package config

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

// withRegistryLock serializes cooperative Claudio processes on the stable
// registry directory inode, not config.json (which is replaced atomically).
// Closing the descriptor releases the kernel lock even after process death.
func withRegistryLock(fn func() error) (err error) {
	dir, err := Dir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("creating registry directory: %w", err)
	}
	before, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !before.IsDir() {
		return fmt.Errorf("registry is not a real directory: %s", dir)
	}
	f, err := os.Open(dir)
	if err != nil {
		return fmt.Errorf("opening registry directory: %w", err)
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	for {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
		if !errors.Is(err, syscall.EINTR) {
			break
		}
	}
	if err != nil {
		return fmt.Errorf("locking registry: %w", err)
	}
	info, err := f.Stat()
	if err != nil {
		return err
	}
	current, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !current.IsDir() || !os.SameFile(before, info) || !os.SameFile(info, current) {
		return fmt.Errorf("registry directory changed while acquiring lock")
	}
	return fn()
}

// Load returns a snapshot. Migration, when necessary, happens under the same
// lock as registry modifications. A snapshot cannot publish changes.
func Load() (cfg *Config, err error) {
	dir, err := Dir()
	if err != nil {
		return nil, err
	}
	if _, err := os.Lstat(dir); os.IsNotExist(err) {
		// An absent registry is an empty snapshot; a read need not create it.
		return New(), nil
	} else if err != nil {
		return nil, err
	}
	err = withRegistryLock(func() error {
		var err error
		cfg, err = load()
		return err
	})
	return cfg, err
}

// WithRegistry loads a fresh registry under an exclusive process lock and
// holds it until the callback returns. The save function publishes the current
// state and must only be invoked within the callback. Operations may publish
// reservations before touching storage and publish completion afterward.
func WithRegistry(fn func(cfg *Config, save func() error) error) error {
	return withRegistryLock(func() error {
		cfg, err := load()
		if err != nil {
			return err
		}
		active := true
		defer func() { active = false }()
		return fn(cfg, func() error {
			if !active {
				return fmt.Errorf("registry operation has ended")
			}
			return cfg.save()
		})
	})
}
