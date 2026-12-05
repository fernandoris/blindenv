package main

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestDoctorHelpListsJSON(t *testing.T) {
	out, errOut, err := captureStdStreams(t, func() error {
		return run([]string{"doctor", "--help"})
	})
	if err != nil {
		t.Fatalf("doctor --help: %v", err)
	}
	if !strings.Contains(out+errOut, "-json") {
		t.Fatalf("doctor help missing -json:\n%s", out+errOut)
	}
}

func TestDoctorJSONMissingVaultExitsNonZero(t *testing.T) {
	home := setTempHome(t)
	vault := filepath.Join(home, "missing.db")
	t.Setenv(EnvVault, vault)
	out, err := captureStdout(t, func() error {
		return run([]string{"doctor", "--json"})
	})
	var ee *exitError
	if !errors.As(err, &ee) || ee.code != 1 {
		t.Fatalf("err = %v, want exit code 1", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal([]byte(out), &decoded); err != nil {
		t.Fatalf("doctor output is not JSON: %v\n%s", err, out)
	}
	if decoded["ok"] != false {
		t.Fatalf("ok = %v, want false", decoded["ok"])
	}
}
