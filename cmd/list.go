package cmd

import (
	"fmt"
	"sort"

	"github.com/jmeiracorbal/claudio/internal/config"
	"github.com/jmeiracorbal/claudio/internal/profile"
	"github.com/jmeiracorbal/claudio/internal/resolver"
	"github.com/spf13/cobra"
)

var listCmd = &cobra.Command{
	Use:          "list",
	Aliases:      []string{"ls"},
	Short:        "List all profiles",
	Args:         cobra.NoArgs,
	RunE:         runList,
	SilenceUsage: true,
}

func runList(_ *cobra.Command, _ []string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if len(cfg.Profiles) == 0 && len(cfg.Pending) == 0 {
		fmt.Println("No profiles found. Run: claudio create <name>")
		return nil
	}

	active, _, routeErr := resolver.Resolve(cfg)

	names := make([]string, 0, len(cfg.Profiles)+len(cfg.Pending))
	for n := range cfg.Profiles {
		names = append(names, n)
	}
	for n := range cfg.Pending {
		names = append(names, n)
	}
	sort.Strings(names)

	maxLen := 4
	for _, n := range names {
		maxLen = max(maxLen, len(n))
	}

	fmt.Printf("  %-*s  %-10s  %s\n", maxLen, "NAME", "STATUS", "ACTIVE")
	for _, n := range names {
		status := "incomplete"
		if p, ready := cfg.Profiles[n]; ready {
			status = profile.Status(config.ExpandPath(p.ConfigDir))
		}
		marker := ""
		if n == active {
			marker = "*"
		}
		fmt.Printf("  %-*s  %-10s  %s\n", maxLen, n, status, marker)
	}
	return routeErr
}
