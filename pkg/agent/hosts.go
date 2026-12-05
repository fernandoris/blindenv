package agent

import (
	"fmt"
	"sort"
	"strings"
)

// Host identifies a supported AI coding agent.
type Host string

const (
	// HostOpenCode is the OpenCode CLI.
	HostOpenCode Host = "opencode"
	// HostClaude is Claude Code.
	HostClaude Host = "claude"
	// HostCodex is the OpenAI Codex CLI.
	HostCodex Host = "codex"
	// HostCopilot is the GitHub Copilot CLI.
	HostCopilot Host = "copilot"
)

// AllHosts lists the supported hosts in a stable order.
var AllHosts = []Host{HostOpenCode, HostClaude, HostCodex, HostCopilot}

// SkillGroup identifies the skill directory layout a host reads.
type SkillGroup string

const (
	// SkillAgents is ~/.agents/skills, read by OpenCode, Codex and Copilot.
	SkillAgents SkillGroup = "agents"
	// SkillClaude is ~/.claude/skills, read by Claude Code.
	SkillClaude SkillGroup = "claude"
)

// Valid reports whether h is a supported host.
func (h Host) Valid() bool {
	switch h {
	case HostOpenCode, HostClaude, HostCodex, HostCopilot:
		return true
	default:
		return false
	}
}

// DisplayName returns a human-readable host name.
func (h Host) DisplayName() string {
	switch h {
	case HostOpenCode:
		return "OpenCode"
	case HostClaude:
		return "Claude Code"
	case HostCodex:
		return "Codex"
	case HostCopilot:
		return "GitHub Copilot CLI"
	default:
		return string(h)
	}
}

// SkillGroup returns the skill directory group for the host.
func (h Host) SkillGroup() SkillGroup {
	if h == HostClaude {
		return SkillClaude
	}
	return SkillAgents
}

// ParseHosts parses a comma-separated host list, rejecting unknown names.
func ParseHosts(value string) ([]Host, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	seen := make(map[Host]bool)
	var out []Host
	for _, part := range strings.Split(value, ",") {
		name := Host(strings.TrimSpace(part))
		if !name.Valid() {
			return nil, fmt.Errorf("unknown agent %q (supported: %s)", part, supportedHostNames())
		}
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out, nil
}

func supportedHostNames() string {
	names := make([]string, 0, len(AllHosts))
	for _, h := range AllHosts {
		names = append(names, string(h))
	}
	return strings.Join(names, ", ")
}

// HostsString renders hosts as a comma-separated list.
func HostsString(hosts []Host) string {
	names := make([]string, 0, len(hosts))
	for _, h := range hosts {
		names = append(names, string(h))
	}
	return strings.Join(names, ", ")
}
