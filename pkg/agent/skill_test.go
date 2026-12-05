package agent

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPathsResolvePlatformLayouts(t *testing.T) {
	tests := []struct {
		name       string
		paths      Paths
		claude     string
		agents     string
		codex      string
		copilot    string
		executable string
	}{
		{
			name:       "linux",
			paths:      Paths{Home: "/home/u", GOOS: "linux"},
			claude:     "/home/u/.claude.json",
			agents:     "/home/u/.agents/skills/blindenv/SKILL.md",
			codex:      "/home/u/.codex/config.toml",
			copilot:    "/home/u/.copilot/mcp-config.json",
			executable: "blindenv",
		},
		{
			name:       "darwin",
			paths:      Paths{Home: "/Users/u", GOOS: "darwin"},
			claude:     "/Users/u/.claude.json",
			agents:     "/Users/u/.agents/skills/blindenv/SKILL.md",
			codex:      "/Users/u/.codex/config.toml",
			copilot:    "/Users/u/.copilot/mcp-config.json",
			executable: "blindenv",
		},
		{
			name:       "windows",
			paths:      Paths{Home: `C:\Users\u`, GOOS: "windows"},
			claude:     `C:\Users\u\.claude.json`,
			agents:     `C:\Users\u\.agents\skills\blindenv\SKILL.md`,
			codex:      `C:\Users\u\.codex\config.toml`,
			copilot:    `C:\Users\u\.copilot\mcp-config.json`,
			executable: "blindenv.exe",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.paths.ClaudeConfig(); got != tt.claude {
				t.Errorf("ClaudeConfig() = %q, want %q", got, tt.claude)
			}
			if got := tt.paths.AgentsSkillPath(); got != tt.agents {
				t.Errorf("AgentsSkillPath() = %q, want %q", got, tt.agents)
			}
			if got := tt.paths.CodexConfig(); got != tt.codex {
				t.Errorf("CodexConfig() = %q, want %q", got, tt.codex)
			}
			if got := tt.paths.CopilotConfig(); got != tt.copilot {
				t.Errorf("CopilotConfig() = %q, want %q", got, tt.copilot)
			}
			if got := tt.paths.ExecutableName(); got != tt.executable {
				t.Errorf("ExecutableName() = %q, want %q", got, tt.executable)
			}
		})
	}
}

func TestPathsHonorHostHomeOverrides(t *testing.T) {
	env := map[string]string{
		"CODEX_HOME":   "/custom/codex",
		"COPILOT_HOME": "/custom/copilot",
	}
	paths := Paths{
		Home: "/home/u",
		GOOS: "linux",
		Getenv: func(key string) string {
			return env[key]
		},
	}
	if got, want := paths.CodexConfig(), "/custom/codex/config.toml"; got != want {
		t.Errorf("CodexConfig() = %q, want %q", got, want)
	}
	if got, want := paths.CopilotConfig(), "/custom/copilot/mcp-config.json"; got != want {
		t.Errorf("CopilotConfig() = %q, want %q", got, want)
	}
}

func TestSkillContent(t *testing.T) {
	data, err := os.ReadFile("skill/SKILL.md")
	if err != nil {
		t.Fatalf("read skill: %v", err)
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	if !strings.HasPrefix(text, "---\nname: blindenv\n") {
		t.Fatalf("skill frontmatter does not declare name blindenv:\n%s", text[:min(80, len(text))])
	}
	for _, want := range []string{
		"list_projects",
		"list_environments",
		"discover_secrets",
		"get_context",
		"environment",
		"print",
		"echo",
		"encode",
		"transform",
		"write",
		"paste",
		"blindenv run",
		"allow_execute",
		"redaction",
		"not a security sandbox",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("skill is missing %q", want)
		}
	}
	project := strings.Index(text, "list_projects")
	discover := strings.Index(text, "discover_secrets")
	context := strings.Index(text, "get_context")
	if project < 0 || discover < 0 || context < 0 {
		t.Fatal("skill is missing a discovery tool")
	}
	if !(project < discover && project < context) {
		t.Errorf("list_projects must be described before discover_secrets and get_context; indexes: %d %d %d", project, discover, context)
	}
}

func TestSkillEmbedMatchesFile(t *testing.T) {
	embedded, err := Skill()
	if err != nil {
		t.Fatalf("Skill: %v", err)
	}
	onDisk, err := os.ReadFile("skill/SKILL.md")
	if err != nil {
		t.Fatalf("read skill: %v", err)
	}
	if !bytes.Equal(embedded, onDisk) {
		t.Fatal("embedded skill differs from the source file")
	}
	hash, err := SkillHash()
	if err != nil {
		t.Fatalf("SkillHash: %v", err)
	}
	modified := append([]byte(nil), embedded...)
	modified = append(modified, []byte("\nmodified\n")...)
	modifiedHash := fmt.Sprintf("%x", sha256.Sum256(modified))
	if hash == "" || hash == modifiedHash {
		t.Fatalf("hash did not detect a modified copy: %q", hash)
	}
}

func TestInstallSkillDefaultTwoPaths(t *testing.T) {
	paths := Paths{Home: t.TempDir(), GOOS: "linux"}
	results, err := InstallSkill(paths, AllHosts, false, OSFS{})
	if err != nil {
		t.Fatalf("InstallSkill: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("results = %d, want 2", len(results))
	}
	agents, err := os.ReadFile(paths.AgentsSkillPath())
	if err != nil {
		t.Fatalf("read agents skill: %v", err)
	}
	claude, err := os.ReadFile(paths.ClaudeSkillPath())
	if err != nil {
		t.Fatalf("read claude skill: %v", err)
	}
	if !bytes.Equal(agents, claude) {
		t.Fatal("skill copies differ")
	}
	want, _ := Skill()
	if !bytes.Equal(agents, want) {
		t.Fatal("installed skill differs from embedded skill")
	}
}

func TestInstallSkillSubset(t *testing.T) {
	paths := Paths{Home: t.TempDir(), GOOS: "linux"}
	if _, err := InstallSkill(paths, []Host{HostCodex}, false, OSFS{}); err != nil {
		t.Fatalf("InstallSkill: %v", err)
	}
	if _, err := os.Stat(paths.AgentsSkillPath()); err != nil {
		t.Fatalf("agents skill missing: %v", err)
	}
	if _, err := os.Stat(paths.ClaudeSkillPath()); !os.IsNotExist(err) {
		t.Fatalf("claude skill should not exist, stat err = %v", err)
	}
}

func TestInstallSkillConflictAndForce(t *testing.T) {
	paths := Paths{Home: t.TempDir(), GOOS: "linux"}
	path := paths.AgentsSkillPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	original := []byte("---\nname: another-skill\n---\n")
	if err := os.WriteFile(path, original, 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	if _, err := InstallSkill(paths, []Host{HostCodex}, false, OSFS{}); err == nil {
		t.Fatal("expected conflict")
	}
	got, _ := os.ReadFile(path)
	if !bytes.Equal(got, original) {
		t.Fatal("conflict changed the file")
	}
	if _, err := InstallSkill(paths, []Host{HostCodex}, true, OSFS{}); err != nil {
		t.Fatalf("force install: %v", err)
	}
	got, _ = os.ReadFile(path)
	if bytes.Equal(got, original) {
		t.Fatal("force did not replace the file")
	}
	if _, err := os.Stat(path + ".blindenv.bak"); err != nil {
		t.Fatalf("backup missing: %v", err)
	}
}

func TestInstallSkillIdempotent(t *testing.T) {
	paths := Paths{Home: t.TempDir(), GOOS: "linux"}
	if _, err := InstallSkill(paths, AllHosts, false, OSFS{}); err != nil {
		t.Fatalf("first install: %v", err)
	}
	before, _ := os.ReadFile(paths.AgentsSkillPath())
	results, err := InstallSkill(paths, AllHosts, false, OSFS{})
	if err != nil {
		t.Fatalf("second install: %v", err)
	}
	for _, r := range results {
		if r.Status != SkillStatusCurrent {
			t.Fatalf("status = %q, want current", r.Status)
		}
	}
	after, _ := os.ReadFile(paths.AgentsSkillPath())
	if !bytes.Equal(before, after) {
		t.Fatal("idempotent install changed the file")
	}
}
