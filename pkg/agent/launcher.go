package agent

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Launcher is the stable binary path written into host entries.
type Launcher struct {
	Path     string
	Warnings []string
}

// LauncherOptions controls launcher resolution.
type LauncherOptions struct {
	Paths      Paths
	LookPath   LookPathFunc
	Executable func() (string, error)
	Stat       func(string) (os.FileInfo, error)
}

// ResolveLauncher prefers a package-manager shim over a version-specific
// build or Homebrew Cellar path.
func ResolveLauncher(opts LauncherOptions) (Launcher, error) {
	if opts.Stat == nil {
		opts.Stat = os.Stat
	}
	if opts.Executable == nil {
		opts.Executable = os.Executable
	}
	exe := opts.Paths.ExecutableName()

	var candidates []string
	if opts.LookPath != nil {
		if path, err := opts.LookPath(strings.TrimSuffix(exe, ".exe")); err == nil && path != "" {
			candidates = append(candidates, path)
		}
	}
	stableDirs := []string{
		filepath.Join(opts.Paths.Home, ".local", "bin"),
		"/opt/homebrew/bin",
		"/usr/local/bin",
	}
	if gobin := opts.Paths.env("GOBIN"); gobin != "" {
		stableDirs = append(stableDirs, gobin)
	}
	for _, dir := range stableDirs {
		candidates = append(candidates, filepath.Join(dir, exe))
	}
	if path, err := opts.Executable(); err == nil && path != "" {
		candidates = append(candidates, path)
	}

	var fallback string
	var warnings []string
	for _, candidate := range candidates {
		abs, err := filepath.Abs(candidate)
		if err != nil {
			continue
		}
		info, err := opts.Stat(abs)
		if err != nil || info.IsDir() {
			continue
		}
		if !isExecutable(info) {
			continue
		}
		if versionSpecific(abs) {
			if fallback == "" {
				fallback = abs
			}
			continue
		}
		return Launcher{Path: abs, Warnings: warnings}, nil
	}
	if fallback != "" {
		warnings = append(warnings, fmt.Sprintf("using version-specific launcher path %s; install BlindEnv through a package manager for a stable path", fallback))
		return Launcher{Path: fallback, Warnings: warnings}, nil
	}
	return Launcher{}, errors.New("could not resolve a blindenv executable; install BlindEnv on PATH or pass a launcher path")
}

func isExecutable(info os.FileInfo) bool {
	if info == nil {
		return false
	}
	if info.Mode()&0o111 != 0 {
		return true
	}
	// Windows executable files do not carry a Unix execute bit.
	return strings.EqualFold(filepath.Ext(info.Name()), ".exe")
}

func versionSpecific(path string) bool {
	normalized := filepath.ToSlash(path)
	for _, marker := range []string{
		"/Cellar/",
		"/pkg/mod/",
		"/go-build",
		"/.cache/go-build/",
	} {
		if strings.Contains(normalized, marker) {
			return true
		}
	}
	return false
}
