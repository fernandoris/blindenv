package agent

import (
	"slices"
	"strings"
)

// Entry is the normalized MCP server entry for BlindEnv.
type Entry struct {
	Command string
	Args    []string
	Env     map[string]string
}

// Clone returns a deep copy of the entry.
func (e Entry) Clone() Entry {
	out := Entry{Command: e.Command, Args: append([]string(nil), e.Args...)}
	if e.Env != nil {
		out.Env = make(map[string]string, len(e.Env))
		for k, v := range e.Env {
			out.Env[k] = v
		}
	}
	return out
}

// EnvValue returns an environment value, or "" when absent.
func (e Entry) EnvValue(key string) string {
	if e.Env == nil {
		return ""
	}
	return e.Env[key]
}

// WithEnv returns a copy with one environment value set.
func (e Entry) WithEnv(key, value string) Entry {
	out := e.Clone()
	if out.Env == nil {
		out.Env = make(map[string]string)
	}
	out.Env[key] = value
	return out
}

// Same reports whether two entries launch the same server with the same
// BlindEnv context. Unknown environment variables are ignored so a user can
// add a passphrase or another local setting without a false conflict.
func (e Entry) Same(other Entry) bool {
	if strings.TrimSpace(e.Command) != strings.TrimSpace(other.Command) {
		return false
	}
	if !slices.Equal(e.Args, other.Args) {
		return false
	}
	for _, key := range []string{"BLINDENV_PROJECT", "BLINDENV_ENV", "BLINDENV_CLIENT"} {
		if e.EnvValue(key) != other.EnvValue(key) {
			return false
		}
	}
	return true
}

// PlannedEntry builds the entry setup writes for a host.
func PlannedEntry(launcher string, host Host, project, environment string) Entry {
	env := map[string]string{
		"BLINDENV_CLIENT": string(host),
	}
	if project != "" {
		env["BLINDENV_PROJECT"] = project
	}
	if environment != "" {
		env["BLINDENV_ENV"] = environment
	}
	return Entry{Command: launcher, Args: []string{"mcp"}, Env: env}
}
