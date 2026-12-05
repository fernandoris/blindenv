# Agent setup and diagnosis

`blindenv setup` installs the MCP server and the shared BlindEnv skill in the
supported agents on this machine. `blindenv doctor` checks an existing
installation. Neither command opens the vault to read a secret value.

## Supported hosts

| Host id | MCP configuration | Skill directory | Native command |
| --- | --- | --- | --- |
| `opencode` | `~/.config/opencode/opencode.json(c)` | `~/.agents/skills` | `opencode mcp add` |
| `claude` | `~/.claude.json` | `~/.claude/skills` | `claude mcp add` |
| `codex` | `$CODEX_HOME/config.toml` or `~/.codex/config.toml` | `~/.agents/skills` | `codex mcp add` |
| `copilot` | `$COPILOT_HOME/mcp-config.json` or `~/.copilot/mcp-config.json` | `~/.agents/skills` | `copilot mcp add` |

Windows uses the same layout under the user profile, with `blindenv.exe` as the
launcher.

## Setup

```sh
blindenv setup --dry-run
blindenv setup
blindenv setup --agents opencode,claude --yes
blindenv setup --project my-api --environment staging
blindenv setup --print
```

Useful options:

| Option | Behavior |
| --- | --- |
| `--dry-run` | Print the plan and exit without writing. |
| `--print` | Print the MCP entry and target paths without writing. |
| `--agents a,b` | Limit the run to the named hosts; an unknown name fails before writing. |
| `--project`, `--environment` | Pin a default context in the installed entries. |
| `--force` | Replace an existing `blindenv` entry or skill that differs. |
| `--yes` | Apply without prompting. Required when standard input is not a terminal. |
| `--json` | Print one JSON report on standard output. |

Without `--project` and `--environment`, the agent discovers the context with
`list_projects` and `list_environments`. Setup writes `BLINDENV_CLIENT` for the
host so the audit log identifies it.

### What setup does

- Detects each host from `PATH` and from its configuration directory.
- Prefers the host's native configuration command.
- Merges a JSON configuration only when that is safe; prints the exact entry for
  TOML and JSONC files without a host CLI.
- Installs the shared skill in `~/.agents/skills/blindenv/SKILL.md` and/or
  `~/.claude/skills/blindenv/SKILL.md`.
- Writes atomically, creates one backup per modified file and refuses a
  conflicting entry without `--force`.
- Verifies the launcher with a temporary vault and a random passphrase. Your
  vault values and keyring are not accessed.
- Completes even when the vault does not exist, and points you to `blindenv ui`.

### What setup never does

- It does not resolve or decrypt a secret value.
- It does not create or migrate the vault.
- It does not print a secret value.
- It does not rewrite a TOML or JSONC file without a host CLI.

## Doctor

```sh
blindenv doctor
blindenv doctor --json
```

Doctor reports:

- The launcher path and version each configured host will use.
- Whether each configuration parses and contains a `blindenv` entry.
- Whether the skill matches the embedded version.
- The vault path and schema version.
- Whether a pinned project and environment exist.
- Any problem with the installation.

A healthy installation exits zero. Any problem exits non-zero. Doctor opens the
vault in SQLite read-only mode, so it does not migrate the vault and does not
need the master key. It does not report a master-key mismatch; that remains a
classified error from the secret-consuming tools.

## Upgrading an existing installation

`setup` and `doctor` are safe to run after every binary upgrade. `setup` is
idempotent: when the launcher, context and skill are already current it writes
nothing.

```sh
# update the binary with the same method you used to install it
blindenv version
blindenv doctor
blindenv setup --yes
```

What to expect:

| Situation | Behavior | Action |
| --- | --- | --- |
| The launcher path is unchanged | The existing entry keeps working; `setup` reports no changes | None |
| The launcher path changed | `doctor` reports the stale launcher; `setup` treats the entry as different | `blindenv setup --force --yes` |
| A manual entry uses `"command": "blindenv"` | `setup` compares it with the planned absolute path and refuses without `--force` | `blindenv setup --force --yes` once |
| The embedded skill changed | `setup` updates a recognized BlindEnv skill; `doctor` reports `stale` otherwise | `blindenv setup --yes` |
| An older vault schema | The next normal open migrates it with a pre-migration snapshot; `setup` and `doctor` do not migrate | None |

This change does not add a self-update command or a release pipeline. The binary
is still updated with `go install`, `make install`, or the package manager once
one is available. `setup` only refreshes the agent integration.

For a manual entry that uses the old relative `blindenv` command, the one-time
`--force` replaces it with the absolute stable launcher and keeps a
`.blindenv.bak` backup of the host configuration.

## Troubleshooting

| Symptom | Check |
| --- | --- |
| Agent cannot find the server | `blindenv doctor` and restart the agent. The entry must use an absolute launcher path. |
| The agent runs an old build | `blindenv version` and `blindenv doctor`; reinstall or repair the launcher path. |
| Skill not available | `blindenv setup` again; check the skill directory for the host in the table above. |
| OpenCode config not updated | Use `opencode mcp add --global` or `blindenv setup --print` and add the entry manually. |
| Codex config not updated | Use `codex mcp add` or `blindenv setup --print` and add the TOML block manually. |
| `blindenv setup` says another run is active | Wait for the other run, or remove a stale lock after ten minutes (`blindenv doctor` reports the path). |
| Setup refuses an entry | Inspect the existing entry, then re-run with `--force` if replacing it is intended. |
| macOS asks for keychain access | The first unlock may prompt. `blindenv doctor` does not need the keyring; MCP tools do. |

## Verified versions

The manual snippets are checked against the host versions below. A host marked
untested has not been verified in this environment; use `--dry-run` and
`--print` first, and record the version after a successful run.

| Host | Verified version | Notes |
| --- | --- | --- |
| OpenCode | `v2.4.3` | `setup` and `doctor` verified in an isolated temporary home: `opencode mcp add --global` wrote the entry and verification discovered 8 tools. |
| Claude Code | untested | Not installed on the development machine. `--scope user` writes to `~/.claude.json`. |
| Codex | untested | Not installed on the development machine. `CODEX_HOME` is honored. |
| GitHub Copilot CLI | `1.0.71` | `setup` and `doctor` verified in an isolated temporary home: `copilot mcp add` wrote the entry and verification discovered 8 tools. |
