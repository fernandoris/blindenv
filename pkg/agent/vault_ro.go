package agent

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// VaultReport is a read-only view of the vault. It never contains values.
type VaultReport struct {
	Path         string              `json:"path"`
	Exists       bool                `json:"exists"`
	Schema       int                 `json:"schema"`
	Projects     []string            `json:"projects,omitempty"`
	Environments map[string][]string `json:"environments,omitempty"`
	Error        string              `json:"error,omitempty"`
}

// ReadVaultReport inspects the vault without creating, migrating or decrypting
// it. It opens SQLite in read-only mode and reads only schema and names.
func ReadVaultReport(ctx context.Context, path string) VaultReport {
	report := VaultReport{Path: path, Environments: map[string][]string{}}
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return report
	} else if err != nil {
		report.Error = err.Error()
		return report
	}
	report.Exists = true

	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	dsn := "file:" + filepath.ToSlash(path) + "?mode=ro&_pragma=query_only(1)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		report.Error = err.Error()
		return report
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := db.PingContext(ctx); err != nil {
		report.Error = err.Error()
		return report
	}

	if err := db.QueryRowContext(ctx, `SELECT version FROM schema_version LIMIT 1`).Scan(&report.Schema); err != nil && !isNoSuchTable(err) && !errors.Is(err, sql.ErrNoRows) {
		report.Error = err.Error()
		return report
	}

	rows, err := db.QueryContext(ctx, `SELECT slug FROM projects ORDER BY slug`)
	if err != nil {
		report.Error = err.Error()
		return report
	}
	for rows.Next() {
		var slug string
		if err := rows.Scan(&slug); err != nil {
			_ = rows.Close()
			report.Error = err.Error()
			return report
		}
		report.Projects = append(report.Projects, slug)
	}
	if err := rows.Close(); err != nil {
		report.Error = err.Error()
		return report
	}

	envRows, err := db.QueryContext(ctx, `
		SELECT p.slug, e.name
		FROM environments e
		JOIN projects p ON p.id = e.project_id
		ORDER BY p.slug, e.name`)
	if err != nil {
		report.Error = err.Error()
		return report
	}
	for envRows.Next() {
		var project, environment string
		if err := envRows.Scan(&project, &environment); err != nil {
			_ = envRows.Close()
			report.Error = err.Error()
			return report
		}
		report.Environments[project] = append(report.Environments[project], environment)
	}
	_ = envRows.Close()
	return report
}

func isNoSuchTable(err error) bool {
	return strings.Contains(strings.ToLower(err.Error()), "no such table")
}
