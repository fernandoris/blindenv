# Proposal

## Why

BlindEnv already exposes its tools over MCP, but installing it still means hand-editing a different configuration file for every agent, copying a skill that does not exist yet, and guessing which project and environment to use. That friction is the main barrier to adoption and the main source of stale, inconsistent or silently broken setups.

## What Changes

- Add `blindenv setup`, a user-level installer that detects installed agents (OpenCode, Claude Code, Codex, Copilot CLI), plans every change before writing, installs the MCP server entry, installs the BlindEnv skill, and verifies each server before reporting success.
  - Prefer each host's native CLI when it is available, fall back to a safe JSON merge when it is not, and print the exact snippet and path when the host cannot be written safely.
  - Be idempotent, write atomically, back up before modifying an existing file, and refuse to overwrite a conflicting `blindenv` entry without `--force`.
  - Support `--dry-run`, `--json`, `--agents`, `--project`, `--environment`, `--print` and a non-interactive mode.
  - Never resolve a secret value and never print or persist one. Vault checks use only the path, schema and metadata.
- Add `blindenv doctor`, a read-only diagnostic that reports which binary each agent will launch, its version, whether the agent configuration parses, whether the skill is installed and current, whether the vault opens and which schema it uses, and whether the pinned project and environment exist.
- Embed one canonical `SKILL.md` in the binary and install it into the agent-compatible skill directories, so the same instructions reach OpenCode, Codex, Copilot CLI and Claude Code without four copies of the content.
- Add the MCP tools `list_projects` and `list_environments` so an agent can discover a valid project and environment before calling `discover_secrets`, without requiring a pinned context or a vault-side project name in the chat.
- Extend the server guidance to describe the project-discovery step before key discovery.
- Document per-host setup in the README and a focused agent-integration page, including the host versions the instructions were verified against.

Out of scope for this change:

- Release automation, GitHub Releases, Homebrew, Scoop/winget, an npm wrapper or a plugin marketplace.
- Project-scoped MCP configuration files (`.mcp.json`, `.codex/config.toml`, project `opencode.jsonc`).
- A `.blindenv.json` repository marker and its resolution precedence.
- Changing the `run` subcommand policy with respect to `allow_execute`.

## Capabilities

### New Capabilities

- `agent-integration`: installation and health-check behavior for agent hosts, including host detection, configuration planning and writing, skill installation, idempotency, dry-run, verification and the guarantee that setup and doctor never read secret values.

### Modified Capabilities

- `cli`: the binary gains the `setup` and `doctor` subcommands, with non-interactive, dry-run and JSON output and strict standard-output rules.
- `mcp-server`: the server gains the `list_projects` and `list_environments` tools and advertises project discovery in its guidance.

## Impact

- New package for host adapters and skill embedding, likely `pkg/agent` or `internal/agent`, with a registry of adapters and injectable filesystem, look-path and command-runner dependencies for testing.
- `cmd/blindenv`: new `setup` and `doctor` commands, flags, exit codes and usage text.
- `pkg/mcp/tools.go` and `pkg/mcp/server.go`: two new tools and updated instructions.
- `README.md` and new per-host documentation; all artifacts in English.
- No vault schema change, no MCP wire-format break, no change to secret storage, redaction or audit semantics.
- Tests: adapter tests against a temporary home directory and fake runner, golden configuration merges, idempotency and conflict tests, a doctor read-only test, cross-platform path tests and an MCP handshake benchmark.
