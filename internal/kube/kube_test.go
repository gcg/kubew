package kube

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFetch(t *testing.T) {
	var calls []string
	run := func(_ context.Context, args ...string) ([]byte, error) {
		calls = append(calls, strings.Join(args, " "))
		if args[0] == "config" {
			return []byte("gke_p_r_prod\n"), nil
		}
		return []byte(`{"items":[{"kind":"Deployment","metadata":{"name":"api","namespace":"default"}}]}`), nil
	}
	got, err := Fetch(context.Background(), run)
	if err != nil {
		t.Fatal(err)
	}
	if got.Context != "gke_p_r_prod" || len(got.Deployments) != 1 || got.Deployments[0].Name != "api" {
		t.Errorf("got %+v", got)
	}
	want := "config current-context|--context gke_p_r_prod get deployments,replicasets -A -o json --request-timeout=10s"
	if strings.Join(calls, "|") != want {
		t.Errorf("calls = %q", calls)
	}
}

func TestFetchError(t *testing.T) {
	boom := errors.New("boom")
	run := func(_ context.Context, args ...string) ([]byte, error) {
		if args[0] == "config" {
			return []byte("ctx"), nil
		}
		return nil, boom
	}
	got, err := Fetch(context.Background(), run)
	if !errors.Is(err, boom) || got.Context != "" || got.Deployments != nil {
		t.Errorf("got %+v, %v", got, err)
	}
}

func fakeKubectl(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "kubectl"), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
}

func TestExecIgnoresStderr(t *testing.T) {
	fakeKubectl(t, "echo 'W: deprecated auth' >&2\necho '{}'\n")
	out, err := Exec(context.Background(), "get")
	if err != nil || string(out) != "{}\n" {
		t.Errorf("got %q, %v", out, err)
	}
}

func TestExecErrorIsLastStderrLine(t *testing.T) {
	fakeKubectl(t, "echo 'E1224 memcache.go:265] noise' >&2\necho 'Unable to connect: login expired' >&2\necho >&2\nexit 1\n")
	_, err := Exec(context.Background(), "get")
	if err == nil || err.Error() != "kubectl: Unable to connect: login expired" {
		t.Errorf("err = %v", err)
	}
}

// A credential plugin is a child of kubectl and keeps its pipes open after kubectl is killed.
func TestExecTimesOutWhenAChildHoldsThePipes(t *testing.T) {
	fakeKubectl(t, "/bin/sleep 20 &\nwait\n")
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := Exec(ctx, "get")
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("Exec took %v", took)
	}
	if err == nil || err.Error() != "kubectl: timed out" {
		t.Errorf("err = %v", err)
	}
}

func TestShortContext(t *testing.T) {
	for in, want := range map[string]string{
		"gke_example-123456_europe-west1_example-eu-1": "example-eu-1",
		"minikube": "minikube",
		"my_local": "my_local",
	} {
		if got := ShortContext(in); got != want {
			t.Errorf("ShortContext(%q) = %q, want %q", in, got, want)
		}
	}
}
