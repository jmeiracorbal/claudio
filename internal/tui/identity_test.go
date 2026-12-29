package tui

import (
	"strings"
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

func TestStaleRuleAdditionPreservesConcurrentChanges(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Chdir(t.TempDir())
	if err := profile.Create("work"); err != nil {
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
	if err := profile.Create("personal"); err != nil {
		t.Fatal(err)
	}
	if err := config.WithRegistry(func(cfg *config.Config, save func() error) error {
		cfg.Rules = append(cfg.Rules, config.Rule{Path: "/personal/**", Profile: cfg.Profiles["personal"].ID})
		return save()
	}); err != nil {
		t.Fatal(err)
	}
	m.screen, m.inputMode, m.input = "projects", "rule-profile", "/work/**"
	m.updateInput("enter")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Profiles) != 2 || len(cfg.Rules) != 2 ||
		cfg.Rules[0].Path != "/personal/**" || cfg.Rules[1].Path != "/work/**" {
		t.Fatalf("concurrent changes were lost: %+v", cfg)
	}
}

func TestStaleRuleRemovalDoesNotRemoveAnotherRule(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Chdir(t.TempDir())
	if err := profile.Create("work"); err != nil {
		t.Fatal(err)
	}
	if err := config.WithRegistry(func(cfg *config.Config, save func() error) error {
		cfg.Rules = []config.Rule{{Path: "/old/**", Profile: cfg.Profiles["work"].ID}}
		return save()
	}); err != nil {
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
	if err := config.WithRegistry(func(cfg *config.Config, save func() error) error {
		cfg.Rules[0].Path = "/new/**"
		return save()
	}); err != nil {
		t.Fatal(err)
	}
	m.screen = "projects"
	m.removeRule()
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Rules) != 1 || cfg.Rules[0].Path != "/new/**" ||
		!strings.Contains(m.message, "rules changed") {
		t.Fatalf("stale removal affected current rule: %+v; %s", cfg.Rules, m.message)
	}
}

func TestStaleRenameRejectsRecreatedProfile(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Chdir(t.TempDir())
	if err := profile.Create("work"); err != nil {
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
	if err := profile.Remove(profile.Selection{Name: "work"}); err != nil {
		t.Fatal(err)
	}
	if err := profile.Create("work"); err != nil {
		t.Fatal(err)
	}
	m.screen, m.inputMode, m.input = "profiles", "rename", "office"
	m.updateInput("enter")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := cfg.Profiles["work"]; !ok || !strings.Contains(m.message, "changed") {
		t.Fatalf("stale selection was not rejected: %+v; %s", cfg.Profiles, m.message)
	}
}
