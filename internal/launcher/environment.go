package launcher

import (
	"slices"
	"strings"
)

const configDirVariable = "CLAUDE_CONFIG_DIR"

// FilterEnvironment is the inherited-environment contract shared by all
// profile launches and doctor. It removes profile, Anthropic authentication,
// model and routing overrides, including known cloud credential selectors.
// It preserves other environment entries verbatim and returns only the names
// of excluded variables for diagnostics, never their values. Native settings
// and provider credential stores remain the responsibility of Claude Code.
//
// This is not a sandbox or an allowlist of every credential a process can
// access. General tools, network configuration and OS credentials remain
// available. Provider SDKs may still use shared on-disk credential stores.
func FilterEnvironment(inherited []string) (retained, excluded []string) {
	retained = make([]string, 0, len(inherited)+1)
	for _, entry := range inherited {
		name, _, ok := strings.Cut(entry, "=")
		if !ok || name == "" {
			continue
		}
		if isProfileOverride(name) {
			excluded = append(excluded, name)
			continue
		}
		retained = append(retained, entry)
	}
	slices.Sort(excluded)
	return retained, slices.Compact(excluded)
}

// Keep the policy in one place. ANTHROPIC_ and CLAUDE_CODE_OAUTH_ are
// provider-specific namespaces. Other Claude Code variables are selected
// narrowly so unrelated features and development tooling remain available.
// See https://code.claude.com/docs/en/env-vars.
func isProfileOverride(name string) bool {
	if strings.HasPrefix(name, "ANTHROPIC_") ||
		strings.HasPrefix(name, "CLAUDE_CODE_OAUTH_") ||
		(strings.HasPrefix(name, "CLAUDE_CODE_SKIP_") && strings.HasSuffix(name, "_AUTH")) ||
		strings.HasPrefix(name, "AWS_ENDPOINT_URL") ||
		strings.HasPrefix(name, "VERTEX_REGION_") {
		return true
	}

	switch name {
	case configDirVariable,
		"CLAUDE_SECURESTORAGE_CONFIG_DIR",
		"CLAUDE_CODE_API_KEY_FILE_DESCRIPTOR",
		"CLAUDE_CODE_PROVIDER_MANAGED_BY_HOST",
		"CLAUDE_CODE_USE_ANTHROPIC_AWS",
		"CLAUDE_CODE_USE_ANTHROPIC_GOOGLE_CLOUD",
		"CLAUDE_CODE_USE_BEDROCK",
		"CLAUDE_CODE_USE_FOUNDRY",
		"CLAUDE_CODE_USE_MANTLE",
		"CLAUDE_CODE_USE_VERTEX",
		"CLAUDE_CODE_SUBAGENT_MODEL",
		"CLAUDE_CODE_SUBAGENT_MODEL_FORCE",
		"AWS_ACCESS_KEY_ID",
		"AWS_SECRET_ACCESS_KEY",
		"AWS_SESSION_TOKEN",
		"AWS_SECURITY_TOKEN",
		"AWS_BEARER_TOKEN_BEDROCK",
		"AWS_PROFILE",
		"AWS_DEFAULT_PROFILE",
		"AWS_REGION",
		"AWS_DEFAULT_REGION",
		"AWS_CONFIG_FILE",
		"AWS_SHARED_CREDENTIALS_FILE",
		"AWS_WEB_IDENTITY_TOKEN_FILE",
		"AWS_ROLE_ARN",
		"AWS_ROLE_SESSION_NAME",
		"AWS_CONTAINER_CREDENTIALS_FULL_URI",
		"AWS_CONTAINER_CREDENTIALS_RELATIVE_URI",
		"AWS_CONTAINER_AUTHORIZATION_TOKEN",
		"AWS_CONTAINER_AUTHORIZATION_TOKEN_FILE",
		"GOOGLE_APPLICATION_CREDENTIALS",
		"GOOGLE_CLOUD_PROJECT",
		"GOOGLE_CLOUD_QUOTA_PROJECT",
		"GCLOUD_PROJECT",
		"CLOUDSDK_CONFIG",
		"CLOUDSDK_CORE_PROJECT",
		"CLOUDSDK_AUTH_ACCESS_TOKEN",
		"CLOUDSDK_AUTH_CREDENTIAL_FILE_OVERRIDE",
		"CLOUD_ML_REGION",
		"AZURE_CLIENT_ID",
		"AZURE_CLIENT_SECRET",
		"AZURE_TENANT_ID",
		"AZURE_FEDERATED_TOKEN_FILE",
		"AZURE_CLIENT_CERTIFICATE_PATH",
		"AZURE_CLIENT_CERTIFICATE_PASSWORD",
		"AZURE_USERNAME",
		"AZURE_PASSWORD",
		"AZURE_AUTHORITY_HOST",
		"AZURE_CONFIG_DIR",
		"AZURE_TOKEN_CREDENTIALS":
		return true
	default:
		return false
	}
}
