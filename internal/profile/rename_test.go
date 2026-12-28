package profile

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/jmeiracorbal/claudio/internal/config"
)

func renameFixture(t *testing.T) (*config.Config, string, string, map[string]string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	previous := rules
	t.Cleanup(func() { rules = previous })
	rules.Copy.RewritePathsIn = []string{"settings.json", "plugins/installed_plugins.json"}
	if err := Create("work"); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	oldDir := cfg.Profiles["work"].ConfigDir
	newDir, err := DefaultConfigDir("office")
	if err != nil {
		t.Fatal(err)
	}
	p := cfg.Profiles["work"]
	p.DefaultModel = "sonnet"
	p.OriginAccount = true
	cfg.Profiles["work"] = p
	cfg.Rules = []config.Rule{{Path: "/work/**", Profile: "work"}}
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	originals := map[string]string{
		"settings.json":                  oldDir + "/hook and " + newDir + "/already-present",
		"plugins/installed_plugins.json": oldDir + "/plugins/example",
	}
	for name, contents := range originals {
		path := filepath.Join(oldDir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return cfg, oldDir, newDir, originals
}

func assertRenameFiles(t *testing.T, dir, absent string, want map[string]string) {
	t.Helper()
	if _, err := os.Lstat(filepath.Dir(absent)); !os.IsNotExist(err) {
		t.Fatalf("unexpected wrapper %s: %v", filepath.Dir(absent), err)
	}
	for name, contents := range want {
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || string(got) != contents {
			t.Fatalf("%s = %q, %v; want %q", name, got, err, contents)
		}
	}
}

func assertRenameRegistry(t *testing.T, want *config.Config) {
	t.Helper()
	got, err := config.Load()
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("registry = %+v, %v; want %+v", got, err, want)
	}
}

func TestRenameCommitsProfileAndRules(t *testing.T) {
	cfg, oldDir, newDir, originals := renameFixture(t)
	if err := Rename("work", "office"); err != nil {
		t.Fatal(err)
	}
	for name, contents := range originals {
		originals[name] = strings.ReplaceAll(contents, oldDir+"/", newDir+"/")
	}
	assertRenameFiles(t, newDir, oldDir, originals)
	p := cfg.Profiles["work"]
	p.ConfigDir = newDir
	delete(cfg.Profiles, "work")
	cfg.Profiles["office"] = p
	cfg.Rules[0].Profile = "office"
	assertRenameRegistry(t, cfg)
}

func TestRenameRollsBackPartialRewrite(t *testing.T) {
	cfg, oldDir, newDir, originals := renameFixture(t)
	failure := errors.New("injected partial write")
	calls := 0
	write := func(path string, data []byte, mode os.FileMode) error {
		calls++
		if calls == 2 {
			if err := os.WriteFile(path, data[:1], mode); err != nil {
				return err
			}
			return failure
		}
		return os.WriteFile(path, data, mode)
	}
	err := renameProfile(cfg, "work", "office", func(*config.Config) error {
		t.Error("must not save after a rewrite failure")
		return nil
	}, write)
	if !errors.Is(err, failure) {
		t.Fatalf("error = %v", err)
	}
	assertRenameFiles(t, oldDir, newDir, originals)
	assertRenameRegistry(t, cfg)
}

func TestRenameRollsBackUnpublishedSave(t *testing.T) {
	cfg, oldDir, newDir, originals := renameFixture(t)
	failure := errors.New("injected unpublished save failure")
	err := renameProfile(cfg, "work", "office", func(*config.Config) error {
		return failure
	}, os.WriteFile)
	if !errors.Is(err, failure) {
		t.Fatalf("error = %v", err)
	}
	assertRenameFiles(t, oldDir, newDir, originals)
	assertRenameRegistry(t, cfg)
}

func TestRenameKeepsPublishedRegistry(t *testing.T) {
	cfg, oldDir, newDir, originals := renameFixture(t)
	failure := errors.New("injected directory sync failure")
	err := renameProfile(cfg, "work", "office", func(next *config.Config) error {
		if err := next.Save(); err != nil {
			t.Fatal(err)
		}
		return errors.Join(config.ErrSavePublished, failure)
	}, os.WriteFile)
	if !errors.Is(err, config.ErrSavePublished) || !errors.Is(err, failure) {
		t.Fatalf("error = %v", err)
	}
	for name, contents := range originals {
		originals[name] = strings.ReplaceAll(contents, oldDir+"/", newDir+"/")
	}
	assertRenameFiles(t, newDir, oldDir, originals)
	p := cfg.Profiles["work"]
	p.ConfigDir = newDir
	delete(cfg.Profiles, "work")
	cfg.Profiles["office"] = p
	cfg.Rules[0].Profile = "office"
	assertRenameRegistry(t, cfg)
}

func TestRenameRejectsExistingDestination(t *testing.T) {
	cfg, oldDir, newDir, originals := renameFixture(t)
	if err := os.MkdirAll(newDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := Rename("work", "office"); err == nil {
		t.Fatal("expected destination conflict")
	}
	for name, contents := range originals {
		got, err := os.ReadFile(filepath.Join(oldDir, name))
		if err != nil || string(got) != contents {
			t.Fatalf("original %s = %q, %v", name, got, err)
		}
	}
	if _, err := os.Stat(newDir); err != nil {
		t.Fatal(err)
	}
	assertRenameRegistry(t, cfg)
}

func TestRenameRejectsLinkedRewrite(t *testing.T) {
	for _, link := range []struct {
		name string
		make func(string, string) error
	}{{"symlink", os.Symlink}, {"hardlink", os.Link}} {
		t.Run(link.name, func(t *testing.T) {
			cfg, oldDir, newDir, originals := renameFixture(t)
			path := filepath.Join(oldDir, "settings.json")
			external := filepath.Join(t.TempDir(), "settings.json")
			if err := os.Rename(path, external); err != nil {
				t.Fatal(err)
			}
			if err := link.make(external, path); err != nil {
				t.Fatal(err)
			}
			if err := Rename("work", "office"); err == nil {
				t.Fatal("expected linked-file rejection")
			}
			got, err := os.ReadFile(external)
			if err != nil || string(got) != originals["settings.json"] {
				t.Fatalf("external file changed: %q, %v", got, err)
			}
			assertRenameFiles(t, oldDir, newDir, originals)
			assertRenameRegistry(t, cfg)
		})
	}
}

func TestRenameReportsRollbackFailure(t *testing.T) {
	cfg, oldDir, _, _ := renameFixture(t)
	saveFailure := errors.New("injected save failure")
	rollbackFailure := errors.New("injected rollback write failure")
	calls := 0
	write := func(path string, data []byte, mode os.FileMode) error {
		calls++
		if calls > 2 {
			return rollbackFailure
		}
		return os.WriteFile(path, data, mode)
	}
	err := renameProfile(cfg, "work", "office", func(*config.Config) error {
		return saveFailure
	}, write)
	if !errors.Is(err, saveFailure) || !errors.Is(err, rollbackFailure) {
		t.Fatalf("missing original or rollback error: %v", err)
	}
	if _, err := os.Stat(oldDir); err != nil {
		t.Fatalf("profile directory was not restored: %v", err)
	}
	assertRenameRegistry(t, cfg)
}

func TestRenameCustomProfilePreservesParent(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	parent := t.TempDir()
	oldDir := filepath.Join(parent, "custom")
	if err := os.Mkdir(oldDir, 0700); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{Profiles: map[string]config.Profile{"work": {ConfigDir: oldDir}}}
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	if err := Rename("work", "office"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(parent); err != nil {
		t.Fatalf("custom parent removed: %v", err)
	}
	if _, err := os.Lstat(oldDir); !os.IsNotExist(err) {
		t.Fatalf("unexpected source: %v", err)
	}
	newDir, err := DefaultConfigDir("office")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(newDir); err != nil {
		t.Fatal(err)
	}
}
