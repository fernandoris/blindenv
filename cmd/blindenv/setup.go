package main

import (
	"context"
	"errors"
	"flag"
	"os"

	"github.com/fernandoris/blindenv/pkg/agent"
	"github.com/fernandoris/blindenv/pkg/version"
)

func cmdSetup(vaultPath string, args []string) error {
	fs := flag.NewFlagSet("setup", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	dryRun := fs.Bool("dry-run", false, "print the plan and exit without writing")
	jsonOut := fs.Bool("json", false, "print one JSON report on standard output")
	agents := fs.String("agents", "", "comma-separated hosts: opencode, claude, codex, copilot")
	project := fs.String("project", "", "default project to pin in the installed entries")
	environment := fs.String("environment", "", "default environment to pin in the installed entries")
	printOnly := fs.Bool("print", false, "print the entries and target paths without writing")
	force := fs.Bool("force", false, "replace a conflicting blindenv entry or skill")
	yes := fs.Bool("yes", false, "apply the plan without prompting")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	hosts, err := agent.ParseHosts(*agents)
	if err != nil {
		return err
	}
	deps, err := agent.DefaultDeps()
	if err != nil {
		return err
	}
	opts := agent.SetupOptions{
		Deps:        deps,
		Hosts:       hosts,
		Project:     *project,
		Environment: *environment,
		DryRun:      *dryRun,
		JSON:        *jsonOut,
		Print:       *printOnly,
		Force:       *force,
		Yes:         *yes,
		VaultPath:   vaultPath,
		Version:     version.Version,
		Out:         os.Stdout,
		Err:         os.Stderr,
	}
	_, err = agent.Setup(context.Background(), opts)
	if err != nil {
		if errors.Is(err, agent.ErrNeedsConfirmation) || errors.Is(err, agent.ErrSetupProblems) {
			return &exitError{code: 1, err: err}
		}
		return err
	}
	return nil
}

// setupUsage is used by the main help text.
const setupUsage = "  blindenv setup [--dry-run] [--json] [--agents list] [--project name] [--environment name]\n" +
	"                                   Install the MCP server and skill in supported agents\n"
