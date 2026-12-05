package agent

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

//go:embed skill/SKILL.md
var skillFS embed.FS

// SkillStatus describes the result of installing the embedded skill.
type SkillStatus string

const (
	SkillStatusCurrent  SkillStatus = "current"
	SkillStatusCreated  SkillStatus = "created"
	SkillStatusUpdated  SkillStatus = "updated"
	SkillStatusConflict SkillStatus = "conflict"
	SkillStatusFailed   SkillStatus = "failed"
)

// SkillResult is the outcome for one skill path.
type SkillResult struct {
	Path   string      `json:"path"`
	Status SkillStatus `json:"status"`
	Error  string      `json:"error,omitempty"`
}

// ErrSkillConflict reports that a target exists but is not a BlindEnv skill.
var ErrSkillConflict = errors.New("target exists and is not a BlindEnv skill")

// Skill returns the embedded skill document.
func Skill() ([]byte, error) {
	data, err := skillFS.ReadFile("skill/SKILL.md")
	if err != nil {
		return nil, fmt.Errorf("read embedded skill: %w", err)
	}
	return append([]byte(nil), data...), nil
}

// SkillHash returns the SHA-256 of the embedded skill.
func SkillHash() (string, error) {
	data, err := Skill()
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(data)), nil
}

// SkillPathForGroup returns the canonical path for a skill group.
func SkillPathForGroup(paths Paths, group SkillGroup) string {
	if group == SkillClaude {
		return paths.ClaudeSkillPath()
	}
	return paths.AgentsSkillPath()
}

// SkillGroupsForHosts returns the distinct skill groups used by hosts.
func SkillGroupsForHosts(hosts []Host) []SkillGroup {
	seen := make(map[SkillGroup]bool)
	var out []SkillGroup
	for _, h := range hosts {
		g := h.SkillGroup()
		if !seen[g] {
			seen[g] = true
			out = append(out, g)
		}
	}
	return out
}

// InstallSkill writes the embedded skill to the directories used by hosts.
func InstallSkill(paths Paths, hosts []Host, force bool, fsys FS) ([]SkillResult, error) {
	if fsys == nil {
		fsys = OSFS{}
	}
	data, err := Skill()
	if err != nil {
		return nil, err
	}
	groups := SkillGroupsForHosts(hosts)
	results := make([]SkillResult, 0, len(groups))
	var conflict bool
	for _, group := range groups {
		result := installSkillFile(fsys, SkillPathForGroup(paths, group), data, force)
		results = append(results, result)
		if result.Status == SkillStatusConflict {
			conflict = true
		}
		if result.Status == SkillStatusFailed {
			return results, fmt.Errorf("install skill %s: %s", result.Path, result.Error)
		}
	}
	if conflict {
		return results, ErrSkillConflict
	}
	return results, nil
}

func installSkillFile(fsys FS, path string, data []byte, force bool) SkillResult {
	result := SkillResult{Path: path}
	if err := fsys.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		result.Status = SkillStatusFailed
		result.Error = err.Error()
		return result
	}
	current, err := fsys.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		if err := fsys.WriteFileAtomic(path, data, 0o600); err != nil {
			result.Status = SkillStatusFailed
			result.Error = err.Error()
			return result
		}
		result.Status = SkillStatusCreated
		return result
	case err != nil:
		result.Status = SkillStatusFailed
		result.Error = err.Error()
		return result
	}
	if bytes.Equal(current, data) {
		result.Status = SkillStatusCurrent
		return result
	}
	if !force && !isBlindEnvSkill(current) {
		result.Status = SkillStatusConflict
		result.Error = "existing SKILL.md is not a BlindEnv skill; use --force to replace it"
		return result
	}
	if _, err := fsys.Backup(path); err != nil {
		result.Status = SkillStatusFailed
		result.Error = err.Error()
		return result
	}
	if err := fsys.WriteFileAtomic(path, data, 0o600); err != nil {
		result.Status = SkillStatusFailed
		result.Error = err.Error()
		return result
	}
	result.Status = SkillStatusUpdated
	return result
}

// isBlindEnvSkill reports whether the document declares name: blindenv in its
// frontmatter.
func isBlindEnvSkill(data []byte) bool {
	return frontmatterName(data) == "blindenv"
}

func frontmatterName(data []byte) string {
	lines := strings.Split(string(data), "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return ""
	}
	for _, line := range lines[1:] {
		line = strings.TrimSpace(line)
		if line == "---" {
			return ""
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		if strings.TrimSpace(key) == "name" {
			return strings.Trim(strings.TrimSpace(value), `"'`)
		}
	}
	return ""
}
