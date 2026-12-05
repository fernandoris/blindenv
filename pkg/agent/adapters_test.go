package agent

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

type failFS struct {
	OSFS
	failWrite  bool
	failBackup bool
}

func (f failFS) WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	if f.failWrite {
		return errors.New("simulated write failure")
	}
	return f.OSFS.WriteFileAtomic(path, data, perm)
}

func (f failFS) Backup(path string) (string, error) {
	if f.failBackup {
		return "", errors.New("simulated backup failure")
	}
	return f.OSFS.Backup(path)
}

type fakeInfo struct {
	name string
	mode os.FileMode
	dir  bool
}

func (f fakeInfo) Name() string       { return f.name }
func (f fakeInfo) Size() int64        { return 0 }
func (f fakeInfo) Mode() os.FileMode  { return f.mode }
func (f fakeInfo) ModTime() time.Time { return time.Time{} }
func (f fakeInfo) IsDir() bool        { return f.dir }
func (f fakeInfo) Sys() any           { return nil }

func TestAdaptersRegistry(t *testing.T) {
	adapters := Adapters()
	if len(adapters) != 4 {
		t.Fatalf("adapters = %d, want 4", len(adapters))
	}
	seen := map[Host]bool{}
	for _, adapter := range adapters {
		if !adapter.Host().Valid() {
			t.Fatalf("invalid host %q", adapter.Host())
		}
		if seen[adapter.Host()] {
			t.Fatalf("duplicate host %q", adapter.Host())
		}
		seen[adapter.Host()] = true
		if found, ok := AdapterFor(adapter.Host()); !ok || found.Host() != adapter.Host() {
			t.Fatalf("AdapterFor(%q) failed", adapter.Host())
		}
	}
}

func TestDetectHosts(t *testing.T) {
	paths := Paths{Home: t.TempDir(), GOOS: "linux"}
	if err := os.WriteFile(paths.ClaudeConfig(), []byte(`{"mcpServers":{}}`), 0o600); err != nil {
		t.Fatalf("write claude config: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(paths.CopilotConfig()), 0o700); err != nil {
		t.Fatalf("mkdir copilot: %v", err)
	}
	if err := os.WriteFile(paths.CopilotConfig(), []byte(`{"mcpServers":{}}`), 0o600); err != nil {
		t.Fatalf("write copilot config: %v", err)
	}
	if _, err := os.Stat(paths.VaultPath()); !os.IsNotExist(err) {
		t.Fatalf("expected no vault, stat err = %v", err)
	}
	lookPath := func(name string) (string, error) {
		if name == "opencode" {
			return "/usr/local/bin/opencode", nil
		}
		return "", errors.New("not found")
	}
	fsys := OSFS{}

	openCode, _ := AdapterFor(HostOpenCode)
	if got := openCode.Detect(fsys, paths, lookPath); !got.Detected || got.CLI == "" {
		t.Fatalf("opencode detection = %+v", got)
	}
	claude, _ := AdapterFor(HostClaude)
	if got := claude.Detect(fsys, paths, lookPath); !got.Detected || got.CLI != "" || !got.ConfigFound {
		t.Fatalf("claude detection = %+v", got)
	}
	codex, _ := AdapterFor(HostCodex)
	if got := codex.Detect(fsys, paths, lookPath); got.Detected {
		t.Fatalf("codex detection = %+v, want absent", got)
	}
	copilot, _ := AdapterFor(HostCopilot)
	if got := copilot.Detect(fsys, paths, lookPath); !got.Detected || !got.ConfigFound {
		t.Fatalf("copilot detection = %+v", got)
	}
}

func TestInspectHostConfigurations(t *testing.T) {
	t.Run("claude", func(t *testing.T) {
		paths := Paths{Home: t.TempDir(), GOOS: "linux"}
		writeFile(t, paths.ClaudeConfig(), `{
  "other": true,
  "mcpServers": {
    "blindenv": {"command": "/bin/blindenv", "args": ["mcp"], "env": {"BLINDENV_CLIENT": "claude"}}
  }
}`)
		adapter, _ := AdapterFor(HostClaude)
		got, err := adapter.Inspect(OSFS{}, paths)
		if err != nil {
			t.Fatalf("inspect: %v", err)
		}
		if !got.Found || got.Entry.Command != "/bin/blindenv" || got.Entry.EnvValue("BLINDENV_CLIENT") != "claude" {
			t.Fatalf("inspect = %+v", got)
		}
	})

	t.Run("opencode v2 jsonc", func(t *testing.T) {
		paths := Paths{Home: t.TempDir(), GOOS: "linux"}
		writeFile(t, paths.OpenCodeConfigCandidates()[1], `{
  // v2 shape
  "mcp": {
    "servers": {
      "blindenv": {
        "type": "local",
        "command": ["/bin/blindenv", "mcp"],
        "environment": {"BLINDENV_CLIENT": "opencode"},
      },
    },
  },
}`)
		adapter, _ := AdapterFor(HostOpenCode)
		got, err := adapter.Inspect(OSFS{}, paths)
		if err != nil {
			t.Fatalf("inspect: %v", err)
		}
		if !got.Found || got.Entry.Command != "/bin/blindenv" || !reflect.DeepEqual(got.Entry.Args, []string{"mcp"}) {
			t.Fatalf("inspect = %+v", got)
		}
	})

	t.Run("opencode v1 json", func(t *testing.T) {
		paths := Paths{Home: t.TempDir(), GOOS: "linux"}
		writeFile(t, paths.OpenCodeConfigCandidates()[0], `{
  "mcp": {"blindenv": {"type": "local", "command": ["/bin/blindenv", "mcp"]}}
}`)
		adapter, _ := AdapterFor(HostOpenCode)
		got, err := adapter.Inspect(OSFS{}, paths)
		if err != nil {
			t.Fatalf("inspect: %v", err)
		}
		if !got.Found {
			t.Fatal("v1 entry not found")
		}
	})

	t.Run("codex", func(t *testing.T) {
		paths := Paths{Home: t.TempDir(), GOOS: "linux"}
		writeFile(t, paths.CodexConfig(), `[mcp_servers.blindenv]
command = "/bin/blindenv"
args = ["mcp"]

[mcp_servers.blindenv.env]
BLINDENV_CLIENT = "codex"
`)
		adapter, _ := AdapterFor(HostCodex)
		got, err := adapter.Inspect(OSFS{}, paths)
		if err != nil {
			t.Fatalf("inspect: %v", err)
		}
		if !got.Found || got.Entry.EnvValue("BLINDENV_CLIENT") != "codex" {
			t.Fatalf("inspect = %+v", got)
		}
	})

	for _, tc := range []struct {
		name string
		host Host
		path func(Paths) string
		body string
	}{
		{"claude malformed", HostClaude, func(p Paths) string { return p.ClaudeConfig() }, `{`},
		{"codex malformed", HostCodex, func(p Paths) string { return p.CodexConfig() }, `[mcp_servers.blindenv`},
		{"opencode malformed", HostOpenCode, func(p Paths) string { return p.OpenCodeConfigCandidates()[1] }, `{ "mcp": `},
	} {
		t.Run(tc.name, func(t *testing.T) {
			paths := Paths{Home: t.TempDir(), GOOS: "linux"}
			writeFile(t, tc.path(paths), tc.body)
			adapter, _ := AdapterFor(tc.host)
			if _, err := adapter.Inspect(OSFS{}, paths); err == nil {
				t.Fatal("expected an inspection error")
			}
		})
	}
}

func TestNativeCommandBuilders(t *testing.T) {
	entry := Entry{
		Command: "/opt/blindenv",
		Args:    []string{"mcp"},
		Env: map[string]string{
			"BLINDENV_CLIENT":  "x",
			"BLINDENV_PROJECT": "proj",
		},
	}
	tests := []struct {
		host Host
		want []string
	}{
		{HostClaude, []string{"mcp", "add", "--scope", "user", "--transport", "stdio", "blindenv", "--env", "BLINDENV_CLIENT=x", "--env", "BLINDENV_PROJECT=proj", "--", "/opt/blindenv", "mcp"}},
		{HostCodex, []string{"mcp", "add", "blindenv", "--env", "BLINDENV_CLIENT=x", "--env", "BLINDENV_PROJECT=proj", "--", "/opt/blindenv", "mcp"}},
		{HostOpenCode, []string{"mcp", "add", "--global", "--env", "BLINDENV_CLIENT=x", "--env", "BLINDENV_PROJECT=proj", "blindenv", "--", "/opt/blindenv", "mcp"}},
		{HostCopilot, []string{"mcp", "add", "--env", "BLINDENV_CLIENT=x", "--env", "BLINDENV_PROJECT=proj", "blindenv", "--", "/opt/blindenv", "mcp"}},
	}
	for _, tc := range tests {
		t.Run(string(tc.host), func(t *testing.T) {
			adapter, _ := AdapterFor(tc.host)
			got := adapter.NativeCommand("/usr/bin/"+string(tc.host), entry)
			if got.Name != "/usr/bin/"+string(tc.host) {
				t.Fatalf("command = %q", got.Name)
			}
			if !reflect.DeepEqual(got.Args, tc.want) {
				t.Fatalf("args = %#v, want %#v", got.Args, tc.want)
			}
		})
	}
}

func TestMergeJSONEntry(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mcp-config.json")
	writeFile(t, path, `{"mcpServers":{"other":{"command":"other"}},"unknown":true}`)
	entry := Entry{Command: "/bin/blindenv", Args: []string{"mcp"}, Env: map[string]string{"BLINDENV_CLIENT": "copilot"}}
	backup, err := MergeJSONEntry(OSFS{}, path, entry, false)
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	if backup == "" {
		t.Fatal("expected a backup")
	}
	data, _ := os.ReadFile(path)
	text := string(data)
	if !strings.Contains(text, `"other"`) || !strings.Contains(text, `"unknown"`) || !strings.Contains(text, `"blindenv"`) {
		t.Fatalf("merge lost data: %s", text)
	}
	if _, err := os.Stat(path + ".blindenv.bak"); err != nil {
		t.Fatalf("backup missing: %v", err)
	}
	changed := entry.WithEnv("BLINDENV_PROJECT", "other")
	if _, err := MergeJSONEntry(OSFS{}, path, changed, false); !errors.Is(err, ErrEntryConflict) {
		t.Fatalf("conflict err = %v", err)
	}
	if _, err := MergeJSONEntry(OSFS{}, path, changed, true); err != nil {
		t.Fatalf("force merge: %v", err)
	}
}

func TestMergeJSONEntryFailedWritePreservesOriginal(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mcp-config.json")
	original := []byte(`{"mcpServers":{}}`)
	writeFile(t, path, string(original))
	entry := Entry{Command: "/bin/blindenv", Args: []string{"mcp"}}
	if _, err := MergeJSONEntry(failFS{failWrite: true}, path, entry, false); err == nil {
		t.Fatal("expected a write error")
	}
	got, _ := os.ReadFile(path)
	if string(got) != string(original) {
		t.Fatalf("original changed: %s", got)
	}
}

func TestMergeJSONEntryNullRootAndServers(t *testing.T) {
	for _, body := range []string{"null", `{"mcpServers":null}`} {
		dir := t.TempDir()
		path := filepath.Join(dir, "mcp-config.json")
		writeFile(t, path, body)
		if _, err := MergeJSONEntry(OSFS{}, path, Entry{Command: "/bin/blindenv", Args: []string{"mcp"}}, false); err != nil {
			t.Fatalf("merge %q: %v", body, err)
		}
		var decoded map[string]any
		if err := json.Unmarshal(mustReadTest(t, path), &decoded); err != nil {
			t.Fatalf("merge %q produced invalid JSON: %v", body, err)
		}
	}
}

func mustReadTest(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return data
}

func TestManualSnippets(t *testing.T) {
	paths := Paths{Home: t.TempDir(), GOOS: "linux"}
	entry := Entry{Command: "/bin/blindenv", Args: []string{"mcp"}, Env: map[string]string{"BLINDENV_CLIENT": "x"}}
	for _, adapter := range Adapters() {
		snippet := adapter.ManualSnippet(paths, entry)
		if !strings.Contains(snippet, adapter.ConfigPath(paths)) {
			t.Errorf("%s snippet missing target path %s:\n%s", adapter.Host(), adapter.ConfigPath(paths), snippet)
		}
		if !strings.Contains(snippet, "blindenv") {
			t.Errorf("%s snippet missing blindenv:\n%s", adapter.Host(), snippet)
		}
	}
}

func TestResolveLauncher(t *testing.T) {
	home := t.TempDir()
	stable := filepath.Join(home, ".local", "bin", "blindenv")
	cellar := filepath.Join(t.TempDir(), "Cellar", "blindenv", "1.0", "bin", "blindenv")
	module := filepath.Join(t.TempDir(), "pkg", "mod", "github.com", "x", "blindenv")
	files := map[string]fakeInfo{
		stable: {name: "blindenv", mode: 0o755},
		cellar: {name: "blindenv", mode: 0o755},
		module: {name: "blindenv", mode: 0o755},
	}
	stat := func(path string) (os.FileInfo, error) {
		if info, ok := files[path]; ok {
			return info, nil
		}
		return nil, os.ErrNotExist
	}
	paths := Paths{Home: home, GOOS: "linux"}

	got, err := ResolveLauncher(LauncherOptions{
		Paths:      paths,
		LookPath:   func(string) (string, error) { return stable, nil },
		Executable: func() (string, error) { return module, nil },
		Stat:       stat,
	})
	if err != nil || got.Path != stable {
		t.Fatalf("stable launcher = %+v, %v", got, err)
	}

	got, err = ResolveLauncher(LauncherOptions{
		Paths:      paths,
		LookPath:   func(string) (string, error) { return cellar, nil },
		Executable: func() (string, error) { return module, nil },
		Stat:       stat,
	})
	if err != nil || got.Path != stable {
		t.Fatalf("preferred stable launcher = %+v, %v", got, err)
	}

	files = map[string]fakeInfo{cellar: {name: "blindenv", mode: 0o755}}
	got, err = ResolveLauncher(LauncherOptions{
		Paths:      paths,
		LookPath:   func(string) (string, error) { return cellar, nil },
		Executable: func() (string, error) { return module, nil },
		Stat:       stat,
	})
	if err != nil || got.Path != cellar || len(got.Warnings) == 0 {
		t.Fatalf("fallback launcher = %+v, %v", got, err)
	}
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}
