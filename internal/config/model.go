package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ProfileModel returns the configured user-scope model, not the effective
// model after Claude Code applies session, project or managed settings.
func ProfileModel(p Profile) (string, error) {
	_, value, err := readModelSettings(ExpandPath(p.ConfigDir))
	return value, err
}

// SetModel changes only the native user-scope model, under the registry lock.
// An empty value removes the setting. Claude Code owns model selection and
// precedence; Claudio never supplies an additional default on launch.
func SetModel(name, value string) error {
	return WithRegistry(func(cfg *Config, _ func() error) error {
		p, ok := cfg.Profiles[name]
		if !ok {
			return fmt.Errorf("profile %q not found", name)
		}
		return updateModel(p, value, false)
	})
}

func readModelSettings(dir string) (map[string]json.RawMessage, string, error) {
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, "", fmt.Errorf("checking profile settings directory: %w", err)
	}
	if !info.IsDir() {
		return nil, "", fmt.Errorf("profile settings directory is not a real directory: %s", dir)
	}
	path := filepath.Join(dir, "settings.json")
	info, err = os.Lstat(path)
	if os.IsNotExist(err) {
		return make(map[string]json.RawMessage), "", nil
	}
	if err != nil {
		return nil, "", fmt.Errorf("checking settings.json: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, "", fmt.Errorf("settings.json is not a regular file: %s", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "", fmt.Errorf("reading settings.json: %w", err)
	}
	var settings map[string]json.RawMessage
	if err := json.Unmarshal(data, &settings); err != nil || settings == nil {
		return nil, "", fmt.Errorf("settings.json must contain a valid JSON object: %s", path)
	}
	var value string
	if raw, ok := settings["model"]; ok {
		if err := json.Unmarshal(raw, &value); err != nil || !validModel(value) {
			return nil, "", fmt.Errorf("settings.json contains an invalid model: %s", path)
		}
	}
	return settings, value, nil
}

func validModel(value string) bool {
	return strings.TrimSpace(value) != "" && strings.TrimSpace(value) == value && !strings.ContainsRune(value, 0)
}

// managedModelDir refuses to mutate custom paths or linked storage. Existing
// profiles with nonstandard paths remain readable, but are not write targets.
func managedModelDir(p Profile) (string, error) {
	dir, err := StorageDir(p.ID)
	if err != nil {
		return "", err
	}
	if ExpandPath(p.ConfigDir) != dir {
		return "", fmt.Errorf("profile does not use its managed storage; refusing to modify settings")
	}
	for _, path := range []string{filepath.Dir(filepath.Dir(dir)), filepath.Dir(dir), dir} {
		info, err := os.Lstat(path)
		if err != nil {
			return "", fmt.Errorf("checking managed settings directory: %w", err)
		}
		if !info.IsDir() {
			return "", fmt.Errorf("managed settings path is not a real directory: %s", path)
		}
	}
	return dir, nil
}

func updateModel(p Profile, value string, migrating bool) error {
	if value != "" && !validModel(value) {
		return fmt.Errorf("invalid model value")
	}
	dir, err := managedModelDir(p)
	if err != nil {
		return err
	}
	settings, current, err := readModelSettings(dir)
	if err != nil {
		return err
	}
	if current == value {
		return nil
	}
	if migrating && current != "" {
		return fmt.Errorf("legacy default model conflicts with the model in settings.json; reconcile the two values before upgrading")
	}
	if value == "" {
		delete(settings, "model")
	} else {
		raw, err := json.Marshal(value)
		if err != nil {
			return err
		}
		settings["model"] = raw
	}
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(dir, "settings.json"), append(data, '\n'))
}
