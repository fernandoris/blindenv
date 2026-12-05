package main

import (
	"strings"
	"testing"
)

func TestSetupHelpListsFlags(t *testing.T) {
	out, errOut, err := captureStdStreams(t, func() error {
		return run([]string{"setup", "--help"})
	})
	if err != nil {
		t.Fatalf("setup --help: %v", err)
	}
	text := out + errOut
	for _, flag := range []string{"-dry-run", "-json", "-agents", "-project", "-environment", "-print", "-force", "-yes"} {
		if !strings.Contains(text, flag) {
			t.Errorf("setup help missing %s:\n%s", flag, text)
		}
	}
}

func TestSetupRejectsUnknownAgentBeforeWriting(t *testing.T) {
	if err := run([]string{"setup", "--agents", "bogus", "--yes"}); err == nil {
		t.Fatal("expected an unknown-agent error")
	}
}

func TestHelpListsSetup(t *testing.T) {
	out, err := captureStdout(t, func() error { return run([]string{"--help"}) })
	if err != nil {
		t.Fatalf("help: %v", err)
	}
	if !strings.Contains(out, "blindenv setup") {
		t.Fatalf("help does not list setup:\n%s", out)
	}
	if !strings.Contains(out, "blindenv doctor") {
		t.Fatalf("help does not list doctor:\n%s", out)
	}
}
