package agent

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/fernandoris/blindenv/pkg/version"
)

// ErrNeedsConfirmation reports a non-interactive setup that needs --yes.
var ErrNeedsConfirmation = errors.New("confirmation required: pass --yes, or use --dry-run or --print")

// ErrSetupProblems reports one or more conflicts, write failures or failed
// verifications.
var ErrSetupProblems = errors.New("setup completed with problems")

// Deps groups the injectable dependencies used by setup and doctor.
type Deps struct {
	Paths      Paths
	FS         FS
	Runner     Runner
	Verifier   Verifier
	LookPath   LookPathFunc
	Executable func() (string, error)
	Stat       func(string) (os.FileInfo, error)
	Now        func() time.Time
	IsTerminal func() bool
	Confirm    func(string) (bool, error)
}

// DefaultDeps returns the production dependencies.
func DefaultDeps() (Deps, error) {
	paths, err := DefaultPaths()
	if err != nil {
		return Deps{}, err
	}
	return Deps{
		Paths:      paths,
		FS:         OSFS{},
		Runner:     ExecRunner{},
		Verifier:   StdioVerifier{},
		LookPath:   exec.LookPath,
		Executable: os.Executable,
		Stat:       os.Stat,
		Now:        time.Now,
		IsTerminal: func() bool { return isTerminal(os.Stdin) },
		Confirm:    confirmStdin,
	}, nil
}

func normalizeDeps(deps Deps) (Deps, error) {
	if deps.Paths.Home == "" {
		paths, err := DefaultPaths()
		if err != nil {
			return Deps{}, err
		}
		deps.Paths = paths
	}
	if deps.Paths.Cache == "" {
		deps.Paths.Cache = filepath.Join(deps.Paths.Home, ".cache")
	}
	if deps.FS == nil {
		deps.FS = OSFS{}
	}
	if deps.Runner == nil {
		deps.Runner = ExecRunner{}
	}
	if deps.Verifier == nil {
		deps.Verifier = StdioVerifier{}
	}
	if deps.LookPath == nil {
		deps.LookPath = exec.LookPath
	}
	if deps.Executable == nil {
		deps.Executable = os.Executable
	}
	if deps.Stat == nil {
		deps.Stat = os.Stat
	}
	if deps.Now == nil {
		deps.Now = time.Now
	}
	if deps.IsTerminal == nil {
		deps.IsTerminal = func() bool { return isTerminal(os.Stdin) }
	}
	if deps.Confirm == nil {
		deps.Confirm = confirmStdin
	}
	return deps, nil
}

// SetupOptions configures a setup run.
type SetupOptions struct {
	Deps
	Hosts       []Host
	Project     string
	Environment string
	DryRun      bool
	JSON        bool
	Print       bool
	Force       bool
	Yes         bool
	Launcher    string
	VaultPath   string
	Version     string
	Out         io.Writer
	Err         io.Writer
}

// AgentReport is the setup or doctor view of one host.
type AgentReport struct {
	ID       Host   `json:"id"`
	Name     string `json:"name"`
	Detected bool   `json:"detected"`
	Selected bool   `json:"selected"`
	Config   string `json:"config"`
	Status   string `json:"status"`
	Mode     string `json:"mode,omitempty"`
	Error    string `json:"error,omitempty"`
}

// SkillReport summarizes the skill installation.
type SkillReport struct {
	Paths  []string `json:"paths"`
	Status string   `json:"status"`
	Errors []string `json:"errors,omitempty"`
}

// VerificationReport is the result of one server verification.
type VerificationReport struct {
	ID    Host   `json:"id"`
	OK    bool   `json:"ok"`
	Tools int    `json:"tools"`
	Error string `json:"error,omitempty"`
}

// PlanLine is the machine-readable form of one plan change.
type PlanLine struct {
	Kind    string `json:"kind"`
	Host    string `json:"host,omitempty"`
	Path    string `json:"path"`
	Action  string `json:"action"`
	Reason  string `json:"reason,omitempty"`
	Error   string `json:"error,omitempty"`
	Snippet string `json:"snippet,omitempty"`
}

// SetupReport is the result of a setup run. It never contains a secret value.
type SetupReport struct {
	Version      string               `json:"version"`
	Vault        VaultReport          `json:"vault"`
	Agents       []AgentReport        `json:"agents"`
	Skill        SkillReport          `json:"skill"`
	Verification []VerificationReport `json:"verification"`
	NextSteps    []string             `json:"next_steps"`
	Plan         []PlanLine           `json:"plan,omitempty"`
	DryRun       bool                 `json:"dry_run,omitempty"`
	PrintOnly    bool                 `json:"print_only,omitempty"`
	Warnings     []string             `json:"warnings,omitempty"`
	Error        string               `json:"error,omitempty"`
}

// Setup detects hosts, plans the changes, applies them and verifies the
// configured servers. It never opens the user's vault.
func Setup(ctx context.Context, opts SetupOptions) (SetupReport, error) {
	deps, err := normalizeDeps(opts.Deps)
	if err != nil {
		return SetupReport{}, err
	}
	if opts.Out == nil {
		opts.Out = io.Discard
	}
	if opts.Err == nil {
		opts.Err = io.Discard
	}
	if opts.Version == "" {
		opts.Version = version.Version
	}
	vaultPath := opts.VaultPath
	if vaultPath == "" {
		vaultPath = deps.Paths.VaultPath()
	}
	report := SetupReport{
		Version:      opts.Version,
		Vault:        ReadVaultReport(ctx, vaultPath),
		Agents:       []AgentReport{},
		Verification: []VerificationReport{},
		NextSteps:    []string{},
		Plan:         []PlanLine{},
		DryRun:       opts.DryRun,
		PrintOnly:    opts.Print,
	}

	launcher := opts.Launcher
	var warnings []string
	if launcher == "" {
		resolved, err := ResolveLauncher(LauncherOptions{
			Paths:      deps.Paths,
			LookPath:   deps.LookPath,
			Executable: deps.Executable,
			Stat:       deps.Stat,
		})
		if err != nil {
			report.Error = err.Error()
			emitSetup(opts, report)
			return report, err
		}
		launcher = resolved.Path
		warnings = append(warnings, resolved.Warnings...)
	}
	if !filepath.IsAbs(launcher) {
		err := fmt.Errorf("launcher path must be absolute: %s", launcher)
		report.Error = err.Error()
		emitSetup(opts, report)
		return report, err
	}

	hosts, explicit := selectHosts(deps, opts.Hosts)
	if len(hosts) == 0 && len(opts.Hosts) == 0 {
		report.NextSteps = append(report.NextSteps, "No supported agent was detected. Install one or pass --agents.")
		report.Agents = agentReports(deps, hosts, explicit, nil, nil)
		report.Skill = SkillReport{Status: "skipped"}
		emitSetup(opts, report)
		return report, nil
	}

	plan := BuildPlan(PlanOptions{
		Paths:       deps.Paths,
		Hosts:       hosts,
		Explicit:    explicit,
		Project:     opts.Project,
		Environment: opts.Environment,
		Launcher:    launcher,
		Force:       opts.Force,
		FS:          deps.FS,
		LookPath:    deps.LookPath,
	})
	plan.Warnings = append(plan.Warnings, warnings...)
	report.Warnings = append(report.Warnings, plan.Warnings...)
	report.Plan = planLines(plan)
	report.Agents = agentReports(deps, hosts, explicit, plan.Changes, nil)
	report.Skill = skillReport(plan.Changes, nil, nil)
	if opts.DryRun || opts.Print {
		if len(report.Skill.Paths) > 0 {
			report.Skill.Status = "planned"
		}
	}

	if opts.DryRun || opts.Print {
		if !opts.JSON {
			printPlan(opts.Out, plan)
			if opts.Print {
				printSnippets(opts.Out, plan)
			}
		}
		report.NextSteps = nextSteps(report, plan, false, false, true)
		emitSetup(opts, report)
		return report, nil
	}

	if !opts.JSON {
		printPlan(opts.Out, plan)
	}

	if plan.HasChanges() && !opts.Yes {
		if !deps.IsTerminal() {
			report.Error = ErrNeedsConfirmation.Error()
			emitSetup(opts, report)
			return report, ErrNeedsConfirmation
		}
		ok, err := deps.Confirm("Apply these changes? [y/N] ")
		if err != nil {
			report.Error = err.Error()
			emitSetup(opts, report)
			return report, err
		}
		if !ok {
			if !opts.JSON {
				fmt.Fprintln(opts.Out, "No changes applied.")
			}
			return report, nil
		}
	}

	lock, err := AcquireLock(deps.Paths, deps.Now)
	if err != nil {
		report.Error = err.Error()
		emitSetup(opts, report)
		return report, err
	}
	defer lock.Release()

	applied, applyErr := ApplyPlan(ctx, plan, deps.FS, deps.Runner)
	appliedSet := changeSet(applied)
	report.Agents = agentReports(deps, hosts, explicit, plan.Changes, appliedSet)
	report.Skill = skillReport(plan.Changes, appliedSet, applyErr)

	var verificationFailed bool
	report.Verification = verifyConfigured(ctx, deps, plan, appliedSet)
	for _, result := range report.Verification {
		if !result.OK {
			verificationFailed = true
		}
	}
	if applyErr != nil {
		report.Error = applyErr.Error()
	}
	report.NextSteps = nextSteps(report, plan, verificationFailed, applyErr != nil, false)

	emitSetup(opts, report)

	if plan.HasProblems() || applyErr != nil || verificationFailed {
		return report, ErrSetupProblems
	}
	return report, nil
}

func selectHosts(deps Deps, requested []Host) ([]Host, bool) {
	if len(requested) > 0 {
		return requested, true
	}
	var hosts []Host
	for _, adapter := range Adapters() {
		if adapter.Detect(deps.FS, deps.Paths, deps.LookPath).Detected {
			hosts = append(hosts, adapter.Host())
		}
	}
	return hosts, false
}

func planLines(plan Plan) []PlanLine {
	lines := make([]PlanLine, 0, len(plan.Changes))
	for _, change := range plan.Changes {
		lines = append(lines, PlanLine{
			Kind:    change.Kind,
			Host:    string(change.Host),
			Path:    change.Path,
			Action:  change.Action,
			Reason:  change.Reason,
			Error:   change.Error,
			Snippet: change.Snippet,
		})
	}
	return lines
}

func agentReports(deps Deps, hosts []Host, explicit bool, changes []PlanChange, applied map[string]bool) []AgentReport {
	selected := make(map[Host]bool, len(hosts))
	for _, host := range hosts {
		selected[host] = true
	}
	byHost := make(map[Host]PlanChange)
	for _, change := range changes {
		if change.Kind == "mcp" {
			byHost[change.Host] = change
		}
	}
	var out []AgentReport
	for _, adapter := range Adapters() {
		host := adapter.Host()
		detection := adapter.Detect(deps.FS, deps.Paths, deps.LookPath)
		entry := AgentReport{
			ID:       host,
			Name:     host.DisplayName(),
			Detected: detection.Detected,
			Selected: selected[host],
			Config:   detection.ConfigPath,
		}
		switch {
		case !detection.Detected:
			entry.Status = "not_detected"
		case !selected[host]:
			entry.Status = "skipped"
		default:
			change, ok := byHost[host]
			if !ok {
				entry.Status = "skipped"
				break
			}
			entry.Config = change.Path
			entry.Mode = change.Action
			entry.Error = change.Error
			switch change.Action {
			case ActionNoop:
				entry.Status = "configured"
			case ActionManual:
				entry.Status = "manual"
			case ActionConflict:
				entry.Status = "conflict"
			case ActionSkipped:
				entry.Status = "skipped"
			case ActionNative, ActionJSON:
				if applied == nil {
					entry.Status = "planned"
				} else if applied[changeKey(change)] {
					entry.Status = "configured"
				} else if change.Error != "" {
					entry.Status = "failed"
				} else {
					entry.Status = "failed"
				}
			default:
				entry.Status = change.Action
			}
		}
		if !explicit && detection.Detected && !selected[host] {
			entry.Status = "skipped"
		}
		out = append(out, entry)
	}
	return out
}

func skillReport(changes []PlanChange, applied map[string]bool, applyErr error) SkillReport {
	report := SkillReport{Paths: []string{}}
	var conflict, failed, installed bool
	for _, change := range changes {
		if change.Kind != "skill" {
			continue
		}
		report.Paths = append(report.Paths, change.Path)
		switch change.Action {
		case ActionNoop:
		case ActionCreate, ActionUpdate:
			if applied != nil && applied[changeKey(change)] {
				installed = true
			} else if applyErr != nil {
				failed = true
				report.Errors = append(report.Errors, change.Path+": "+applyErr.Error())
			}
		case ActionConflict:
			conflict = true
			if change.Error != "" {
				report.Errors = append(report.Errors, change.Path+": "+change.Error)
			}
		}
	}
	switch {
	case len(report.Paths) == 0:
		report.Status = "skipped"
	case conflict:
		report.Status = "conflict"
	case failed:
		report.Status = "failed"
	case installed:
		report.Status = "installed"
	default:
		report.Status = "current"
	}
	return report
}

func verifyConfigured(ctx context.Context, deps Deps, plan Plan, applied map[string]bool) []VerificationReport {
	out := []VerificationReport{}
	for _, change := range plan.Changes {
		if change.Kind != "mcp" {
			continue
		}
		if change.Action != ActionNoop && change.Action != ActionNative && change.Action != ActionJSON {
			continue
		}
		if change.Action != ActionNoop && !applied[changeKey(change)] {
			continue
		}
		verifyCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		tools, err := deps.Verifier.Verify(verifyCtx, change.Entry)
		cancel()
		result := VerificationReport{ID: change.Host, OK: err == nil, Tools: tools}
		if err != nil {
			result.Error = err.Error()
		}
		out = append(out, result)
	}
	return out
}

func changeKey(change PlanChange) string {
	return fmt.Sprintf("%s|%s|%s", change.Kind, change.Host, change.Path)
}

func backupPaths(change PlanChange) []string {
	if len(change.BackupPaths) > 0 {
		return change.BackupPaths
	}
	if change.Path != "" {
		return []string{change.Path}
	}
	return nil
}

func changeSet(changes []PlanChange) map[string]bool {
	out := make(map[string]bool, len(changes))
	for _, change := range changes {
		out[changeKey(change)] = true
	}
	return out
}

func emitSetup(opts SetupOptions, report SetupReport) {
	if opts.JSON {
		encoder := json.NewEncoder(opts.Out)
		encoder.SetIndent("", "  ")
		_ = encoder.Encode(report)
		return
	}
	printWarnings(opts.Err, report.Warnings)
	printResults(opts.Out, report)
}

func printWarnings(w io.Writer, warnings []string) {
	for _, warning := range warnings {
		fmt.Fprintf(w, "blindenv: warning: %s\n", warning)
	}
}

func printPlan(w io.Writer, plan Plan) {
	if len(plan.Changes) == 0 {
		fmt.Fprintln(w, "No changes needed.")
		return
	}
	fmt.Fprintln(w, "Plan:")
	for _, change := range plan.Changes {
		target := change.Path
		if target == "" {
			target = change.Kind
		}
		fmt.Fprintf(w, "  %-7s %-9s %s\n", change.Kind, change.Action, target)
		if change.Reason != "" {
			fmt.Fprintf(w, "          %s\n", change.Reason)
		}
		if change.Error != "" {
			fmt.Fprintf(w, "          error: %s\n", change.Error)
		}
	}
}

func printSnippets(w io.Writer, plan Plan) {
	for _, change := range plan.Changes {
		if change.Snippet != "" {
			fmt.Fprintln(w)
			fmt.Fprint(w, change.Snippet)
		}
	}
}

func printResults(w io.Writer, report SetupReport) {
	fmt.Fprintf(w, "BlindEnv %s\n", report.Version)
	if report.Error != "" {
		fmt.Fprintf(w, "Error: %s\n", report.Error)
	}
	if report.Vault.Exists {
		fmt.Fprintf(w, "Vault: %s (schema v%d)\n", report.Vault.Path, report.Vault.Schema)
	} else {
		fmt.Fprintf(w, "Vault: %s (missing)\n", report.Vault.Path)
	}
	fmt.Fprintln(w, "Agents:")
	for _, agent := range report.Agents {
		marker := " "
		if agent.Detected {
			marker = "x"
		}
		fmt.Fprintf(w, "  [%s] %-20s %-12s %s\n", marker, agent.Name, agent.Status, agent.Config)
		if agent.Error != "" {
			fmt.Fprintf(w, "      error: %s\n", agent.Error)
		}
	}
	if len(report.Skill.Paths) > 0 {
		fmt.Fprintf(w, "Skill: %s (%s)\n", strings.Join(report.Skill.Paths, ", "), report.Skill.Status)
	} else {
		fmt.Fprintf(w, "Skill: %s\n", report.Skill.Status)
	}
	if len(report.Verification) > 0 {
		fmt.Fprintln(w, "Verification:")
		for _, result := range report.Verification {
			status := "ok"
			if !result.OK {
				status = "failed"
			}
			fmt.Fprintf(w, "  %-20s %s (%d tools)\n", result.ID, status, result.Tools)
			if result.Error != "" {
				fmt.Fprintf(w, "      error: %s\n", result.Error)
			}
		}
	}
	if len(report.NextSteps) > 0 {
		fmt.Fprintln(w, "Next steps:")
		for _, step := range report.NextSteps {
			fmt.Fprintf(w, "  - %s\n", step)
		}
	}
}

func nextSteps(report SetupReport, plan Plan, verificationFailed, applyFailed, preview bool) []string {
	var steps []string
	if preview {
		if plan.HasChanges() {
			steps = append(steps, "Review the plan; run `blindenv setup` to apply it.")
		} else {
			steps = append(steps, "No changes needed.")
		}
	}
	if !report.Vault.Exists {
		steps = append(steps, "Run `blindenv ui` to create the vault and add a project.")
	} else if len(report.Vault.Projects) == 0 {
		steps = append(steps, "Run `blindenv ui` to create a project and add secrets.")
	}
	manual := false
	for _, change := range plan.Changes {
		if change.Action == ActionManual {
			manual = true
		}
	}
	if manual {
		steps = append(steps, "Add the printed MCP entries to the hosts that need manual configuration.")
	}
	if !preview && (verificationFailed || applyFailed) {
		steps = append(steps, "Run `blindenv doctor` to diagnose the failed host.")
	}
	if len(steps) == 0 {
		steps = append(steps, "Restart your agents to pick up the new MCP server.")
	}
	return steps
}

func isTerminal(file *os.File) bool {
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func confirmStdin(prompt string) (bool, error) {
	fmt.Fprint(os.Stderr, prompt)
	reader := bufio.NewReader(os.Stdin)
	line, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}
	answer := strings.ToLower(strings.TrimSpace(line))
	return answer == "y" || answer == "yes", nil
}
