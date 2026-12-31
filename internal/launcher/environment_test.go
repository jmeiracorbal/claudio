package launcher

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestFilterEnvironmentContract(t *testing.T) {
	excluded := []string{
		"CLAUDE_CONFIG_DIR",
		"CLAUDE_SECURESTORAGE_CONFIG_DIR",
		"ANTHROPIC_API_KEY",
		"ANTHROPIC_AUTH_TOKEN",
		"ANTHROPIC_BASE_URL",
		"ANTHROPIC_CUSTOM_HEADERS",
		"ANTHROPIC_PROFILE",
		"ANTHROPIC_CONFIG_DIR",
		"ANTHROPIC_MODEL",
		"ANTHROPIC_DEFAULT_SONNET_MODEL",
		"ANTHROPIC_BEDROCK_BASE_URL",
		"ANTHROPIC_VERTEX_PROJECT_ID",
		"ANTHROPIC_FOUNDRY_API_KEY",
		"CLAUDE_CODE_OAUTH_TOKEN",
		"CLAUDE_CODE_OAUTH_REFRESH_TOKEN",
		"CLAUDE_CODE_OAUTH_SCOPES",
		"CLAUDE_CODE_API_KEY_FILE_DESCRIPTOR",
		"CLAUDE_CODE_PROVIDER_MANAGED_BY_HOST",
		"CLAUDE_CODE_USE_BEDROCK",
		"CLAUDE_CODE_USE_VERTEX",
		"CLAUDE_CODE_USE_FOUNDRY",
		"CLAUDE_CODE_USE_MANTLE",
		"CLAUDE_CODE_USE_ANTHROPIC_AWS",
		"CLAUDE_CODE_USE_ANTHROPIC_GOOGLE_CLOUD",
		"CLAUDE_CODE_SKIP_VERTEX_AUTH",
		"CLAUDE_CODE_SKIP_FOUNDRY_AUTH",
		"CLAUDE_CODE_SUBAGENT_MODEL",
		"AWS_BEARER_TOKEN_BEDROCK",
		"AWS_PROFILE",
		"AWS_ACCESS_KEY_ID",
		"AWS_SECRET_ACCESS_KEY",
		"AWS_SESSION_TOKEN",
		"AWS_ENDPOINT_URL_BEDROCK_RUNTIME",
		"GOOGLE_APPLICATION_CREDENTIALS",
		"VERTEX_REGION_CLAUDE_3_5_SONNET",
		"AZURE_CLIENT_SECRET",
		"AZURE_FEDERATED_TOKEN_FILE",
	}
	retained := []string{
		"PATH=/bin:/usr/bin",
		"HOME=/home/user",
		"TERM=xterm-256color",
		"GITHUB_TOKEN=unrelated",
		"HTTPS_PROXY=https://proxy.example",
		"CLAUDE_CODE_USE_POWERSHELL_TOOL=1",
		"CLAUDE_CODE_SKIP_PROMPT_HISTORY=1",
		"CLAUDE_CODE_ENABLE_TELEMETRY=1",
		"OTHER=value=with=equals",
		"EMPTY=",
		"MY_ANTHROPIC_API_KEY=unrelated",
	}
	inherited := slices.Clone(retained)
	for _, name := range excluded {
		inherited = append(inherited, name+"=synthetic-secret")
	}
	inherited = append(inherited, "ANTHROPIC_API_KEY=", "CLAUDE_CONFIG_DIR=/another", "malformed", "=invalid")
	before := slices.Clone(inherited)
	got, names := FilterEnvironment(inherited)
	slices.Sort(excluded)
	if !reflect.DeepEqual(got, retained) {
		t.Fatalf("retained environment = %v, want %v", got, retained)
	}
	if !reflect.DeepEqual(names, excluded) {
		t.Fatalf("excluded names = %v, want %v", names, excluded)
	}
	if !slices.Equal(inherited, before) {
		t.Fatal("filter mutated the inherited environment")
	}
}

func TestProfileProcessWorker(t *testing.T) {
	mode := os.Getenv("CLAUDIO_TEST_PROCESS_MODE")
	if mode == "" {
		t.Skip("subprocess helper")
	}
	dir := os.Getenv("CLAUDIO_TEST_PROFILE_DIR")
	var err error
	switch mode {
	case "launch":
		err = Launch(dir, []string{"--continue"})
	case "exec":
		err = Exec(dir, "claude", []string{"--continue"})
	default:
		t.Fatal("unexpected process mode")
	}
	t.Fatalf("process replacement failed: %v", err)
}

func TestProfileProcessEnvironment(t *testing.T) {
	bin := t.TempDir()
	dir := t.TempDir()
	executable := filepath.Join(bin, "claude")
	script := "#!/bin/sh\nprintf '%s\\n' \"$CLAUDE_CONFIG_DIR\" \"${ANTHROPIC_API_KEY-unset}\" \"${ANTHROPIC_BASE_URL-unset}\" \"${CLAUDE_CODE_OAUTH_TOKEN-unset}\" \"${CLAUDE_CODE_USE_BEDROCK-unset}\" \"${AWS_PROFILE-unset}\" \"$GITHUB_TOKEN\"\n"
	if err := os.WriteFile(executable, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	inherited := []string{
		"PATH=" + bin,
		"HOME=" + t.TempDir(),
		"CLAUDE_CONFIG_DIR=/another-profile",
		"ANTHROPIC_API_KEY=synthetic-key",
		"ANTHROPIC_BASE_URL=https://example.invalid",
		"CLAUDE_CODE_OAUTH_TOKEN=synthetic-token",
		"CLAUDE_CODE_USE_BEDROCK=1",
		"AWS_PROFILE=another-account",
		"GITHUB_TOKEN=preserved",
	}
	for _, entry := range inherited {
		key, value, _ := strings.Cut(entry, "=")
		t.Setenv(key, value)
	}
	want := dir + "\nunset\nunset\nunset\nunset\nunset\npreserved\n"

	t.Run("command", func(t *testing.T) {
		cmd, err := Command(dir, []string{"--continue"})
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		for _, entry := range cmd.Env {
			if strings.HasPrefix(entry, configDirVariable+"=") {
				count++
			}
		}
		if count != 1 {
			t.Fatalf("profile directory appears %d times", count)
		}
		got, err := cmd.Output()
		if err != nil || string(got) != want {
			t.Fatalf("process environment = %q, %v; want %q", got, err, want)
		}
	})

	testBinary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"launch", "exec"} {
		t.Run(mode, func(t *testing.T) {
			cmd := exec.Command(testBinary, "-test.run=^TestProfileProcessWorker$")
			cmd.Env = append(slices.Clone(inherited), "CLAUDIO_TEST_PROCESS_MODE="+mode, "CLAUDIO_TEST_PROFILE_DIR="+dir)
			got, err := cmd.CombinedOutput()
			if err != nil || string(got) != want {
				t.Fatalf("process environment = %q, %v; want %q", got, err, want)
			}
		})
	}
	if os.Getenv("ANTHROPIC_API_KEY") != "synthetic-key" || os.Getenv("CLAUDE_CONFIG_DIR") != "/another-profile" {
		t.Fatal("launcher modified the caller's environment")
	}
}

func TestProfileCommandRejectsInvalidConfigDirectory(t *testing.T) {
	for _, dir := range []string{"", "relative/path", "/invalid\x00path"} {
		if _, err := profileCommand(dir, "claude", nil); err == nil {
			t.Fatalf("accepted invalid profile directory %q", dir)
		}
	}
}

func TestCommandLeavesModelSelectionToClaude(t *testing.T) {
	bin := t.TempDir()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	settingsPath := filepath.Join(dir, "settings.json")
	const settings = `{"model":"sonnet","env":{"CUSTOM":"value"}}`
	if err := os.WriteFile(settingsPath, []byte(settings), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("ANTHROPIC_MODEL", "inherited")
	for _, args := range [][]string{nil, {"--continue"}, {"--model", "opus"}, {"--model=haiku"}} {
		cmd, err := Command(dir, args)
		if err != nil {
			t.Fatal(err)
		}
		if len(cmd.Args) < 3 || cmd.Args[1] != "--settings" || !slices.Equal(cmd.Args[3:], args) {
			t.Fatalf("launcher changed model arguments: %v, input %v", cmd.Args, args)
		}
		for _, entry := range cmd.Env {
			if strings.HasPrefix(entry, "ANTHROPIC_MODEL=") {
				t.Fatal("inherited model override reached the process")
			}
		}
	}
	got, err := os.ReadFile(settingsPath)
	if err != nil || string(got) != settings {
		t.Fatal("launch modified native model settings")
	}
}
