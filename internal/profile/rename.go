package profile

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/jmeiracorbal/claudio/internal/config"
)

// Rename moves a profile and updates its registry entry. Returned errors
// before publication trigger rollback; a published registry must keep the new
// directory. This is not a crash-recovery or concurrent-writer protocol.
func Rename(old, newName string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	return renameProfile(cfg, old, newName, (*config.Config).Save, os.WriteFile)
}

func renameProfile(cfg *config.Config, old, newName string, save func(*config.Config) error, write func(string, []byte, os.FileMode) error) (err error) {
	p, ok := cfg.Profiles[old]
	if !ok {
		return fmt.Errorf("profile %q not found", old)
	}
	if _, exists := cfg.Profiles[newName]; exists {
		return fmt.Errorf("profile %q already exists", newName)
	}
	expectedOld, err := DefaultConfigDir(old)
	if err != nil {
		return err
	}
	newDir, err := DefaultConfigDir(newName)
	if err != nil {
		return err
	}
	oldDir := config.ExpandPath(p.ConfigDir)
	if !filepath.IsAbs(oldDir) {
		return fmt.Errorf("profile directory is not absolute: %s", oldDir)
	}
	oldDir = filepath.Clean(oldDir)
	newWrapper := filepath.Dir(newDir)
	root := filepath.Dir(newWrapper)

	sourceInfo, err := os.Lstat(oldDir)
	if err != nil {
		return fmt.Errorf("checking source profile: %w", err)
	}
	if !sourceInfo.IsDir() {
		return fmt.Errorf("profile source is not a real directory: %s", oldDir)
	}
	oldReal, err := filepath.EvalSymlinks(oldDir)
	if err != nil {
		return fmt.Errorf("resolving source profile: %w", err)
	}
	// The registry directory exists. Resolve it before examining the profiles
	// root so aliases of the home directory are handled consistently.
	configReal, err := filepath.EvalSymlinks(filepath.Dir(root))
	if err != nil {
		return fmt.Errorf("resolving registry directory: %w", err)
	}
	rootReal := filepath.Join(configReal, filepath.Base(root))
	rootInfo, rootErr := os.Lstat(root)
	if rootErr != nil && !os.IsNotExist(rootErr) {
		return fmt.Errorf("checking profiles root: %w", rootErr)
	}
	if rootErr == nil && !rootInfo.IsDir() {
		return fmt.Errorf("profiles root is not a real directory: %s", root)
	}
	if pathContains(oldReal, rootReal) || pathContains(oldReal, filepath.Join(rootReal, newName)) {
		return fmt.Errorf("profile source overlaps profiles root or destination: %s", oldDir)
	}
	if err := requireAbsent(newWrapper); err != nil {
		return err
	}

	managed := oldDir == expectedOld
	source, destination := oldDir, newDir
	if managed {
		source, destination = filepath.Dir(oldDir), newWrapper
		info, err := os.Lstat(source)
		if err != nil {
			return fmt.Errorf("checking profile wrapper: %w", err)
		}
		if !info.IsDir() {
			return fmt.Errorf("profile wrapper is not a real directory: %s", source)
		}
	}
	sourceReal, err := filepath.EvalSymlinks(source)
	if err != nil {
		return err
	}
	for name, other := range cfg.Profiles {
		if name == old {
			continue
		}
		otherDir := config.ExpandPath(other.ConfigDir)
		otherReal, err := filepath.EvalSymlinks(otherDir)
		if os.IsNotExist(err) {
			// A missing registered directory cannot currently alias the source.
			continue
		}
		if err != nil {
			return fmt.Errorf("resolving profile %q: %w", name, err)
		}
		if pathContains(sourceReal, otherReal) || pathContains(otherReal, sourceReal) {
			return fmt.Errorf("profile source overlaps profile %q", name)
		}
	}

	edits, err := planPathRewrites(oldDir, oldDir, newDir)
	if err != nil {
		return fmt.Errorf("planning path rewrites: %w", err)
	}
	for _, edit := range edits {
		path := filepath.Join(oldDir, edit.name)
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil {
			return err
		}
		if resolved != filepath.Join(oldReal, edit.name) {
			return fmt.Errorf("cannot safely rewrite symlinked file: %s", path)
		}
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		stat, ok := info.Sys().(*syscall.Stat_t)
		if !info.Mode().IsRegular() || !ok || stat.Nlink != 1 {
			return fmt.Errorf("cannot safely rewrite linked or non-regular file: %s", path)
		}
	}

	rootCreated, wrapperCreated, moved, published := false, false, false, false
	attempted := 0
	defer func() {
		if published {
			return
		}
		if moved {
			// Even a failed write may have truncated its target. Restore exact
			// original bytes, not a reverse string replacement.
			for i := attempted - 1; i >= 0; i-- {
				edit := edits[i]
				path := filepath.Join(newDir, edit.name)
				if restoreErr := write(path, edit.original, edit.mode); restoreErr != nil {
					err = errors.Join(err, fmt.Errorf("rollback restoring %s: %w", path, restoreErr))
				}
			}
			if moveErr := requireAbsent(source); moveErr != nil {
				err = errors.Join(err, fmt.Errorf("rollback: %w", moveErr))
			} else if moveErr := os.Rename(destination, source); moveErr != nil {
				err = errors.Join(err, fmt.Errorf("rollback moving profile back: %w", moveErr))
			}
		}
		if wrapperCreated {
			if removeErr := os.Remove(newWrapper); removeErr != nil {
				err = errors.Join(err, fmt.Errorf("rollback removing new wrapper: %w", removeErr))
			}
		}
		if rootCreated {
			if removeErr := os.Remove(root); removeErr != nil {
				err = errors.Join(err, fmt.Errorf("rollback removing profiles root: %w", removeErr))
			}
		}
	}()

	if os.IsNotExist(rootErr) {
		if err := os.Mkdir(root, 0755); err != nil {
			return fmt.Errorf("creating profiles root: %w", err)
		}
		rootCreated = true
	}
	if !managed {
		if err := os.Mkdir(newWrapper, 0755); err != nil {
			return fmt.Errorf("creating destination wrapper: %w", err)
		}
		wrapperCreated = true
	}
	if err := os.Rename(source, destination); err != nil {
		return fmt.Errorf("moving profile: %w", err)
	}
	moved = true
	for i, edit := range edits {
		attempted = i + 1
		if err := write(filepath.Join(newDir, edit.name), edit.updated, edit.mode); err != nil {
			return fmt.Errorf("rewriting %s: %w", edit.name, err)
		}
	}

	next := *cfg
	next.Profiles = maps.Clone(cfg.Profiles)
	next.Rules = slices.Clone(cfg.Rules)
	p.ConfigDir = newDir
	next.Profiles[newName] = p
	delete(next.Profiles, old)
	for i, rule := range next.Rules {
		if rule.Profile == old {
			next.Rules[i].Profile = newName
		}
	}
	if err := save(&next); err != nil {
		published = errors.Is(err, config.ErrSavePublished)
		return fmt.Errorf("saving renamed profile: %w", err)
	}
	published = true
	return nil
}

func requireAbsent(path string) error {
	_, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("checking destination %s: %w", path, err)
	}
	return fmt.Errorf("destination already exists: %s", path)
}

func pathContains(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
