package tui

import (
	"testing"

	"github.com/jmeiracorbal/claudio/internal/config"
	"github.com/jmeiracorbal/claudio/internal/profile"
	resolverpkg "github.com/jmeiracorbal/claudio/internal/resolver"
)

func TestRenameInputRefreshesModelAndPinnedProfile(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	project := t.TempDir()
	t.Chdir(project)
	if err := profile.Create("work"); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if err := resolverpkg.Pin(cfg, project, "work"); err != nil {
		t.Fatal(err)
	}
	theme, err := LoadTheme("")
	if err != nil {
		t.Fatal(err)
	}
	m, err := newModel(theme, false)
	if err != nil {
		t.Fatal(err)
	}
	m.screen, m.inputMode, m.input = "profiles", "rename", "office"
	m.updateInput("enter")
	if m.inputMode != "" || len(m.profiles) != 1 || m.profiles[0] != "office" || m.active != "office" || m.routeErr != nil {
		t.Fatalf("model did not refresh: profiles=%v active=%q error=%v message=%q", m.profiles, m.active, m.routeErr, m.message)
	}
}
