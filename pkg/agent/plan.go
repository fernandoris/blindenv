package agent

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// Plan actions.
const (
	ActionCreate   = "create"
	ActionUpdate   = "update"
	ActionNoop     = "noop"
	ActionNative   = "native"
	ActionJSON     = "json"
	ActionManual   = "manual"
	ActionConflict = "conflict"
	ActionSkipped  = "skipped"
)

// PlanChange is one planned change for a host entry or skill file.
type PlanChange struct {
	Kind        string   `json:"kind"`
	Host        Host     `json:"host,omitempty"`
	Path        string   `json:"path"`
	Action      string   `json:"action"`
	Reason      string   `json:"reason,omitempty"`
	Error       string   `json:"error,omitempty"`
	Snippet     string   `json:"-"`
	Entry       Entry    `json:"-"`
	Command     Command  `json:"-"`
	BackupPaths []string `json:"-"`
}

// Plan is the complete set of changes setup will make.
type Plan struct {
	Changes  []PlanChange
	Warnings []string
}

// HasChanges reports whether the plan would write anything.
func (p Plan) HasChanges() bool {
	for _, change := range p.Changes {
		switch change.Action {
		case ActionCreate, ActionUpdate, ActionNative, ActionJSON:
			return true
		}
	}
	return false
}

// HasProblems reports whether the plan contains a conflict or an error.
func (p Plan) HasProblems() bool {
	for _, change := range p.Changes {
		if change.Action == ActionConflict || change.Error != "" {
			return true
		}
	}
	return false
}

// PlanOptions controls plan construction.
type PlanOptions struct {
	Paths       Paths
	Hosts       []Host
	Explicit    bool
	Project     string
	Environment string
	Launcher    string
	Force       bool
	FS          FS
	LookPath    LookPathFunc
}

// BuildPlan inspects every selected host and returns the changes to apply.
func BuildPlan(opts PlanOptions) Plan {
	if opts.FS == nil {
		opts.FS = OSFS{}
	}
	if opts.LookPath == nil {
		opts.LookPath = exec.LookPath
	}
	var plan Plan
	for _, host := range opts.Hosts {
		adapter, ok := AdapterFor(host)
		if !ok {
			continue
		}
		detection := adapter.Detect(opts.FS, opts.Paths, opts.LookPath)
		if !detection.Detected {
			if opts.Explicit {
				plan.Changes = append(plan.Changes, PlanChange{
					Kind:   "mcp",
					Host:   host,
					Path:   adapter.ConfigPath(opts.Paths),
					Action: ActionSkipped,
					Reason: "host not detected",
				})
			}
			continue
		}
		inspect, err := adapter.Inspect(opts.FS, opts.Paths)
		if err != nil {
			plan.Changes = append(plan.Changes, PlanChange{
				Kind:    "mcp",
				Host:    host,
				Path:    inspect.Path,
				Action:  ActionManual,
				Reason:  "configuration could not be inspected",
				Error:   err.Error(),
				Snippet: adapter.ManualSnippet(opts.Paths, PlannedEntry(opts.Launcher, host, opts.Project, opts.Environment)),
			})
			continue
		}
		planned := PlannedEntry(opts.Launcher, host, opts.Project, opts.Environment)
		change := PlanChange{
			Kind:        "mcp",
			Host:        host,
			Path:        inspect.Path,
			Entry:       planned,
			Action:      ActionCreate,
			Snippet:     adapter.ManualSnippet(opts.Paths, planned),
			BackupPaths: adapter.ConfigPaths(opts.Paths),
		}
		if inspect.Found {
			if inspect.Entry.Same(planned) {
				change.Action = ActionNoop
				plan.Changes = append(plan.Changes, change)
				continue
			}
			if !opts.Force {
				change.Action = ActionConflict
				change.Reason = "existing blindenv entry differs; use --force to replace it"
				plan.Changes = append(plan.Changes, change)
				continue
			}
		}
		switch {
		case detection.CLI != "":
			change.Action = ActionNative
			change.Command = adapter.NativeCommand(detection.CLI, planned)
		default:
			if path, ok := adapter.JSONFallback(opts.Paths); ok {
				change.Action = ActionJSON
				change.Path = path
			} else {
				change.Action = ActionManual
				change.Snippet = adapter.ManualSnippet(opts.Paths, planned)
			}
		}
		if inspect.Found {
			change.Reason = "replacing the existing entry because --force was given"
		}
		plan.Changes = append(plan.Changes, change)
	}
	plan.Changes = append(plan.Changes, buildSkillPlan(opts.Paths, opts.Hosts, opts.Force, opts.FS)...)
	return plan
}

func buildSkillPlan(paths Paths, hosts []Host, force bool, fsys FS) []PlanChange {
	data, err := Skill()
	if err != nil {
		return []PlanChange{{Kind: "skill", Action: ActionConflict, Error: err.Error()}}
	}
	var changes []PlanChange
	for _, group := range SkillGroupsForHosts(hosts) {
		path := SkillPathForGroup(paths, group)
		change := PlanChange{Kind: "skill", Path: path, Action: ActionCreate}
		current, err := fsys.ReadFile(path)
		switch {
		case errors.Is(err, os.ErrNotExist):
			change.Action = ActionCreate
		case err != nil:
			change.Action = ActionConflict
			change.Error = err.Error()
		case bytes.Equal(current, data):
			change.Action = ActionNoop
		case isBlindEnvSkill(current) || force:
			change.Action = ActionUpdate
		default:
			change.Action = ActionConflict
			change.Reason = "existing SKILL.md is not a BlindEnv skill; use --force to replace it"
		}
		changes = append(changes, change)
	}
	return changes
}

// ApplyPlan applies the writable changes in order. It stops at the first
// failure and returns the changes that were applied.
func ApplyPlan(ctx context.Context, plan Plan, fsys FS, runner Runner) ([]PlanChange, error) {
	if fsys == nil {
		fsys = OSFS{}
	}
	skillData, skillErr := Skill()
	var applied []PlanChange
	for _, change := range plan.Changes {
		switch change.Action {
		case ActionNative:
			if runner == nil {
				return applied, errors.New("no command runner available")
			}
			for _, path := range backupPaths(change) {
				if _, err := fsys.Backup(path); err != nil {
					return applied, fmt.Errorf("back up %s: %w", path, err)
				}
			}
			if err := runner.Run(ctx, change.Command); err != nil {
				return applied, fmt.Errorf("run %s: %w", change.Command.String(), err)
			}
			applied = append(applied, change)
		case ActionJSON:
			if err := fsys.MkdirAll(filepath.Dir(change.Path), 0o700); err != nil {
				return applied, err
			}
			if _, err := MergeJSONEntry(fsys, change.Path, change.Entry, true); err != nil {
				return applied, fmt.Errorf("write %s: %w", change.Path, err)
			}
			applied = append(applied, change)
		case ActionCreate, ActionUpdate:
			if change.Kind != "skill" {
				continue
			}
			if skillErr != nil {
				return applied, skillErr
			}
			result := installSkillFile(fsys, change.Path, skillData, true)
			if result.Status == SkillStatusFailed {
				return applied, fmt.Errorf("write %s: %s", result.Path, result.Error)
			}
			applied = append(applied, change)
		}
	}
	return applied, nil
}
