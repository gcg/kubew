package tui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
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
		}
		out = append(out, r)
	}
	return out
}

const (
	// maxVersion keeps one long branch tag from pushing every row's pods to the right.
	maxVersion = 20
	// minVersion still leaves room for the commit hash.
	minVersion = 12
)

// short cuts the middle of a long tag, keeping the commit hash at its end.
// Image tags are ASCII, so slicing bytes is safe.
func short(v string, limit int) string {
	if len(v) <= limit {
		return v
	}
	return v[:limit-9] + "…" + v[len(v)-8:]
}

// versions is the plain version column of a deployment.
func versions(d *deploy.Deployment, limit int) string {
	if d.OldVersion == "" {
		return short(d.Version, limit)
	}
	return short(d.OldVersion, limit) + " → " + short(d.Version, limit)
}

type ageStyle int

const (
	noAge    ageStyle = iota
	shortAge          // 14m
	longAge           // 14 minutes ago
)

// Reserved width of the age column, so rows don't jump as the ages tick.
var ageWidth = map[ageStyle]int{noAge: 0, shortAge: 2 + len("999d"), longAge: 2 + len("59 minutes ago")}

// layout is how much detail the rows show. It is shared by all of them, so columns stay aligned.
type layout struct {
	bar                 bool // rollout bar instead of the pod count
	age                 ageStyle
	limit               int  // longest version
	wrap                bool // rollouts put their pods on a second line
	name, version, pods int  // column widths
}

// layout picks the most detailed layout that fits in inner columns.
func (m Model) layout(width, inner int) layout {
	rows := m.rows()
	// Same threshold as ghp and promptbook for a wide pane.
	tries := []layout{{bar: width >= 110, age: longAge, limit: maxVersion}}
	// Versions are cut before ages, because a narrower age column would move the pods.
	for _, age := range []ageStyle{longAge, shortAge} {
		for limit := maxVersion; limit >= minVersion; limit-- {
			tries = append(tries, layout{age: age, limit: limit})
		}
	}
	tries = append(tries, layout{limit: minVersion})

	var l layout
	for _, wrap := range []bool{false, true} {
		for _, l = range tries {
			l.wrap = wrap
			if l.measure(rows) <= inner {
				return l
			}
		}
	}
	return l
}

// measure sets the column widths and returns the width of the widest row.
func (l *layout) measure(rows []row) int {
	for _, r := range rows {
		l.name = max(l.name, lipgloss.Width(r.name))
		if r.d == nil {
			continue
		}
		l.pods = max(l.pods, len(podCount(r.d)))
		if !l.wrap || r.d.OldVersion == "" {
			l.version = max(l.version, lipgloss.Width(versions(r.d, l.limit)))
		}
	}
	left := 4 + l.name + 2 // cursor, icon, name
	widest := left + l.version + 2 + l.pods + ageWidth[l.age]
	for _, r := range rows {
		switch {
		case r.d == nil:
		case l.wrap && r.d.OldVersion != "":
			widest = max(widest, left+lipgloss.Width(versions(r.d, l.limit)))
		case l.bar && r.d.OldPods > 0:
			widest = max(widest, left+l.version+2+lipgloss.Width(rollout(r.d))+ageWidth[l.age])
		}
	}
	return widest
}

func podCount(d *deploy.Deployment) string { return fmt.Sprintf("%d/%d", d.Available, d.Desired) }

// rollout is the bar with the new and old pod counts.
func rollout(d *deploy.Deployment) string {
	return rolloutBar(d.NewPods, d.Desired) + "  " +
		incoming.Render(fmt.Sprintf("%d new", d.NewPods)) + muted.Render(" · ") +
		outgoing.Render(fmt.Sprintf("%d old", d.OldPods))
}

// renderRow returns one line, or two when the pane is too narrow for the pods.
func (m Model) renderRow(r row, selected bool, l layout, inner int) []string {
	cursor := "  "
	if selected {
		cursor = incoming.Render("▸") + " "
	}
	name := r.name + strings.Repeat(" ", l.name-lipgloss.Width(r.name))

	icon, style, versionStyle := "●", stable, stable
	var version, pods string
	switch {
	case m.synced.IsZero():
		return []string{cursor + muted.Render("○ "+name+"  …")}
	case r.d == nil:
		return []string{cursor + muted.Render("○ "+name+"  not found")}
	default:
		version, pods = short(r.d.Version, l.limit), podCount(r.d)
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

	oldVersion, shown := short(r.d.OldVersion, l.limit), versionStyle.Render(version)
	if oldVersion != "" {
		next := incoming
		if r.state == deploy.Failed {
			next = broken
		}
		shown = outgoing.Render(oldVersion) + muted.Render(" → ") + next.Render(version)
	} else if r.state == deploy.Deploying {
		shown = incoming.Render(version)
	}
	shown += strings.Repeat(" ", max(l.version-lipgloss.Width(shown), 0))

	if l.bar && r.d.OldPods > 0 {
		pods = rollout(r.d)
	}
	age, ageStyle := "", muted
	if l.age != noAge && !r.d.Deployed.IsZero() {
		ago := m.now().Sub(r.d.Deployed)
		age = since(ago)
		if l.age == shortAge {
			age = sinceShort(ago)
		}
	}
	out := style.Render(icon) + " " + nameStyle.Render(name) + "  " + shown
	// Old data must not look current, whether the fetch failed or is still hanging.
	if m.err != nil || m.now().Sub(m.synced) > fetchTimeout+pollEvery {
		out = staleRow.Render(icon + " " + name + "  " + strings.TrimSpace(oldVersion+" "+version))
		pods, ageStyle = staleRow.Render(ansi.Strip(pods)), staleRow
	}
	out = cursor + out
	// Pods and age are anchored to the right edge, so a longer version doesn't move them.
	right := pods + strings.Repeat(" ", max(ageWidth[l.age]-len(age), 0)) + ageStyle.Render(age)
	gap := inner - lipgloss.Width(out) - lipgloss.Width(right)
	if !(l.wrap && oldVersion != "") && gap >= 2 {
		return []string{out + strings.Repeat(" ", gap) + right}
	}
	return []string{out, strings.Repeat(" ", max(inner-lipgloss.Width(right), 4)) + right}
}

// rowLine starts an underline that is only just visible on the terminal's background.
func rowLine(bg tea.BackgroundColorMsg) string {
	if bg.Color == nil {
		return ""
	}
	line := lipgloss.Darken(bg, 0.10)
	if bg.IsDark() {
		line = lipgloss.Lighten(bg, 0.08)
	}
	r, g, b, _ := line.RGBA()
	return fmt.Sprintf("\x1b[4;58;2;%d;%d;%dm", r>>8, g>>8, b>>8)
}

// underline draws a thin line under s, as started by on, across width columns, without using a row of its own.
// The styles inside s end with a full reset, so the underline is turned back on after each one.
func underline(s, on string, width int) string {
	s += strings.Repeat(" ", max(width-lipgloss.Width(s), 0))
	return on + strings.ReplaceAll(s, "\x1b[m", "\x1b[m"+on) + "\x1b[m"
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

// sinceShort is since for narrow panes: "14m" for "14 minutes ago".
func sinceShort(d time.Duration) string {
	n, unit, _ := strings.Cut(since(d), " ")
	return n + unit[:1]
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
