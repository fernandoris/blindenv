package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
)

// ErrEntryConflict reports an existing blindenv entry that differs from the
// planned one.
var ErrEntryConflict = errors.New("existing blindenv entry differs from the planned entry")

// MergeJSONEntry installs a blindenv server entry into a JSON configuration.
// It preserves unrelated top-level keys and other MCP servers.
func MergeJSONEntry(fsys FS, path string, entry Entry, force bool) (string, error) {
	data, err := fsys.ReadFile(path)
	exists := err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	root := map[string]json.RawMessage{}
	if exists && len(data) > 0 {
		if err := json.Unmarshal(data, &root); err != nil {
			return "", fmt.Errorf("%s: %w", path, err)
		}
	}
	if root == nil {
		root = map[string]json.RawMessage{}
	}
	servers := map[string]json.RawMessage{}
	if raw, ok := root["mcpServers"]; ok {
		if err := json.Unmarshal(raw, &servers); err != nil {
			return "", fmt.Errorf("%s: mcpServers: %w", path, err)
		}
	}
	if servers == nil {
		servers = map[string]json.RawMessage{}
	}
	if raw, ok := servers["blindenv"]; ok {
		var existing map[string]any
		if err := json.Unmarshal(raw, &existing); err != nil {
			return "", fmt.Errorf("%s: mcpServers.blindenv: %w", path, err)
		}
		current, err := entryFromRaw(existing)
		if err != nil {
			return "", fmt.Errorf("%s: mcpServers.blindenv: %w", path, err)
		}
		if !current.Same(entry) && !force {
			return "", fmt.Errorf("%w: %s", ErrEntryConflict, path)
		}
	}
	env := entry.Env
	if env == nil {
		env = map[string]string{}
	}
	payload, err := json.Marshal(map[string]any{
		"type":    "local",
		"command": entry.Command,
		"args":    entry.Args,
		"env":     env,
		"tools":   []string{"*"},
	})
	if err != nil {
		return "", err
	}
	servers["blindenv"] = payload
	encodedServers, err := json.Marshal(servers)
	if err != nil {
		return "", err
	}
	root["mcpServers"] = encodedServers
	out, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return "", err
	}
	out = append(out, '\n')
	backup := ""
	if exists {
		backup, err = fsys.Backup(path)
		if err != nil {
			return "", err
		}
	}
	if err := fsys.WriteFileAtomic(path, out, 0o600); err != nil {
		return backup, err
	}
	return backup, nil
}
