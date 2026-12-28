package profile

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/jmeiracorbal/claudio/internal/config"
	"github.com/jmeiracorbal/claudio/internal/limits"
	"github.com/jmeiracorbal/claudio/internal/resolver"
)

func TestRenamePreservesIdentityStorageAndRouting(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	project := t.TempDir()
	t.Chdir(project)
	if err := Create("work"); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	original := cfg.Profiles["work"]
	contents := original.ConfigDir + "/hook"
	file := filepath.Join(original.ConfigDir, "settings.json")
	if err := os.WriteFile(file, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	if err := resolver.Pin(cfg, project, "work"); err != nil {
		t.Fatal(err)
	}
	cfg.Rules = []config.Rule{{Path: project, Profile: original.ID}}
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	if err := Rename("work", "office"); err != nil {
		t.Fatal(err)
	}
	renamed, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(renamed.Profiles["office"], original) || !reflect.DeepEqual(renamed.Rules, cfg.Rules) {
		t.Fatal("rename changed identity, storage or rules")
	}
	if _, exists := renamed.Profiles["work"]; exists {
		t.Fatal("old display name remains")
	}
	got, err := os.ReadFile(file)
	if err != nil || string(got) != contents {
		t.Fatalf("profile contents = %q, %v", got, err)
	}
	if limits.KeychainService(original.ConfigDir) != limits.KeychainService(renamed.Profiles["office"].ConfigDir) {
		t.Fatal("Keychain service changed")
	}
	pin := filepath.Join(project, ".claudio-account")
	data, err := os.ReadFile(pin)
	if err != nil || string(data) != original.ID+"\n" {
		t.Fatalf("pin = %q, %v", data, err)
	}
	if name, _, err := resolver.ResolveEffective(renamed); err != nil || name != "office" {
		t.Fatalf("pinned profile = %q, %v", name, err)
	}
	if err := Create("work"); err != nil {
		t.Fatal(err)
	}
	renamed, err = config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if p := renamed.Profiles["work"]; p.ID == original.ID || p.ConfigDir == original.ConfigDir {
		t.Fatal("reused display name reused an identity or directory")
	}
	if name, _, err := resolver.ResolveEffective(renamed); err != nil || name != "office" {
		t.Fatalf("pin changed when display name reused: %q, %v", name, err)
	}
	if err := os.Remove(pin); err != nil {
		t.Fatal(err)
	}
	if name, _, err := resolver.ResolveEffective(renamed); err != nil || name != "office" {
		t.Fatalf("rule changed when display name reused: %q, %v", name, err)
	}
	if err := Remove("office"); err != nil {
		t.Fatal(err)
	}
	remaining, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(remaining.Rules) != 0 {
		t.Fatal("deleted profile left a dangling registry rule")
	}
	if _, err := os.Stat(remaining.Profiles["work"].ConfigDir); err != nil {
		t.Fatalf("unrelated directory removed: %v", err)
	}
	if _, err := os.Lstat(filepath.Dir(original.ConfigDir)); !os.IsNotExist(err) {
		t.Fatalf("old storage wrapper still exists: %v", err)
	}
	if err := os.WriteFile(pin, []byte(original.ID+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if name, _, err := resolver.ResolveEffective(remaining); err == nil || name != "" {
		t.Fatalf("deleted identity resolved to another profile: %q, %v", name, err)
	}
}

func TestAllocateKeepsInterruptedCopyDestination(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cfg := config.New()
	first, err := Allocate(cfg, "work")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(first.ConfigDir, 0700); err != nil {
		t.Fatal(err)
	}
	second, err := Allocate(cfg, "work")
	if err != nil {
		t.Fatal(err)
	}
	if second.ConfigDir != first.ConfigDir {
		t.Fatal("unregistered copy destination was abandoned")
	}
}

func TestAllocateResumesCopyAfterEarlierSlotIsFreed(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if err := Create("work"); err != nil {
		t.Fatal(err)
	}
	if err := Rename("work", "office"); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	partial, err := Allocate(cfg, "work")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(partial.ConfigDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := Remove("office"); err != nil {
		t.Fatal(err)
	}
	cfg, err = config.Load()
	if err != nil {
		t.Fatal(err)
	}
	resumed, err := Allocate(cfg, "work")
	if err != nil {
		t.Fatal(err)
	}
	if resumed.ConfigDir != partial.ConfigDir {
		t.Fatal("abandoned the existing partial copy")
	}
}
