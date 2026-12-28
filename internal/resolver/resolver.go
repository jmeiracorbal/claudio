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
		if matchPath(rule.Path, cwd) {
			name, ok := cfg.ProfileName(rule.Profile)
			if !ok {
				return "", "", fmt.Errorf("rule %q references unknown profile identity %q", rule.Path, rule.Profile)
			}
			return name, fmt.Sprintf("directory rule (%s)", rule.Path), nil
		}
	}
	return "", "", nil
}

// ResolveEffective selects the sole profile only in the absence of a route.
func ResolveEffective(cfg *config.Config) (name, reason string, err error) {
	name, reason, err = Resolve(cfg)
	if err != nil {
		return "", "", err
	}
	if name == "" && len(cfg.Profiles) == 1 {
		for only := range cfg.Profiles {
			return only, "only profile", nil
		}
	}
	return name, reason, nil
}

func ReadPin(cfg *config.Config, path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("reading project pin %s: %w", path, err)
	}
	id := strings.TrimSpace(string(data))
	name, ok := cfg.ProfileName(id)
	if !ok {
		return "", fmt.Errorf("project pin %s references unknown profile identity %q", path, id)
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

// matchPath checks whether path falls under the given glob pattern.
// Supports ~ expansion and ** for recursive matching.
func matchPath(pattern, path string) bool {
	expanded := config.ExpandPath(pattern)

	if strings.HasSuffix(expanded, "/**") {
		prefix := strings.TrimSuffix(expanded, "/**")
		return path == prefix || strings.HasPrefix(path, prefix+string(filepath.Separator))
	}

	if strings.HasSuffix(expanded, "/*") {
		prefix := strings.TrimSuffix(expanded, "/*")
		rel := strings.TrimPrefix(path, prefix+string(filepath.Separator))
		return strings.HasPrefix(path, prefix+string(filepath.Separator)) &&
			!strings.Contains(rel, string(filepath.Separator))
	}

	matched, _ := filepath.Match(expanded, path)
	return matched || path == expanded
}
