# Design

## Context

BlindEnv is a single Go binary that already serves the vault over MCP stdio. The missing layer is host integration: every agent needs its own configuration entry, its own skill location and a way to discover a valid project. See `proposal.md` for motivation and `specs/agent-integration/spec.md`, `specs/cli/spec.md` and `specs/mcp-server/spec.md` for the behavior contract.

Constraints that shape the approach:

- The MCP channel reserves standard output; setup and doctor must keep human output separate from the server stream.
- `openVault` creates the vault and the master key on first use, and `db.Open` runs migrations. Neither is acceptable for a read-only diagnostic or for an installer that promises not to touch the user's vault.
- Host configuration formats drift: OpenCode moved between `mcp.<name>` and `mcp.servers`, and each host has its own CLI, file format and skill path.
- On macOS, a keyring read can prompt, and GUI-launched agents do not always inherit the shell `PATH`.
- `github.com/mark3labs/mcp-go` already ships a stdio client, and `Store.ListProjects` / `Store.ListEnvironments` already exist.

## Goals / Non-Goals

**Goals:**

- One `blindenv setup` that detects hosts, plans every change, applies it safely, installs the skill and verifies the launcher.
- One `blindenv doctor` that diagnoses an installation without creating, migrating or decrypting the vault.
- A single embedded skill that reaches all four hosts through their compatible directories.
- Two MCP discovery tools that let an agent start without a pinned project or environment.

**Non-Goals:**

- Release binaries, package managers, npm wrappers or plugin marketplaces.
- Project-scoped configuration files, a `.blindenv.json` repository marker or automatic project resolution from the working directory.
- Changing `blindenv run` or the vault schema.
- Supporting GUI-only hosts such as Claude Desktop or Cursor in this change, although the adapter registry is designed to add them later.

## Decisions

### 1. Adapter registry with three write modes

Each host is an adapter with a small contract: identify itself, detect installation, inspect the current entry, plan changes, apply them, verify the launcher and report skill paths. The registry is data-driven so a new host is a new adapter rather than a change to the command.

Every adapter uses the safest available write mode:

| Mode | When | Examples |
| --- | --- | --- |
| Native CLI | The host provides a configuration command and a readable `get`/`list` form | Claude Code, Codex, OpenCode, Copilot CLI |
| JSON merge | The target is a JSON file, the host has no CLI, and the file parses | Copilot CLI fallback |
| Print only | The target is TOML or JSONC, or the format cannot be inspected safely | Codex and OpenCode without their CLI |

The adapter inspects before it applies. If an existing `blindenv` entry differs from the plan, setup refuses unless `--force` is given. If inspection is not supported, the adapter degrades to print-only rather than risking a blind overwrite.

Alternatives considered:

- **Own every writer.** Rejected: it would require comment-preserving JSONC and TOML writers and would break whenever a host changes shape.
- **Print only.** Rejected: it is safe but does not satisfy "installable".
- **Always delegate.** Rejected: a host CLI may be absent even when the user edits the configuration through an IDE extension.

Host matrix for this change:

| Host id | Detection | User configuration | Skill directory |
| --- | --- | --- | --- |
| `opencode` | `opencode` on `PATH` or OpenCode config dir | `~/.config/opencode/opencode.json(c)` | `~/.agents/skills` |
| `claude` | `claude` on `PATH` or `~/.claude.json` | `~/.claude.json` | `~/.claude/skills` |
| `codex` | `codex` on `PATH` or `~/.codex` | `$CODEX_HOME/config.toml` or `~/.codex/config.toml` | `~/.agents/skills` |
| `copilot` | `copilot` on `PATH` or `~/.copilot` | `$COPILOT_HOME/mcp-config.json` or `~/.copilot/mcp-config.json` | `~/.agents/skills` |

### 2. Setup never opens the user's vault

`openVault` creates a vault and a master key when none exists, and `db.Open` migrates an older schema. Verification must not do either.

Setup verifies by spawning the exact installed launcher with `mcp` in a temporary directory, a temporary `BLINDENV_VAULT` and a random `BLINDENV_PASSPHRASE`. The passphrase provider avoids the OS keyring, and the temporary vault is removed afterwards. The verification client uses `mcp-go/client` over stdio to run `initialize` and `tools/list`, with a per-host timeout. This proves that the launcher path, the arguments and the MCP handshake work without touching user state.

Alternatives considered:

- **Verify against the real vault.** Rejected: it can prompt for a keyring, create a vault on first run, migrate an old schema and observe real metadata.
- **Use an in-process server.** Rejected: it does not validate the launcher path or the generated host entry.
- **Skip verification.** Rejected: a broken path would only be discovered when the agent starts.

### 3. Doctor is read-only down to SQLite

Doctor must not call `openVault` or `db.Open`. It stats the vault path; if the file exists, it opens SQLite with `mode=ro` and `query_only`, reads the schema version, project names and environment names, and closes the connection. It never needs the master key, never asks the keyring and never decrypts a value.

The launcher check runs `<launcher> version` with a short timeout and falls back to a file check when the process cannot start. Doctor does not perform an MCP handshake; setup owns that. The result is a diagnostic that is safe to run at any time and does not migrate a vault that the user has not opened with the current binary.

Alternatives considered:

- **Use `db.Open`.** Rejected: it migrates and writes.
- **Use `VerifyMasterKey`.** Rejected: it reads sensitive values and may prompt for the keyring.
- **Report only file paths.** Rejected: it would not detect a stale launcher or a missing project.

### 4. Read-only parsers, JSON-only writer

Configuration inspection uses stdlib `encoding/json` for Claude and Copilot, a JSONC reader such as `github.com/tailscale/hujson` for OpenCode, and a TOML reader such as `github.com/pelletier/go-toml/v2` for Codex. The parsers are read-only; they never rewrite a file.

The only file writer is a JSON merge for simple JSON targets, used when the host CLI is unavailable. It unmarshals into `map[string]json.RawMessage`, replaces only the `mcpServers.blindenv` entry, marshals with indentation and writes atomically. Key order may change, so the adapter backs up the original first. JSONC and TOML targets are never written by this path.

Alternatives considered:

- **Comment-preserving JSONC/TOML writers.** Rejected: too much surface area and formatting risk for a configuration file the host already knows how to edit.
- **Regex or line edits.** Rejected: fragile against quoting, nesting and comments.
- **A new dependency-free parser.** Rejected: reinventing TOML/JSONC is riskier than two small, pure-Go libraries.

### 5. Stable launcher path

The entry must launch a path that survives an upgrade. Setup resolves the running executable and prefers a stable install location: the directory reported by `exec.LookPath`, a package-manager shim such as `/opt/homebrew/bin` or `/usr/local/bin`, `~/.local/bin`, or `GOBIN`. It rejects paths that contain a version-specific component such as a Homebrew `Cellar` directory, a module cache or a build directory. When no stable path can be found, it writes the absolute current path and warns; doctor reports the path so the user can repair it.

The entry also sets `BLINDENV_CLIENT` to the host id, so the existing audit log can identify which agent made a call.

Alternatives considered:

- **Write `blindenv` and rely on `PATH`.** Rejected: GUI-launched agents may not inherit the shell `PATH`.
- **Write `os.Executable()`.** Rejected: Homebrew and `go install` can produce version-specific paths.
- **Copy the binary into a private directory.** Rejected: it duplicates the binary and breaks package-manager updates.

### 6. One embedded skill, two compatible directories

The canonical skill lives at `pkg/agent/skill/SKILL.md` and is embedded with `//go:embed`. It uses only the open Agent Skills frontmatter (`name`, `description`, `license`) and avoids host-specific fields.

Setup writes the same bytes to the directories used by the selected hosts:

- `~/.agents/skills/blindenv/SKILL.md` for OpenCode, Codex and Copilot CLI.
- `~/.claude/skills/blindenv/SKILL.md` for Claude Code.

The skill is identified by its frontmatter `name: blindenv`; a target with different content is treated as a conflict and is not overwritten without `--force`. Doctor compares the installed bytes with the embedded copy.

Alternatives considered:

- **Four copies, one per host.** Rejected: four documents drift and cost four reviews.
- **A plugin bundle for Claude/Codex only.** Deferred: it does not cover OpenCode or Copilot CLI and does not remove the need for an installer.
- **Fetch the skill from the network.** Rejected: setup must work offline and must not depend on a release asset.

### 7. Context is discovered, not guessed

By default, setup writes no project or environment into the host entry. The agent calls `list_projects`, then `list_environments`, then `discover_secrets`; the user can also pin a context per call. `--project` and `--environment` are opt-in shortcuts for single-project users and write `BLINDENV_PROJECT` and `BLINDENV_ENV` into the entry.

The two new tools are read-only metadata queries. They return sorted names, no values, and remain available when the master key does not match. `list_projects` needs no context; `list_environments` needs a project and returns an actionable error for an unknown one.

Alternatives considered:

- **Always bake a default project.** Rejected: it is wrong for multi-project users and hides the discovery step.
- **A repository marker read at startup.** Deferred: it assumes the host starts the server with the repository as its working directory and adds a precedence decision.
- **Project-scoped configuration files.** Deferred: four formats, repository trust dialogs and committed agent-specific files.

### 8. Idempotency, atomic writes and locking

The plan is a list of changes, each with a target path, a kind (host entry or skill), the current value and the planned value. `--dry-run` renders the plan and exits; a second run with the same options produces an empty plan and exits zero.

Apply runs under a per-user lock (`os.UserCacheDir()/blindenv/setup.lock`) created with `O_CREATE|O_EXCL`; a stale lock with a dead PID or an expired timestamp is reclaimed. Each write goes to a temporary file in the same directory, is flushed, and is renamed over the target. The first modification of an existing file creates `<file>.blindenv.bak` once, so the pre-BlindEnv state survives repeated runs. A failure stops the run and reports the target; earlier hosts that were configured successfully remain configured, which the spec permits.

Alternatives considered:

- **Roll back every host on any failure.** Rejected: it complicates the code and can undo a working configuration because an unrelated host failed.
- **No lock.** Rejected: two concurrent runs can interleave a read-modify-write.
- **Write in place.** Rejected: a crash can truncate a host configuration.

### 9. Verification and reporting

Setup reports the plan, one result per host, the skill result, the verification result and the next steps. Doctor reports one row per configured host plus the vault, skill and context sections. Errors and diagnostics go to standard error; the human report goes to standard output.

`--json` emits one document with a stable shape:

```json
{
  "version": "0.2.0",
  "vault": {"path": "...", "exists": true, "schema": 5},
  "agents": [
    {"id": "opencode", "detected": true, "config": "...", "status": "configured", "error": ""}
  ],
  "skill": {"paths": ["..."], "status": "current"},
  "verification": [{"id": "opencode", "ok": true, "tools": 8}],
  "next_steps": ["Restart your agents."]
}
```

Every field is a path, name, version, boolean, count or error. No field can carry a secret value.

### 10. Testing seams

The agent package injects the user home, config and cache directories, `LookPath`, the command runner, the clock and the MCP verifier. Tests run against a temporary home, never touch the real user configuration and never reach the network or the OS keyring.

Adapter tests use golden files and fake host CLIs (small scripts that record their arguments) to assert the exact command shape and the JSON/JSONC/TOML inspection. Setup tests cover dry-run, idempotency, conflict refusal, backups, failed writes and concurrent runs. Doctor tests use a read-only SQLite fixture and assert that the vault file's bytes and modification time do not change. A handshake benchmark uses the in-process MCP server and client to measure `initialize` plus `tools/list`; the new tools and instructions must not change the order of magnitude.

## Risks / Trade-offs

- **Host CLI flags drift between versions.** Mitigation: adapters verify the command shape in tests, prefer the host CLI only when it can also inspect, and fall back to print-only. The documentation pins the versions it was verified against.
- **Read-only parsers add two dependencies.** Mitigation: both are small, pure Go and used only for inspection; the binary remains CGO-free. If a host CLI provides a machine-readable `get`, the adapter can use it instead.
- **Doctor cannot report a master-key mismatch.** Mitigation: this is already a classified tool-time error; doctor reports the vault schema and project metadata, and the documentation states the boundary.
- **Temporary-vault verification costs an Argon2id derivation per host.** Mitigation: verification is sequential and bounded by a timeout; four hosts is still a small one-off cost.
- **Stable-path detection is a heuristic.** Mitigation: setup warns when it cannot find a stable path, and doctor reports the launcher path and version so the user can repair it.
- **Two skill copies can drift if edited by hand.** Mitigation: setup rewrites a recognized BlindEnv skill and doctor compares both copies with the embedded version.
- **`--force` can overwrite a user's custom entry.** Mitigation: it is opt-in, the conflict names the existing value, and every write is backed up first.
- **Non-interactive setup without `--yes` exits non-zero.** Mitigation: the plan is printed, `--dry-run` is available, and the error names `--yes`; this is the safe default for a command that edits user configuration.
- **Windows path and locking behavior differs.** Mitigation: path tests for `%USERPROFILE%`, no symlinks, `.exe` resolution and lock cleanup; the CI matrix already runs Windows.

## Migration Plan

This change is additive. It adds subcommands, MCP tools and a skill file; it does not change the vault schema, the MCP wire format, the existing tools or the environment variables.

- Existing manual configurations continue to work. Setup inspects them; an identical `blindenv` entry is a no-op, a different one is reported unless `--force` is given.
- Existing skill directories are untouched unless they contain a BlindEnv skill.
- Rolling back means reverting the binary. Host entries still launch `blindenv mcp`, which older binaries support, and the installed skill remains a harmless file.
- README integration examples are updated to the current host shapes, with the host versions used for verification. A focused agent-integration page documents the commands, the supported matrix and the doctor output.

## Open Questions

- The exact non-interactive flag names of the OpenCode and Copilot CLI versions in the support matrix should be verified during implementation; the print-only fallback keeps the approach valid if a flag differs.
- Whether `opencode mcp add --global` writes the v1 or v2 object shape should be confirmed; the adapter inspects with the JSONC reader rather than assuming.
- Whether every supported Codex version exposes `codex mcp get --json`; the TOML reader is the fallback.
- Whether older Copilot CLI versions read `~/.agents/skills` or only `~/.copilot/skills`; add the third path only if the support matrix requires it.
