package cmd

import (
	"reflect"
	"strings"
	"testing"
)

func TestCheckInheritedOverridesUsesLaunchPolicy(t *testing.T) {
	inherited := []string{
		"CLAUDE_CONFIG_DIR=/private/other-profile",
		"ANTHROPIC_API_KEY=secret-key",
		"ANTHROPIC_AUTH_TOKEN=secret-token",
		"ANTHROPIC_BASE_URL=https://secret:password@example.invalid",
		"CLAUDE_CODE_USE_BEDROCK=1",
		"AWS_PROFILE=secret-account",
		"PATH=/bin",
		"GITHUB_TOKEN=unrelated-secret",
	}
	var names []string
	checkInheritedOverrides(inherited, func(label, value, status string) {
		names = append(names, label)
		if value != "set" || !strings.HasPrefix(status, "IGNORED") {
			t.Fatalf("unexpected diagnostic for %s", label)
		}
		if strings.Contains(label+value+status, "secret") || strings.Contains(label+value+status, "/private/") {
			t.Fatal("diagnostic exposes an inherited value")
		}
	})
	want := []string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_BASE_URL", "AWS_PROFILE", "CLAUDE_CODE_USE_BEDROCK", "CLAUDE_CONFIG_DIR"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("diagnostic variables = %v, want %v", names, want)
	}
}

func TestCheckInheritedOverridesSilentWithoutOverrides(t *testing.T) {
	checkInheritedOverrides([]string{"PATH=/bin", "TERM=xterm"}, func(_, _, _ string) {
		t.Fatal("unrelated environment variable reported")
	})
}
