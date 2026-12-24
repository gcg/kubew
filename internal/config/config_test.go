package config

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestMissingFileGivesDefaults(t *testing.T) {
	c, err := Load(filepath.Join(t.TempDir(), "none.yaml"))
	want := []string{"default/api", "default/sdk", "default/widget"}
	if err != nil || !slices.Equal(c.Services, want) {
		t.Errorf("got %v, %v", c.Services, err)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "kubew", "config.yaml")
	for _, services := range [][]string{{"default/api", "x/y"}, {}} {
		if err := Save(path, Config{Services: services}); err != nil {
			t.Fatal(err)
		}
		c, err := Load(path)
		if err != nil || !slices.Equal(c.Services, services) {
			t.Errorf("saved %v, loaded %v, %v", services, c.Services, err)
		}
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Errorf("temp files left behind: %v", entries)
	}
}

func TestInvalidFileIsReportedAndKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	os.WriteFile(path, []byte("services: [oops"), 0o644)
	if _, err := Load(path); err == nil {
		t.Error("want error")
	}
	if b, _ := os.ReadFile(path); string(b) != "services: [oops" {
		t.Errorf("file changed: %q", b)
	}
}
