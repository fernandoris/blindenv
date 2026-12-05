# agent-integration Specification

## Purpose
Lets a user install and keep BlindEnv wired into supported AI coding agents without editing host configuration by hand, and without exposing secret values during setup or diagnosis.

## Requirements

### Requirement: Supported agent hosts are detected

The setup command SHALL detect which supported agent hosts are installed and report each as detected or not detected with its configuration location. Supported hosts SHALL include OpenCode, Claude Code, Codex and GitHub Copilot CLI. Detection MUST NOT require an existing vault or read any secret value.

#### Scenario: Installed host reported

- **WHEN** an agent host is installed on the machine
- **THEN** setup reports it as detected and reports its configuration location

#### Scenario: Absent host reported

- **WHEN** an agent host is not installed
- **THEN** setup reports it as not detected and makes no change for it

#### Scenario: Detection before first vault

- **WHEN** the vault does not exist yet
- **THEN** setup still detects hosts and reports the vault as missing

#### Scenario: Detection without values

- **WHEN** setup detects hosts
- **THEN** it reads no secret value and its output contains no secret value

### Requirement: Setup plans before applying changes

The setup command SHALL compute a plan naming every host configuration and skill file it will create or modify, and SHALL make no change while producing that plan. `--dry-run` SHALL print the plan and exit successfully without writing.

#### Scenario: Dry run writes nothing

- **WHEN** the user runs setup with `--dry-run`
- **THEN** setup prints the planned paths and changes and leaves every file byte-identical

#### Scenario: Plan names every target

- **WHEN** setup plans changes for several hosts
- **THEN** the plan names each host configuration and each skill path it intends to write

#### Scenario: Plan distinguishes a no-op

- **WHEN** setup is already installed with the same options
- **THEN** the plan reports that no change is needed

### Requirement: Setup installs an MCP server entry per host

The setup command SHALL install a `blindenv` MCP server entry that launches the running binary with the `mcp` subcommand. It SHALL use the host's native configuration command when available, SHALL merge JSON only for a valid JSON configuration when the host has no CLI, and SHALL print the exact entry for manual installation otherwise. The launcher SHALL be an absolute path that does not contain a version-specific directory.

#### Scenario: Entry installed through the host CLI

- **WHEN** the host provides a configuration command
- **THEN** setup uses it and the host configuration contains a blindenv entry that launches the mcp subcommand

#### Scenario: JSON merge preserves unrelated settings

- **WHEN** setup merges into a valid JSON host configuration that contains other servers and unknown keys
- **THEN** those entries remain unchanged

#### Scenario: Manual entry when writing is unsafe

- **WHEN** the host configuration is TOML or JSONC and no host CLI is available
- **THEN** setup prints the exact entry and target path and does not rewrite the file

#### Scenario: Launcher survives an upgrade

- **WHEN** setup writes the launcher path
- **THEN** the path is absolute and does not contain a version-specific directory

### Requirement: Setup refuses conflicting entries

The setup command SHALL NOT replace an existing `blindenv` host entry or skill whose command, arguments or content differs from the planned one unless the user passes `--force`. It SHALL report the conflict, the existing value and the path to resolve it.

#### Scenario: Conflicting server entry

- **WHEN** the host already defines a blindenv server with a different command or arguments
- **THEN** setup reports the conflict and leaves the entry unchanged

#### Scenario: Force replaces the entry

- **WHEN** the user passes `--force`
- **THEN** setup writes the planned entry

#### Scenario: Unknown skill file

- **WHEN** the skill target exists but is not a BlindEnv skill
- **THEN** setup reports the conflict and leaves the file unchanged

### Requirement: Setup installs the shared skill

The setup command SHALL install one canonical BlindEnv skill document into the skill directories used by the selected hosts: `~/.agents/skills/blindenv/SKILL.md` for OpenCode, Codex and Copilot CLI, and `~/.claude/skills/blindenv/SKILL.md` for Claude Code. Paths SHALL resolve under the user profile on every platform. When every host is selected, both copies SHALL be byte-identical.

#### Scenario: Default installation covers compatible hosts

- **WHEN** setup selects every detected host
- **THEN** both canonical paths contain the same SKILL.md content

#### Scenario: Host subset limits skill targets

- **WHEN** setup selects only Codex
- **THEN** it writes the agents-compatible skill path and does not write the Claude path

#### Scenario: Previous BlindEnv skill updated

- **WHEN** a previous BlindEnv skill exists at a selected path
- **THEN** setup replaces its content with the embedded version

#### Scenario: Current skill unchanged

- **WHEN** the selected skill already matches the embedded version
- **THEN** setup does not rewrite it

### Requirement: Setup verifies configured servers

After applying changes, the setup command SHALL verify each configured host by starting its BlindEnv server and completing initialization and tool discovery without calling a secret-consuming tool. It SHALL report success or failure per host and, on failure, name the host, the failure and the diagnostic command. A failure for one host MUST NOT undo another host's successful configuration.

#### Scenario: Successful verification

- **WHEN** the configured server starts and lists its tools
- **THEN** setup reports the host as verified and reports the number of tools discovered

#### Scenario: Failed verification

- **WHEN** a server fails to start or list tools
- **THEN** setup reports that host as failed and points to `blindenv doctor`

#### Scenario: Verification reads no values

- **WHEN** setup verifies a server
- **THEN** it calls no secret-consuming tool and its output contains no secret value

#### Scenario: One host fails

- **WHEN** verification fails for one host and succeeds for another
- **THEN** the successful host remains configured and the failure is reported

### Requirement: Setup is idempotent and crash-safe

Re-running setup with the same options SHALL make no change and exit successfully. Every write SHALL be atomic, a modified file SHALL be backed up before its first change, and a failed write MUST leave the original content intact. Concurrent setup runs MUST NOT produce a corrupted configuration.

#### Scenario: Second run is a no-op

- **WHEN** setup runs twice with the same options
- **THEN** the second run changes no file and exits successfully

#### Scenario: Backup before change

- **WHEN** setup modifies an existing host configuration
- **THEN** a backup of the original is written next to it before the change

#### Scenario: Failed write preserves the original

- **WHEN** a write fails
- **THEN** the original file remains unchanged and setup reports the failure

#### Scenario: Concurrent runs do not corrupt

- **WHEN** two setup processes run at the same time
- **THEN** the configuration remains valid and each run reports success or a busy condition

### Requirement: Doctor reports installation health

The doctor command SHALL report, for each configured host, the launcher path and version, whether the configuration parses and contains a BlindEnv entry, whether the skill matches the embedded version, the vault path and schema version, and whether the pinned project and environment exist. It SHALL exit successfully when no problem is found and non-zero otherwise.

#### Scenario: Healthy installation

- **WHEN** every configured host, the skill and the vault are consistent
- **THEN** doctor reports no problem and exits successfully

#### Scenario: Stale launcher detected

- **WHEN** a host configuration points at a binary that does not exist or reports no version
- **THEN** doctor reports the host and the stale path

#### Scenario: Missing or stale skill detected

- **WHEN** a canonical skill path is missing or differs from the embedded version
- **THEN** doctor reports the path and the mismatch

#### Scenario: Missing vault reported

- **WHEN** the vault does not exist
- **THEN** doctor reports the missing vault path and points to `blindenv ui`

#### Scenario: Missing project or environment

- **WHEN** the pinned project or environment does not exist in the vault
- **THEN** doctor reports it as a problem

#### Scenario: Healthy report is read-only

- **WHEN** doctor runs
- **THEN** it modifies no file

### Requirement: Setup and doctor never expose secret values

The setup and doctor commands MUST NOT resolve a secret value, and their human and JSON output MUST NOT contain a secret value. Any vault check SHALL use path, schema and metadata only.

#### Scenario: JSON output carries no values

- **WHEN** setup or doctor prints JSON
- **THEN** every field is a path, name, version, boolean, count or error, and no secret value appears

#### Scenario: Sensitive vault stays opaque

- **WHEN** the vault contains a sensitive value
- **THEN** neither command prints or stores that value

### Requirement: Skill describes the discovery workflow

The installed skill SHALL instruct the agent to list projects, list environments for the chosen project, discover keys, read the execution context, and only then use a secret-consuming tool. It SHALL state that the secret-consuming tools require an explicit environment.

#### Scenario: Project discovery comes first

- **WHEN** the skill is loaded
- **THEN** it describes `list_projects` before `discover_secrets` and `get_context`

#### Scenario: Environment requirement stated

- **WHEN** the skill is loaded
- **THEN** it states that secret-consuming tools require an environment

#### Scenario: Discovery tools never return values

- **WHEN** the skill describes discovery
- **THEN** it states that listing and discovery return names and metadata only

### Requirement: Skill states the safety rules

The installed skill MUST instruct the agent not to print, echo, encode, transform or write a secret value; not to ask the user to paste a secret; not to use `blindenv run` because it bypasses the per-project `allow_execute` gate; and to treat redaction as leakage prevention rather than a security sandbox.

#### Scenario: Run bypass called out

- **WHEN** the skill is loaded
- **THEN** it tells the agent not to use the blindenv run subcommand and explains that MCP tools enforce the project gate

#### Scenario: Value handling called out

- **WHEN** the skill is loaded
- **THEN** it tells the agent not to print, echo, encode, transform or persist a secret value

#### Scenario: Redaction caveat stated

- **WHEN** the skill is loaded
- **THEN** it states that redaction prevents accidental leakage and is not a security sandbox

### Requirement: Setup completes without a vault

The setup command SHALL install and verify the MCP server and skill even when the vault does not exist or has no projects, and SHALL report `blindenv ui` as the next step instead of failing.

#### Scenario: No vault

- **WHEN** setup runs before the first vault exists
- **THEN** it installs the server and skill, reports the missing vault and exits successfully

#### Scenario: No projects

- **WHEN** the vault exists but contains no projects
- **THEN** setup reports that a project must be created in the dashboard and exits successfully
