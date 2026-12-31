package cmd

import (
	"fmt"

	"github.com/jmeiracorbal/claudio/internal/config"
	"github.com/spf13/cobra"
)

var modelUnset bool

var modelCmd = &cobra.Command{
	Use:   "model <name> [model]",
	Short: "Get or set the native default model for a profile",
	Long: `Get or set the default model for a profile.

Reads and writes the model field in the profile's Claude Code settings.json.
With no model argument, prints the user-scope default model.
With a model argument, sets it as the default for that profile.
Use --unset to remove the setting. Claude Code applies its own precedence.

Examples:
  claudio model personal
  claudio model personal claude-sonnet-4-6
  claudio model work claude-opus-4-5
  claudio model personal --unset`,
	Args:         cobra.RangeArgs(1, 2),
	RunE:         runModelCmd,
	SilenceUsage: true,
}

func init() {
	modelCmd.Flags().BoolVar(&modelUnset, "unset", false, "remove the default model for this profile")
}

func runModelCmd(_ *cobra.Command, args []string) error {
	name := args[0]
	if modelUnset {
		if len(args) != 1 {
			return fmt.Errorf("a model and --unset cannot be used together")
		}
		if err := config.SetModel(name, ""); err != nil {
			return err
		}
		fmt.Printf("Profile %q: default model cleared.\n", name)
		return nil
	}
	if len(args) == 2 {
		if args[1] == "" {
			return fmt.Errorf("a model is required")
		}
		if err := config.SetModel(name, args[1]); err != nil {
			return err
		}
		fmt.Printf("Profile %q: default model set to %q.\n", name, args[1])
		return nil
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	p, ok := cfg.Profiles[name]
	if !ok {
		return fmt.Errorf("profile %q not found", name)
	}
	value, err := config.ProfileModel(p)
	if err != nil {
		return err
	}
	if value == "" {
		fmt.Printf("Profile %q: no default model set.\n", name)
	} else {
		fmt.Printf("Profile %q: default model = %s\n", name, value)
	}
	return nil
}
