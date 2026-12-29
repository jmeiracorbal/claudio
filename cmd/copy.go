package cmd

import (
	"fmt"

	"github.com/jmeiracorbal/claudio/internal/profile"
	"github.com/spf13/cobra"
)

var (
	copyToProfile string
	copyFromLocal bool
	copyFrom      string
	copyHistory   bool
)

var copyCmd = &cobra.Command{
	Use:   "copy --to-profile=<name> (--from-local | --from=<profile>) [--with-history]",
	Short: "Copy a Claude configuration into a new profile",
	Long: `Copy creates a new profile from a copy of an existing Claude
configuration: settings, CLAUDE.md, plugins, skills, hooks and MCP servers.
History, conversations and sessions are personal data of the source account
and are copied only with --with-history (for example, when the new profile
will use the same account). The account identity is never copied. After the
copy the profile is independent: nothing is shared or kept in sync.
What is copied is defined in claude.toml ([copy]).

--from-local copies your local installation (~/.claude and ~/.claude.json)
and marks the profile as the origin account, the default for claudio restore.
--from copies another claudio profile.

Paths that point into the source (hook commands, plugin locations) are
rewritten to the new profile. Login tokens live in the system keychain per
config directory and are not copied: run claudio login <name> afterwards.
The source is never modified.

Examples:
  claudio copy --to-profile=personal --from-local --with-history
  claudio copy --to-profile=work-2 --from=work`,
	Args:         cobra.NoArgs,
	RunE:         runCopy,
	SilenceUsage: true,
}

func init() {
	copyCmd.Flags().StringVar(&copyToProfile, "to-profile", "", "name of the new profile")
	copyCmd.Flags().BoolVar(&copyFromLocal, "from-local", false, "copy the local installation (~/.claude)")
	copyCmd.Flags().StringVar(&copyFrom, "from", "", "copy an existing claudio profile")
	copyCmd.Flags().BoolVar(&copyHistory, "with-history", false, "also copy history, conversations and sessions")
	_ = copyCmd.MarkFlagRequired("to-profile")
	copyCmd.MarkFlagsMutuallyExclusive("from-local", "from")
	copyCmd.MarkFlagsOneRequired("from-local", "from")
}

func runCopy(_ *cobra.Command, _ []string) error {
	if err := profile.Copy(copyToProfile, copyFrom, copyFromLocal, copyHistory); err != nil {
		return err
	}
	fmt.Printf("Profile %q created.\n", copyToProfile)
	fmt.Printf("\nTo authenticate: claudio login %s\n", copyToProfile)
	return nil
}
