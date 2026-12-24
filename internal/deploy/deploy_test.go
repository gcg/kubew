package deploy

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

const registry = "europe-west1-docker.pkg.dev/p/example/api:"

// dep renders a Deployment as kubectl would list it.
func dep(tag string, desired, updated, available, total int, reason string) string {
	return fmt.Sprintf(`{"kind":"Deployment","metadata":{"name":"api","namespace":"default"},
	"spec":{"replicas":%d,"template":{"spec":{"containers":[{"name":"api","image":"%s%s"}]}}},
	"status":{"replicas":%d,"updatedReplicas":%d,"availableReplicas":%d,
	"conditions":[{"type":"Progressing","reason":"%s"}]}}`, desired, registry, tag, total, updated, available, reason)
}

func rs(tag string, revision, pods, available int) string {
	return fmt.Sprintf(`{"kind":"ReplicaSet","metadata":{"name":"api-%d","namespace":"default",
	"annotations":{"deployment.kubernetes.io/revision":"%d"},
	"ownerReferences":[{"kind":"Deployment","name":"api"}]},
	"spec":{"template":{"spec":{"containers":[{"name":"api","image":"%s%s"}]}}},
	"status":{"replicas":%d,"availableReplicas":%d}}`, revision, revision, registry, tag, pods, available)
}

func list(items ...string) []byte {
	return []byte(`{"items":[` + strings.Join(items, ",") + `]}`)
}

func TestVersion(t *testing.T) {
	for image, want := range map[string]string{
		"europe-west1-docker.pkg.dev/p/example/api:v1.4.11": "v1.4.11",
		"host:5000/api":                  "latest",
		"api@sha256:0123456789abcdef":    "sha256:0123456789ab",
		"api:v1@sha256:0123456789abcdef": "v1",
	} {
		if got := Version(image); got != want {
			t.Errorf("Version(%q) = %q, want %q", image, got, want)
		}
	}
}

func TestParse(t *testing.T) {
	const done, going = "NewReplicaSetAvailable", "ReplicaSetUpdated"
	tests := []struct {
		name  string
		in    []byte
		want  Deployment
		state State
		later State // state after 61s of missing pods
	}{
		{"stable", list(dep("v1", 10, 10, 10, 10, done), rs("v1", 2, 10, 10), rs("v0", 1, 0, 0)),
			Deployment{Version: "v1", Desired: 10, Available: 10, NewPods: 10}, Stable, Stable},
		{"rolling", list(dep("v1.4.12", 10, 3, 10, 10, going), rs("v1.4.12", 2, 3, 3), rs("v1.4.11", 1, 7, 7)),
			Deployment{Version: "v1.4.12", OldVersion: "v1.4.11", Desired: 10, Available: 10, NewPods: 3, OldPods: 7}, Deploying, Deploying},
		{"not observed", list(dep("v2", 2, 2, 2, 2, done), rs("v1", 1, 2, 2)),
			Deployment{Version: "v2", OldVersion: "v1", Desired: 2, Available: 2, OldPods: 2}, Deploying, Deploying},
		{"restart", list(dep("v1", 2, 1, 2, 3, going), rs("v1", 2, 1, 0), rs("v1", 1, 2, 2)),
			Deployment{Version: "v1", OldVersion: "v1", Desired: 2, Available: 2, OldPods: 2}, Deploying, Deploying},
		{"double deploy", list(dep("v3", 10, 1, 10, 10, going), rs("v3", 3, 1, 1), rs("v1", 1, 5, 5), rs("v2", 2, 4, 4)),
			Deployment{Version: "v3", OldVersion: "v2", Desired: 10, Available: 10, NewPods: 1, OldPods: 9}, Deploying, Deploying},
		{"deadline", list(dep("v2", 2, 1, 1, 2, "ProgressDeadlineExceeded"), rs("v2", 2, 1, 0), rs("v1", 1, 1, 1)),
			Deployment{Version: "v2", OldVersion: "v1", Desired: 2, Available: 1, OldPods: 1}, Failed, Failed},
		{"scaling", list(dep("v1", 14, 14, 10, 14, done), rs("v1", 1, 14, 10)),
			Deployment{Version: "v1", Desired: 14, Available: 10, NewPods: 10}, Stable, Unhealthy},
		{"none available", list(dep("v1", 2, 2, 0, 2, done), rs("v1", 1, 2, 0)),
			Deployment{Version: "v1", Desired: 2}, Unhealthy, Unhealthy},
		{"zero", list(dep("v1", 0, 0, 0, 0, done), rs("v1", 1, 0, 0)),
			Deployment{Version: "v1"}, Idle, Idle},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(tt.in)
			if err != nil || len(got) != 1 {
				t.Fatalf("Parse = %v, %v", got, err)
			}
			d := got[0]
			if s := d.State(0); s != tt.state {
				t.Errorf("State(0) = %v, want %v", s, tt.state)
			}
			if s := d.State(61 * time.Second); s != tt.later {
				t.Errorf("State(61s) = %v, want %v", s, tt.later)
			}
			d.rollingOut, d.failed = false, false
			tt.want.Namespace, tt.want.Name = "default", "api"
			if d != tt.want {
				t.Errorf("got %+v, want %+v", d, tt.want)
			}
		})
	}
}

func TestParseDeployedIsWhenTheCurrentReplicaSetWasCreated(t *testing.T) {
	at := func(s, when string) string {
		return strings.Replace(s, `"metadata":{`, `"metadata":{"creationTimestamp":"`+when+`",`, 1)
	}
	got, err := Parse(list(dep("v2", 1, 1, 1, 1, "NewReplicaSetAvailable"),
		at(rs("v1", 1, 0, 0), "2026-01-01T00:00:00Z"), at(rs("v2", 2, 1, 1), "2026-02-03T04:05:06Z")))
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC); !got[0].Deployed.Equal(want) {
		t.Errorf("Deployed = %v, want %v", got[0].Deployed, want)
	}
}

func TestParsePicksContainerNamedLikeDeploymentAndSorts(t *testing.T) {
	item := func(ns, name string) string {
		return fmt.Sprintf(`{"kind":"Deployment","metadata":{"name":"%s","namespace":"%s"},
		"spec":{"template":{"spec":{"containers":[{"name":"proxy","image":"proxy:v9"},{"name":"%s","image":"app:v1"}]}}}}`, name, ns, name)
	}
	got, err := Parse(list(item("default", "widget"), item("default", "api"), item("a", "zed")))
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, d := range got {
		order = append(order, d.Namespace+"/"+d.Name+"@"+d.Version)
	}
	want := "a/zed@v1 default/api@v1 default/widget@v1"
	if strings.Join(order, " ") != want {
		t.Errorf("got %v, want %s", order, want)
	}
}

func TestParseInvalid(t *testing.T) {
	if _, err := Parse([]byte("error: not logged in")); err == nil {
		t.Error("want error")
	}
}
