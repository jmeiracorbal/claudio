package launcher

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/jmeiracorbal/claudio/internal/profile"
)

// Launch replaces the current process with claude using the given configDir.
// Uses syscall.Exec so there is no wrapper process: signals, stdin/stdout/stderr
// are all directly connected to claude.
func Launch(configDir string, args []string) error {
	cmd, err := Command(configDir, args)
	if err != nil {
		return err
	}
	return syscall.Exec(cmd.Path, cmd.Args, cmd.Env)
}

// WithModel prepends --model <model> to args when model is non-empty and
// --model is not already present in args.
func WithModel(model string, args []string) []string {
	if model == "" {
		return args
	}
	for _, a := range args {
		if a == "--model" || strings.HasPrefix(a, "--model=") {
			return args
		}
	}
	return append([]string{"--model", model}, args...)
}

// Command builds the Claude process used by the full-screen manager. Bubble Tea
// runs it as a child so it can restore the terminal before handing off control.
func Command(configDir string, args []string) (*exec.Cmd, error) {
	// Keep the local installation's CLAUDE.md out of the profile (claude.toml,
	// [launch]). A --settings passed by the user comes later and wins.
	settings, err := profile.LaunchSettings()
	if err != nil {
		return nil, err
	}
	return profileCommand(configDir, "claude", append([]string{"--settings", settings}, args...))
}

// Exec replaces the current process with an arbitrary program running against
// the profile, so installers that honor CLAUDE_CONFIG_DIR write into it.
func Exec(configDir, name string, args []string) error {
	cmd, err := profileCommand(configDir, name, args)
	if err != nil {
		return err
	}
	return syscall.Exec(cmd.Path, cmd.Args, cmd.Env)
}

// profileCommand is the sole construction path for profile-bound processes.
// Every execution mode receives the same environment policy.
func profileCommand(configDir, name string, args []string) (*exec.Cmd, error) {
	if !filepath.IsAbs(configDir) || strings.ContainsRune(configDir, 0) {
		return nil, fmt.Errorf("profile configuration directory must be an absolute path")
	}
	cmd := exec.Command(name, args...)
	if cmd.Err != nil {
		return nil, fmt.Errorf("resolving executable %q: %w", name, cmd.Err)
	}
	env, _ := FilterEnvironment(os.Environ())
	cmd.Env = append(env, configDirVariable+"="+configDir)
	return cmd, nil
}
