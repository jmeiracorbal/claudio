<h1 align="center">
  <img src="assets/gallo-claudio.svg" alt="Gallo Claudio, mascota de claudio" width="100" align="absmiddle">
  claudio
</h1>

[![Release](https://img.shields.io/github/v/release/jmeiracorbal/claudio)](https://github.com/jmeiracorbal/claudio/releases/latest)
[![Go](https://img.shields.io/badge/go-1.26+-00ADD8?logo=go&logoColor=white)](https://go.dev)
[![License](https://img.shields.io/github/license/jmeiracorbal/claudio)](LICENSE)
[![macOS](https://img.shields.io/badge/macOS-arm64%20%7C%20amd64-000000?logo=apple)](https://github.com/jmeiracorbal/claudio/releases/latest)
[![Linux](https://img.shields.io/badge/Linux-arm64%20%7C%20amd64-FCC624?logo=linux&logoColor=black)](https://github.com/jmeiracorbal/claudio/releases/latest)

Multiple Claude Code accounts on the same machine.

```bash
claudio create work
claudio login work
claudio work
```

## Install

```bash
curl -sSfL https://raw.githubusercontent.com/jmeiracorbal/claudio/main/install.sh | sh
```

Build from source:

```bash
git clone https://github.com/jmeiracorbal/claudio
cd claudio
go build -o claudio .
sudo mv claudio /usr/local/bin/
```

Requires Go 1.26+ when building from source, and [Claude Code](https://claude.ai/code) in PATH.

## Quick start

```bash
claudio create personal
claudio create work

claudio login personal
claudio login work

claudio personal
claudio work
```

## Commands

| Command | Description |
|---|---|
| `claudio create <name>` | Create a new profile |
| `claudio copy --to-profile=<name> --from-local [--with-history]` | Create a profile from your local installation's configuration (`~/.claude`) |
| `claudio copy --to-profile=<name> --from=<profile> [--with-history]` | Create a profile from another profile's configuration |
| `claudio restore` | Copy the origin account back to the local installation (`~/.claude`) |
| `claudio login <name>` | Open Claude with the given profile to authenticate |
| `claudio <name> [-- args...]` | Launch Claude with that profile |
| `claudio exec <name> -- <command> [args...]` | Run any command with `CLAUDE_CONFIG_DIR` set to that profile |
| `claudio switch` | Interactive profile selector |
| `claudio list` | List all profiles |
| `claudio current` | Show which profile applies to the current directory |
| `claudio status [name] [--json] [--watch[=s]]` | Show plan usage limits for every profile, or one in detail |
| `claudio pin <name>` | Pin a profile to the current directory |
| `claudio pin unpin` | Remove the pin |
| `claudio rename <old> <new>` | Change a profile's display name without moving its data |
| `claudio remove <name>` | Delete a profile and its managed storage |
| `claudio model <name>` | Show the default model for a profile |
| `claudio model <name> <model>` | Set the default model for a profile |
| `claudio model <name> --unset` | Remove the default model |
| `claudio doctor` | Check the setup |
| `claudio manage` | Open the interactive Task Hub |

## Interactive manager

Run `claudio manage` to open the full-screen Task Hub. It includes:

- **Launch Claude:** choose a profile and start a Claude session.
- **Profile Library:** create profiles, log in, rename, launch, and remove profiles.
- **Project Routing:** see the profile resolved for the current directory, pin or unpin a project, and add or remove path rules.
- **Check setup:** inspect Claude availability, configuration, profile directories, and the active route.

Use the arrow keys and Enter to navigate. Press `?` for the key guide. Existing commands such as `claudio create`, `claudio switch`, and `claudio <profile>` remain available.

For a static illustrative frame (with sample profile names and paths):

```bash
claudio manage --frame --screen home --cols 100 --rows 30
```

## Copying an existing configuration

If you already use Claude Code in `~/.claude`, copy it into a profile:

```bash
claudio copy --to-profile=personal --from-local
```

This copies the configuration of `~/.claude` and `~/.claude.json` (settings, `CLAUDE.md`, plugins, skills, hooks and MCP servers) into the new profile's configuration directory and marks the profile as the **origin account**. History, conversations and sessions are personal data of an account, so they are copied only if you ask for them, typically when the profile will use the same account:

```bash
claudio copy --to-profile=personal --from-local --with-history
```

The account identity is never copied; Claude fills it in when you log in. What counts as configuration, history or disposable cache is defined in [`claude.toml`](claude.toml) (`[copy]`). Paths that pointed into `~/.claude`, such as hook commands and plugin locations, are rewritten to the profile. From then on the profile is independent: nothing is shared or synced with `~/.claude`, which is left untouched and keeps working with plain `claude`.

To start a profile from another profile's configuration:

```bash
claudio copy --to-profile=work-2 --from=work
```

Login tokens are stored in the system keychain per config directory and are never copied, so log in once in the new profile (`claudio login <name>`).

To copy the origin account back to the local installation:

```bash
claudio restore
```

Existing `~/.claude` and `~/.claude.json` are backed up as `<name>.bak.<timestamp>` before being replaced. To restore a specific profile instead of the origin account:

```bash
claudio restore --from-profile=personal
```

## Usage limits

`claudio status` shows each account's plan usage: the 5-hour session and weekly windows, and when they reset.

```bash
claudio status              # every profile
claudio status personal     # one profile in detail: email, plan, model, token, extra usage
claudio status --watch      # refresh every 60s (--watch=30 for another interval)
claudio status --json       # for scripts
```

```
  NAME        PLAN    STATE        5H               RESETS      7D               RESETS
  ----        ----    -----        --               ------      --               ------
  personal    pro     ok             9% ░░░░░░░░░░  18:10        20% ██░░░░░░░░  Sat 20:00
  work        team    ok             7% ░░░░░░░░░░  17:40        11% █░░░░░░░░░  Sun 09:00
```

Usage is read from Anthropic's OAuth usage endpoint with the token Claude Code stored for each profile (macOS Keychain, or `.credentials.json` on Linux; Claudio does not switch between stores); it does not consume tokens. claudio never refreshes a token: when one has expired the state is `expired`, and launching the profile once refreshes it. `none` means the profile has never logged in.

## Default model per profile

Assign a default Claude model to any profile so it launches with that model automatically:

```bash
claudio model personal claude-sonnet-4-6
claudio model work claude-opus-4-5

claudio model personal          # show current default
claudio model personal --unset  # remove the default
```

The command reads and writes the `model` field in the profile's native Claude Code `settings.json`, the same setting used by `/model`. All launch paths leave model selection to Claude Code. Project and managed settings and explicit session arguments such as `--model` retain Claude Code's native precedence. The value shown by `claudio model` and `claudio status <name>` is the user-scope default, not the effective model for a particular session. Existing Claudio defaults migrate automatically unless the native setting conflicts; in that case reconcile the two values before upgrading.

## Profiles

Each profile is a fully independent Claude Code config directory under `~/.claudio/profiles/`, with its own account, history, settings, plugins, skills, hooks and MCP servers. `claudio create` leaves it empty and Claude builds its layout on first launch, exactly as it does for `~/.claude`, so profiles always match the Claude Code version you run.

Anything you install from a profile session stays in that profile, because Claude runs with `CLAUDE_CONFIG_DIR` pointing at it:

```bash
claudio work                               # then /plugin, /mcp, /config inside the session
claudio work plugin install drawio@drawio  # Claude CLI subcommands work too
claudio work mcp add <name> -- <command>
```

Third-party installers reach a profile only if they honor `CLAUDE_CONFIG_DIR`. `claudio exec` runs any command with it set to a profile, without launching Claude, so you never have to set the variable yourself:

```bash
claudio exec work -- npx skills add <owner/repo> -g
claudio exec work -- mnemo setup refresh --agent=claudecode
```

All profile launches, including `exec`, replace any inherited `CLAUDE_CONFIG_DIR` and remove inherited Anthropic, Claude OAuth, model/provider routing and known cloud credential-selector variables (for example `ANTHROPIC_API_KEY`, `ANTHROPIC_AUTH_TOKEN`, `ANTHROPIC_BASE_URL` and `AWS_PROFILE`). Configure Claude authentication and provider selection in the profile's native Claude Code settings or login flow, not in the launching shell. Claudio does not modify those authentication or provider settings. `claudio doctor` reports excluded variable names without their values.

Other environment variables, including ordinary development tools and proxy settings, remain available. This is not a security sandbox: provider SDKs can still use shared credential stores, and Claude Code continues to apply project and managed settings.

Installers that ignore `CLAUDE_CONFIG_DIR` keep writing to `~/.claude` or `~/.claude.json`, even through `claudio exec`. Some honor it only in part: `mnemo setup` puts its skill and `CLAUDE.md` block in the profile but its MCP server in `~/.claude.json`, and `codegraph install` writes only to `~/.claude.json`. Check the profile afterwards with `claudio work mcp list` and register any missing MCP server with `claudio work mcp add`:

```bash
claudio work mcp add -s user codegraph -- codegraph serve --mcp
```

### Skills

Global skills installed with [`npx skills`](https://skills.sh) work per profile. The `skills` CLI stores each skill once in `~/.agents/skills/` and symlinks it into `$CLAUDE_CONFIG_DIR/skills/`, so each profile gets its own link to the same skill:

```bash
claudio exec work -- npx skills add <owner/repo> -g
claudio exec personal -- npx skills add <owner/repo> -g
```

Project skills (without `-g`) go into the project's `.claude/skills/` and are shared by every profile that opens the project.

### Agent skill

claudio ships a skill, `claudio-profiles`, that tells Claude how to install into profiles: when you ask it to add an MCP server, a skill, a plugin or run a tool's installer, it picks the target profile and uses `claudio exec` or `claudio <profile> mcp|plugin` instead of writing to `~/.claude` or copying files by hand. Install it in each profile where you want it:

```bash
claudio exec work -- npx skills add jmeiracorbal/claudio -g
```

## Multiple terminals

Each `claudio <name>` call is independent. There is no global state that one terminal can change for another.

```
Terminal A: claudio work      # work account
Terminal B: claudio personal  # personal account
```

## Project pinning

```bash
cd ~/projects/client-x
claudio pin client-x
```

Creates a local project pin in `.claudio-account`. Renaming a profile preserves its data, login and existing project pins. Add the file to `.gitignore` to avoid sharing a machine-specific pin.

Use `claudio manage` to configure directory rules by profile name.

When running `claudio` with no profile name, the resolution order is:

1. Nearest project pin (up to the Git root).
2. First matching directory rule.
3. Interactive profile selection if neither applies.

An invalid pin is an error. Replace it with `claudio pin <name>` or remove it with `claudio pin unpin`.

Existing profiles are upgraded automatically when first accessed. No migration command or manual identifier management is required. If a copy is interrupted, repeat the same command to resume it. An unfinished operation can be cancelled with `claudio remove <name>`.

## Settings and local `.claude` directories

claudio sets `CLAUDE_CONFIG_DIR` to the profile directory before launching Claude. Claude also loads `.claude/CLAUDE.md` and `.claude/rules/` from every directory above the working directory as project instructions, and your home directory is one of them, so the local installation's `~/.claude/CLAUDE.md` would leak into every profile. claudio prevents it by passing `--settings` with `claudeMdExcludes` on every launch; the patterns live in [`claude.toml`](claude.toml) (`[launch]`). A `--settings` you pass yourself takes precedence.

Project-level `.claude` directories work as normal. Claude Code merges project settings on top of global settings and runs project hooks alongside global hooks. If a project's `.claude` has its own `settings.json` or `hooks/`, those will override or extend the profile's config, which is standard Claude Code behavior. `claudio doctor` flags any local `.claude` directories where this could be unexpected.

## Troubleshooting

### After `claudio copy`, Claude asks me to log in again

This is expected. Claude Code stores login tokens in the system keychain, keyed by config directory, and they are not copied. Your configuration (and history, with `--with-history`) is copied; only the login needs to be done once:

```bash
claudio login personal
```

### `claudio copy` fails with "profile already exists"

`claudio copy` always creates a new profile. Pick another name, or remove the existing profile first:

```bash
claudio remove <name>
claudio copy --to-profile=<name> --from-local
```

### `claudio remove` reports a matching Keychain item on macOS

Claudio refuses to delete an entry using only its truncated service hash, and retains the profile until the matching item is absent. Verify that Claude Code is using the intended account before signing out of that profile. On Linux, the managed credentials file is removed with the profile directory.

## License

[MIT](LICENSE)
