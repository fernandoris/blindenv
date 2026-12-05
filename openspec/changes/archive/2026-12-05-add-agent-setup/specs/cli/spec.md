# Spec Delta

## MODIFIED Requirements

### Requirement: Binary subcommands

The binary SHALL provide the `mcp`, `ui`, `run`, `backup`, `version`, `setup` and `doctor` subcommands.

#### Scenario: Binary help

- **WHEN** the user runs `blindenv --help`
- **THEN** the system lists the available subcommands

#### Scenario: Unknown subcommand

- **WHEN** the user runs an unrecognized subcommand
- **THEN** the system shows an error and returns a non-zero exit code

## ADDED Requirements

### Requirement: Setup and doctor command options

The `setup` subcommand SHALL accept `--dry-run`, `--json`, `--agents`, `--project`, `--environment`, `--print`, `--force` and `--yes`. It SHALL NOT prompt when standard input is not a terminal: without `--yes` it SHALL print the plan, make no change and exit non-zero asking for confirmation. The `doctor` subcommand SHALL accept `--json` and SHALL be read-only. Both SHALL write human-readable output to standard output and diagnostics to standard error.

#### Scenario: Non-interactive run without confirmation

- **WHEN** setup runs without a terminal on standard input and without `--yes`
- **THEN** it prints the plan, changes no file and exits non-zero

#### Scenario: Confirmed non-interactive run

- **WHEN** setup runs with `--yes`
- **THEN** it applies the plan without prompting and reports the result

#### Scenario: Host selection

- **WHEN** setup runs with `--agents opencode,claude`
- **THEN** it changes configuration only for the named hosts and rejects an unknown host name before writing

#### Scenario: Pinned context

- **WHEN** setup runs with `--project` and `--environment`
- **THEN** the installed entry carries those values as the default project and environment

#### Scenario: Print only

- **WHEN** setup runs with `--print`
- **THEN** it prints the MCP entry and target paths and writes nothing

#### Scenario: JSON output

- **WHEN** setup or doctor runs with `--json`
- **THEN** it prints one JSON document on standard output and no human prose

### Requirement: Setup and doctor exit status

The `setup` subcommand SHALL exit zero when every requested host is configured or deliberately skipped, and non-zero when a requested host fails or a write fails. The `doctor` subcommand SHALL exit zero when no problem is found and non-zero otherwise.

#### Scenario: Setup success

- **WHEN** every requested host is configured or deliberately skipped
- **THEN** setup exits zero

#### Scenario: Setup failure

- **WHEN** a requested host fails or a write fails
- **THEN** setup exits non-zero and names the failing host or path

#### Scenario: Doctor healthy

- **WHEN** doctor finds no problem
- **THEN** it exits zero

#### Scenario: Doctor finds a problem

- **WHEN** doctor finds at least one problem
- **THEN** it exits non-zero
