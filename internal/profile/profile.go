package profile

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"

	"github.com/jmeiracorbal/claudio/internal/config"
)

func DefaultConfigDir(name string) (string, error) {
	if err := config.ValidateName(name); err != nil {
		return "", err
	}
	dir, err := config.Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "profiles", name, "claude"), nil
}

// Create registers a profile with an empty config directory. Claude builds
// its own layout there on first launch, so the profile is fully independent.
func Create(name string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if _, exists := cfg.Profiles[name]; exists {
		return fmt.Errorf("profile %q already exists", name)
	}

	p, err := Allocate(cfg, name)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(p.ConfigDir); err == nil {
		return fmt.Errorf("profile directory already exists: %s", p.ConfigDir)
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.MkdirAll(p.ConfigDir, 0755); err != nil {
		return fmt.Errorf("creating profile directory: %w", err)
	}
	cfg.Profiles[name] = p
	return cfg.Save()
}

func Remove(name string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	p, ok := cfg.Profiles[name]
	if !ok {
		return fmt.Errorf("profile %q not found", name)
	}

	dir := filepath.Clean(config.ExpandPath(p.ConfigDir))
	root, err := config.Dir()
	if err != nil {
		return err
	}
	wrapper := filepath.Dir(dir)
	managed := filepath.Base(dir) == "claude" && filepath.Dir(wrapper) == filepath.Join(root, "profiles")
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("removing profile directory: %w", err)
	}
	// The storage slot belongs to the original allocation, not the current
	// display name. Only remove an empty wrapper; never delete sibling data.
	if managed {
		entries, err := os.ReadDir(wrapper)
		if err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("reading profile wrapper: %w", err)
		}
		if err == nil && len(entries) == 0 {
			if err := os.Remove(wrapper); err != nil {
				return fmt.Errorf("removing empty profile wrapper: %w", err)
			}
		}
	}
	delete(cfg.Profiles, name)
	kept := cfg.Rules[:0]
	for _, rule := range cfg.Rules {
		if rule.Profile != p.ID {
			kept = append(kept, rule)
		}
	}
	cfg.Rules = kept
	return cfg.Save()
}

// Rename changes only the display name; identity, directory and routing stay intact.
func Rename(old, newName string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	p, ok := cfg.Profiles[old]
	if !ok {
		return fmt.Errorf("profile %q not found", old)
	}
	if err := config.ValidateName(newName); err != nil {
		return err
	}
	if old == newName {
		return nil
	}
	if _, exists := cfg.Profiles[newName]; exists {
		return fmt.Errorf("profile %q already exists", newName)
	}
	cfg.Profiles[newName] = p
	delete(cfg.Profiles, old)
	return cfg.Save()
}

// Allocate chooses an unregistered deterministic storage slot for a new name.
// Existing registered slots stay occupied after rename. An interrupted copy
// can reuse its unregistered slot without persistent staging metadata.
func Allocate(cfg *config.Config, name string) (config.Profile, error) {
	if err := config.ValidateName(name); err != nil {
		return config.Profile{}, err
	}
	if _, exists := cfg.Profiles[name]; exists {
		return config.Profile{}, fmt.Errorf("profile %q already exists", name)
	}
	base, err := DefaultConfigDir(name)
	if err != nil {
		return config.Profile{}, err
	}
	root := filepath.Dir(filepath.Dir(base))
	rootReal, err := config.CanonicalPath(root)
	if err != nil {
		return config.Profile{}, err
	}
	if info, err := os.Lstat(root); err == nil && !info.IsDir() {
		return config.Profile{}, fmt.Errorf("profiles root is not a real directory: %s", root)
	} else if err != nil && !os.IsNotExist(err) {
		return config.Profile{}, err
	}
	registered := make([]string, 0, len(cfg.Profiles))
	for _, other := range cfg.Profiles {
		otherDir, err := config.CanonicalPath(other.ConfigDir)
		if err != nil {
			return config.Profile{}, err
		}
		if config.PathContains(otherDir, rootReal) {
			return config.Profile{}, fmt.Errorf("profile storage root overlaps registered directory %s", otherDir)
		}
		registered = append(registered, otherDir)
	}
	for i := 0; ; i++ {
		slot := name
		if i > 0 {
			slot = fmt.Sprintf("%s~%d", name, i)
		}
		dir := filepath.Join(root, slot, "claude")
		real, err := config.CanonicalPath(dir)
		if err != nil {
			return config.Profile{}, err
		}
		if real != filepath.Join(rootReal, slot, "claude") {
			return config.Profile{}, fmt.Errorf("profile storage path is linked: %s", dir)
		}
		occupied := false
		for _, otherDir := range registered {
			if config.PathsOverlap(filepath.Dir(real), otherDir) {
				occupied = true
				break
			}
		}
		if occupied {
			continue
		}
		id, err := cfg.NewProfileID()
		if err != nil {
			return config.Profile{}, err
		}
		candidate := config.Profile{ID: id, ConfigDir: dir}
		next := *cfg
		next.Profiles = maps.Clone(cfg.Profiles)
		next.Profiles[name] = candidate
		if err := next.Validate(); err != nil {
			return config.Profile{}, err
		}
		return candidate, nil
	}
}

// FindOriginAccount returns the name of the profile marked as origin_account=true.
func FindOriginAccount(cfg *config.Config) (string, bool) {
	for name, p := range cfg.Profiles {
		if p.OriginAccount {
			return name, true
		}
	}
	return "", false
}

func Status(configDir string) string {
	entries, err := os.ReadDir(configDir)
	if os.IsNotExist(err) {
		return "missing"
	}
	if err != nil {
		return "error"
	}
	if len(entries) == 0 {
		return "created"
	}
	return "ready"
}

// Email returns the account email Claude Code recorded in the profile's
// .claude.json, or "" before the first login.
func Email(configDir string) string {
	var cj struct {
		OauthAccount struct {
			EmailAddress string `json:"emailAddress"`
		} `json:"oauthAccount"`
	}
	data, err := os.ReadFile(filepath.Join(configDir, ".claude.json"))
	if err != nil || json.Unmarshal(data, &cj) != nil {
		return ""
	}
	return cj.OauthAccount.EmailAddress
}
