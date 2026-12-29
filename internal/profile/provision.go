package profile

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"

	"github.com/jmeiracorbal/claudio/internal/config"
)

// Create prepares a new empty profile in a uniquely allocated directory.
func Create(name string) error {
	return config.WithRegistry(func(cfg *config.Config, save func() error) error {
		p, err := reserve(cfg, save, name, config.Reservation{})
		if err != nil {
			return err
		}
		if err := prepareStorage(p.ConfigDir); err != nil {
			return err
		}
		entries, err := os.ReadDir(p.ConfigDir)
		if err != nil {
			return err
		}
		if len(entries) != 0 {
			return fmt.Errorf("unfinished creation of profile %q has unexpected files", name)
		}
		return complete(cfg, save, name)
	})
}

// Copy reconciles the requested source into the reserved final directory.
// Until publication, the destination cannot be selected as a profile.
func Copy(name, sourceName string, fromLocal, withHistory bool) error {
	return config.WithRegistry(func(cfg *config.Config, save func() error) error {
		if fromLocal == (sourceName != "") {
			return fmt.Errorf("specify exactly one copy source")
		}
		request := config.Reservation{
			Profile:     config.Profile{OriginAccount: fromLocal},
			Copy:        true,
			WithHistory: withHistory,
		}
		var state string
		if fromLocal {
			home, err := os.UserHomeDir()
			if err != nil {
				return err
			}
			request.SourceDir = filepath.Join(home, ".claude")
			state = filepath.Join(home, ".claude.json")
		} else {
			source, ok := cfg.Profiles[sourceName]
			if !ok {
				return fmt.Errorf("profile %q not found", sourceName)
			}
			request.SourceID = source.ID
			request.SourceDir = config.ExpandPath(source.ConfigDir)
			state = filepath.Join(request.SourceDir, ".claude.json")
		}
		info, err := os.Stat(request.SourceDir)
		if err != nil {
			return fmt.Errorf("reading copy source: %w", err)
		}
		if !info.IsDir() {
			return fmt.Errorf("copy source is not a directory")
		}
		p, err := reserve(cfg, save, name, request)
		if err != nil {
			return err
		}
		if err := prepareStorage(p.ConfigDir); err != nil {
			return err
		}
		if err := CopyConfig(request.SourceDir, p.ConfigDir, withHistory); err != nil {
			return err
		}
		if err := CopyState(state, p.ConfigDir, withHistory); err != nil {
			return err
		}
		if err := RewritePaths(p.ConfigDir, request.SourceDir); err != nil {
			return fmt.Errorf("rewriting paths: %w", err)
		}
		return complete(cfg, save, name)
	})
}

// reserve persists the allocation before touching its directory. A retry of
// the same operation reuses only its own recorded destination; it never
// discovers or adopts an unregistered directory.
func reserve(cfg *config.Config, save func() error, name string, request config.Reservation) (config.Profile, error) {
	if err := config.ValidateName(name); err != nil {
		return config.Profile{}, err
	}
	if _, exists := cfg.Profiles[name]; exists {
		return config.Profile{}, fmt.Errorf("profile %q already exists", name)
	}
	if existing, ok := cfg.Pending[name]; ok {
		if existing.Copy != request.Copy || existing.SourceID != request.SourceID ||
			existing.SourceDir != request.SourceDir || existing.WithHistory != request.WithHistory ||
			existing.Profile.OriginAccount != request.Profile.OriginAccount {
			return config.Profile{}, fmt.Errorf("profile %q has an unfinished operation with different parameters; retry it or remove the profile", name)
		}
		if err := checkManagedStorage(existing.Profile.ConfigDir); err != nil {
			return config.Profile{}, err
		}
		if err := checkCopyDestination(existing); err != nil {
			return config.Profile{}, err
		}
		return existing.Profile, nil
	}
	id, err := cfg.NewProfileID()
	if err != nil {
		return config.Profile{}, err
	}
	dir, err := config.StorageDir(id)
	if err != nil {
		return config.Profile{}, err
	}
	if err := checkManagedStorage(dir); err != nil {
		return config.Profile{}, err
	}
	if _, err := os.Lstat(filepath.Dir(dir)); err == nil {
		return config.Profile{}, fmt.Errorf("new profile storage already exists")
	} else if !os.IsNotExist(err) {
		return config.Profile{}, err
	}
	request.Profile.ID = id
	request.Profile.ConfigDir = dir
	if err := checkCopyDestination(request); err != nil {
		return config.Profile{}, err
	}
	next := *cfg
	next.Pending = maps.Clone(cfg.Pending)
	if next.Pending == nil {
		next.Pending = make(map[string]config.Reservation)
	}
	next.Pending[name] = request
	*cfg = next
	if err := save(); err != nil {
		return config.Profile{}, err
	}
	return request.Profile, nil
}

func checkCopyDestination(request config.Reservation) error {
	if !request.Copy {
		return nil
	}
	source, err := config.CanonicalPath(request.SourceDir)
	if err != nil {
		return err
	}
	destination, err := config.CanonicalPath(request.Profile.ConfigDir)
	if err != nil {
		return err
	}
	if config.PathsOverlap(source, destination) {
		return fmt.Errorf("copy source and destination overlap")
	}
	return nil
}

// checkManagedStorage accepts only the expected three real directory levels
// beneath the registry. It rejects links instead of following them.
func checkManagedStorage(dir string) error {
	root, err := config.Dir()
	if err != nil {
		return err
	}
	root = filepath.Join(root, "profiles")
	wrapper := filepath.Dir(dir)
	if filepath.Base(dir) != "claude" || filepath.Dir(wrapper) != root {
		return fmt.Errorf("invalid managed profile directory: %s", dir)
	}
	for _, path := range []string{root, wrapper, dir} {
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("profile storage is not a real directory: %s", path)
		}
	}
	return nil
}

func prepareStorage(dir string) error {
	if err := checkManagedStorage(dir); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("creating profile directory: %w", err)
	}
	return nil
}

func complete(cfg *config.Config, save func() error, name string) error {
	pending, ok := cfg.Pending[name]
	if !ok {
		return fmt.Errorf("profile %q has no pending operation", name)
	}
	if err := checkManagedStorage(pending.Profile.ConfigDir); err != nil {
		return err
	}
	info, err := os.Stat(pending.Profile.ConfigDir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("profile %q storage is not a directory", name)
	}
	next := *cfg
	next.Profiles = maps.Clone(cfg.Profiles)
	next.Profiles[name] = pending.Profile
	next.Pending = maps.Clone(cfg.Pending)
	delete(next.Pending, name)
	if len(next.Pending) == 0 {
		next.Pending = nil
	}
	*cfg = next
	return save()
}
