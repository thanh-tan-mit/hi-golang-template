package outbox

import (
	"context"
	"database/sql"
	"strings"

	_ "embed"
)

// SchemaSQL creates outbox_events and inbox. Apply it from the service
// migrator; the API process does not migrate on boot.
//
//go:embed schema.sql
var SchemaSQL string

// ApplySchema runs each statement in SchemaSQL. The pool must reject
// multiStatements, so the statements are split here.
func ApplySchema(ctx context.Context, db *sql.DB) error {
	for _, stmt := range statements(SchemaSQL) {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func statements(script string) []string {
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
