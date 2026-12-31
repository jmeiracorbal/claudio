package profile

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/jmeiracorbal/claudio/internal/config"
	"github.com/jmeiracorbal/claudio/internal/credentials"
)

// Remove deletes only the storage assigned to the registered identity. Custom
// directories are not owned by Claudio and must never be deleted by it.
func Remove(target Selection) error {
	store, err := credentials.Native()
	if err != nil {
		return err
	}
	return remove(target, store)
}

func remove(target Selection, store credentials.Store) error {
	name := target.Name
	return config.WithRegistry(func(cfg *config.Config, save func() error) (err error) {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		homeRoot, err := os.OpenRoot(home)
		if err != nil {
			return fmt.Errorf("opening home directory: %w", err)
		}
		defer func() { err = errors.Join(err, homeRoot.Close()) }()
		registry, err := openStorageDirectory(homeRoot, config.DirName)
		if err != nil {
			return err
		}
		if registry == nil {
			return fmt.Errorf("profile %q not found", name)
		}
		defer func() { err = errors.Join(err, registry.Close()) }()

		p, ready := cfg.Profiles[name]
		if !ready {
			reservation, ok := cfg.Pending[name]
			if !ok {
				return fmt.Errorf("profile %q not found", name)
			}
			p = reservation.Profile
		}

		if err := target.check(p); err != nil {
			return err
		}
		expected, err := config.StorageDir(p.ID)
		if err != nil {
			return err
		}
		if config.ExpandPath(p.ConfigDir) != expected {
			return fmt.Errorf("profile %q does not use its managed storage; refusing to remove its directory", name)
		}
		if err := removeStorage(registry, p.ID, func() error {
			return store.CheckRemoval(context.Background(), expected)
		}); err != nil {
			return err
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
		return save()
	})
}

// openStorageDirectory opens exactly one real child directory, without
// accepting a symbolic link. Only a missing child is treated as absent.
func openStorageDirectory(parent *os.Root, name string) (*os.Root, error) {
	info, err := parent.Lstat(name)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("profile storage is not a real directory: %s/%s", parent.Name(), name)
	}
	child, err := parent.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	opened, err := child.Stat(".")
	if err != nil {
		return nil, errors.Join(err, child.Close())
	}
	if !os.SameFile(info, opened) {
		return nil, errors.Join(fmt.Errorf("profile storage changed while opening: %s/%s", parent.Name(), name), child.Close())
	}
	return child, nil
}

// removeStorage uses directory handles for traversal and recursive removal.
// The profile wrapper may contain only its Claude configuration. Unexpected
// siblings are rejected before deleting anything, rather than abandoned.
func removeStorage(registry *os.Root, id string, checkCredentials func() error) (err error) {
	profiles, err := openStorageDirectory(registry, "profiles")
	if err != nil {
		return err
	}
	if profiles == nil {
		return checkCredentials()
	}
	defer func() { err = errors.Join(err, profiles.Close()) }()
	wrapper, err := openStorageDirectory(profiles, id)
	if err != nil {
		return err
	}
	if wrapper == nil {
		return checkCredentials()
	}
	defer func() { err = errors.Join(err, wrapper.Close()) }()

	entries, err := fs.ReadDir(wrapper.FS(), ".")
	if err != nil {
		return fmt.Errorf("reading profile storage: %w", err)
	}
	for _, entry := range entries {
		if entry.Name() != "claude" || !entry.IsDir() {
			return fmt.Errorf("unexpected entry in profile storage: %s", entry.Name())
		}
	}
	if err := checkCredentials(); err != nil {
		return err
	}
	if err := wrapper.RemoveAll("claude"); err != nil {
		return fmt.Errorf("removing profile directory: %w", err)
	}
	if err := profiles.Remove(id); err != nil {
		return fmt.Errorf("removing empty profile wrapper: %w", err)
	}
	return nil
}
