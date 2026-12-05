package main

import (
	"context"
	"errors"
	"flag"
	"os"

	"github.com/fernandoris/blindenv/pkg/agent"
	"github.com/fernandoris/blindenv/pkg/version"
)

func cmdDoctor(vaultPath string, args []string) error {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	jsonOut := fs.Bool("json", false, "print one JSON report on standard output")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	deps, err := agent.DefaultDeps()
	if err != nil {
		return err
	}
	report, err := agent.Doctor(context.Background(), agent.DoctorOptions{
		Deps:      deps,
		VaultPath: vaultPath,
		JSON:      *jsonOut,
		Out:       os.Stdout,
		Err:       os.Stderr,
		Version:   version.Version,
	})
	if err != nil {
		return err
	}
	if !report.OK {
		return &exitError{code: 1, err: errors.New("doctor found problems")}
	}
	return nil
}

const doctorUsage = "  blindenv doctor [--json]         Diagnose the installed agent configuration\n"
