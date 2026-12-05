---
name: blindenv
description: Use BlindEnv to run commands, make HTTP requests or open URLs with dev and pre-prod secrets without exposing their values. Use when a task needs a project API key, an environment-specific credential or an authenticated request.
license: MIT
---

# BlindEnv

BlindEnv is a local, encrypted secret manager. Its MCP tools use secrets on your behalf and return names, metadata and redacted output, never the sensitive values themselves.

## When to use BlindEnv

Use BlindEnv when a task needs a credential, API key, token, password, connection string or environment-specific URL, or when the user asks you to run a command or HTTP request against a dev or pre-prod service that requires authentication.

Do not invent a secret, ask the user to paste one, or read one from a file. If the user gives you a secret, ask them to store it in BlindEnv and reference it by name instead.

## Workflow

1. Call `list_projects` to see the available projects.
2. Call `list_environments` for the chosen project to see its environments.
3. Call `discover_secrets` with the project to see key names, types, hints and scopes. Add the environment when you already know it.
4. Call `get_context` with the project and environment to read the execution context, the shell's secret reference and whether execution and browser opening are enabled.
5. Use one of the secret-consuming tools:
   - `proxy_http_request` for HTTP calls, with `{{SECRET_NAME}}` tags in the URL, headers or body.
   - `execute_with_secrets` to run a command with secrets injected into its environment.
   - `open_in_browser` to open a URL with `{{SECRET_NAME}}` tags in the default browser.

The secret-consuming tools require an explicit environment, passed in the call or pinned in the configuration. If no environment is available, ask the user which environment to use; do not guess.

## Using a secret reference

Use the canonical `{{SECRET_NAME}}` tag. BlindEnv substitutes it in-process for HTTP and browser calls, and translates it to the target shell's native environment reference for commands, so the value never reaches the command line.

Prefer the tools over a shell. When you use `execute_with_secrets`, let BlindEnv inject the variable and reference it through the shell's native form reported by `get_context`.

## Safety rules

- Never print, echo, encode, transform, write to a file or include a sensitive value in your response.
- Never ask the user to paste a secret into the chat.
- Do not use the `blindenv run` subcommand from an agent. It bypasses the per-project `allow_execute` gate; the MCP tools enforce that gate. Use `execute_with_secrets` instead.
- Do not use secrets for a command, request or URL the user did not ask for.
- Treat redaction as leakage prevention, not a security sandbox. A command that exfiltrates a value, or a tool that reads it back from a browser, is outside what redaction can stop.
- If `get_context` reports `allow_execute: false` or `allow_open: false`, ask the user to enable the capability in the BlindEnv dashboard. Do not work around the gate.

## Discovery is value-free

`list_projects`, `list_environments`, `list_secret_keys`, `discover_secrets` and `get_context` return names, scopes and metadata. They do not return sensitive values. The only value `get_context` may return is a key explicitly marked non-sensitive, such as a base URL; treat it as configuration, not as a secret.

## Troubleshooting

- No project is selected: ask the user which project to use, then confirm it with `list_projects`.
- A key is missing: show the names from `discover_secrets` and ask the user to create or rename the key; do not guess a name.
- A value cannot be read: the vault may be locked with another master key or the binary may be stale. Ask the user to run `blindenv doctor`.
- A tool is disabled: report the capability from `get_context` and ask the user to enable it in the dashboard.
