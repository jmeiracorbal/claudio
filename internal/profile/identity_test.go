package profile

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/jmeiracorbal/claudio/internal/config"
	"github.com/jmeiracorbal/claudio/internal/credentials"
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
	if err := saveFixture(cfg); err != nil {
		t.Fatal(err)
	}
	if err := Rename(Selection{Name: "work"}, "office"); err != nil {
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
	if credentials.KeychainService(original.ConfigDir) != credentials.KeychainService(renamed.Profiles["office"].ConfigDir) {
		t.Fatal("Keychain service changed")
	}
	pin := filepath.Join(project, ".claudio-account")
	data, err := os.ReadFile(pin)
	if err != nil || string(data) != original.ID+"\n" {
		t.Fatalf("pin = %q, %v", data, err)
	}
	if name, _, err := resolver.Resolve(renamed); err != nil || name != "office" {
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
	if name, _, err := resolver.Resolve(renamed); err != nil || name != "office" {
		t.Fatalf("pin changed when display name reused: %q, %v", name, err)
	}
	if err := os.Remove(pin); err != nil {
		t.Fatal(err)
	}
	if name, _, err := resolver.Resolve(renamed); err != nil || name != "office" {
		t.Fatalf("rule changed when display name reused: %q, %v", name, err)
	}
	if err := Remove(Selection{Name: "office"}); err != nil {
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
	if name, _, err := resolver.Resolve(remaining); err == nil || name != "" {
		t.Fatalf("deleted identity resolved to another profile: %q, %v", name, err)
	}
}

func TestRecreatedProfileNeverReusesStorage(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if err := Create("work"); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	old := cfg.Profiles["work"]
	if err := Remove(Selection{Name: "work"}); err != nil {
		t.Fatal(err)
	}
	if err := Create("work"); err != nil {
		t.Fatal(err)
	}
	cfg, err = config.Load()
	if err != nil {
		t.Fatal(err)
	}
	current := cfg.Profiles["work"]
	if current.ID == old.ID || current.ConfigDir == old.ConfigDir {
		t.Fatal("profile identity or storage was reused")
	}
	if current.ConfigDir != filepath.Join(filepath.Dir(filepath.Dir(old.ConfigDir)), current.ID, "claude") {
		t.Fatal("storage does not derive from profile identity")
	}
}

func TestCopyResumesOnlyItsReservedDestination(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if err := Create("source"); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	src := cfg.Profiles["source"].ConfigDir
	if err := os.WriteFile(filepath.Join(src, "notes.md"), []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(src, ".claude.json")
	if err := os.WriteFile(state, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Copy("work", "source", false, false); err == nil {
		t.Fatal("copy should fail on invalid source state")
	}
	cfg, err = config.Load()
	if err != nil {
		t.Fatal(err)
	}
	pending, ok := cfg.Pending["work"]
	if !ok {
		t.Fatal("copy reservation was lost")
	}
	if _, ok := cfg.Profiles["work"]; ok {
		t.Fatal("incomplete profile was published")
	}
	dst := pending.Profile.ConfigDir
	original, err := os.ReadFile(filepath.Join(dst, "notes.md"))
	if err != nil || string(original) != "original" {
		t.Fatalf("partial copy = %q, %v", original, err)
	}
	if err := Copy("work", "source", false, true); err == nil {
		t.Fatal("copy resumed with different history options")
	}
	if err := Create("work"); err == nil {
		t.Fatal("creation adopted an incomplete copy")
	}
	if err := Rename(Selection{Name: "source"}, "renamed"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(state, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Copy("work", "renamed", false, false); err != nil {
		t.Fatal(err)
	}
	cfg, err = config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Profiles["work"] != pending.Profile || len(cfg.Pending) != 0 {
		t.Fatal("copy did not publish its reserved identity and clear its reservation")
	}
}

func TestRemoveCancelsIncompleteProfile(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if err := config.WithRegistry(func(cfg *config.Config, save func() error) error {
		p, err := reserve(cfg, save, "work", config.Reservation{})
		if err != nil {
			return err
		}
		return prepareStorage(p.ConfigDir)
	}); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	p := cfg.Pending["work"].Profile
	if err := Remove(Selection{Name: "work"}); err != nil {
		t.Fatal(err)
	}
	cfg, err = config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Pending) != 0 || len(cfg.Profiles) != 0 {
		t.Fatal("cancelled reservation remains registered")
	}
	if _, err := os.Lstat(filepath.Dir(p.ConfigDir)); !os.IsNotExist(err) {
		t.Fatalf("cancelled storage remains: %v", err)
	}
}

func TestCreateDoesNotAdoptUnregisteredStorage(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	old, err := config.StorageDir("work")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(old, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(old, "old"), []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Create("work"); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Profiles["work"].ConfigDir == old {
		t.Fatal("adopted unregistered directory")
	}
	if _, err := os.Stat(filepath.Join(old, "old")); err != nil {
		t.Fatal(err)
	}
}
