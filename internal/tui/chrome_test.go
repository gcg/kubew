package tui

import (
	"fmt"
	"image/color"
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

// One long rollout must not make some of the other rows wrap: the whole list gets compact instead.
func TestLongRolloutFitsTheAvailableWidth(t *testing.T) {
	c := &clock{}
	m := newModel(c, "default/api", "default/api-stage", "default/platform", "default/widget-cache")
	snap := snapshot(t, gke,
		svc{name: "api", tag: "v13.23.0", desired: 14, available: 14},
		svc{name: "api-stage", tag: "preview_docs-new_42f53aa5", old: "preview_docs-old_3732f2bb", desired: 4, available: 4},
		svc{name: "platform", tag: "v3.2.32", desired: 2, available: 2},
		svc{name: "widget-cache", tag: "v1.0.18", desired: 5, available: 5})
	for i, ago := range []time.Duration{9 * time.Minute, 15 * time.Second, 14 * time.Minute, 24 * time.Hour} {
		snap.Deployments[i].Deployed = c.now().Add(-ago)
	}
	m = send(m, fetchedMsg{snap: snap})
	for width := 30; width <= 140; width++ {
		m = send(m, tea.WindowSizeMsg{Width: width, Height: 30})
		out := view(m)
		for _, l := range strings.Split(out, "\n") {
			if w := lipgloss.Width(l); w > width {
				t.Errorf("width %d: line is %d wide: %q", width, w, l)
			}
		}
		column := -1
		for name, pods := range map[string]string{"● api ": "14/14", "● platform": "2/2", "● widget-cache": "5/5"} {
			for _, l := range strings.Split(out, "\n") {
				if !strings.Contains(l, name) {
					continue
				}
				before, _, found := strings.Cut(l, pods)
				at := lipgloss.Width(before + pods)
				if width >= 40 && (!found || column >= 0 && at != column) {
					t.Errorf("width %d: pods wrapped or out of line:\n%s", width, out)
				}
				column = at
			}
		}
		if got := line(t, m, "api-stage"); width >= 60 && !strings.Contains(got, "4/4") && !strings.Contains(got, "3 new · 1 old") {
			t.Errorf("width %d: rollout wrapped:\n%s", width, out)
		}
	}
	for width, want := range map[int]string{95: "14 minutes ago", 80: "14 minutes ago", 66: "14m", 52: "14m"} {
		m = send(m, tea.WindowSizeMsg{Width: width, Height: 30})
		if got := line(t, m, "platform"); !strings.Contains(got, "2/2 "+want) {
			t.Errorf("width %d: row = %q, want age %q", width, got, want)
		}
	}
}

// A thin line separates the services: every row but the last is underlined, gaps included.
func TestRowsAreUnderlinedExceptTheLast(t *testing.T) {
	for _, width := range []int{140, 80, 40} {
		m := deployingModel(t, width, 30)
		if strings.Contains(m.View().Content, "\x1b[4") {
			t.Errorf("width %d: lines drawn before the background is known", width)
		}
		m = send(m, tea.BackgroundColorMsg{Color: color.White})
		inner := width - 2 - 2*paneHorizontalPadding(width)
		l := m.layout(width, inner)
		for _, r := range m.rows() {
			lines := m.renderRow(r, false, l, inner)
			got := underline(lines[len(lines)-1], m.rowLine, inner)
			if w := lipgloss.Width(got); w != inner {
				t.Errorf("width %d: underlined %s is %d wide, want %d", width, r.name, w, inner)
			}
			if resets := strings.Count(got, "\x1b[m"); strings.Count(got, m.rowLine) != resets {
				t.Errorf("width %d: a color reset ends the line early: %q", width, got)
			}
		}
		if n := len(strings.Split(m.View().Content, "\n")); n != 30 {
			t.Errorf("width %d: view is %d lines, want 30", width, n)
		}
		for _, line := range strings.Split(m.View().Content, "\n") {
			for name, want := range map[string]bool{"api": true, "sdk": true, "widget": false} {
				if strings.Contains(line, name) && strings.Contains(line, m.rowLine) != want {
					t.Errorf("width %d: %s underlined = %v, want %v", width, name, !want, want)
				}
			}
		}
	}
}

// A rollout widens the version column; the pod counts of the other rows must not move.
func TestPodCountsStayPutWhenARolloutStarts(t *testing.T) {
	const tag = "preview_docs-new_42f53aa5"
	for width := 80; width <= 140; width++ {
		m := newModel(&clock{}, "default/api", "default/api-stage")
		m = send(m, tea.WindowSizeMsg{Width: width, Height: 30})
		column := func(old string) int {
			m = send(m, fetchedMsg{snap: snapshot(t, gke, api, svc{name: "api-stage", tag: tag, old: old, desired: 4, available: 4})})
			for _, l := range strings.Split(view(m), "\n") {
				if before, _, ok := strings.Cut(l, "10/10"); ok {
					return lipgloss.Width(before)
				}
			}
			t.Fatalf("width %d: no pod count in:\n%s", width, view(m))
			return 0
		}
		if before, during := column(""), column("preview_docs-old_3732f2bb"); before != during {
			t.Errorf("width %d: pods moved from column %d to %d", width, before, during)
		}
	}
}

func TestRowLineStaysCloseToTheBackground(t *testing.T) {
	for bg, want := range map[color.RGBA]string{
		{R: 240, G: 235, B: 190, A: 255}: "\x1b[4;58;2;216;211;171m",
		{R: 30, G: 30, B: 32, A: 255}:    "\x1b[4;58;2;50;50;52m",
	} {
		if got := rowLine(tea.BackgroundColorMsg{Color: bg}); got != want {
			t.Errorf("rowLine(%v) = %q, want %q", bg, got, want)
		}
	}
}

// Ages end where the section line above them ends, at every width and during a rollout.
func TestAgesEndAtTheRightEdge(t *testing.T) {
	c := &clock{}
	m := newModel(c, "default/api", "default/widget")
	snap := snapshot(t, gke, api, svc{name: "widget", tag: "v1.4.12", old: "v1.4.11", desired: 10, available: 10})
	snap.Deployments[0].Deployed = c.now().Add(-49 * time.Hour)
	snap.Deployments[1].Deployed = c.now().Add(-14 * time.Minute)
	m = send(m, fetchedMsg{snap: snap})
	for width := 40; width <= 140; width++ {
		m = send(m, tea.WindowSizeMsg{Width: width, Height: 30})
		ages := 0
		for _, l := range strings.Split(view(m), "\n")[3:] {
			l = strings.TrimSuffix(l, "│")
			text := strings.TrimRight(l, " ")
			if !strings.HasSuffix(text, "2 days ago") && !strings.HasSuffix(text, "14 minutes ago") &&
				!strings.HasSuffix(text, " 2d") && !strings.HasSuffix(text, " 14m") {
				continue
			}
			ages++
			if gap := len(l) - len(text); gap != paneHorizontalPadding(width) {
				t.Errorf("width %d: %d columns left after the age: %q", width, gap, l)
			}
		}
		if ages != 2 && (ages != 0 || width >= 60) { // narrow panes may hide them all
			t.Errorf("width %d: %d ages shown, want 2:\n%s", width, ages, view(m))
		}
	}
}
