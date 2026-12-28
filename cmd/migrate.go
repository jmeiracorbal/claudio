package cmd

import (
	"fmt"

	"github.com/jmeiracorbal/claudio/internal/config"
	"github.com/spf13/cobra"
)

var migrateCmd = &cobra.Command{
	Use:          "migrate",
	Short:        "Migrate the registry to stable profile identities",
	Args:         cobra.NoArgs,
	SilenceUsage: true,
	RunE: func(_ *cobra.Command, _ []string) error {
		if err := config.Migrate(); err != nil {
			return err
		}
		fmt.Println("Configuration uses stable profile identities.")
		return nil
	},
}
