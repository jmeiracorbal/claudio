package resolver

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/jmeiracorbal/claudio/internal/config"
)

const overrideFile = ".claudio-account"

// Resolve selects a profile by stable identity and returns its display name.
// Invalid pins are errors, never a reason to route to another account.
func Resolve(cfg *config.Config) (name, reason string, err error) {
	pin, err := ProjectOverridePath()
	if err == nil {
		name, err := ReadPin(cfg, pin)
		if err != nil {
			return "", "", err
		}
		return name, fmt.Sprintf("project override (%s)", overrideFile), nil
	}
	if !os.IsNotExist(err) {
		return "", "", err
	}

	cwd, err := os.Getwd()
	if err != nil {
		return "", "", err
	}
	for _, rule := range cfg.Rules {
		matched, err := rule.Match(cwd)
		if err != nil {
			return "", "", err
		}
		if matched {
			name, ok := cfg.ProfileName(rule.Profile)
			if !ok {
				return "", "", fmt.Errorf("rule %q references a missing profile", rule.Path)
			}
			return name, fmt.Sprintf("directory rule (%s)", rule.Path), nil
		}
	}
	return "", "", nil
}

func ReadPin(cfg *config.Config, path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("reading project pin %s: %w", path, err)
	}
	id := strings.TrimSpace(string(data))
	name, ok := cfg.ProfileName(id)
	if !ok {
		return "", fmt.Errorf("project pin %s references a missing profile; pin an existing profile or unpin the project", path)
	}
	return name, nil
}

func Pin(cfg *config.Config, dir, name string) error {
	p, ok := cfg.Profiles[name]
	if !ok {
		return fmt.Errorf("profile %q not found", name)
	}
	return os.WriteFile(filepath.Join(dir, overrideFile), []byte(p.ID+"\n"), 0644)
}

// ProjectOverridePath finds the nearest pin up to the Git root.
func ProjectOverridePath() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		path := filepath.Join(dir, overrideFile)
		if _, err := os.Lstat(path); err == nil {
			return path, nil
		} else if !os.IsNotExist(err) {
			return "", err
		}
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			break
		} else if !os.IsNotExist(err) {
			return "", err
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "", os.ErrNotExist
}
