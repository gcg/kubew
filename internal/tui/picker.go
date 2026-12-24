package tui

import (
	"slices"
	"strings"

	"github.com/gcg/kubew/internal/config"
)

// picker is the "which services do I track" screen.
type picker struct {
	names   []string // every deployment, plus tracked ones the cluster lacks
	tracked map[string]bool
	cursor  int
	err     error // last failed save
}

func (m Model) newPicker() *picker {
	p := &picker{names: slices.Clone(m.cfg.Services), tracked: map[string]bool{}}
	for _, name := range m.cfg.Services {
		p.tracked[name] = true
	}
	for _, d := range m.snap.Deployments {
		p.names = append(p.names, d.Namespace+"/"+d.Name)
	}
	slices.Sort(p.names)
	p.names = slices.Compact(p.names)
	return p
}

func (m *Model) pick(key string) {
	p := m.picker
	switch key {
	case "j", "down":
		p.cursor = min(p.cursor+1, max(len(p.names)-1, 0))
	case "k", "up":
		p.cursor = max(p.cursor-1, 0)
	case "space":
		if len(p.names) > 0 {
			p.tracked[p.names[p.cursor]] = !p.tracked[p.names[p.cursor]]
		}
	case "esc":
		m.picker = nil
	case "enter":
		// Keep the existing order, so a hand-edited config stays as written.
		services := []string{}
		for _, name := range m.cfg.Services {
			if p.tracked[name] {
				services = append(services, name)
			}
		}
		for _, name := range p.names {
			if p.tracked[name] && !slices.Contains(services, name) {
				services = append(services, name)
			}
		}
		if p.err = config.Save(m.cfgPath, config.Config{Services: services}); p.err == nil {
			m.cfg.Services, m.picker = services, nil
			m.cursor = min(m.cursor, max(len(services)-1, 0))
		}
	}
}

// lines returns the list and the line the cursor ends on.
func (p *picker) lines() (list []string, cursorEnd int) {
	for i, name := range p.names {
		box := muted.Render("[ ]")
		if p.tracked[name] {
			box = stable.Render("[x]")
		}
		cursor, label := "  ", strings.TrimSpace(name)
		if i == p.cursor {
			cursor, label, cursorEnd = incoming.Render("▸")+" ", bold.Render(label), i+1
		}
		list = append(list, cursor+box+" "+label)
	}
	return list, cursorEnd
}
