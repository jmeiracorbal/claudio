package profile

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/jmeiracorbal/claudio/internal/config"
)

// Selection identifies a profile by name, optionally constrained by the
// identity observed by a caller that presents an earlier snapshot (the TUI).
// An explicit CLI name is resolved at execution time under the registry lock.
type Selection struct {
	Name string
	ID   string
}

func (s Selection) check(p config.Profile) error {
	if s.ID != "" && s.ID != p.ID {
		return fmt.Errorf("profile %q changed; select it again", s.Name)
	}
	return nil
}

// Rename changes only the display name; identity, directory and routing stay intact.
func Rename(target Selection, newName string) error {
	old := target.Name
	return config.WithRegistry(func(cfg *config.Config, save func() error) error {
		p, ok := cfg.Profiles[old]
		if !ok {
			return fmt.Errorf("profile %q not found", old)
		}
		if err := target.check(p); err != nil {
			return err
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
		return save()
	})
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
