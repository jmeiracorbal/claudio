package profile

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/jmeiracorbal/claudio/internal/config"
)

func Remove(name string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	p, ready := cfg.Profiles[name]
	if !ready {
		reservation, ok := cfg.Pending[name]
		if !ok {
			return fmt.Errorf("profile %q not found", name)
		}
		p = reservation.Profile
	}

	dir := filepath.Clean(config.ExpandPath(p.ConfigDir))
	root, err := config.Dir()
	if err != nil {
		return err
	}
	wrapper := filepath.Dir(dir)
	managed := filepath.Base(dir) == "claude" && filepath.Dir(wrapper) == filepath.Join(root, "profiles")
	if managed {
		if err := checkManagedStorage(dir); err != nil {
			return err
		}
	}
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
	delete(cfg.Pending, name)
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
	if _, exists := cfg.Pending[newName]; exists {
		return fmt.Errorf("profile %q has an unfinished operation", newName)
	}
	cfg.Profiles[newName] = p
	delete(cfg.Profiles, old)
	return cfg.Save()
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
