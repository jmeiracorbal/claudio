package resolver

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jmeiracorbal/claudio/internal/config"
)

func TestInvalidPinDoesNotSelectRuleOrSoleProfile(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	cfg := config.New()
	cfg.Profiles["office"] = config.Profile{ID: "stable-id"}
	cfg.Rules = []config.Rule{{Path: dir, Profile: "stable-id"}}
	for _, pin := range []string{"office", "missing", ""} {
		if err := os.WriteFile(filepath.Join(dir, overrideFile), []byte(pin+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		if name, _, err := ResolveEffective(cfg); err == nil || name != "" {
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
	if name, _, err := ResolveEffective(cfg); err != nil || name != "office" {
		t.Fatalf("legacy pin resolves to %q, %v", name, err)
	}
}
