package config

import (
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSaveRoundTrip(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cfg := &Config{
		Version:  CurrentVersion,
		Profiles: map[string]Profile{"work": {ID: "work", ConfigDir: "/work/claude", DefaultModel: "sonnet", OriginAccount: true}},
		Rules:    []Rule{{Path: "/work/**", Profile: "work"}},
	}
	if err := saveFixture(cfg); err != nil {
		t.Fatal(err)
	}
	got, err := Load()
	if err != nil || !reflect.DeepEqual(got, cfg) {
		t.Fatalf("Load = %+v, %v; want %+v", got, err, cfg)
	}
	path, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("config permissions = %o, want 0600", info.Mode().Perm())
	}
	assertNoTemporaryConfig(t, filepath.Dir(path))
}

func TestWriteAtomicReplacesWithoutTruncatingOpenFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ConfigFile)
	oldData := []byte("old complete configuration")
	newData := []byte("new")
	if err := os.WriteFile(path, oldData, 0600); err != nil {
		t.Fatal(err)
	}
	old, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	if err := writeAtomic(path, newData); err != nil {
		t.Fatal(err)
	}
	gotOld, err := io.ReadAll(old)
	if err != nil || string(gotOld) != string(oldData) {
		t.Fatalf("old open file = %q, %v", gotOld, err)
	}
	gotNew, err := os.ReadFile(path)
	if err != nil || string(gotNew) != string(newData) {
		t.Fatalf("new file = %q, %v", gotNew, err)
	}
	assertNoTemporaryConfig(t, dir)
}

func TestWriteAtomicCleansUpAfterRenameFailure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ConfigFile)
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	original := filepath.Join(path, "original")
	if err := os.WriteFile(original, []byte("preserve"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := writeAtomic(path, []byte("new")); err == nil {
		t.Fatal("expected rename failure")
	}
	got, err := os.ReadFile(original)
	if err != nil || string(got) != "preserve" {
		t.Fatalf("original = %q, %v", got, err)
	}
	assertNoTemporaryConfig(t, dir)
}

func assertNoTemporaryConfig(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != ConfigFile {
		t.Fatalf("unexpected directory entries: %v", entries)
	}
}

func saveFixture(cfg *Config) error {
	return WithRegistry(func(current *Config, save func() error) error {
		*current = *cfg
		return save()
	})
}
