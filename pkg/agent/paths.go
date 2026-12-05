package agent

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Paths holds the platform locations the agent integration needs. Every field
// is injectable so tests can resolve Darwin, Linux and Windows layouts without
// reading the real user home.
type Paths struct {
	// Home is the user's home directory.
	Home string
	// Config is the operating system user configuration directory. It is used
	// for the default vault path, not for agent host files.
	Config string
	// Cache is the operating system user cache directory.
	Cache string
	// GOOS is the target operating system. Empty means runtime.GOOS.
	GOOS string
	// Getenv reads an environment variable. Nil means os.Getenv.
	Getenv func(string) string
}

// DefaultPaths resolves the current user's paths.
func DefaultPaths() (Paths, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Paths{}, err
	}
	config, err := os.UserConfigDir()
	if err != nil {
		return Paths{}, err
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return Paths{}, err
	}
	return Paths{Home: home, Config: config, Cache: cache, GOOS: runtime.GOOS, Getenv: os.Getenv}, nil
}

func (p Paths) os() string {
	if p.GOOS == "" {
		return runtime.GOOS
	}
	return p.GOOS
}

func (p Paths) env(key string) string {
	if p.Getenv != nil {
		return p.Getenv(key)
	}
	return os.Getenv(key)
}

func (p Paths) exeName() string {
	if p.os() == "windows" {
		return "blindenv.exe"
	}
	return "blindenv"
}

// join joins path elements and normalizes separators for the configured GOOS.
// It lets a Darwin test assert the Windows layout without running on Windows.
func (p Paths) join(elem ...string) string {
	joined := filepath.Join(elem...)
	if p.os() == "windows" {
		return strings.ReplaceAll(joined, "/", `\`)
	}
	return strings.ReplaceAll(joined, `\`, "/")
}

// OpenCodeConfigCandidates returns the JSON and JSONC files OpenCode may use.
func (p Paths) OpenCodeConfigCandidates() []string {
	dir := p.join(p.Home, ".config", "opencode")
	return []string{p.join(dir, "opencode.json"), p.join(dir, "opencode.jsonc")}
}

// OpenCodeConfig returns the preferred OpenCode configuration path.
func (p Paths) OpenCodeConfig() string { return p.OpenCodeConfigCandidates()[0] }

// ClaudeConfig returns the user-level Claude Code configuration path.
func (p Paths) ClaudeConfig() string { return p.join(p.Home, ".claude.json") }

// CodexConfig returns the Codex configuration path, honoring CODEX_HOME.
func (p Paths) CodexConfig() string {
	dir := p.env("CODEX_HOME")
	if dir == "" {
		dir = p.join(p.Home, ".codex")
	}
	return p.join(dir, "config.toml")
}

// CopilotConfig returns the Copilot CLI configuration path, honoring
// COPILOT_HOME.
func (p Paths) CopilotConfig() string {
	dir := p.env("COPILOT_HOME")
	if dir == "" {
		dir = p.join(p.Home, ".copilot")
	}
	return p.join(dir, "mcp-config.json")
}

// AgentsSkillPath is the shared skill path read by OpenCode, Codex and
// Copilot CLI.
func (p Paths) AgentsSkillPath() string {
	return p.join(p.Home, ".agents", "skills", "blindenv", "SKILL.md")
}

// ClaudeSkillPath is the Claude Code skill path.
func (p Paths) ClaudeSkillPath() string {
	return p.join(p.Home, ".claude", "skills", "blindenv", "SKILL.md")
}

// SetupLockPath is the per-user setup lock.
func (p Paths) SetupLockPath() string {
	return p.join(p.Cache, "blindenv", "setup.lock")
}

// VaultPath resolves the default vault path.
func (p Paths) VaultPath() string {
	if p.Config == "" {
		return p.join(p.Home, ".config", "blindenv", "vault.db")
	}
	return p.join(p.Config, "blindenv", "vault.db")
}

// ExecutableName is the platform binary name.
func (p Paths) ExecutableName() string { return p.exeName() }
