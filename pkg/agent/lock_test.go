package agent

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestAcquireLockRejectsConcurrentAndReleases(t *testing.T) {
	paths := Paths{Home: t.TempDir(), Cache: t.TempDir(), GOOS: "linux"}
	lock, err := AcquireLock(paths, time.Now)
	if err != nil {
		t.Fatalf("AcquireLock: %v", err)
	}
	if _, err := AcquireLock(paths, time.Now); !errors.Is(err, ErrBusy) {
		t.Fatalf("second lock err = %v, want ErrBusy", err)
	}
	lock.Release()
	second, err := AcquireLock(paths, time.Now)
	if err != nil {
		t.Fatalf("lock after release: %v", err)
	}
	second.Release()
}

func TestAcquireLockReclaimsStale(t *testing.T) {
	paths := Paths{Home: t.TempDir(), Cache: t.TempDir(), GOOS: "linux"}
	path := paths.SetupLockPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	old := time.Now().Add(-time.Hour).Unix()
	if err := os.WriteFile(path, []byte("pid=1\ntime="+itoa(old)+"\n"), 0o600); err != nil {
		t.Fatalf("write lock: %v", err)
	}
	lock, err := AcquireLock(paths, time.Now)
	if err != nil {
		t.Fatalf("AcquireLock stale: %v", err)
	}
	lock.Release()
}

func TestAcquireLockConcurrentRuns(t *testing.T) {
	paths := Paths{Home: t.TempDir(), Cache: t.TempDir(), GOOS: "linux"}
	lock, err := AcquireLock(paths, time.Now)
	if err != nil {
		t.Fatalf("AcquireLock: %v", err)
	}
	busy := make(chan error, 1)
	go func() {
		_, err := AcquireLock(paths, time.Now)
		busy <- err
	}()
	if err := <-busy; !errors.Is(err, ErrBusy) {
		t.Fatalf("concurrent lock err = %v, want ErrBusy", err)
	}
	lock.Release()
	after, err := AcquireLock(paths, time.Now)
	if err != nil {
		t.Fatalf("lock after release: %v", err)
	}
	after.Release()
}

func TestVerifierEnvReplacesUserVault(t *testing.T) {
	env := envWith([]string{"BLINDENV_VAULT=/user/vault.db", "OTHER=1"}, map[string]string{
		"BLINDENV_VAULT": "/tmp/verify.db",
	})
	for _, value := range env {
		if value == "BLINDENV_VAULT=/user/vault.db" {
			t.Fatal("user vault was not replaced")
		}
	}
}

func TestStdioVerifierFailedLauncher(t *testing.T) {
	entry := Entry{Command: filepath.Join(t.TempDir(), "missing-blindenv"), Args: []string{"mcp"}}
	_, err := (StdioVerifier{Timeout: 200 * time.Millisecond}).Verify(context.Background(), entry)
	if err == nil {
		t.Fatal("expected a failed launcher error")
	}
}

func TestStdioVerifierTimeout(t *testing.T) {
	if os.PathSeparator == '\\' {
		t.Skip("shell sleep is not portable to Windows")
	}
	entry := Entry{Command: "sh", Args: []string{"-c", "sleep 5"}}
	start := time.Now()
	_, err := (StdioVerifier{Timeout: 100 * time.Millisecond}).Verify(context.Background(), entry)
	if err == nil {
		t.Fatal("expected a timeout error")
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("verifier did not honor timeout: %s", elapsed)
	}
}

func itoa(v int64) string {
	return strconv.FormatInt(v, 10)
}
