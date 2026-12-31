package config

import (
	"encoding/json"
	"fmt"
	"slices"
)

// migrate is the only reader of legacy model fields. Both supported older
// formats converge directly to the current registry; no runtime reader or
// launcher consults a legacy value. The registry is published only after
// settings writes succeed, so an interrupted migration can be retried.
func (c *Config) migrate(data []byte) error {
	if c.Version == 0 {
		if err := c.migrateIdentity(); err != nil {
			return err
		}
	}
	c.Version = CurrentVersion
	if err := c.Validate(); err != nil {
		return err
	}

	type legacyModel struct {
		DefaultModel string `json:"defaultModel"`
	}
	var old struct {
		Profiles map[string]legacyModel `json:"profiles"`
		Pending  map[string]struct {
			Profile legacyModel `json:"profile"`
		} `json:"pending"`
	}
	if err := json.Unmarshal(data, &old); err != nil {
		return fmt.Errorf("reading legacy models: %w", err)
	}
	for name, reservation := range old.Pending {
		if reservation.Profile.DefaultModel != "" {
			return fmt.Errorf("pending profile %q has an unexpected legacy model", name)
		}
	}
	names := make([]string, 0, len(old.Profiles))
	for name, legacy := range old.Profiles {
		if legacy.DefaultModel != "" {
			names = append(names, name)
		}
	}
	slices.Sort(names)

	// Preflight every model before touching any native settings. Existing
	// conflicting values are never silently discarded or overwritten.
	for _, name := range names {
		value := old.Profiles[name].DefaultModel
		if !validModel(value) {
			return fmt.Errorf("profile %q has an invalid legacy model", name)
		}
		dir, err := managedModelDir(c.Profiles[name])
		if err != nil {
			return fmt.Errorf("migrating model for %q: %w", name, err)
		}
		_, current, err := readModelSettings(dir)
		if err != nil {
			return fmt.Errorf("migrating model for %q: %w", name, err)
		}
		if current != "" && current != value {
			return fmt.Errorf("profile %q has conflicting legacy and native models; reconcile defaultModel in the old registry and model in settings.json before upgrading", name)
		}
	}
	for _, name := range names {
		if err := updateModel(c.Profiles[name], old.Profiles[name].DefaultModel, true); err != nil {
			return fmt.Errorf("migrating model for %q: %w", name, err)
		}
	}
	return c.save()
}
