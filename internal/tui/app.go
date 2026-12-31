// Package tui is the Bubble Tea screen.
package tui

import (
	"context"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/gcg/kubew/internal/config"
	"github.com/gcg/kubew/internal/deploy"
	"github.com/gcg/kubew/internal/kube"
)

const (
	pollEvery    = 3 * time.Second
	fetchTimeout = 15 * time.Second
)

type (
	fetchedMsg struct {
		snap kube.Snapshot
		err  error
	}
	pollMsg struct{}
	animMsg struct{}
)

type Model struct {
	run     kube.Runner
	cfg     config.Config
	cfgPath string
	now     func() time.Time

	snap     kube.Snapshot
	synced   time.Time // last successful fetch
	err      error
	fetching bool
	missing  map[string]time.Time // since when a deployment has had too few pods

	rowLine                      string // underline between services, empty until the background color is known
	cursor, frame, width, height int
	picker                       *picker // nil while the list is showing
}

func New(run kube.Runner, cfg config.Config, cfgPath string, now func() time.Time) Model {
	// Init has a value receiver, so the first fetch is marked here.
	return Model{run: run, cfg: cfg, cfgPath: cfgPath, now: now, fetching: true, missing: map[string]time.Time{}}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(m.fetch(), poll(), m.animate(), tea.RequestBackgroundColor)
}

func (m Model) fetch() tea.Cmd {
	run := m.run
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), fetchTimeout)
		defer cancel()
		snap, err := kube.Fetch(ctx, run)
		return fetchedMsg{snap, err}
	}
}

// startFetch returns nil while a fetch is already running.
func (m *Model) startFetch() tea.Cmd {
	if m.fetching {
		return nil
	}
	m.fetching = true
	return m.fetch()
}

func poll() tea.Cmd {
	return tea.Tick(pollEvery, func(time.Time) tea.Msg { return pollMsg{} })
}

// animate redraws the age every second, and faster while a spinner is showing.
func (m Model) animate() tea.Cmd {
	every := time.Second
	for _, r := range m.rows() {
		if r.d != nil && r.state == deploy.Deploying {
			every = 150 * time.Millisecond
		}
	}
	return tea.Tick(every, func(time.Time) tea.Msg { return animMsg{} })
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.BackgroundColorMsg:
		m.rowLine = rowLine(msg)
	case pollMsg:
		cmd := m.startFetch()
		// Asked again each time, because the terminal can switch between light and dark.
		return m, tea.Batch(cmd, poll(), tea.RequestBackgroundColor)
	case animMsg:
		m.frame++
		return m, m.animate()
	case fetchedMsg:
		m.fetched(msg)
	case tea.KeyPressMsg:
		switch key := msg.String(); {
		case key == "q" || key == "ctrl+c":
			return m, tea.Quit
		case m.picker != nil:
			m.pick(key)
		case key == "s" && !m.synced.IsZero():
			m.picker = m.newPicker()
		case key == "r":
			cmd := m.startFetch()
			return m, cmd
		case key == "j" || key == "down":
			m.cursor = min(m.cursor+1, max(len(m.cfg.Services)-1, 0))
		case key == "k" || key == "up":
			m.cursor = max(m.cursor-1, 0)
		}
	}
	return m, nil
}

func (m *Model) fetched(msg fetchedMsg) {
	m.fetching = false
	m.err = msg.err
	if msg.err != nil {
		return
	}
	if msg.snap.Context != m.snap.Context {
		m.missing = map[string]time.Time{}
	}
	first := m.synced.IsZero()
	m.snap, m.synced = msg.snap, m.now()
	if first && len(m.cfg.Services) == 0 {
		m.picker = m.newPicker()
	}
	for _, d := range m.snap.Deployments {
		key := d.Namespace + "/" + d.Name
		if d.Available >= d.Desired {
			delete(m.missing, key)
		} else if _, ok := m.missing[key]; !ok {
			m.missing[key] = m.now()
		}
	}
}

func (m Model) View() tea.View {
	width, height := m.width, m.height
	if width == 0 { // before the first size message
		width, height = 80, 24
	}
	inner := width - 2 - 2*paneHorizontalPadding(width)
	title, meta := muted.Render("context: …"), muted.Render("loading")
	if !m.synced.IsZero() {
		title = muted.Render("context: ") + bold.Render(kube.ShortContext(m.snap.Context))
		since := age(m.now().Sub(m.synced)) + " ago"
		meta = muted.Render("synced " + since)
		if lipgloss.Width(title)+lipgloss.Width(meta)+9 > width { // keep the context whole
			meta = muted.Render(since)
		}
	}
	head := []string{""}
	var list []string
	cursorEnd := 0
	if m.picker != nil {
		head = append(head, muted.Bold(true).Render("CHOOSE SERVICES"))
		list, cursorEnd = m.picker.lines()
	} else {
		head = append(head, m.section(inner))
		if len(m.cfg.Services) == 0 && !m.synced.IsZero() {
			list = append(list, muted.Render("  No services tracked. Press s to choose."))
		}
		l := m.layout(width, inner)
		for i, r := range m.rows() {
			lines := m.renderRow(r, i == m.cursor, l, inner)
			if last := len(lines) - 1; m.rowLine != "" && i < len(m.cfg.Services)-1 {
				lines[last] = underline(lines[last], m.rowLine, inner)
			}
			list = append(list, lines...)
			if i == m.cursor {
				cursorEnd = len(list)
			}
		}
	}
	// Scroll just far enough to keep the cursor row on screen.
	room := max(height-1-2-len(head), 1)
	if len(list) > room {
		start := max(cursorEnd-room, 0)
		list = list[start:min(start+room, len(list))]
	}

	body := strings.Join(append(head, list...), "\n")
	v := tea.NewView(renderTitledPane(title, meta, body, width, height-1) + "\n" + ansi.Truncate("  "+m.footer(), width, "…"))
	v.AltScreen = true
	return v
}
