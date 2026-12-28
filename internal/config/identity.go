package config

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

const CurrentVersion = 2

var profileNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

func ValidateName(name string) error {
	if !profileNamePattern.MatchString(name) {
		return fmt.Errorf("invalid profile name %q: use 1-64 letters, numbers, dots, underscores or hyphens, starting with a letter or number", name)
	}
	return nil
}

func New() *Config {
	return &Config{Version: CurrentVersion, Profiles: make(map[string]Profile)}
}

// ProfileName resolves only the stored identity, never the display name.
func (c *Config) ProfileName(id string) (string, bool) {
	for name, p := range c.Profiles {
		if p.ID == id {
			return name, true
		}
	}
	return "", false
}

func (c *Config) NewProfileID() (string, error) {
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	id := "p-" + hex.EncodeToString(random[:])
	if _, exists := c.ProfileName(id); exists {
		return "", fmt.Errorf("profile identity collision: %s", id)
	}
	return id, nil
}

// CanonicalPath resolves existing ancestors even when the final path is absent.
// A dangling link is an error, not an absent directory.
func CanonicalPath(path string) (string, error) {
	path = filepath.Clean(ExpandPath(path))
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("profile directory is not absolute: %q", path)
	}
	if _, err := os.Lstat(path); err == nil {
		return filepath.EvalSymlinks(path)
	} else if !os.IsNotExist(err) {
		return "", err
	}
	parent, err := CanonicalPath(filepath.Dir(path))
	if err != nil {
		return "", err
	}
	return filepath.Join(parent, filepath.Base(path)), nil
}

func PathContains(parent, child string) bool {
	// Reject ambiguous casing conservatively on macOS, including missing paths.
	if runtime.GOOS == "darwin" {
		parent, child = strings.ToLower(parent), strings.ToLower(child)
	}
	rel, err := filepath.Rel(parent, child)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func PathsOverlap(a, b string) bool {
	return PathContains(a, b) || PathContains(b, a)
}

func (c *Config) Validate() error {
	if c.Version != CurrentVersion {
		return fmt.Errorf("unsupported configuration version %d", c.Version)
	}
	if c.Profiles == nil {
		return fmt.Errorf("missing profiles map")
	}
	registry, err := Dir()
	if err != nil {
		return err
	}
	registry, err = CanonicalPath(registry)
	if err != nil {
		return err
	}
	ids := make(map[string]string, len(c.Profiles))
	dirs := make(map[string]string, len(c.Profiles))
	for name, p := range c.Profiles {
		if err := ValidateName(name); err != nil {
			return err
		}
		if err := ValidateName(p.ID); err != nil {
			return fmt.Errorf("profile %q has invalid identity: %w", name, err)
		}
		if other, exists := ids[p.ID]; exists {
			return fmt.Errorf("profiles %q and %q share identity %q", other, name, p.ID)
		}
		ids[p.ID] = name
		dir, err := CanonicalPath(p.ConfigDir)
		if err != nil {
			return fmt.Errorf("profile %q: %w", name, err)
		}
		if PathsOverlap(dir, filepath.Join(registry, ConfigFile)) {
			return fmt.Errorf("profile %q overlaps the configuration registry", name)
		}
		if info, err := os.Stat(dir); err == nil && !info.IsDir() {
			return fmt.Errorf("profile %q is not a directory: %s", name, dir)
		} else if err != nil && !os.IsNotExist(err) {
			return err
		}
		for other, previous := range dirs {
			if PathsOverlap(dir, previous) {
				return fmt.Errorf("profiles %q and %q have overlapping directories", other, name)
			}
			a, aErr := os.Stat(dir)
			b, bErr := os.Stat(previous)
			if aErr == nil && bErr == nil && os.SameFile(a, b) {
				return fmt.Errorf("profiles %q and %q share a directory", other, name)
			}
		}
		dirs[name] = dir
	}
	for _, rule := range c.Rules {
		if _, ok := ids[rule.Profile]; !ok {
			return fmt.Errorf("rule %q references unknown profile identity %q", rule.Path, rule.Profile)
		}
	}
	return nil
}

// Migrate upgrades the original name-keyed format in one atomic save. Existing
// names become stable IDs, so valid existing pins and rules need no rewriting.
// Directory strings are preserved exactly, including their original spelling.
func Migrate() error {
	path, err := Path()
	if err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		return fmt.Errorf("parsing configuration: %w", err)
	}
	if c.Version == CurrentVersion {
		return c.Validate()
	}
	if c.Version != 0 {
		return fmt.Errorf("unsupported configuration version %d", c.Version)
	}
	if c.Profiles == nil {
		return fmt.Errorf("missing profiles map")
	}
	for name, p := range c.Profiles {
		if p.ID != "" {
			return fmt.Errorf("unversioned profile %q already has an identity", name)
		}
		p.ID = name
		c.Profiles[name] = p
	}
	c.Version = CurrentVersion
	return c.Save()
}
