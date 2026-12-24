package tui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/gcg/kubew/internal/config"
)

var (
	keyS     = tea.KeyPressMsg{Code: 's', Text: "s"}
	keyJ     = tea.KeyPressMsg{Code: 'j', Text: "j"}
	keySpace = tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	keyEnter = tea.KeyPressMsg{Code: tea.KeyEnter}
	keyEsc   = tea.KeyPressMsg{Code: tea.KeyEscape}
)

func pickerModel(t *testing.T, path string) Model {
	t.Helper()
	m := newModel(&clock{}, "default/api", "default/gone")
	m.cfgPath = path
	m = send(m, fetchedMsg{snap: snapshot(t, "prod", api, svc{name: "web", tag: "v1", desired: 1, available: 1})})
	return send(m, keyS)
}

func TestPickerListsEverythingWithTrackedTicked(t *testing.T) {
	m := pickerModel(t, "")
	for name, mark := range map[string]string{"default/api": "[x]", "default/gone": "[x]", "default/web": "[ ]"} {
		if got := line(t, m, name); !strings.Contains(got, mark+" "+name) {
			t.Errorf("row = %q, want %s", got, mark)
		}
	}
}

func TestPickerSavesOnEnter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	m := pickerModel(t, path)
	// sorted: api, gone, web. Untick gone, tick web.
	for _, k := range []tea.Msg{keyJ, keySpace, keyJ, keySpace, keyEnter} {
		m = send(m, k)
	}
	want := []string{"default/api", "default/web"}
	saved, err := config.Load(path)
	if err != nil || !slices.Equal(saved.Services, want) || !slices.Equal(m.cfg.Services, want) {
		t.Errorf("saved %v, model %v, %v", saved.Services, m.cfg.Services, err)
	}
	if !strings.Contains(view(m), "SERVICES (2)") {
		t.Errorf("not back on the list:\n%s", view(m))
	}
}

func TestPickerEscDiscards(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	m := pickerModel(t, path)
	m = send(send(m, keySpace), keyEsc)
	if _, err := os.Stat(path); err == nil {
		t.Error("esc wrote the config")
	}
	if !slices.Equal(m.cfg.Services, []string{"default/api", "default/gone"}) {
		t.Errorf("services = %v", m.cfg.Services)
	}
}

func TestPickerStaysOpenWhenSaveFails(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "file")
	os.WriteFile(blocker, nil, 0o644)
	m := send(pickerModel(t, filepath.Join(blocker, "config.yaml")), keyEnter)
	if out := view(m); !strings.Contains(out, "[x] default/api") || !strings.Contains(out, "not saved") {
		t.Errorf("want the picker with an error:\n%s", out)
	}
}

func TestPickerNeedsData(t *testing.T) {
	m := send(newModel(&clock{}, "default/api"), keyS)
	if strings.Contains(view(m), "[x]") {
		t.Error("picker opened before the first fetch")
	}
}

func TestPickerOpensOnFirstLaunchOnly(t *testing.T) {
	m := newModel(&clock{})
	snap := snapshot(t, "prod", api)
	m = send(m, fetchedMsg{snap: snap})
	if got := line(t, m, "default/api"); !strings.Contains(got, "[ ] default/api") {
		t.Fatalf("picker not open: %q", got)
	}
	m = send(send(m, keyEsc), fetchedMsg{snap: snap})
	out := view(m)
	if strings.Contains(out, "[ ]") {
		t.Errorf("picker reopened after esc:\n%s", out)
	}
	if !strings.Contains(out, "No services tracked. Press s to choose.") {
		t.Errorf("no hint:\n%s", out)
	}
}

func TestPickerStaysClosedWhenServicesAreSaved(t *testing.T) {
	m := send(newModel(&clock{}, "default/api"), fetchedMsg{snap: snapshot(t, "prod", api)})
	if strings.Contains(view(m), "[x]") {
		t.Error("picker opened")
	}
}
