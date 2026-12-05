# Spec Delta

## ADDED Requirements

### Requirement: Tool list_projects

The Tool SHALL return the NAMES of all projects in the vault, sorted, without returning any secret value. It SHALL require no project or environment and SHALL remain available when the master key does not match the vault.

#### Scenario: Names without values

- **WHEN** the model invokes `list_projects`
- **THEN** the response contains the project names and no secret value

#### Scenario: Empty vault

- **WHEN** the vault contains no projects
- **THEN** the response contains an empty list and no error

#### Scenario: Key mismatch

- **WHEN** the vault was unlocked with a non-matching master key
- **THEN** the Tool still returns the project names

#### Scenario: No context required

- **WHEN** neither a project nor an environment is pinned in the configuration
- **THEN** the Tool returns the project names without an error

### Requirement: Tool list_environments

The Tool SHALL return the NAMES of the environments defined for the given project, sorted, without returning any secret value. It SHALL require a project and SHALL return an actionable error when the project does not exist.

#### Scenario: Names without values

- **WHEN** the model invokes `list_environments` for an existing project
- **THEN** the response contains the environment names and no secret value

#### Scenario: Unknown project

- **WHEN** the requested project does not exist
- **THEN** the Tool returns an error naming the project

#### Scenario: Key mismatch

- **WHEN** the vault was unlocked with a non-matching master key
- **THEN** the Tool still returns the environment names

## MODIFIED Requirements

### Requirement: Discovery phase in server guidance

The server SHALL advertise a discovery-first workflow in its MCP instructions: the model lists projects with `list_projects` and their environments with `list_environments`, discovers available keys with `discover_secrets`, reads the shell's secret reference from `get_context`, then uses secrets through `proxy_http_request` or `execute_with_secrets`.

#### Scenario: Guidance advertises discovery

- **WHEN** an MCP client reads the server instructions
- **THEN** the instructions describe `discover_secrets` and the discover-then-use order before the secret-consuming tools

#### Scenario: Guidance describes project discovery

- **WHEN** an MCP client reads the server instructions
- **THEN** the instructions describe `list_projects` and `list_environments` before `discover_secrets`

#### Scenario: Guidance describes the reference step

- **WHEN** an MCP client reads the server instructions
- **THEN** the instructions describe reading the shell's secret reference from `get_context` between discovery and use
