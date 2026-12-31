package config

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func modelFixture(t *testing.T, name string) Profile {
	t.Helper()
	dir, err := StorageDir(name)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	return Profile{ID: name, ConfigDir: dir}
}

func writeSettings(t *testing.T, p Profile, data string) string {
	t.Helper()
	path := filepath.Join(p.ConfigDir, "settings.json")
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func readBytes(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestModelUsesNativeSettingsOnly(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	p := modelFixture(t, "work")
	cfg := New()
	cfg.Profiles["work"] = p
	if err := saveFixture(cfg); err != nil {
		t.Fatal(err)
	}
	registry, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	before := readBytes(t, registry)
	settings := writeSettings(t, p, `{"env":{"CUSTOM":"value"},"permissions":{"allow":["Bash(git status)"]},"unknown":{"number":9007199254740993},"model":"sonnet"}`)
	if model, err := ProfileModel(p); err != nil || model != "sonnet" {
		t.Fatalf("initial model = %q, %v", model, err)
	}
	if err := SetModel("work", "opus"); err != nil {
		t.Fatal(err)
	}
	if model, err := ProfileModel(p); err != nil || model != "opus" {
		t.Fatalf("updated model = %q, %v", model, err)
	}
	var got, want map[string]json.RawMessage
	if err := json.Unmarshal(readBytes(t, settings), &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(`{"env":{"CUSTOM":"value"},"permissions":{"allow":["Bash(git status)"]},"unknown":{"number":9007199254740993},"model":"opus"}`), &want); err != nil {
		t.Fatal(err)
	}
	for key, raw := range got {
		var compact bytes.Buffer
		if err := json.Compact(&compact, raw); err != nil {
			t.Fatal(err)
		}
		got[key] = compact.Bytes()
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unrelated native settings changed: %s", readBytes(t, settings))
	}
	after := readBytes(t, settings)
	if err := SetModel("work", "opus"); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(after, readBytes(t, settings)) {
		t.Fatal("idempotent update rewrote settings")
	}
	if err := SetModel("work", ""); err != nil {
		t.Fatal(err)
	}
	if model, err := ProfileModel(p); err != nil || model != "" {
		t.Fatalf("unset model = %q, %v", model, err)
	}
	got = nil
	if err := json.Unmarshal(readBytes(t, settings), &got); err != nil {
		t.Fatal(err)
	}
	if _, exists := got["model"]; exists || len(got) != 3 {
		t.Fatal("unset did not remove only the model")
	}
	if !bytes.Equal(before, readBytes(t, registry)) {
		t.Fatal("model changes modified Claudio's registry")
	}
}

func TestModelReadsNativeChanges(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	p := modelFixture(t, "work")
	cfg := New()
	cfg.Profiles["work"] = p
	if err := saveFixture(cfg); err != nil {
		t.Fatal(err)
	}
	if err := SetModel("work", "sonnet"); err != nil {
		t.Fatal(err)
	}
	writeSettings(t, p, `{"model":"opus"}`)
	if value, err := ProfileModel(p); err != nil || value != "opus" {
		t.Fatalf("native model change not observed: %q, %v", value, err)
	}
}

func TestModelRejectsInvalidSettings(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	p := modelFixture(t, "work")
	cfg := New()
	cfg.Profiles["work"] = p
	if err := saveFixture(cfg); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{"{", "null", "[]", `{"model":null}`, `{"model":42}`} {
		path := writeSettings(t, p, invalid)
		if _, err := ProfileModel(p); err == nil {
			t.Fatal("invalid settings accepted")
		}
		if err := SetModel("work", "sonnet"); err == nil {
			t.Fatal("invalid settings overwritten")
		}
		if string(readBytes(t, path)) != invalid {
			t.Fatal("invalid file modified")
		}
	}
}

func TestModelRejectsLinkedSettings(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	p := modelFixture(t, "work")
	cfg := New()
	cfg.Profiles["work"] = p
	if err := saveFixture(cfg); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(target, []byte(`{"model":"keep"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(p.ConfigDir, "settings.json")); err != nil {
		t.Fatal(err)
	}
	if err := SetModel("work", "opus"); err == nil {
		t.Fatal("linked settings accepted")
	}
	if string(readBytes(t, target)) != `{"model":"keep"}` {
		t.Fatal("external settings modified")
	}
}

func TestModelUnsetMissingFileDoesNotCreateSettings(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	p := modelFixture(t, "work")
	cfg := New()
	cfg.Profiles["work"] = p
	if err := saveFixture(cfg); err != nil {
		t.Fatal(err)
	}
	if err := SetModel("work", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(p.ConfigDir, "settings.json")); !os.IsNotExist(err) {
		t.Fatalf("unset created settings: %v", err)
	}
}

func legacyRegistry(t *testing.T, profiles map[string]map[string]string) string {
	t.Helper()
	path, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(map[string]any{"version": 2, "profiles": profiles})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestMigrateModelV2IsIdempotent(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	p := modelFixture(t, "work")
	path := legacyRegistry(t, map[string]map[string]string{
		"work": {"id": p.ID, "configDir": p.ConfigDir, "defaultModel": "sonnet"},
	})
	settings := writeSettings(t, p, `{"env":{"CUSTOM":"value"}}`)
	old := readBytes(t, path)
	cfg, err := Load()
	if err != nil || cfg.Version != CurrentVersion {
		t.Fatalf("migration: %v", err)
	}
	if value, err := ProfileModel(p); err != nil || value != "sonnet" {
		t.Fatalf("migrated model = %q, %v", value, err)
	}
	if bytes.Contains(readBytes(t, path), []byte("defaultModel")) {
		t.Fatal("legacy default remains in registry")
	}
	after := readBytes(t, settings)
	// Simulate failure after settings publication but before registry
	// publication. Retry must recognize the already migrated value.
	if err := os.WriteFile(path, old, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(after, readBytes(t, settings)) {
		t.Fatal("retry rewrote migrated settings")
	}
}

func TestMigrateModelPreflightsConflictsBeforeWrites(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	a, b := modelFixture(t, "a"), modelFixture(t, "b")
	path := legacyRegistry(t, map[string]map[string]string{
		"a": {"id": a.ID, "configDir": a.ConfigDir, "defaultModel": "sonnet"},
		"b": {"id": b.ID, "configDir": b.ConfigDir, "defaultModel": "opus"},
	})
	before := readBytes(t, path)
	conflicting := writeSettings(t, b, `{"model":"haiku"}`)
	if _, err := Load(); err == nil {
		t.Fatal("conflicting defaults accepted")
	}
	if !bytes.Equal(before, readBytes(t, path)) {
		t.Fatal("failed migration changed registry")
	}
	if _, err := os.Lstat(filepath.Join(a.ConfigDir, "settings.json")); !os.IsNotExist(err) {
		t.Fatal("preflight conflict modified an earlier profile")
	}
	if string(readBytes(t, conflicting)) != `{"model":"haiku"}` {
		t.Fatal("native conflict was overwritten")
	}
}
