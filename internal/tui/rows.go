package tui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/gcg/kubew/internal/deploy"
	"github.com/gcg/kubew/internal/kube"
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
		}
		out = append(out, r)
	}
	return out
}

func (m Model) renderRow(r row, selected bool) string {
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
		return cursor + muted.Render("○ "+name+"  …")
	case r.d == nil:
		return cursor + muted.Render("○ "+name+"  not found")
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

	const versionWidth = 30
	width, shown := lipgloss.Width(version), versionStyle.Render(version)
	if r.d.OldVersion != "" {
		width = lipgloss.Width(r.d.OldVersion + " → " + version)
		next := incoming
		if r.state == deploy.Failed {
			next = broken
		}
		shown = outgoing.Render(r.d.OldVersion) + muted.Render(" → ") + next.Render(version)
	} else if r.state == deploy.Deploying {
		shown = incoming.Render(version)
	}
	shown += strings.Repeat(" ", max(versionWidth-width, 1))

	out := style.Render(icon) + " " + nameStyle.Render(name) + "  " + shown + pods
	// Old data must not look current, whether the fetch failed or is still hanging.
	if m.err != nil || m.now().Sub(m.synced) > fetchTimeout+pollEvery {
		out = staleRow.Render(icon + " " + name + "  " + strings.TrimSpace(r.d.OldVersion+" "+version) + "  " + pods)
	}
	return cursor + out
}

func (m Model) header() string {
	out := bold.Render("kubew")
	if m.synced.IsZero() {
		return out + muted.Render(" · loading")
	}
	return out + muted.Render(" · ") + kube.ShortContext(m.snap.Context) + muted.Render(" · synced "+age(m.now().Sub(m.synced))+" ago")
}

func age(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	return fmt.Sprintf("%dm", int(d.Minutes()))
}

func (m Model) footer() string {
	if m.err != nil {
		return broken.Render(m.err.Error())
	}
	key := func(k, label string) string { return bold.Render(k) + " " + muted.Render(label) }
	return strings.Join([]string{key("j/k", "move"), key("r", "refresh"), key("q", "quit")}, "  ")
}
