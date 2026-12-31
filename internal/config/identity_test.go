package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestMigratePreservesDirectoriesAndReferences(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	path, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, ".claudio", "profiles", "work", "claude"), 0700); err != nil {
		t.Fatal(err)
	}
	legacy := []byte(`{"profiles":{"work":{"configDir":"~/.claudio/profiles/work/claude","defaultModel":"sonnet","origin_account":true}},"rules":[{"path":"/work/**","profile":"work"}]}`)
	if err := os.WriteFile(path, legacy, 0600); err != nil {
		t.Fatal(err)
	}
	want := &Config{
		Version: CurrentVersion,
		Profiles: map[string]Profile{"work": {
			ID: "work", ConfigDir: "~/.claudio/profiles/work/claude", OriginAccount: true,
		}},
		Rules: []Rule{{Path: "/work/**", Profile: "work"}},
	}
	got, err := Load()
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("migrated registry = %+v, %v; want %+v", got, err, want)
	}
	if model, err := ProfileModel(got.Profiles["work"]); err != nil || model != "sonnet" {
		t.Fatalf("migrated native model = %q, %v", model, err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var persisted Config
	if err := json.Unmarshal(before, &persisted); err != nil || !reflect.DeepEqual(&persisted, want) {
		t.Fatalf("migration was not persisted: %+v, %v", persisted, err)
	}
	got, err = Load()
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("repeated load = %+v, %v", got, err)
	}
	after, err := os.ReadFile(path)
	if err != nil || string(after) != string(before) {
		t.Fatalf("current registry changed on load: %v", err)
	}
}

func TestMigrationRejectsInvalidReferencesWithoutReplacingRegistry(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	path, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	legacy := []byte(`{"profiles":{},"rules":[{"path":"/work/**","profile":"missing"}]}`)
	if err := os.WriteFile(path, legacy, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(); err == nil {
		t.Fatal("migration accepted an unknown identity")
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != string(legacy) {
		t.Fatalf("original registry = %q, %v", got, err)
	}
}

func TestValidateRejectsDuplicateMissingDirectoriesAndIDs(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir := filepath.Join(t.TempDir(), "missing")
	c := New()
	c.Profiles["one"] = Profile{ID: "one", ConfigDir: dir}
	c.Profiles["two"] = Profile{ID: "two", ConfigDir: filepath.Join(dir, "nested")}
	if err := c.Validate(); err == nil {
		t.Fatal("overlapping missing paths were accepted")
	}
	c.Profiles["two"] = Profile{ID: "one", ConfigDir: filepath.Join(t.TempDir(), "other")}
	if err := c.Validate(); err == nil {
		t.Fatal("duplicate profile identity accepted")
	}
}

func TestValidateRejectsAliasedMissingDirectories(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	root := t.TempDir()
	real := filepath.Join(root, "real")
	alias := filepath.Join(root, "alias")
	if err := os.Mkdir(real, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, alias); err != nil {
		t.Fatal(err)
	}
	c := New()
	c.Profiles["one"] = Profile{ID: "one", ConfigDir: filepath.Join(real, "missing")}
	c.Profiles["two"] = Profile{ID: "two", ConfigDir: filepath.Join(alias, "missing")}
	if err := c.Validate(); err == nil {
		t.Fatal("aliased missing paths were accepted")
	}
}

func TestProfileNameDoesNotResolveDisplayName(t *testing.T) {
	c := New()
	c.Profiles["office"] = Profile{ID: "old-work"}
	if name, ok := c.ProfileName("old-work"); !ok || name != "office" {
		t.Fatalf("identity resolved to %q, %v", name, ok)
	}
	if _, ok := c.ProfileName("office"); ok {
		t.Fatal("display name used as a fallback identity")
	}
}

func TestInvalidDirectoryRuleRejected(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cfg := New()
	cfg.Profiles["work"] = Profile{ID: "work", ConfigDir: filepath.Join(t.TempDir(), "work")}
	for _, pattern := range []string{"", "/bad/[", "/bad/[/**"} {
		cfg.Rules = []Rule{{Path: pattern, Profile: "work"}}
		if err := saveFixture(cfg); err == nil {
			t.Fatalf("accepted invalid rule %q", pattern)
		}
	}
}

func TestPendingIdentityCannotBeResolved(t *testing.T) {
	cfg := New()
	cfg.Pending = map[string]Reservation{"work": {Profile: Profile{ID: "p-pending"}}}
	if _, ok := cfg.ProfileName("p-pending"); ok {
		t.Fatal("pending identity was selectable")
	}
}
