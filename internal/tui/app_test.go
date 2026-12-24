package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/gcg/kubew/internal/config"
	"github.com/gcg/kubew/internal/kube"
)

type svc struct {
	name, tag, old     string // old != "" means a rollout with old pods left
	desired, available int
}

// snapshot builds a kube.Snapshot through the real parser.
func snapshot(t *testing.T, kubeContext string, services ...svc) kube.Snapshot {
	t.Helper()
	var items []string
	for _, s := range services {
		rs := func(rev int, tag string, pods, available int) string {
			return fmt.Sprintf(`{"kind":"ReplicaSet","metadata":{"namespace":"default","annotations":{"deployment.kubernetes.io/revision":"%d"},
			"ownerReferences":[{"kind":"Deployment","name":"%s"}]},"spec":{"template":{"spec":{"containers":[{"image":"r/i:%s"}]}}},
			"status":{"replicas":%d,"availableReplicas":%d}}`, rev, s.name, tag, pods, available)
		}
		reason, updated := "NewReplicaSetAvailable", s.desired
		if s.old != "" {
			reason, updated = "ReplicaSetUpdated", 3
			items = append(items, rs(2, s.tag, 3, 3), rs(1, s.old, s.desired-3, s.desired-3))
		} else {
			items = append(items, rs(1, s.tag, s.desired, s.available))
		}
		items = append(items, fmt.Sprintf(`{"kind":"Deployment","metadata":{"name":"%s","namespace":"default"},
		"spec":{"replicas":%d,"template":{"spec":{"containers":[{"image":"r/i:%s"}]}}},
		"status":{"updatedReplicas":%d,"availableReplicas":%d,"conditions":[{"type":"Progressing","reason":"%s"}]}}`,
			s.name, s.desired, s.tag, updated, s.available, reason))
	}
	got, err := kube.Fetch(context.Background(), func(_ context.Context, args ...string) ([]byte, error) {
		if args[0] == "config" {
			return []byte(kubeContext), nil
		}
		return []byte(`{"items":[` + strings.Join(items, ",") + `]}`), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func newModel(c *clock, services ...string) Model {
	c.t = time.Unix(1_000_000, 0) // a zero time means "never synced"
	m := New(nil, config.Config{Services: services}, "", c.now)
	return send(m, tea.WindowSizeMsg{Width: 120, Height: 30})
}

func send(m Model, msg tea.Msg) Model {
	next, _ := m.Update(msg)
	return next.(Model)
}

func view(m Model) string { return ansi.Strip(m.View().Content) }

func line(t *testing.T, m Model, containing string) string {
	t.Helper()
	for _, l := range strings.Split(view(m), "\n") {
		if strings.Contains(l, containing) {
			return strings.Join(strings.Fields(l), " ")
		}
	}
	t.Fatalf("no line containing %q in:\n%s", containing, view(m))
	return ""
}

var api = svc{name: "api", tag: "v1.4.11", desired: 10, available: 10}

func TestRowsShowTrackedServicesOnly(t *testing.T) {
	m := newModel(&clock{}, "default/api", "default/gone")
	m = send(m, fetchedMsg{snap: snapshot(t, "prod", api, svc{name: "other", tag: "v1", desired: 1, available: 1})})
	if got := line(t, m, "api"); !strings.Contains(got, "● api v1.4.11 10/10") {
		t.Errorf("row = %q", got)
	}
	if got := line(t, m, "gone"); !strings.Contains(got, "not found") {
		t.Errorf("row = %q", got)
	}
	if strings.Contains(view(m), "other") {
		t.Error("untracked deployment shown")
	}
}

func TestDeployingRowShowsBothVersions(t *testing.T) {
	m := newModel(&clock{}, "default/api")
	m = send(m, fetchedMsg{snap: snapshot(t, "prod", svc{name: "api", tag: "v1.4.12", old: "v1.4.11", desired: 10, available: 10})})
	if got := line(t, m, "api"); !strings.Contains(got, "api v1.4.11 → v1.4.12") {
		t.Errorf("row = %q", got)
	}
	raw := m.View().Content
	for _, want := range []string{outgoing.Render("v1.4.11"), incoming.Render("v1.4.12")} {
		if !strings.Contains(raw, want) {
			t.Errorf("missing colored %q", want)
		}
	}
}

func TestErrorKeepsRowsAndAgeGrows(t *testing.T) {
	c := &clock{}
	m := newModel(c, "default/api")
	m = send(m, fetchedMsg{snap: snapshot(t, "prod", api)})
	c.t = c.t.Add(40 * time.Second)
	m = send(m, fetchedMsg{err: errors.New("kubectl: login expired")})
	for _, want := range []string{"v1.4.11", "synced 40s ago", "kubectl: login expired"} {
		if !strings.Contains(view(m), want) {
			t.Errorf("missing %q in:\n%s", want, view(m))
		}
	}
	if strings.Contains(m.View().Content, stable.Render("●")) {
		t.Error("stale row still painted green")
	}
}

func TestNoSecondFetchWhileOneIsInFlight(t *testing.T) {
	m := newModel(&clock{}, "default/api")
	r := tea.KeyPressMsg{Code: 'r', Text: "r"}
	if _, cmd := m.Update(r); cmd != nil {
		t.Error("fetch started while the first one is running")
	}
	m = send(m, fetchedMsg{snap: snapshot(t, "prod", api)})
	if _, cmd := m.Update(r); cmd == nil {
		t.Error("no fetch after the previous one finished")
	}
}

func TestMissingPodsTurnRedAfterGrace(t *testing.T) {
	c := &clock{}
	m := newModel(c, "default/api")
	short := snapshot(t, "prod", svc{name: "api", tag: "v1", desired: 14, available: 10})
	m = send(m, fetchedMsg{snap: short})
	c.t = c.t.Add(30 * time.Second)
	m = send(m, fetchedMsg{snap: short})
	if got := line(t, m, "api"); !strings.Contains(got, "● api") {
		t.Errorf("before grace: %q", got)
	}
	c.t = c.t.Add(31 * time.Second)
	m = send(m, fetchedMsg{snap: short})
	if got := line(t, m, "api"); !strings.Contains(got, "✖ api") {
		t.Errorf("after grace: %q", got)
	}

	// A new context starts the grace period over.
	m = send(m, fetchedMsg{snap: snapshot(t, "staging", svc{name: "api", tag: "v9", desired: 14, available: 10})})
	if got := line(t, m, "api"); !strings.Contains(got, "● api v9") {
		t.Errorf("after switch: %q", got)
	}
	if !strings.Contains(view(m), "staging") || strings.Contains(view(m), "prod") {
		t.Errorf("title not switched:\n%s", view(m))
	}
}

func TestStableVersionIsGreen(t *testing.T) {
	m := newModel(&clock{}, "default/api")
	m = send(m, fetchedMsg{snap: snapshot(t, "prod", api)})
	if want := stable.Render("v1.4.11"); !strings.Contains(m.View().Content, want) {
		t.Errorf("version not green:\n%q", m.View().Content)
	}
}

func TestRowsDimWhenAFetchHangs(t *testing.T) {
	c := &clock{}
	m := newModel(c, "default/api")
	m = send(m, fetchedMsg{snap: snapshot(t, "prod", api)})
	c.t = c.t.Add(17 * time.Second)
	if !strings.Contains(m.View().Content, stable.Render("●")) {
		t.Error("dimmed while a slow fetch can still be running")
	}
	c.t = c.t.Add(2 * time.Second)
	if strings.Contains(m.View().Content, stable.Render("●")) {
		t.Error("19s old data still painted green")
	}
}

func TestRowsShowHowLongAgoTheVersionWentOut(t *testing.T) {
	c := &clock{}
	m := newModel(c, "default/api")
	snap := snapshot(t, "prod", api)
	snap.Deployments[0].Deployed = c.now().Add(-49 * time.Hour)
	m = send(m, fetchedMsg{snap: snap})
	if got := line(t, m, "api"); !strings.Contains(got, "10/10 2 days ago") {
		t.Errorf("row = %q", got)
	}
}

func TestSince(t *testing.T) {
	for d, want := range map[time.Duration]string{
		-time.Second:     "0 seconds ago",
		time.Second:      "1 second ago",
		10 * time.Second: "10 seconds ago",
		90 * time.Second: "1 minute ago",
		3 * time.Hour:    "3 hours ago",
		24 * time.Hour:   "1 day ago",
		49 * time.Hour:   "2 days ago",
	} {
		if got := since(d); got != want {
			t.Errorf("since(%v) = %q, want %q", d, got, want)
		}
	}
}

func TestLongVersionsAreShortenedKeepingTheHash(t *testing.T) {
	m := newModel(&clock{}, "default/api")
	m = send(m, fetchedMsg{snap: snapshot(t, "prod", svc{name: "api", desired: 10, available: 10,
		old: "preview_fix-search-index-dri_e2c837a9", tag: "preview_fix-gs-search-index_95578770"})})
	want := "preview_fix…e2c837a9 → preview_fix…95578770"
	if got := line(t, m, "api"); !strings.Contains(got, want) {
		t.Errorf("row = %q, want %q", got, want)
	}
}
