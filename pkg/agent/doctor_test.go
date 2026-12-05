package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fernandoris/blindenv/pkg/crypto"
	"github.com/fernandoris/blindenv/pkg/db"
)

func doctorFixture(t *testing.T) (Paths, Deps, string, string) {
	t.Helper()
	home := t.TempDir()
	paths := Paths{Home: home, Cache: t.TempDir(), GOOS: "linux"}
	vault := filepath.Join(home, "vault.db")
	key, err := crypto.NewSalt(crypto.KeySize)
	if err != nil {
		t.Fatalf("key: %v", err)
	}
	store, err := db.Open(vault, key)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	ctx := context.Background()
	if _, err := store.CreateProject(ctx, "my-api"); err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	if _, err := store.CreateEnvironment(ctx, "my-api", "staging"); err != nil {
		t.Fatalf("CreateEnvironment: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	launcher := filepath.Join(home, "bin", "blindenv")
	writeFile(t, launcher, "#!/bin/sh\nexit 0\n")
	if err := os.Chmod(launcher, 0o755); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	writeFile(t, paths.CopilotConfig(), copilotConfigJSON(t, launcher, "my-api", "staging"))
	if _, err := InstallSkill(paths, []Host{HostCopilot}, false, OSFS{}); err != nil {
		t.Fatalf("InstallSkill: %v", err)
	}
	deps := Deps{
		Paths:      paths,
		FS:         OSFS{},
		LookPath:   func(string) (string, error) { return "", errors.New("not found") },
		Stat:       os.Stat,
		Now:        time.Now,
		IsTerminal: func() bool { return false },
	}
	return paths, deps, launcher, vault
}

func TestReadVaultReportIsReadOnly(t *testing.T) {
	paths, _, _, vault := doctorFixture(t)
	before, err := os.ReadFile(vault)
	if err != nil {
		t.Fatalf("read vault: %v", err)
	}
	infoBefore, _ := os.Stat(vault)
	report := ReadVaultReport(context.Background(), vault)
	if !report.Exists || report.Schema == 0 {
		t.Fatalf("report = %+v", report)
	}
	if len(report.Projects) != 1 || report.Projects[0] != "my-api" {
		t.Fatalf("projects = %v", report.Projects)
	}
	if len(report.Environments["my-api"]) != 1 || report.Environments["my-api"][0] != "staging" {
		t.Fatalf("environments = %v", report.Environments)
	}
	after, err := os.ReadFile(vault)
	if err != nil {
		t.Fatalf("read vault after: %v", err)
	}
	infoAfter, _ := os.Stat(vault)
	if !bytes.Equal(before, after) || !infoBefore.ModTime().Equal(infoAfter.ModTime()) {
		t.Fatal("read-only vault report modified the vault")
	}
	_ = paths
}

func TestReadVaultReportMissingDoesNotCreate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.db")
	report := ReadVaultReport(context.Background(), path)
	if report.Exists || report.Error != "" {
		t.Fatalf("report = %+v", report)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("missing vault was created: %v", err)
	}
}

func TestDoctorHealthy(t *testing.T) {
	_, deps, _, vault := doctorFixture(t)
	out := &bytes.Buffer{}
	report, err := Doctor(context.Background(), DoctorOptions{
		Deps:         deps,
		VaultPath:    vault,
		Out:          out,
		VersionCheck: func(context.Context, string) (string, error) { return "blindenv 0.1.0", nil },
	})
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	if !report.OK || len(report.Problems) != 0 {
		t.Fatalf("report = %+v\n%s", report, out.String())
	}
	if report.Skill.Status != "current" {
		t.Fatalf("skill = %+v", report.Skill)
	}
	if !strings.Contains(out.String(), "No problems found.") {
		t.Fatalf("human output = %s", out.String())
	}
}

func TestDoctorStaleLauncher(t *testing.T) {
	paths, deps, launcher, vault := doctorFixture(t)
	writeFile(t, paths.CopilotConfig(), copilotConfigJSON(t, launcher+".missing", "", ""))
	report, err := Doctor(context.Background(), DoctorOptions{Deps: deps, VaultPath: vault, Out: &bytes.Buffer{}})
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	if report.OK || !hasProblem(report, "launcher") {
		t.Fatalf("report = %+v", report)
	}
}

func TestDoctorStaleSkill(t *testing.T) {
	paths, deps, _, vault := doctorFixture(t)
	writeFile(t, paths.AgentsSkillPath(), "---\nname: blindenv\n---\nold\n")
	report, err := Doctor(context.Background(), DoctorOptions{Deps: deps, VaultPath: vault, Out: &bytes.Buffer{}})
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	if report.OK || report.Skill.Status != "stale" {
		t.Fatalf("report = %+v", report.Skill)
	}
}

func TestDoctorUnparseableConfig(t *testing.T) {
	paths, deps, _, vault := doctorFixture(t)
	writeFile(t, paths.CopilotConfig(), `{`)
	report, err := Doctor(context.Background(), DoctorOptions{Deps: deps, VaultPath: vault, Out: &bytes.Buffer{}})
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	if report.OK || !hasProblem(report, "copilot") {
		t.Fatalf("report = %+v", report)
	}
}

func TestDoctorMissingProject(t *testing.T) {
	paths, deps, launcher, vault := doctorFixture(t)
	writeFile(t, paths.CopilotConfig(), copilotConfigJSON(t, launcher, "gone", "staging"))
	report, err := Doctor(context.Background(), DoctorOptions{
		Deps:         deps,
		VaultPath:    vault,
		Out:          &bytes.Buffer{},
		VersionCheck: func(context.Context, string) (string, error) { return "blindenv 0.1.0", nil },
	})
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	if report.OK || !hasProblem(report, "pinned project") {
		t.Fatalf("report = %+v", report)
	}
}

func TestDoctorMissingVault(t *testing.T) {
	paths, deps, _, _ := doctorFixture(t)
	vault := filepath.Join(t.TempDir(), "missing.db")
	out := &bytes.Buffer{}
	report, err := Doctor(context.Background(), DoctorOptions{Deps: deps, VaultPath: vault, Out: out})
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	if report.OK || !hasProblem(report, "blindenv ui") {
		t.Fatalf("report = %+v\n%s", report, out.String())
	}
	if _, err := os.Stat(vault); !os.IsNotExist(err) {
		t.Fatal("doctor created the missing vault")
	}
	_ = paths
}

func TestDoctorNoHostsConfigured(t *testing.T) {
	paths := Paths{Home: t.TempDir(), Cache: t.TempDir(), GOOS: "linux"}
	deps := Deps{
		Paths:      paths,
		FS:         OSFS{},
		LookPath:   func(string) (string, error) { return "", errors.New("not found") },
		Stat:       os.Stat,
		Now:        time.Now,
		IsTerminal: func() bool { return false },
	}
	report, err := Doctor(context.Background(), DoctorOptions{Deps: deps, VaultPath: paths.VaultPath(), Out: &bytes.Buffer{}})
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	if report.OK || !hasProblem(report, "no agent is configured") {
		t.Fatalf("report = %+v", report)
	}
}

func TestDoctorResolvesRelativeLauncher(t *testing.T) {
	paths, deps, launcher, vault := doctorFixture(t)
	writeFile(t, paths.CopilotConfig(), copilotConfigJSON(t, "blindenv", "", ""))
	deps.LookPath = func(string) (string, error) { return launcher, nil }
	report, err := Doctor(context.Background(), DoctorOptions{
		Deps:         deps,
		VaultPath:    vault,
		Out:          &bytes.Buffer{},
		VersionCheck: func(context.Context, string) (string, error) { return "blindenv 0.1.0", nil },
	})
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	if !report.OK {
		t.Fatalf("report = %+v", report)
	}
}

func TestDoctorJSON(t *testing.T) {
	_, deps, _, vault := doctorFixture(t)
	out := &bytes.Buffer{}
	_, err := Doctor(context.Background(), DoctorOptions{
		Deps:         deps,
		VaultPath:    vault,
		JSON:         true,
		Out:          out,
		VersionCheck: func(context.Context, string) (string, error) { return "blindenv 0.1.0", nil },
	})
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(out.Bytes(), &decoded); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out.String())
	}
	if _, ok := decoded["problems"]; !ok {
		t.Fatalf("JSON missing problems: %s", out.String())
	}
}

func hasProblem(report DoctorReport, fragment string) bool {
	for _, problem := range report.Problems {
		if strings.Contains(problem, fragment) {
			return true
		}
	}
	return false
}

func copilotConfigJSON(t *testing.T, command, project, environment string) string {
	t.Helper()
	blindenv := map[string]any{
		"type":    "local",
		"command": command,
		"args":    []string{"mcp"},
	}
	env := map[string]string{}
	if project != "" {
		env["BLINDENV_PROJECT"] = project
	}
	if environment != "" {
		env["BLINDENV_ENV"] = environment
	}
	if len(env) > 0 {
		blindenv["env"] = env
	}
	data, err := json.Marshal(map[string]any{
		"mcpServers": map[string]any{"blindenv": blindenv},
	})
	if err != nil {
		t.Fatalf("marshal copilot config: %v", err)
	}
	return string(data)
}
