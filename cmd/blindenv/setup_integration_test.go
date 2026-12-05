package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/fernandoris/blindenv/pkg/agent"
)

func TestSetupEndToEndWithFakeHosts(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake host CLIs use POSIX shell scripts; Windows paths are covered by unit tests")
	}
	bin := buildBinary(t)
	vault := seedIntegrationVault(t)
	home := setTempHome(t)
	binDir := t.TempDir()
	logPath := filepath.Join(t.TempDir(), "host-calls.log")

	launcher := filepath.Join(binDir, "blindenv")
	if runtime.GOOS == "windows" {
		launcher += ".exe"
	}
	if err := os.WriteFile(launcher, mustRead(t, bin), 0o755); err != nil {
		t.Fatalf("copy launcher: %v", err)
	}
	t.Setenv("PATH", binDir)

	base := agent.Paths{Home: home, GOOS: runtime.GOOS}
	claude := mustJSON(t, map[string]any{
		"mcpServers": map[string]any{
			"blindenv": map[string]any{
				"command": launcher,
				"args":    []string{"mcp"},
				"env":     map[string]string{"BLINDENV_CLIENT": "claude"},
			},
		},
	})
	openCode := mustJSON(t, map[string]any{
		"mcp": map[string]any{
			"servers": map[string]any{
				"blindenv": map[string]any{
					"type":        "local",
					"command":     []string{launcher, "mcp"},
					"environment": map[string]string{"BLINDENV_CLIENT": "opencode"},
				},
			},
		},
	})
	copilot := mustJSON(t, map[string]any{
		"mcpServers": map[string]any{
			"blindenv": map[string]any{
				"type":    "local",
				"command": launcher,
				"args":    []string{"mcp"},
				"env":     map[string]string{"BLINDENV_CLIENT": "copilot"},
				"tools":   []string{"*"},
			},
		},
	})
	codex := fmt.Sprintf(`[mcp_servers.blindenv]
command = %q
args = ["mcp"]

[mcp_servers.blindenv.env]
BLINDENV_CLIENT = "codex"
`, launcher)

	writeFakeHost(t, binDir, logPath, "claude", base.ClaudeConfig(), claude)
	writeFakeHost(t, binDir, logPath, "opencode", base.OpenCodeConfigCandidates()[0], openCode)
	writeFakeHost(t, binDir, logPath, "codex", base.CodexConfig(), codex)
	writeFakeHost(t, binDir, logPath, "copilot", base.CopilotConfig(), copilot)

	beforeVault := mustRead(t, vault)
	setupOut, _, err := captureStdStreams(t, func() error {
		return run([]string{"setup", "--agents", "opencode,claude,codex,copilot", "--yes", "--json"})
	})
	var setupReport agent.SetupReport
	if err := json.Unmarshal([]byte(setupOut), &setupReport); err != nil {
		t.Fatalf("setup output is not JSON: %v\n%s", err, setupOut)
	}
	for _, id := range []agent.Host{agent.HostOpenCode, agent.HostClaude, agent.HostCodex, agent.HostCopilot} {
		found := false
		for _, report := range setupReport.Agents {
			if report.ID == id && report.Status == "configured" {
				found = true
			}
		}
		if !found {
			t.Fatalf("host %s not configured: %+v", id, setupReport.Agents)
		}
	}
	if len(setupReport.Skill.Paths) != 2 {
		t.Fatalf("skill paths = %v", setupReport.Skill.Paths)
	}
	if len(setupReport.Verification) != 4 {
		t.Fatalf("verification = %+v", setupReport.Verification)
	}
	for _, result := range setupReport.Verification {
		if !result.OK || result.Tools != 8 {
			t.Fatalf("verification = %+v", setupReport.Verification)
		}
	}
	for _, path := range []string{base.ClaudeConfig(), base.OpenCodeConfigCandidates()[0], base.CodexConfig(), base.CopilotConfig()} {
		data := string(mustRead(t, path))
		if !strings.Contains(data, "blindenv") {
			t.Fatalf("%s does not contain a blindenv entry:\n%s", path, data)
		}
	}
	agentsSkill := mustRead(t, base.AgentsSkillPath())
	claudeSkill := mustRead(t, base.ClaudeSkillPath())
	if !bytes.Equal(agentsSkill, claudeSkill) {
		t.Fatal("skill copies differ")
	}
	if !bytes.Equal(beforeVault, mustRead(t, vault)) {
		t.Fatal("setup modified the user vault")
	}
	if strings.Contains(setupOut, itSecret) {
		t.Fatal("setup output leaked the secret")
	}

	doctorOut, _, err := captureStdStreams(t, func() error {
		return run([]string{"doctor", "--json"})
	})
	if err != nil {
		t.Fatalf("doctor: %v\n%s", err, doctorOut)
	}
	var doctorReport agent.DoctorReport
	if err := json.Unmarshal([]byte(doctorOut), &doctorReport); err != nil {
		t.Fatalf("doctor output is not JSON: %v\n%s", err, doctorOut)
	}
	if !doctorReport.OK {
		t.Fatalf("doctor problems = %v", doctorReport.Problems)
	}
	if strings.Contains(doctorOut, itSecret) {
		t.Fatal("doctor output leaked the secret")
	}

	if err := os.WriteFile(logPath, nil, 0o600); err != nil {
		t.Fatalf("clear host log: %v", err)
	}
	secondOut, _, err := captureStdStreams(t, func() error {
		return run([]string{"setup", "--agents", "opencode,claude,codex,copilot", "--yes", "--json"})
	})
	if err != nil {
		t.Fatalf("second setup: %v\n%s", err, secondOut)
	}
	var secondReport agent.SetupReport
	if err := json.Unmarshal([]byte(secondOut), &secondReport); err != nil {
		t.Fatalf("second setup output is not JSON: %v\n%s", err, secondOut)
	}
	for _, line := range secondReport.Plan {
		if line.Kind == "mcp" && line.Action != "noop" {
			t.Fatalf("second plan = %+v, want noops", secondReport.Plan)
		}
	}
	if log := mustRead(t, logPath); len(log) != 0 {
		t.Fatalf("second setup invoked a host CLI: %s", log)
	}
}

func writeFakeHost(t *testing.T, dir, logPath, name, configPath, config string) {
	t.Helper()
	expected := filepath.Join(dir, name+".expected")
	if err := os.WriteFile(expected, []byte(config), 0o600); err != nil {
		t.Fatalf("write expected config: %v", err)
	}
	configDir := filepath.Dir(configPath)
	if runtime.GOOS == "windows" {
		scriptPath := filepath.Join(dir, name+".cmd")
		script := fmt.Sprintf("@echo off\r\nif not exist \"%s\" mkdir \"%s\"\r\necho %%* >> \"%s\"\r\ncopy /Y \"%s\" \"%s\" >NUL\r\n",
			configDir, configDir, logPath, expected, configPath)
		if err := os.WriteFile(scriptPath, []byte(script), 0o700); err != nil {
			t.Fatalf("write fake host: %v", err)
		}
		return
	}
	scriptPath := filepath.Join(dir, name)
	script := fmt.Sprintf("#!/bin/sh\n/bin/mkdir -p %s\nprintf '%%s\\n' \"$*\" >> %s\n/bin/cp %s %s\n",
		shellQuote(configDir), shellQuote(logPath), shellQuote(expected), shellQuote(configPath))
	if err := os.WriteFile(scriptPath, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake host: %v", err)
	}
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

func mustJSON(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(data)
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return data
}
