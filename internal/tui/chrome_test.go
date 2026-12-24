package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const gke = "gke_p_europe-west1_example-eu-1"

func deployingModel(t *testing.T, width, height int) Model {
	t.Helper()
	c := &clock{}
	m := newModel(c, "default/api", "default/sdk", "default/widget")
	m = send(m, tea.WindowSizeMsg{Width: width, Height: height})
	m = send(m, fetchedMsg{snap: snapshot(t, gke,
		svc{name: "api", tag: "v1.4.11", desired: 10, available: 10},
		svc{name: "sdk", tag: "v1.4.11", desired: 2, available: 2},
		svc{name: "widget", tag: "v1.4.12", old: "v1.4.11", desired: 10, available: 10})})
	c.t = c.t.Add(2 * time.Second)
	return m
}

func TestLayoutFitsEveryWidth(t *testing.T) {
	for _, width := range []int{140, 80, 40} {
		m := deployingModel(t, width, 30)
		out := view(m)
		for _, l := range strings.Split(out, "\n") {
			if w := lipgloss.Width(l); w > width {
				t.Errorf("width %d: line is %d wide: %q", width, w, l)
			}
		}
		for _, want := range []string{"context: example-eu-1", "2s ago", "SERVICES (3) · 1 deploying", "v1.4.11 → v1.4.12", "10/10"} {
			if !strings.Contains(out, want) {
				t.Errorf("width %d: missing %q in:\n%s", width, want, out)
			}
		}
		if got := strings.Contains(out, "3 new · 7 old"); got != (width >= 110) {
			t.Errorf("width %d: bar shown = %v\n%s", width, got, out)
		}
		if strings.ContainsAny(out, "█▀▄") || strings.Count(out, "example-eu-1") != 1 {
			t.Errorf("width %d: cluster should appear once, with no banner:\n%s", width, out)
		}
		if top := strings.Split(out, "\n")[0]; !strings.Contains(top, "context: example-eu-1") || strings.Contains(top, "kubew") {
			t.Errorf("width %d: title = %q", width, top)
		}
	}
}

func TestWideRowsKeepPodCounts(t *testing.T) {
	m := deployingModel(t, 140, 30)
	if got := line(t, m, "● api"); !strings.Contains(got, "10/10") {
		t.Errorf("row = %q", got)
	}
	bar := incoming.Render("━━━") + outgoing.Render("━━━━━━━")
	if !strings.Contains(m.View().Content, bar) {
		t.Errorf("bar should be 3 blue, 7 yellow:\n%q", m.View().Content)
	}
}

func TestLongListScrollsToTheCursor(t *testing.T) {
	var services []string
	for i := range 40 {
		services = append(services, fmt.Sprintf("default/svc-%02d", i))
	}
	m := newModel(&clock{}, services...)
	m = send(m, tea.WindowSizeMsg{Width: 80, Height: 12})
	m = send(m, fetchedMsg{snap: snapshot(t, "prod")})
	for range 39 {
		m = send(m, tea.KeyPressMsg{Code: 'j', Text: "j"})
	}
	out := view(m)
	if !strings.Contains(out, "svc-39") || strings.Contains(out, "svc-00") {
		t.Errorf("cursor row not visible:\n%s", out)
	}
	if n := strings.Count(out, "\n") + 1; n > 12 {
		t.Errorf("view is %d lines", n)
	}
}
