package resolver

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jmeiracorbal/claudio/internal/config"
)

func TestInvalidPinDoesNotSelectRule(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	cfg := config.New()
	cfg.Profiles["office"] = config.Profile{ID: "stable-id"}
	cfg.Rules = []config.Rule{{Path: dir, Profile: "stable-id"}}
	for _, pin := range []string{"office", "missing", ""} {
		if err := os.WriteFile(filepath.Join(dir, overrideFile), []byte(pin+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		if name, _, err := Resolve(cfg); err == nil || name != "" {
			t.Fatalf("invalid pin %q resolved to %q, %v", pin, name, err)
		}
	}
}

func TestValidMigratedPinResolvesRenamedProfile(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	cfg := config.New()
	cfg.Profiles["office"] = config.Profile{ID: "work"}
	if err := os.WriteFile(filepath.Join(dir, overrideFile), []byte("work\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if name, _, err := Resolve(cfg); err != nil || name != "office" {
		t.Fatalf("legacy pin resolves to %q, %v", name, err)
	}
}

func TestNoRouteDoesNotAutomaticallySelectSoleProfile(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.Mkdir(filepath.Join(dir, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	cfg := config.New()
	cfg.Profiles["work"] = config.Profile{ID: "stable-id"}
	if name, reason, err := Resolve(cfg); err != nil || name != "" || reason != "" {
		t.Fatalf("unrouted profile = %q, %q, %v", name, reason, err)
	}
}

func TestInvalidRuleIsNotSilentlySkipped(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.Mkdir(filepath.Join(dir, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	cfg := config.New()
	cfg.Profiles["work"] = config.Profile{ID: "stable-id"}
	cfg.Rules = []config.Rule{{Path: "/bad/[/**", Profile: "stable-id"}, {Path: dir, Profile: "stable-id"}}
	if name, _, err := Resolve(cfg); err == nil || name != "" {
		t.Fatalf("invalid rule resolved to %q, %v", name, err)
	}
}
