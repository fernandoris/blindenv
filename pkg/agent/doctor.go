package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/fernandoris/blindenv/pkg/version"
)

// DoctorOptions configures a doctor run.
type DoctorOptions struct {
	Deps         Deps
	VaultPath    string
	JSON         bool
	Out          io.Writer
	Err          io.Writer
	Version      string
	VersionCheck func(context.Context, string) (string, error)
}

// DoctorAgent is the diagnostic view of one host.
type DoctorAgent struct {
	ID                Host   `json:"id"`
	Name              string `json:"name"`
	Detected          bool   `json:"detected"`
	Configured        bool   `json:"configured"`
	Config            string `json:"config"`
	Launcher          string `json:"launcher,omitempty"`
	LauncherVersion   string `json:"launcher_version,omitempty"`
	Error             string `json:"error,omitempty"`
	PinnedProject     string `json:"pinned_project,omitempty"`
	PinnedEnvironment string `json:"pinned_environment,omitempty"`
	ProjectExists     *bool  `json:"project_exists,omitempty"`
	EnvironmentExists *bool  `json:"environment_exists,omitempty"`
}

// DoctorSkill is the diagnostic view of the installed skill.
type DoctorSkill struct {
	Paths  []string `json:"paths"`
	Status string   `json:"status"`
	Error  string   `json:"error,omitempty"`
}

// DoctorReport is the result of a doctor run.
type DoctorReport struct {
	Version  string        `json:"version"`
	Vault    VaultReport   `json:"vault"`
	Agents   []DoctorAgent `json:"agents"`
	Skill    DoctorSkill   `json:"skill"`
	Problems []string      `json:"problems"`
	OK       bool          `json:"ok"`
}

// Doctor diagnoses an installation without creating, migrating or decrypting
// the vault.
func Doctor(ctx context.Context, opts DoctorOptions) (DoctorReport, error) {
	deps, err := normalizeDeps(opts.Deps)
	if err != nil {
		return DoctorReport{}, err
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
	if opts.VersionCheck == nil {
		opts.VersionCheck = runVersion
	}
	vaultPath := opts.VaultPath
	if vaultPath == "" {
		vaultPath = deps.Paths.VaultPath()
	}
	report := DoctorReport{
		Version:  opts.Version,
		Vault:    ReadVaultReport(ctx, vaultPath),
		Agents:   []DoctorAgent{},
		Problems: []string{},
		Skill:    DoctorSkill{Paths: []string{}},
	}
	if !report.Vault.Exists {
		report.Problems = append(report.Problems, fmt.Sprintf("vault is missing at %s; run `blindenv ui` to create it", report.Vault.Path))
	} else if report.Vault.Error != "" {
		report.Problems = append(report.Problems, fmt.Sprintf("vault at %s could not be read: %s", report.Vault.Path, report.Vault.Error))
	}

	configuredGroups := map[SkillGroup]bool{}
	for _, adapter := range Adapters() {
		host := adapter.Host()
		detection := adapter.Detect(deps.FS, deps.Paths, deps.LookPath)
		agent := DoctorAgent{
			ID:       host,
			Name:     host.DisplayName(),
			Detected: detection.Detected,
			Config:   detection.ConfigPath,
		}
		if !detection.Detected {
			report.Agents = append(report.Agents, agent)
			continue
		}
		inspect, inspectErr := adapter.Inspect(deps.FS, deps.Paths)
		if inspectErr != nil {
			agent.Error = inspectErr.Error()
			report.Problems = append(report.Problems, fmt.Sprintf("%s: %s", host, inspectErr))
			report.Agents = append(report.Agents, agent)
			continue
		}
		if !inspect.Found {
			report.Agents = append(report.Agents, agent)
			continue
		}
		agent.Configured = true
		agent.Config = inspect.Path
		agent.Launcher = inspect.Entry.Command
		agent.PinnedProject = inspect.Entry.EnvValue("BLINDENV_PROJECT")
		agent.PinnedEnvironment = inspect.Entry.EnvValue("BLINDENV_ENV")
		configuredGroups[host.SkillGroup()] = true

		launcherPath := agent.Launcher
		if !filepath.IsAbs(launcherPath) {
			if resolved, err := deps.LookPath(launcherPath); err == nil {
				launcherPath = resolved
			}
		}
		if _, err := deps.Stat(launcherPath); err != nil {
			agent.Error = fmt.Sprintf("launcher %s: %v", agent.Launcher, err)
			report.Problems = append(report.Problems, fmt.Sprintf("%s: %s", host, agent.Error))
		} else {
			versionCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
			launcherVersion, err := opts.VersionCheck(versionCtx, launcherPath)
			cancel()
			if err != nil {
				agent.Error = fmt.Sprintf("launcher %s did not report a version: %v", agent.Launcher, err)
				report.Problems = append(report.Problems, fmt.Sprintf("%s: %s", host, agent.Error))
			} else {
				agent.LauncherVersion = launcherVersion
			}
		}
		if report.Vault.Exists && agent.PinnedProject != "" {
			exists := slices.Contains(report.Vault.Projects, agent.PinnedProject)
			agent.ProjectExists = &exists
			if !exists {
				report.Problems = append(report.Problems, fmt.Sprintf("%s: pinned project %q does not exist", host, agent.PinnedProject))
			}
			if agent.PinnedEnvironment != "" {
				envExists := slices.Contains(report.Vault.Environments[agent.PinnedProject], agent.PinnedEnvironment)
				agent.EnvironmentExists = &envExists
				if !envExists && exists {
					report.Problems = append(report.Problems, fmt.Sprintf("%s: pinned environment %q does not exist in %q", host, agent.PinnedEnvironment, agent.PinnedProject))
				}
			}
		}
		report.Agents = append(report.Agents, agent)
	}

	if len(configuredGroups) == 0 {
		report.Skill.Status = "skipped"
	} else {
		data, err := Skill()
		if err != nil {
			report.Skill.Status = "failed"
			report.Skill.Error = err.Error()
			report.Problems = append(report.Problems, err.Error())
		} else {
			var missing, stale bool
			for _, group := range []SkillGroup{SkillAgents, SkillClaude} {
				if !configuredGroups[group] {
					continue
				}
				path := SkillPathForGroup(deps.Paths, group)
				report.Skill.Paths = append(report.Skill.Paths, path)
				current, err := deps.FS.ReadFile(path)
				if err != nil {
					missing = true
					report.Problems = append(report.Problems, fmt.Sprintf("skill is missing at %s", path))
					continue
				}
				if !bytes.Equal(current, data) {
					stale = true
					report.Problems = append(report.Problems, fmt.Sprintf("skill at %s differs from the embedded version", path))
				}
			}
			switch {
			case missing:
				report.Skill.Status = "missing"
			case stale:
				report.Skill.Status = "stale"
			default:
				report.Skill.Status = "current"
			}
		}
	}
	if len(configuredGroups) == 0 {
		report.Problems = append(report.Problems, "no agent is configured; run `blindenv setup`")
	}
	report.OK = len(report.Problems) == 0

	if opts.JSON {
		encoder := json.NewEncoder(opts.Out)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(report); err != nil {
			return report, err
		}
	} else {
		printDoctor(opts.Out, report)
	}
	return report, nil
}

func runVersion(ctx context.Context, path string) (string, error) {
	out, err := exec.CommandContext(ctx, path, "version").Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func printDoctor(w io.Writer, report DoctorReport) {
	fmt.Fprintf(w, "BlindEnv %s\n", report.Version)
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
		status := "not configured"
		if agent.Configured {
			status = "configured"
		}
		fmt.Fprintf(w, "  [%s] %-20s %-14s %s\n", marker, agent.Name, status, agent.Config)
		if agent.Launcher != "" {
			fmt.Fprintf(w, "      launcher: %s", agent.Launcher)
			if agent.LauncherVersion != "" {
				fmt.Fprintf(w, " (%s)", firstLine(agent.LauncherVersion))
			}
			fmt.Fprintln(w)
		}
		if agent.PinnedProject != "" {
			fmt.Fprintf(w, "      context: %s/%s\n", agent.PinnedProject, agent.PinnedEnvironment)
		}
		if agent.Error != "" {
			fmt.Fprintf(w, "      error: %s\n", agent.Error)
		}
	}
	if len(report.Skill.Paths) > 0 {
		fmt.Fprintf(w, "Skill: %s (%s)\n", strings.Join(report.Skill.Paths, ", "), report.Skill.Status)
	} else {
		fmt.Fprintf(w, "Skill: %s\n", report.Skill.Status)
	}
	if report.Skill.Error != "" {
		fmt.Fprintf(w, "  error: %s\n", report.Skill.Error)
	}
	if len(report.Problems) > 0 {
		fmt.Fprintln(w, "Problems:")
		for _, problem := range report.Problems {
			fmt.Fprintf(w, "  - %s\n", problem)
		}
	} else {
		fmt.Fprintln(w, "No problems found.")
	}
}

func firstLine(value string) string {
	if index := strings.IndexByte(value, '\n'); index >= 0 {
		return value[:index]
	}
	return value
}
