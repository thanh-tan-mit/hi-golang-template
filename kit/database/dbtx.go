package database

import (
	"context"
	"database/sql"
	"errors"
)

// DBTX is the subset of *sql.DB and *sql.Tx that outbox and idempotency need.
// A GORM transaction satisfies it too: pass tx.Statement.ConnPool, which is
// the *sql.Tx while a callback from gorm.DB.Transaction is running.
type DBTX interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// AsDBTX accepts *sql.DB, *sql.Tx, or a GORM ConnPool with the same methods.
func AsDBTX(pool any) (DBTX, error) {
	dbtx, ok := pool.(DBTX)
	if !ok || dbtx == nil {
		return nil, errors.New("database: pool does not implement DBTX")
	}
	return dbtx, nil
}
