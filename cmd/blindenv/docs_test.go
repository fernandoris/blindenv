package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDocumentedSetupAndDoctorCommands(t *testing.T) {
	readme, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatalf("read README: %v", err)
	}
	guide, err := os.ReadFile("../../docs/agents/setup.md")
	if err != nil {
		t.Fatalf("read agent guide: %v", err)
	}
	docs := string(readme) + "\n" + string(guide)
	for _, command := range []string{
		"blindenv setup --dry-run",
		"blindenv setup",
		"blindenv setup --agents opencode,claude --yes",
		"blindenv setup --project my-api --environment staging",
		"blindenv setup --print",
		"blindenv doctor",
		"blindenv doctor --json",
	} {
		if !strings.Contains(docs, command) {
			t.Errorf("documentation is missing command %q", command)
		}
	}

	home := setTempHome(t)
	emptyPath := t.TempDir()
	t.Setenv("PATH", emptyPath)
	t.Setenv(EnvVault, filepath.Join(home, "missing.db"))

	for _, args := range [][]string{
		{"setup", "--dry-run"},
		{"setup", "--print"},
		{"setup", "--yes"},
		{"setup", "--agents", "opencode,claude", "--yes"},
		{"setup", "--project", "my-api", "--environment", "staging", "--dry-run"},
	} {
		if _, err := captureStdout(t, func() error { return run(args) }); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}
	for _, args := range [][]string{
		{"doctor"},
		{"doctor", "--json"},
	} {
		_, err := captureStdout(t, func() error { return run(args) })
		var ee *exitError
		if !errors.As(err, &ee) || ee.code != 1 {
			t.Fatalf("%v: err = %v, want exit code 1", args, err)
		}
	}
}
