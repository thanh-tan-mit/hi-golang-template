// Package migrate applies SQL files. The API and the worker do not call it.
package migrate

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/thanh-tan-mit/hi-golang-template/kit/idempotency"
	"github.com/thanh-tan-mit/hi-golang-template/kit/outbox"

	"embed"
)

//go:embed sql/*.sql
var files embed.FS

// Apply creates the kit tables and the service tables, recording each version.
func Apply(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version VARCHAR(64) NOT NULL,
			applied_at DATETIME(6) NOT NULL,
			PRIMARY KEY (version)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	steps := []struct {
		version string
		sql     string
	}{
		{version: "001_outbox", sql: outbox.SchemaSQL},
		{version: "002_idempotency", sql: idempotency.SchemaSQL},
	}
	entries, err := files.ReadDir("sql")
	if err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	for _, entry := range entries {
		body, err := files.ReadFile("sql/" + entry.Name())
		if err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
		steps = append(steps, struct {
			version string
			sql     string
		}{version: strings.TrimSuffix(entry.Name(), ".sql"), sql: string(body)})
	}
	for _, step := range steps {
		if err := applyStep(ctx, db, step.version, step.sql); err != nil {
			return err
		}
	}
	return nil
}

func applyStep(ctx context.Context, db *sql.DB, version, script string) error {
	var found int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations WHERE version = ?`, version).Scan(&found); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	if found == 1 {
		return nil
	}
	for _, stmt := range splitSQL(script) {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("migrate %s: %w", version, err)
		}
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO schema_migrations (version, applied_at) VALUES (?, NOW(6))`, version); err != nil {
		return fmt.Errorf("migrate %s: %w", version, err)
	}
	return nil
}

func splitSQL(script string) []string {
	parts := strings.Split(script, ";")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		stmt := strings.TrimSpace(part)
		if stmt != "" {
			out = append(out, stmt)
		}
	}
	return out
}
