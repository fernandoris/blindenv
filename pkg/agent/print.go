package agent

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

func jsonSnippet(path, header string, value any) string {
	data, _ := json.MarshalIndent(value, "", "  ")
	return fmt.Sprintf("# Add to %s\n%s\n", path, data)
}

func claudeSnippet(paths Paths, entry Entry) string {
	return jsonSnippet(paths.ClaudeConfig(), "Claude Code", map[string]any{
		"mcpServers": map[string]any{
			"blindenv": map[string]any{
				"command": entry.Command,
				"args":    entry.Args,
				"env":     entry.Env,
			},
		},
	})
}

func copilotSnippet(paths Paths, entry Entry) string {
	return jsonSnippet(paths.CopilotConfig(), "GitHub Copilot CLI", map[string]any{
		"mcpServers": map[string]any{
			"blindenv": map[string]any{
				"type":    "local",
				"command": entry.Command,
				"args":    entry.Args,
				"env":     entry.Env,
				"tools":   []string{"*"},
			},
		},
	})
}

func openCodeSnippet(paths Paths, entry Entry) string {
	command := append([]string{entry.Command}, entry.Args...)
	snippet := jsonSnippet(paths.OpenCodeConfig(), "OpenCode", map[string]any{
		"mcp": map[string]any{
			"servers": map[string]any{
				"blindenv": map[string]any{
					"type":        "local",
					"command":     command,
					"environment": entry.Env,
				},
			},
		},
	})
	return snippet + "# OpenCode v1 uses the same object under \"mcp\".\"blindenv\".\n"
}

func codexSnippet(paths Paths, entry Entry) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Add to %s\n", paths.CodexConfig())
	b.WriteString("[mcp_servers.blindenv]\n")
	fmt.Fprintf(&b, "command = %s\n", strconv.Quote(entry.Command))
	b.WriteString("args = [")
	for i, arg := range entry.Args {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(strconv.Quote(arg))
	}
	b.WriteString("]\n\n")
	b.WriteString("[mcp_servers.blindenv.env]\n")
	keys := make([]string, 0, len(entry.Env))
	for key := range entry.Env {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		fmt.Fprintf(&b, "%s = %s\n", key, strconv.Quote(entry.Env[key]))
	}
	return b.String()
}
