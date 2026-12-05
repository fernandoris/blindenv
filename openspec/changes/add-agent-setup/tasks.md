# Tasks

## 1. Agent package and embedded skill

- [x] 1.1 Create `pkg/agent` with an injected `Paths` value for the user home, host config root and cache root; verify table-driven tests resolve Darwin, Linux and Windows paths without reading the real home.
- [x] 1.2 Write `pkg/agent/skill/SKILL.md` with open Agent Skills frontmatter (`name: blindenv`, description, license) and sections for when to use BlindEnv, project and key discovery, secret use, and safety; verify a test parses the frontmatter and asserts the required statements, including project discovery, the environment requirement, no print/echo/encode/transform, no asking the user to paste a secret, the `blindenv run` warning and the redaction caveat.
- [x] 1.3 Embed the skill with `//go:embed` and expose its bytes and content hash; verify a test compares the embedded bytes with a direct file read and detects a modified copy.
- [x] 1.4 Implement skill install, compare and conflict detection for the selected host groups; verify tests cover the default two paths, a Codex-only subset, byte-identical copies, an unrelated file at the target and an idempotent second install.

## 2. Host adapters

- [x] 2.1 Define the adapter contract and registry with the `opencode`, `claude`, `codex` and `copilot` identifiers; verify a test asserts four unique adapters and a stable lookup by id.
- [x] 2.2 Implement host detection from `PATH` and from the host config directory; verify tests cover CLI present, config present without CLI, neither present and a missing vault.
- [x] 2.3 Implement read-only inspection of JSON, JSONC and TOML host configurations, adding the JSONC and TOML readers to `go.mod`; verify `go mod tidy` leaves the build clean and table-driven tests read a `blindenv` entry from each format and reject malformed files with an actionable error.
- [x] 2.4 Implement the native CLI command builders for the four hosts, including `--scope user` or `--global` and optional context variables; verify a fake runner captures the exact argument vector for each host.
- [x] 2.5 Implement plan and conflict handling from the inspected entry; verify tests cover a matching entry, a different entry without `--force`, a different entry with `--force` and an uninspectable entry that degrades to print-only.
- [x] 2.6 Implement the JSON merge fallback for a simple JSON target; verify tests preserve unrelated keys, create a backup once, write atomically and leave the original file intact when the write fails.
- [x] 2.7 Implement the print-only fallback for TOML and JSONC targets and for hosts without a usable CLI; verify the test asserts the exact snippet and target path and that the file is byte-identical afterwards.
- [x] 2.8 Implement stable launcher resolution; verify tests prefer a stable bin directory, reject a Homebrew `Cellar` path and a module-cache path, and warn when only the current executable path is available.

## 3. Setup command

- [x] 3.1 Add the `setup` subcommand, flags and usage text; verify `blindenv setup --help` lists the flags and an unknown `--agents` value exits non-zero before writing.
- [x] 3.2 Wire the planner and applier for the selected hosts and the skill; verify `--dry-run` leaves every file byte-identical, `--agents codex` touches only Codex, `--project`/`--environment` appear in the entry and `--print` writes nothing.
- [x] 3.3 Implement non-interactive behavior; verify a run without a terminal and without `--yes` prints the plan, changes nothing and exits non-zero, while `--yes` applies it.
- [x] 3.4 Implement server verification with a temporary vault and a random passphrase through the MCP stdio client; verify tests cover a successful handshake and tool count, a failed launcher, a timeout and that the user vault path is never opened.
- [x] 3.5 Implement the per-user lock, atomic writes and one-time backups; verify a second run is a no-op, a simulated write failure preserves the original and two concurrent runs leave a valid configuration with one reporting busy.
- [x] 3.6 Implement the `--json` report with the documented shape; verify the test parses one JSON document, asserts every field is a path, name, version, boolean, count or error, and asserts that no seeded sentinel value appears.
- [x] 3.7 Document setup in `README.md` and a focused `docs/agents/` page with the supported matrix; verify every documented command runs against a temporary home in the documentation test.

## 4. Doctor command

- [x] 4.1 Implement read-only vault status by opening SQLite with `mode=ro` and `query_only`, reading the schema version, projects and environments; verify a test asserts the vault bytes and modification time are unchanged and a missing vault is reported without creation.
- [x] 4.2 Implement launcher, skill and host-configuration checks; verify tests cover a healthy install, a stale launcher path, a stale skill, an unparseable configuration and a missing project or environment.
- [x] 4.3 Add the `doctor` subcommand, `--json`, exit codes and human report; verify a healthy fixture exits zero, a broken fixture exits non-zero and `--json` prints one document.
- [x] 4.4 Document doctor and the troubleshooting flow; verify the documented commands run against the healthy and broken fixtures.

## 5. MCP discovery tools

- [x] 5.1 Add `list_projects` and implement its handler without requiring a project or environment; verify tests cover sorted names, an empty vault, a key mismatch and the absence of any value.
- [x] 5.2 Add `list_environments` and implement its handler for an existing project; verify tests cover sorted names, an unknown project error, a key mismatch and the absence of any value.
- [x] 5.3 Update the server instructions to advertise `list_projects` and `list_environments` before `discover_secrets`; verify a test asserts both tool names appear before the discovery tool and that the environment requirement is stated.
- [x] 5.4 Add an in-process `initialize` plus `tools/list` benchmark and assert the eight tools are exposed; verify `go test -bench . ./pkg/mcp` reports the handshake benchmark.
- [x] 5.5 Update the README tool list and CLI reference to the current set; verify a test compares the documented tool names with `tools/list`.

## 6. Integration and compatibility

- [x] 6.1 Add an end-to-end test with a temporary home and fake host CLIs that runs the real `setup`, asserts the four host entries and both skill copies, runs `doctor` healthy and runs `setup` again as a no-op.
- [x] 6.2 Add a sentinel-vault test that seeds a known value and asserts it never appears in `setup`, `doctor` or their JSON output.
- [ ] 6.3 Run the new tests on the CI matrix for Linux, macOS and Windows and fix path, permission or locking differences; verify `make check` passes on all three.
- [x] 6.4 Run `setup` and `doctor` manually against the installed OpenCode, Claude Code, Codex and Copilot CLI versions available on the development machine, and record each verified version in the support matrix; where a host is unavailable, record it as untested rather than claiming support.
- [x] 6.5 Run `openspec validate add-agent-setup --strict` and the full test suite; verify both pass before requesting review.

## Workflow follow-up

- Archive the change after the project's review requirements are satisfied.
- Verify the archived specs and the updated README links after archiving.
