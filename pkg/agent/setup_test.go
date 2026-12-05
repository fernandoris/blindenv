package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fernandoris/blindenv/pkg/crypto"
	"github.com/fernandoris/blindenv/pkg/db"
)

type fakeRunner struct {
	calls []Command
	err   error
}

func (f *fakeRunner) Run(_ context.Context, command Command) error {
	f.calls = append(f.calls, command)
	return f.err
}

type fakeVerifier struct {
	entries []Entry
	tools   int
	err     error
}

func (f *fakeVerifier) Verify(_ context.Context, entry Entry) (int, error) {
	f.entries = append(f.entries, entry)
	if f.tools == 0 {
		f.tools = 8
	}
	return f.tools, f.err
}

func setupDeps(paths Paths, lookPath LookPathFunc) Deps {
	return Deps{
		Paths:      paths,
		FS:         OSFS{},
		Runner:     &fakeRunner{},
		Verifier:   &fakeVerifier{},
		LookPath:   lookPath,
		Executable: func() (string, error) { return "/bin/blindenv", nil },
		Stat:       os.Stat,
		Now:        time.Now,
		IsTerminal: func() bool { return false },
	}
}

func allHostConfigs(t *testing.T, paths Paths) {
	t.Helper()
	writeFile(t, paths.ClaudeConfig(), `{"mcpServers":{}}`)
	writeFile(t, paths.OpenCodeConfigCandidates()[0], `{"mcp":{}}`)
	writeFile(t, paths.CodexConfig(), "")
	writeFile(t, paths.CopilotConfig(), `{"mcpServers":{}}`)
}

func allHostLookPath(string) (string, error) { return "/usr/bin/fake", nil }

func TestSetupDryRunWritesNothing(t *testing.T) {
	home := t.TempDir()
	paths := Paths{Home: home, Cache: t.TempDir(), GOOS: "linux"}
	allHostConfigs(t, paths)
	before := snapshot(t, home)
	runner := &fakeRunner{}
	verifier := &fakeVerifier{}
	out := &bytes.Buffer{}
	deps := setupDeps(paths, allHostLookPath)
	deps.Runner = runner
	deps.Verifier = verifier

	report, err := Setup(context.Background(), SetupOptions{
		Deps:     deps,
		Launcher: testLauncher(t),
		DryRun:   true,
		JSON:     true,
		Out:      out,
	})
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if !report.DryRun {
		t.Fatal("report should be marked dry-run")
	}
	if len(runner.calls) != 0 || len(verifier.entries) != 0 {
		t.Fatalf("dry-run ran commands or verification: %d %d", len(runner.calls), len(verifier.entries))
	}
	if after := snapshot(t, home); !equalSnapshots(before, after) {
		t.Fatal("dry-run changed files")
	}
	if !strings.Contains(out.String(), "\"dry_run\": true") {
		t.Fatalf("JSON output missing dry_run: %s", out.String())
	}
}

func TestSetupSubsetAndPinnedContext(t *testing.T) {
	paths := Paths{Home: t.TempDir(), Cache: t.TempDir(), GOOS: "linux"}
	writeFile(t, paths.CodexConfig(), "")
	runner := &fakeRunner{}
	deps := setupDeps(paths, allHostLookPath)
	deps.Runner = runner

	report, err := Setup(context.Background(), SetupOptions{
		Deps:        deps,
		Hosts:       []Host{HostCodex},
		Launcher:    testLauncher(t),
		Project:     "proj",
		Environment: "staging",
		Yes:         true,
		JSON:        true,
		Out:         &bytes.Buffer{},
	})
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if len(runner.calls) != 1 {
		t.Fatalf("runner calls = %d, want 1", len(runner.calls))
	}
	args := strings.Join(runner.calls[0].Args, " ")
	if !strings.Contains(args, "BLINDENV_PROJECT=proj") || !strings.Contains(args, "BLINDENV_ENV=staging") {
		t.Fatalf("pinned context missing from %s", args)
	}
	for _, line := range report.Plan {
		if line.Kind == "mcp" && line.Host != "codex" {
			t.Fatalf("selected codex but planned %s", line.Host)
		}
	}
	if len(report.Skill.Paths) != 1 || !strings.Contains(report.Skill.Paths[0], ".agents") {
		t.Fatalf("skill paths = %v", report.Skill.Paths)
	}
	if _, err := os.Stat(paths.CodexConfig() + ".blindenv.bak"); err != nil {
		t.Fatalf("native host config was not backed up: %v", err)
	}
}

func TestSetupPrintIncludesEntryForNativeHost(t *testing.T) {
	paths := Paths{Home: t.TempDir(), Cache: t.TempDir(), GOOS: "linux"}
	writeFile(t, paths.CodexConfig(), "")
	out := &bytes.Buffer{}
	deps := setupDeps(paths, allHostLookPath)
	_, err := Setup(context.Background(), SetupOptions{
		Deps:     deps,
		Hosts:    []Host{HostCodex},
		Launcher: testLauncher(t),
		Print:    true,
		Out:      out,
	})
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}
	text := out.String()
	if !strings.Contains(text, "[mcp_servers.blindenv]") || !strings.Contains(text, paths.CodexConfig()) {
		t.Fatalf("print output missing entry:\n%s", text)
	}
}

func TestSetupInteractiveDeclineChangesNothing(t *testing.T) {
	paths := Paths{Home: t.TempDir(), Cache: t.TempDir(), GOOS: "linux"}
	writeFile(t, paths.CodexConfig(), "")
	deps := setupDeps(paths, allHostLookPath)
	deps.IsTerminal = func() bool { return true }
	deps.Confirm = func(string) (bool, error) { return false, nil }
	out := &bytes.Buffer{}
	runner := deps.Runner.(*fakeRunner)
	_, err := Setup(context.Background(), SetupOptions{
		Deps:     deps,
		Hosts:    []Host{HostCodex},
		Launcher: testLauncher(t),
		Out:      out,
	})
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if len(runner.calls) != 0 {
		t.Fatal("declined setup applied changes")
	}
	if !strings.Contains(out.String(), "Plan:") || !strings.Contains(out.String(), "No changes applied.") {
		t.Fatalf("output = %s", out.String())
	}
	if _, err := os.Stat(paths.CodexConfig() + ".blindenv.bak"); !os.IsNotExist(err) {
		t.Fatal("declined setup wrote a backup")
	}
}

func TestSetupNeedsConfirmationWithoutTerminal(t *testing.T) {
	paths := Paths{Home: t.TempDir(), Cache: t.TempDir(), GOOS: "linux"}
	writeFile(t, paths.CodexConfig(), "")
	runner := &fakeRunner{}
	deps := setupDeps(paths, allHostLookPath)
	deps.Runner = runner
	out := &bytes.Buffer{}
	_, err := Setup(context.Background(), SetupOptions{
		Deps:     deps,
		Hosts:    []Host{HostCodex},
		Launcher: testLauncher(t),
		JSON:     true,
		Out:      out,
	})
	if !errors.Is(err, ErrNeedsConfirmation) {
		t.Fatalf("err = %v, want ErrNeedsConfirmation", err)
	}
	if len(runner.calls) != 0 {
		t.Fatal("confirmation failure applied changes")
	}
	if !strings.Contains(out.String(), "confirmation required") {
		t.Fatalf("JSON output missing error: %s", out.String())
	}
	if _, err := os.Stat(paths.CodexConfig() + ".blindenv.bak"); !os.IsNotExist(err) {
		t.Fatal("confirmation failure wrote a backup")
	}
}

func TestSetupJSONFallbackIsIdempotent(t *testing.T) {
	paths := Paths{Home: t.TempDir(), Cache: t.TempDir(), GOOS: "linux"}
	writeFile(t, paths.CopilotConfig(), `{"mcpServers":{"other":{"command":"other"}}}`)
	runner := &fakeRunner{}
	verifier := &fakeVerifier{}
	deps := setupDeps(paths, func(string) (string, error) {
		return "", errors.New("not found")
	})
	deps.Runner = runner
	deps.Verifier = verifier
	launcher := testLauncher(t)
	out := &bytes.Buffer{}
	first, err := Setup(context.Background(), SetupOptions{
		Deps:     deps,
		Hosts:    []Host{HostCopilot},
		Launcher: launcher,
		Yes:      true,
		JSON:     true,
		Out:      out,
	})
	if err != nil {
		t.Fatalf("first Setup: %v", err)
	}
	if len(verifier.entries) != 1 || !slices.Equal(verifier.entries[0].Args, []string{"mcp"}) {
		t.Fatalf("verification entries = %+v", verifier.entries)
	}
	cfg, _ := os.ReadFile(paths.CopilotConfig())
	if !strings.Contains(string(cfg), `"blindenv"`) || !strings.Contains(string(cfg), `"other"`) {
		t.Fatalf("merge output = %s", cfg)
	}
	if _, err := os.Stat(paths.CopilotConfig() + ".blindenv.bak"); err != nil {
		t.Fatalf("backup missing: %v", err)
	}

	before := snapshot(t, paths.Home)
	beforeCalls := len(runner.calls)
	second, err := Setup(context.Background(), SetupOptions{
		Deps:     deps,
		Hosts:    []Host{HostCopilot},
		Launcher: launcher,
		Yes:      true,
		JSON:     true,
		Out:      &bytes.Buffer{},
	})
	if err != nil {
		t.Fatalf("second Setup: %v", err)
	}
	if len(runner.calls) != beforeCalls {
		t.Fatalf("second run executed commands: %d", len(runner.calls))
	}
	if after := snapshot(t, paths.Home); !equalSnapshots(before, after) {
		t.Fatal("second run changed files")
	}
	if !hasAction(second.Plan, "mcp", ActionNoop) {
		t.Fatalf("second plan = %+v, want noop", second.Plan)
	}
	if !hasAction(first.Plan, "mcp", ActionJSON) {
		t.Fatalf("first plan = %+v, want json", first.Plan)
	}
}

func TestSetupFailedWritePreservesOriginal(t *testing.T) {
	paths := Paths{Home: t.TempDir(), Cache: t.TempDir(), GOOS: "linux"}
	original := `{"mcpServers":{}}`
	writeFile(t, paths.CopilotConfig(), original)
	deps := setupDeps(paths, func(string) (string, error) { return "", errors.New("not found") })
	deps.FS = failFS{failWrite: true}
	_, err := Setup(context.Background(), SetupOptions{
		Deps:     deps,
		Hosts:    []Host{HostCopilot},
		Launcher: testLauncher(t),
		Yes:      true,
		JSON:     true,
		Out:      &bytes.Buffer{},
	})
	if !errors.Is(err, ErrSetupProblems) {
		t.Fatalf("err = %v, want ErrSetupProblems", err)
	}
	got, _ := os.ReadFile(paths.CopilotConfig())
	if string(got) != original {
		t.Fatalf("original changed: %s", got)
	}
}

func TestSetupJSONReportCarriesNoSecretValues(t *testing.T) {
	home := t.TempDir()
	paths := Paths{Home: home, Cache: t.TempDir(), GOOS: "linux"}
	writeFile(t, paths.CopilotConfig(), `{"mcpServers":{}}`)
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
	const sentinel = "sk-sentinel-991122"
	if _, err := store.PutSecret(ctx, "my-api", "staging", "API_KEY", sentinel); err != nil {
		t.Fatalf("PutSecret: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	out := &bytes.Buffer{}
	deps := setupDeps(paths, func(string) (string, error) { return "", errors.New("not found") })
	_, err = Setup(context.Background(), SetupOptions{
		Deps:      deps,
		Hosts:     []Host{HostCopilot},
		Launcher:  testLauncher(t),
		VaultPath: vault,
		Yes:       true,
		JSON:      true,
		Out:       out,
	})
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if strings.Contains(out.String(), sentinel) {
		t.Fatalf("secret leaked into report: %s", out.String())
	}
	var decoded map[string]any
	if err := json.Unmarshal(out.Bytes(), &decoded); err != nil {
		t.Fatalf("report is not JSON: %v", err)
	}
	if _, ok := decoded["vault"]; !ok {
		t.Fatalf("report missing vault: %s", out.String())
	}
}

func TestSetupWithoutVaultReportsNextStep(t *testing.T) {
	paths := Paths{Home: t.TempDir(), Cache: t.TempDir(), GOOS: "linux"}
	writeFile(t, paths.CodexConfig(), "")
	deps := setupDeps(paths, allHostLookPath)
	report, err := Setup(context.Background(), SetupOptions{
		Deps:     deps,
		Hosts:    []Host{HostCodex},
		Launcher: testLauncher(t),
		Yes:      true,
		JSON:     true,
		Out:      &bytes.Buffer{},
	})
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if report.Vault.Exists {
		t.Fatal("vault should be missing")
	}
	if !strings.Contains(strings.Join(report.NextSteps, " "), "blindenv ui") {
		t.Fatalf("next steps = %v", report.NextSteps)
	}
}

func TestSetupLockBusy(t *testing.T) {
	paths := Paths{Home: t.TempDir(), Cache: t.TempDir(), GOOS: "linux"}
	writeFile(t, paths.CopilotConfig(), `{"mcpServers":{}}`)
	lock, err := AcquireLock(paths, time.Now)
	if err != nil {
		t.Fatalf("AcquireLock: %v", err)
	}
	defer lock.Release()
	deps := setupDeps(paths, func(string) (string, error) { return "", errors.New("not found") })
	_, err = Setup(context.Background(), SetupOptions{
		Deps:     deps,
		Hosts:    []Host{HostCopilot},
		Launcher: testLauncher(t),
		Yes:      true,
		JSON:     true,
		Out:      &bytes.Buffer{},
	})
	if !errors.Is(err, ErrBusy) {
		t.Fatalf("err = %v, want ErrBusy", err)
	}
}

func TestSetupNoHostsDetected(t *testing.T) {
	paths := Paths{Home: t.TempDir(), Cache: t.TempDir(), GOOS: "linux"}
	deps := setupDeps(paths, func(string) (string, error) { return "", errors.New("not found") })
	out := &bytes.Buffer{}
	report, err := Setup(context.Background(), SetupOptions{
		Deps:     deps,
		Launcher: testLauncher(t),
		JSON:     true,
		Out:      out,
	})
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if len(report.NextSteps) == 0 || !strings.Contains(report.NextSteps[0], "No supported agent") {
		t.Fatalf("next steps = %v", report.NextSteps)
	}
}

func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		out[path] = string(data)
		return nil
	})
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	return out
}

func equalSnapshots(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for key, value := range a {
		if b[key] != value {
			return false
		}
	}
	return true
}

func hasAction(lines []PlanLine, kind, action string) bool {
	for _, line := range lines {
		if line.Kind == kind && line.Action == action {
			return true
		}
	}
	return false
}

func testLauncher(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "blindenv")
}
