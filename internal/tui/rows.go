package tui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/gcg/kubew/internal/deploy"
)

var (
	// ANSI colors only, so the terminal theme decides the shades.
	stable   = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	outgoing = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	incoming = lipgloss.NewStyle().Foreground(lipgloss.Color("4")).Bold(true)
	broken   = lipgloss.NewStyle().Foreground(lipgloss.Color("1")).Bold(true)
	muted    = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	staleRow = muted.Faint(true)
	bold     = lipgloss.NewStyle().Bold(true)
	plain    = lipgloss.NewStyle()
)

var spinner = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

type row struct {
	name  string
	d     *deploy.Deployment // nil when the cluster has no such deployment
	state deploy.State
}

// rows lists the tracked services in config order.
func (m Model) rows() []row {
	found := map[string]*deploy.Deployment{}
	for i, d := range m.snap.Deployments {
		found[d.Namespace+"/"+d.Name] = &m.snap.Deployments[i]
	}
	var out []row
	for _, key := range m.cfg.Services {
		r := row{name: strings.TrimPrefix(key, "default/"), d: found[key]}
		if r.d != nil {
			var missingFor time.Duration
			if since, ok := m.missing[key]; ok {
				missingFor = m.now().Sub(since)
			}
			r.state = r.d.State(missingFor)
			d := *r.d // shorten a copy, the snapshot keeps the full tags
			d.Version, d.OldVersion = short(d.Version), short(d.OldVersion)
			r.d = &d
		}
		out = append(out, r)
	}
	return out
}

// maxVersion keeps one long branch tag from pushing every row's pods to the right.
const maxVersion = 20

// short cuts the middle of a long tag, keeping the commit hash at its end.
// Image tags are ASCII, so slicing bytes is safe.
func short(v string) string {
	if len(v) <= maxVersion {
		return v
	}
	return v[:maxVersion-9] + "…" + v[len(v)-8:]
}

// renderRow returns one line, or two when the pane is too narrow for the pods.
func (m Model) renderRow(r row, selected bool, width, inner int) []string {
	nameWidth := 0
	for _, key := range m.cfg.Services {
		nameWidth = max(nameWidth, lipgloss.Width(strings.TrimPrefix(key, "default/")))
	}
	cursor := "  "
	if selected {
		cursor = incoming.Render("▸") + " "
	}
	name := r.name + strings.Repeat(" ", nameWidth-lipgloss.Width(r.name))

	icon, style, versionStyle := "●", stable, stable
	var version, pods string
	switch {
	case m.synced.IsZero():
		return []string{cursor + muted.Render("○ "+name+"  …")}
	case r.d == nil:
		return []string{cursor + muted.Render("○ "+name+"  not found")}
	default:
		version, pods = r.d.Version, fmt.Sprintf("%d/%d", r.d.Available, r.d.Desired)
	}
	nameStyle := plain
	switch r.state {
	case deploy.Deploying:
		icon, style, nameStyle = spinner[m.frame%len(spinner)], outgoing, outgoing
	case deploy.Unhealthy, deploy.Failed:
		icon, style, nameStyle, versionStyle = "✖", broken, broken, broken
	case deploy.Idle:
		icon, style, nameStyle, versionStyle = "○", muted, muted, muted
	}
	if selected {
		nameStyle = nameStyle.Bold(true)
	}

	versionWidth, shown := lipgloss.Width(version), versionStyle.Render(version)
	if r.d.OldVersion != "" {
		versionWidth = lipgloss.Width(r.d.OldVersion + " → " + version)
		next := incoming
		if r.state == deploy.Failed {
			next = broken
		}
		shown = outgoing.Render(r.d.OldVersion) + muted.Render(" → ") + next.Render(version)
	} else if r.state == deploy.Deploying {
		shown = incoming.Render(version)
	}
	shown += strings.Repeat(" ", max(m.versionWidth()-versionWidth, 0))

	// Padded so the ages line up; a rollout bar is wider and simply pushes its own age out.
	podsWidth := 0
	for _, other := range m.rows() {
		if other.d != nil {
			podsWidth = max(podsWidth, len(fmt.Sprintf("%d/%d", other.d.Available, other.d.Desired)))
		}
	}
	// Same threshold as ghp and promptbook for a wide pane.
	if width >= 110 && r.d.OldPods > 0 {
		pods = rolloutBar(r.d.NewPods, r.d.Desired) + "  " +
			incoming.Render(fmt.Sprintf("%d new", r.d.NewPods)) + muted.Render(" · ") +
			outgoing.Render(fmt.Sprintf("%d old", r.d.OldPods))
	}
	if !r.d.Deployed.IsZero() {
		pods += strings.Repeat(" ", max(podsWidth-lipgloss.Width(pods), 0)) + "  " + muted.Render(since(m.now().Sub(r.d.Deployed)))
	}
	out := style.Render(icon) + " " + nameStyle.Render(name) + "  " + shown
	// Old data must not look current, whether the fetch failed or is still hanging.
	if m.err != nil || m.now().Sub(m.synced) > fetchTimeout+pollEvery {
		out = staleRow.Render(icon + " " + name + "  " + strings.TrimSpace(r.d.OldVersion+" "+version))
		pods = staleRow.Render(ansi.Strip(pods))
	}
	out = cursor + out
	if lipgloss.Width(out)+2+lipgloss.Width(pods) <= inner {
		return []string{out + "  " + pods}
	}
	return []string{out, "    " + pods}
}

func (m Model) versionWidth() int {
	w := 0
	for _, r := range m.rows() {
		if r.d == nil {
			continue
		}
		v := r.d.Version
		if r.d.OldVersion != "" {
			v = r.d.OldVersion + " → " + v
		}
		w = max(w, lipgloss.Width(v))
	}
	return w
}

// rolloutBar is ten cells: blue for new pods, yellow for the rest.
func rolloutBar(newPods, desired int) string {
	filled := 0
	if desired > 0 {
		filled = min(newPods*10/desired, 10)
	}
	return incoming.Render(strings.Repeat("━", filled)) + outgoing.Render(strings.Repeat("━", 10-filled))
}

// section is the "SERVICES (n) · m deploying ───" line.
func (m Model) section(width int) string {
	deploying := 0
	for _, r := range m.rows() {
		if r.d != nil && r.state == deploy.Deploying {
			deploying++
		}
	}
	out := muted.Bold(true).Render("SERVICES") + muted.Render(fmt.Sprintf(" (%d)", len(m.cfg.Services)))
	if deploying > 0 {
		out += muted.Render(" · ") + outgoing.Render(fmt.Sprintf("%d deploying", deploying))
	}
	return out + " " + muted.Render(strings.Repeat("─", max(width-lipgloss.Width(out)-1, 0)))
}

func age(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	return fmt.Sprintf("%dm", int(d.Minutes()))
}

// since is how long ago something happened, in its largest whole unit.
func since(d time.Duration) string {
	d = max(d, 0) // the cluster clock can be ahead of this one
	n, unit := int(d/time.Second), "second"
	switch {
	case d >= 24*time.Hour:
		n, unit = int(d/(24*time.Hour)), "day"
	case d >= time.Hour:
		n, unit = int(d/time.Hour), "hour"
	case d >= time.Minute:
		n, unit = int(d/time.Minute), "minute"
	}
	if n != 1 {
		unit += "s"
	}
	return fmt.Sprintf("%d %s ago", n, unit)
}

func (m Model) footer() string {
	key := func(k, label string) string { return bold.Render(k) + " " + muted.Render(label) }
	if m.picker != nil {
		if m.picker.err != nil {
			return broken.Render("not saved: " + m.picker.err.Error())
		}
		return strings.Join([]string{key("j/k", "move"), key("space", "toggle"), key("enter", "save"), key("esc", "cancel")}, "  ")
	}
	if m.err != nil {
		return broken.Render(m.err.Error())
	}
	return strings.Join([]string{key("j/k", "move"), key("s", "services"), key("r", "refresh"), key("q", "quit")}, "  ")
}
