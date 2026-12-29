package cmd

import "github.com/jmeiracorbal/claudio/internal/launcher"

// checkInheritedOverrides reports the launcher's policy, not a second list
// of credential variables. Values are intentionally never exposed.
func checkInheritedOverrides(inherited []string, check func(label, value, status string)) {
	_, excluded := launcher.FilterEnvironment(inherited)
	for _, name := range excluded {
		check(name, "set", "IGNORED  replaced or removed for profile execution")
	}
}
