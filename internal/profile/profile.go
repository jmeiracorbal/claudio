package profile

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/jmeiracorbal/claudio/internal/config"
)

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
