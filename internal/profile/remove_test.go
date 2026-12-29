package profile

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/jmeiracorbal/claudio/internal/config"
)

func removalFixture(t *testing.T) (*config.Config, config.Profile) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	if err := Create("work"); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	return cfg, cfg.Profiles["work"]
}

func writeRemovalMarker(t *testing.T, dir string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "keep")
	if err := os.WriteFile(path, []byte("preserve"), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func assertRemovalMarker(t *testing.T, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "preserve" {
		t.Fatalf("protected file changed: %s: %q, %v", path, data, err)
	}
}

func assertRemovalRejected(t *testing.T, before *config.Config, markers ...string) {
	t.Helper()
	if err := Remove(Selection{Name: "work"}); err == nil {
		t.Fatal("unsafe removal succeeded")
	}
	for _, path := range markers {
		assertRemovalMarker(t, path)
	}
	path, err := config.Path()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var after config.Config
	if err := json.Unmarshal(data, &after); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, &after) {
		t.Fatal("rejected removal changed the registry")
	}
}

func TestRemoveRejectsCustomDirectory(t *testing.T) {
	cfg, p := removalFixture(t)
	external := t.TempDir()
	marker := writeRemovalMarker(t, external)
	original := writeRemovalMarker(t, p.ConfigDir)
	p.ConfigDir = external
	cfg.Profiles["work"] = p
	if err := saveFixture(cfg); err != nil {
		t.Fatal(err)
	}
	assertRemovalRejected(t, cfg, marker, original)
}

func TestRemoveRejectsAnotherStorageIdentity(t *testing.T) {
	cfg, p := removalFixture(t)
	other, err := config.StorageDir("unregistered")
	if err != nil {
		t.Fatal(err)
	}
	marker := writeRemovalMarker(t, other)
	original := writeRemovalMarker(t, p.ConfigDir)
	p.ConfigDir = other
	cfg.Profiles["work"] = p
	if err := saveFixture(cfg); err != nil {
		t.Fatal(err)
	}
	assertRemovalRejected(t, cfg, marker, original)
}

func TestRemoveRejectsLinkedStorageLevels(t *testing.T) {
	for _, level := range []string{"registry", "profiles", "wrapper", "claude"} {
		t.Run(level, func(t *testing.T) {
			cfg, p := removalFixture(t)
			path := p.ConfigDir
			switch level {
			case "wrapper":
				path = filepath.Dir(path)
			case "profiles":
				path = filepath.Dir(filepath.Dir(path))
			case "registry":
				path = filepath.Dir(filepath.Dir(filepath.Dir(path)))
			}
			marker := writeRemovalMarker(t, p.ConfigDir)
			external := filepath.Join(t.TempDir(), "target")
			rel, err := filepath.Rel(path, marker)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(path, external); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(external, path); err != nil {
				t.Fatal(err)
			}
			assertRemovalRejected(t, cfg, filepath.Join(external, rel))
		})
	}
}

func TestRemovePreservesUnexpectedWrapperSibling(t *testing.T) {
	cfg, p := removalFixture(t)
	sibling := writeRemovalMarker(t, filepath.Join(filepath.Dir(p.ConfigDir), "unexpected"))
	marker := writeRemovalMarker(t, p.ConfigDir)
	assertRemovalRejected(t, cfg, sibling, marker)
}

func TestRemoveUnlinksInternalSymlinkWithoutRemovingTarget(t *testing.T) {
	_, p := removalFixture(t)
	external := t.TempDir()
	marker := writeRemovalMarker(t, external)
	if err := os.Symlink(external, filepath.Join(p.ConfigDir, "skills")); err != nil {
		t.Fatal(err)
	}
	if err := Remove(Selection{Name: "work"}); err != nil {
		t.Fatal(err)
	}
	assertRemovalMarker(t, marker)
	if _, err := os.Lstat(filepath.Dir(p.ConfigDir)); !os.IsNotExist(err) {
		t.Fatalf("profile wrapper still present: %v", err)
	}
}

func TestRemoveMissingStorageClearsRegistration(t *testing.T) {
	cfg, p := removalFixture(t)
	cfg.Rules = []config.Rule{{Path: "/work/**", Profile: p.ID}}
	if err := saveFixture(cfg); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Dir(p.ConfigDir)); err != nil {
		t.Fatal(err)
	}
	if err := Remove(Selection{Name: "work"}); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Profiles) != 0 || len(cfg.Rules) != 0 {
		t.Fatal("missing profile registration was not removed")
	}
}

func TestRemoveMigratedProfileUsesOriginalIdentity(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir, err := config.StorageDir("work")
	if err != nil {
		t.Fatal(err)
	}
	writeRemovalMarker(t, dir)
	path, err := config.Path()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"profiles":{"work":{"configDir":"~/.claudio/profiles/work/claude"}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Rename(Selection{Name: "work"}, "office"); err != nil {
		t.Fatal(err)
	}
	if err := Remove(Selection{Name: "office"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Dir(dir)); !os.IsNotExist(err) {
		t.Fatalf("original profile wrapper still present: %v", err)
	}
}
