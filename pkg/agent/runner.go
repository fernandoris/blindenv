package agent

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Runner executes host configuration commands.
type Runner interface {
	Run(ctx context.Context, command Command) error
}

// ExecRunner runs commands with the operating system.
type ExecRunner struct{}

// Run executes a command and includes its combined output in the error.
func (ExecRunner) Run(ctx context.Context, command Command) error {
	cmd := exec.CommandContext(ctx, command.Name, command.Args...)
	cmd.Env = append(os.Environ(), command.Env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		message := strings.TrimSpace(string(out))
		if message == "" {
			return err
		}
		return fmt.Errorf("%w: %s", err, message)
	}
	return nil
}
