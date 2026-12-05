package agent

import (
	"errors"
	"strings"
	"testing"
)

func TestBuildPlanMatchingEntryIsNoop(t *testing.T) {
	paths := Paths{Home: t.TempDir(), GOOS: "linux"}
	entry := PlannedEntry("/bin/blindenv", HostClaude, "", "")
	writeFile(t, paths.ClaudeConfig(), `{"mcpServers":{"blindenv":{"command":"/bin/blindenv","args":["mcp"],"env":{"BLINDENV_CLIENT":"claude"}}}}`)
	plan := BuildPlan(PlanOptions{
		Paths:    paths,
		Hosts:    []Host{HostClaude},
		Explicit: true,
		Launcher: "/bin/blindenv",
		FS:       OSFS{},
		LookPath: func(string) (string, error) { return "/usr/bin/claude", nil },
	})
	if len(plan.Changes) == 0 || plan.Changes[0].Action != ActionNoop {
		t.Fatalf("plan = %+v, want noop", plan.Changes)
	}
	if plan.HasProblems() {
		t.Fatal("unexpected problems")
	}
	_ = entry
}

func TestBuildPlanConflictWithoutForce(t *testing.T) {
	paths := Paths{Home: t.TempDir(), GOOS: "linux"}
	writeFile(t, paths.ClaudeConfig(), `{"mcpServers":{"blindenv":{"command":"/other/blindenv","args":["mcp"]}}}`)
	plan := BuildPlan(PlanOptions{
		Paths:    paths,
		Hosts:    []Host{HostClaude},
		Explicit: true,
		Launcher: "/bin/blindenv",
		FS:       OSFS{},
		LookPath: func(string) (string, error) { return "/usr/bin/claude", nil },
	})
	if len(plan.Changes) == 0 || plan.Changes[0].Action != ActionConflict {
		t.Fatalf("plan = %+v, want conflict", plan.Changes)
	}
	if !plan.HasProblems() {
		t.Fatal("conflict should be a problem")
	}
}

func TestBuildPlanForceUsesNativeCLI(t *testing.T) {
	paths := Paths{Home: t.TempDir(), GOOS: "linux"}
	writeFile(t, paths.ClaudeConfig(), `{"mcpServers":{"blindenv":{"command":"/other/blindenv","args":["mcp"]}}}`)
	plan := BuildPlan(PlanOptions{
		Paths:    paths,
		Hosts:    []Host{HostClaude},
		Explicit: true,
		Launcher: "/bin/blindenv",
		Force:    true,
		FS:       OSFS{},
		LookPath: func(string) (string, error) { return "/usr/bin/claude", nil },
	})
	if len(plan.Changes) == 0 || plan.Changes[0].Action != ActionNative {
		t.Fatalf("plan = %+v, want native", plan.Changes)
	}
	if plan.Changes[0].Command.Name != "/usr/bin/claude" {
		t.Fatalf("command = %+v", plan.Changes[0].Command)
	}
}

func TestBuildPlanUninspectableDegradesToManual(t *testing.T) {
	paths := Paths{Home: t.TempDir(), GOOS: "linux"}
	writeFile(t, paths.ClaudeConfig(), `{`)
	plan := BuildPlan(PlanOptions{
		Paths:    paths,
		Hosts:    []Host{HostClaude},
		Explicit: true,
		Launcher: "/bin/blindenv",
		FS:       OSFS{},
		LookPath: func(string) (string, error) { return "/usr/bin/claude", nil },
	})
	if len(plan.Changes) == 0 || plan.Changes[0].Action != ActionManual {
		t.Fatalf("plan = %+v, want manual", plan.Changes)
	}
	if plan.Changes[0].Error == "" {
		t.Fatal("manual fallback should retain the inspection error")
	}
	if !strings.Contains(plan.Changes[0].Snippet, paths.ClaudeConfig()) {
		t.Fatalf("snippet missing path: %s", plan.Changes[0].Snippet)
	}
}

func TestBuildPlanPrintOnlyForTOML(t *testing.T) {
	paths := Paths{Home: t.TempDir(), GOOS: "linux"}
	writeFile(t, paths.CodexConfig(), `[mcp_servers.blindenv]
command = "/other/blindenv"
args = ["mcp"]
`)
	plan := BuildPlan(PlanOptions{
		Paths:    paths,
		Hosts:    []Host{HostCodex},
		Explicit: true,
		Launcher: "/bin/blindenv",
		Force:    true,
		FS:       OSFS{},
		LookPath: func(string) (string, error) { return "", errors.New("not found") },
	})
	if len(plan.Changes) == 0 || plan.Changes[0].Action != ActionManual {
		t.Fatalf("plan = %+v, want manual", plan.Changes)
	}
	if !strings.Contains(plan.Changes[0].Snippet, "[mcp_servers.blindenv]") {
		t.Fatalf("snippet = %s", plan.Changes[0].Snippet)
	}
}
