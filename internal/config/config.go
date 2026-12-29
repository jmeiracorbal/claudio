package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	DirName    = ".claudio"
	ConfigFile = "config.json"
)

type Profile struct {
	ID            string `json:"id"`
	ConfigDir     string `json:"configDir"`
	DefaultModel  string `json:"defaultModel,omitempty"`
	OriginAccount bool   `json:"origin_account,omitempty"`
}

type Rule struct {
	Path    string `json:"path"`
	Profile string `json:"profile"`
}

// Reservation tracks a profile being prepared in its final directory.
// It is not a selectable profile until the operation completes.
type Reservation struct {
	Profile     Profile `json:"profile"`
	Copy        bool    `json:"copy,omitempty"`
	SourceID    string  `json:"sourceId,omitempty"`
	SourceDir   string  `json:"sourceDir,omitempty"`
	WithHistory bool    `json:"withHistory,omitempty"`
}

type Config struct {
	Version  int                    `json:"version"`
	Profiles map[string]Profile     `json:"profiles"`
	Rules    []Rule                 `json:"rules,omitempty"`
	Pending  map[string]Reservation `json:"pending,omitempty"`
}

func Dir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, DirName), nil
}

func Path() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, ConfigFile), nil
}

func ExpandPath(p string) string {
	if strings.HasPrefix(p, "~/") {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, p[2:])
	}
	return p
}

func Load() (*Config, error) {
	path, err := Path()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return New(), nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading config: %w", err)
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parsing config: %w", err)
	}
	if cfg.Version == 0 {
		if err := cfg.migrateLegacy(); err != nil {
			return nil, err
		}
		return &cfg, nil
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func (c *Config) Save() error {
	if err := c.Validate(); err != nil {
		return err
	}
	dir, err := Dir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("creating config dir: %w", err)
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(dir, ConfigFile), data)
}

// writeAtomic publishes a complete file with a same-directory rename. Errors
// before the rename leave the previous file intact. A directory sync failure
// after the rename is reported explicitly: the new file is already visible.
func writeAtomic(path string, data []byte) (err error) {
	dir := filepath.Dir(path)
	parent, err := os.Open(dir)
	if err != nil {
		return fmt.Errorf("opening config directory: %w", err)
	}
	defer func() {
		if closeErr := parent.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("closing config directory: %w", closeErr))
		}
	}()

	f, err := os.CreateTemp(dir, "."+filepath.Base(path)+"-*")
	if err != nil {
		return fmt.Errorf("creating temporary config: %w", err)
	}
	closed, published := false, false
	defer func() {
		if !closed {
			if closeErr := f.Close(); closeErr != nil {
				err = errors.Join(err, fmt.Errorf("closing temporary config: %w", closeErr))
			}
		}
		if !published {
			if removeErr := os.Remove(f.Name()); removeErr != nil && !os.IsNotExist(removeErr) {
				err = errors.Join(err, fmt.Errorf("removing temporary config: %w", removeErr))
			}
		}
	}()

	if _, err := f.Write(data); err != nil {
		return fmt.Errorf("writing temporary config: %w", err)
	}
	if err := f.Sync(); err != nil {
		return fmt.Errorf("syncing temporary config: %w", err)
	}
	closeErr := f.Close()
	closed = true
	if closeErr != nil {
		return fmt.Errorf("closing temporary config: %w", closeErr)
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return fmt.Errorf("replacing config: %w", err)
	}
	published = true
	if err := parent.Sync(); err != nil {
		return fmt.Errorf("config replaced but directory sync failed: %w", err)
	}
	return nil
}

func (c *Config) ProfileConfigDir(name string) (string, error) {
	p, ok := c.Profiles[name]
	if !ok {
		return "", fmt.Errorf("profile %q not found", name)
	}
	return ExpandPath(p.ConfigDir), nil
}
