package agent

import (
	"os"
)

// LookPathFunc resolves an executable name on PATH.
type LookPathFunc func(string) (string, error)

// Detection describes whether a host is present and how to launch it.
type Detection struct {
	Host        Host
	Detected    bool
	CLI         string
	ConfigPath  string
	ConfigFound bool
}

// Adapter describes one supported agent host.
type Adapter interface {
	Host() Host
	ConfigPaths(paths Paths) []string
	ConfigPath(paths Paths) string
	Detect(fsys FS, paths Paths, lookPath LookPathFunc) Detection
	Inspect(fsys FS, paths Paths) (InspectResult, error)
	NativeCommand(cli string, entry Entry) Command
	JSONFallback(paths Paths) (path string, ok bool)
	ManualSnippet(paths Paths, entry Entry) string
}

type hostAdapter struct {
	host        Host
	configPaths func(Paths) []string
	inspect     func(FS, Paths) (InspectResult, error)
	native      func(string, Entry) Command
	jsonPath    func(Paths) (string, bool)
	manual      func(Paths, Entry) string
}

func (a hostAdapter) Host() Host { return a.host }

func (a hostAdapter) ConfigPaths(paths Paths) []string { return a.configPaths(paths) }

func (a hostAdapter) ConfigPath(paths Paths) string {
	for _, path := range a.configPaths(paths) {
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return a.configPaths(paths)[0]
}

func (a hostAdapter) Detect(fsys FS, paths Paths, lookPath LookPathFunc) Detection {
	result := Detection{Host: a.host, ConfigPath: a.ConfigPath(paths)}
	if lookPath != nil {
		if cli, err := lookPath(string(a.host)); err == nil && cli != "" {
			result.CLI = cli
			result.Detected = true
		}
	}
	for _, path := range a.configPaths(paths) {
		if _, err := fsys.Stat(path); err == nil {
			result.ConfigFound = true
			result.Detected = true
			result.ConfigPath = path
			break
		}
	}
	return result
}

func (a hostAdapter) Inspect(fsys FS, paths Paths) (InspectResult, error) {
	return a.inspect(fsys, paths)
}

func (a hostAdapter) NativeCommand(cli string, entry Entry) Command { return a.native(cli, entry) }

func (a hostAdapter) JSONFallback(paths Paths) (string, bool) { return a.jsonPath(paths) }

func (a hostAdapter) ManualSnippet(paths Paths, entry Entry) string { return a.manual(paths, entry) }

// Adapters returns the supported adapters in a stable order.
func Adapters() []Adapter {
	return []Adapter{
		hostAdapter{
			host:        HostOpenCode,
			configPaths: func(p Paths) []string { return p.OpenCodeConfigCandidates() },
			inspect:     inspectOpenCode,
			native:      openCodeMCPAdd,
			jsonPath:    func(Paths) (string, bool) { return "", false },
			manual:      openCodeSnippet,
		},
		hostAdapter{
			host: HostClaude,
			configPaths: func(p Paths) []string {
				return []string{p.ClaudeConfig()}
			},
			inspect:  inspectClaude,
			native:   claudeMCPAdd,
			jsonPath: func(Paths) (string, bool) { return "", false },
			manual:   claudeSnippet,
		},
		hostAdapter{
			host: HostCodex,
			configPaths: func(p Paths) []string {
				return []string{p.CodexConfig()}
			},
			inspect:  inspectCodex,
			native:   codexMCPAdd,
			jsonPath: func(Paths) (string, bool) { return "", false },
			manual:   codexSnippet,
		},
		hostAdapter{
			host: HostCopilot,
			configPaths: func(p Paths) []string {
				return []string{p.CopilotConfig()}
			},
			inspect:  inspectCopilot,
			native:   copilotMCPAdd,
			jsonPath: func(p Paths) (string, bool) { return p.CopilotConfig(), true },
			manual:   copilotSnippet,
		},
	}
}

// AdapterFor returns the adapter for a host.
func AdapterFor(host Host) (Adapter, bool) {
	for _, adapter := range Adapters() {
		if adapter.Host() == host {
			return adapter, true
		}
	}
	return nil, false
}
