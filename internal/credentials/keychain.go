package credentials

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

const (
	keychainBase                 = "Claude Code-credentials"
	keychainTimeout              = 4 * time.Second
	keychainItemNotFoundExitCode = 44
)

// KeychainService describes the observed Claude Code service naming convention.
// It is NOT proof of ownership; the suffix contains only 32 bits of the hash.
func KeychainService(configDir string) string {
	sum := sha256.Sum256([]byte(configDir))
	return keychainBase + "-" + hex.EncodeToString(sum[:])[:8]
}

type keychainStore struct {
	run func(context.Context, ...string) ([]byte, error)
}

var _ Store = keychainStore{}

func runSecurity(ctx context.Context, args ...string) ([]byte, error) {
	// Use the system binary, not a program selected from the caller's PATH.
	return exec.CommandContext(ctx, "/usr/bin/security", args...).Output()
}

func keychainItemNotFound(err error) bool {
	var exitErr *exec.ExitError
	return errors.As(err, &exitErr) && exitErr.ExitCode() == keychainItemNotFoundExitCode
}

func (s keychainStore) find(ctx context.Context, configDir string, password bool) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, keychainTimeout)
	defer cancel()
	args := []string{"find-generic-password", "-s", KeychainService(configDir)}
	if password {
		args = append(args, "-w")
	}
	data, err := s.run(ctx, args...)
	if ctx.Err() != nil {
		return nil, fmt.Errorf("accessing macOS Keychain: %w", ctx.Err())
	}
	if keychainItemNotFound(err) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("accessing macOS Keychain: %w", err)
	}
	return data, nil
}

func (s keychainStore) Read(ctx context.Context, dir string) (OAuth, error) {
	data, err := s.find(ctx, dir, true)
	if errors.Is(err, ErrNotFound) {
		// A file on macOS indicates a different native storage mode, not a
		// reason to silently read a second store.
		if _, fileErr := os.Lstat(filepath.Join(dir, fileName)); fileErr == nil {
			return OAuth{}, fmt.Errorf("credentials file exists but the native Keychain item is absent")
		} else if !os.IsNotExist(fileErr) {
			return OAuth{}, fmt.Errorf("checking alternate credential storage: %w", fileErr)
		}
	}
	if err != nil {
		return OAuth{}, err
	}
	return parse(data)
}

func (s keychainStore) CheckRemoval(ctx context.Context, dir string) error {
	// Check metadata only. Never fetch the password or issue delete by
	// service: an unrelated directory may have the same truncated hash.
	_, err := s.find(ctx, dir, false)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return fmt.Errorf("%w: a matching Keychain item exists; verify the account and sign out in Claude Code before removing the profile", ErrOwnershipUnverified)
}
