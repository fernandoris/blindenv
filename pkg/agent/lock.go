package agent

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ErrBusy reports that another setup process holds the user lock.
var ErrBusy = errors.New("another blindenv setup is running")

// Lock is the per-user setup lock.
type Lock struct {
	path string
	file *os.File
}

// AcquireLock takes the per-user setup lock. A lock older than ten minutes is
// treated as stale and reclaimed.
func AcquireLock(paths Paths, now func() time.Time) (*Lock, error) {
	if now == nil {
		now = time.Now
	}
	path := paths.SetupLockPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err == nil {
		lock := &Lock{path: path, file: file}
		_, _ = fmt.Fprintf(file, "pid=%d\ntime=%d\n", os.Getpid(), now().Unix())
		return lock, nil
	}
	if !errors.Is(err, os.ErrExist) {
		return nil, err
	}
	data, readErr := os.ReadFile(path)
	if readErr == nil && !staleLock(data, now()) {
		return nil, ErrBusy
	}
	if removeErr := os.Remove(path); removeErr != nil {
		return nil, ErrBusy
	}
	file, err = os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return nil, ErrBusy
		}
		return nil, err
	}
	lock := &Lock{path: path, file: file}
	_, _ = fmt.Fprintf(file, "pid=%d\ntime=%d\n", os.Getpid(), now().Unix())
	return lock, nil
}

func staleLock(data []byte, now time.Time) bool {
	for _, line := range strings.Split(string(data), "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok || key != "time" {
			continue
		}
		seconds, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return true
		}
		return now.Sub(time.Unix(seconds, 0)) > 10*time.Minute
	}
	return true
}

// Release releases the lock.
func (l *Lock) Release() {
	if l == nil {
		return
	}
	if l.file != nil {
		_ = l.file.Close()
	}
	_ = os.Remove(l.path)
}
