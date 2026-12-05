package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"github.com/tailscale/hujson"
)

// InspectResult is the read-only view of a host's BlindEnv entry.
type InspectResult struct {
	Path  string
	Entry Entry
	Found bool
}

func inspectClaude(fsys FS, paths Paths) (InspectResult, error) {
	path := paths.ClaudeConfig()
	root, err := readJSONObject(fsys, path)
	if err != nil {
		return InspectResult{Path: path}, err
	}
	servers, _ := asMap(root["mcpServers"])
	return inspectJSONServers(path, servers)
}

func inspectCopilot(fsys FS, paths Paths) (InspectResult, error) {
	path := paths.CopilotConfig()
	root, err := readJSONObject(fsys, path)
	if err != nil {
		return InspectResult{Path: path}, err
	}
	servers, _ := asMap(root["mcpServers"])
	return inspectJSONServers(path, servers)
}

func inspectJSONServers(path string, servers map[string]any) (InspectResult, error) {
	raw, ok := asMap(servers["blindenv"])
	if !ok {
		return InspectResult{Path: path, Found: false}, nil
	}
	entry, err := entryFromRaw(raw)
	if err != nil {
		return InspectResult{Path: path}, fmt.Errorf("%s: %w", path, err)
	}
	return InspectResult{Path: path, Entry: entry, Found: true}, nil
}

func inspectOpenCode(fsys FS, paths Paths) (InspectResult, error) {
	candidates := paths.OpenCodeConfigCandidates()
	var firstExisting string
	for _, path := range candidates {
		data, err := fsys.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return InspectResult{Path: path}, err
		}
		if firstExisting == "" {
			firstExisting = path
		}
		standard, err := hujson.Standardize(data)
		if err != nil {
			return InspectResult{Path: path}, fmt.Errorf("%s: %w", path, err)
		}
		var root map[string]any
		if err := json.Unmarshal(standard, &root); err != nil {
			return InspectResult{Path: path}, fmt.Errorf("%s: %w", path, err)
		}
		mcp, _ := asMap(root["mcp"])
		servers, _ := asMap(mcp["servers"])
		if raw, ok := asMap(servers["blindenv"]); ok {
			entry, err := entryFromOpenCodeRaw(raw)
			if err != nil {
				return InspectResult{Path: path}, fmt.Errorf("%s: %w", path, err)
			}
			return InspectResult{Path: path, Entry: entry, Found: true}, nil
		}
		if raw, ok := asMap(mcp["blindenv"]); ok {
			entry, err := entryFromOpenCodeRaw(raw)
			if err != nil {
				return InspectResult{Path: path}, fmt.Errorf("%s: %w", path, err)
			}
			return InspectResult{Path: path, Entry: entry, Found: true}, nil
		}
	}
	if firstExisting != "" {
		return InspectResult{Path: firstExisting, Found: false}, nil
	}
	return InspectResult{Path: candidates[0], Found: false}, nil
}

func inspectCodex(fsys FS, paths Paths) (InspectResult, error) {
	path := paths.CodexConfig()
	data, err := fsys.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return InspectResult{Path: path, Found: false}, nil
	}
	if err != nil {
		return InspectResult{Path: path}, err
	}
	var root map[string]any
	if err := toml.Unmarshal(data, &root); err != nil {
		return InspectResult{Path: path}, fmt.Errorf("%s: %w", path, err)
	}
	servers, _ := asMap(root["mcp_servers"])
	raw, ok := asMap(servers["blindenv"])
	if !ok {
		return InspectResult{Path: path, Found: false}, nil
	}
	entry, err := entryFromRaw(raw)
	if err != nil {
		return InspectResult{Path: path}, fmt.Errorf("%s: %w", path, err)
	}
	return InspectResult{Path: path, Entry: entry, Found: true}, nil
}

func entryFromOpenCodeRaw(raw map[string]any) (Entry, error) {
	command, args, err := commandAndArgs(raw["command"], raw["args"])
	if err != nil {
		return Entry{}, err
	}
	env := stringMap(raw["environment"])
	for k, v := range stringMap(raw["env"]) {
		env[k] = v
	}
	return Entry{Command: command, Args: args, Env: env}, nil
}

func entryFromRaw(raw map[string]any) (Entry, error) {
	command, args, err := commandAndArgs(raw["command"], raw["args"])
	if err != nil {
		return Entry{}, err
	}
	return Entry{Command: command, Args: args, Env: stringMap(raw["env"])}, nil
}

func commandAndArgs(commandRaw, argsRaw any) (string, []string, error) {
	var command string
	var args []string
	switch c := commandRaw.(type) {
	case string:
		command = strings.TrimSpace(c)
	case []any:
		parts := stringSlice(c)
		if len(parts) > 0 {
			command = parts[0]
			args = append(args, parts[1:]...)
		}
	case []string:
		if len(c) > 0 {
			command = c[0]
			args = append(args, c[1:]...)
		}
	}
	args = append(args, stringSlice(argsRaw)...)
	if command == "" {
		return "", nil, errors.New("blindenv entry has no command")
	}
	return command, args, nil
}

func readJSONObject(fsys FS, path string) (map[string]any, error) {
	data, err := fsys.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]any{}, nil
	}
	if err != nil {
		return nil, err
	}
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if root == nil {
		root = map[string]any{}
	}
	return root, nil
}

func asMap(value any) (map[string]any, bool) {
	m, ok := value.(map[string]any)
	return m, ok
}

func stringSlice(value any) []string {
	var out []string
	switch v := value.(type) {
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
	case []string:
		out = append(out, v...)
	case string:
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

func stringMap(value any) map[string]string {
	out := map[string]string{}
	switch v := value.(type) {
	case map[string]any:
		for key, item := range v {
			if s, ok := item.(string); ok {
				out[key] = s
			}
		}
	case map[string]string:
		for key, item := range v {
			out[key] = item
		}
	}
	return out
}
