package agent

import (
	"fmt"
	"sort"
	"strings"
)

// Command is an external process invocation used to configure a host.
type Command struct {
	Name string
	Args []string
	Env  []string
}

// String renders the command for diagnostics and tests.
func (c Command) String() string {
	parts := append([]string{c.Name}, c.Args...)
	return strings.Join(parts, " ")
}

func envArgs(entry Entry) []string {
	keys := make([]string, 0, len(entry.Env))
	for key := range entry.Env {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	args := make([]string, 0, len(keys)*2)
	for _, key := range keys {
		args = append(args, "--env", fmt.Sprintf("%s=%s", key, entry.Env[key]))
	}
	return args
}

func serverArgs(entry Entry) []string {
	return append([]string{"--", entry.Command}, entry.Args...)
}

func claudeMCPAdd(cli string, entry Entry) Command {
	args := []string{"mcp", "add", "--scope", "user", "--transport", "stdio", "blindenv"}
	args = append(args, envArgs(entry)...)
	args = append(args, serverArgs(entry)...)
	return Command{Name: cli, Args: args}
}

func codexMCPAdd(cli string, entry Entry) Command {
	args := []string{"mcp", "add", "blindenv"}
	args = append(args, envArgs(entry)...)
	args = append(args, serverArgs(entry)...)
	return Command{Name: cli, Args: args}
}

func openCodeMCPAdd(cli string, entry Entry) Command {
	args := []string{"mcp", "add", "--global"}
	args = append(args, envArgs(entry)...)
	args = append(args, "blindenv")
	args = append(args, serverArgs(entry)...)
	return Command{Name: cli, Args: args}
}

func copilotMCPAdd(cli string, entry Entry) Command {
	args := []string{"mcp", "add"}
	args = append(args, envArgs(entry)...)
	args = append(args, "blindenv")
	args = append(args, serverArgs(entry)...)
	return Command{Name: cli, Args: args}
}
