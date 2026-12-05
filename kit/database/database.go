// Package database opens a MySQL pool and runs a transaction.
package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/go-sql-driver/mysql"
)

// Open connects to MySQL, applies the pool limits and pings before returning.
// The caller closes the pool.
func Open(ctx context.Context, cfg Config) (*sql.DB, error) {
	if err := validateDSN(cfg.DSN); err != nil {
		return nil, err
	}
	db, err := sql.Open("mysql", cfg.DSN)
	if err != nil {
		return nil, fmt.Errorf("database: open: %w", err)
	}
	applyPool(db, cfg)
	pingTimeout := cfg.PingTimeout
	if pingTimeout <= 0 {
		pingTimeout = defaultPingTimeout
	}
	pingCtx, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("database: ping: %w", err)
	}
	return db, nil
}

func validateDSN(dsn string) error {
	parsed, err := mysql.ParseDSN(dsn)
	if err != nil {
		return fmt.Errorf("database: parse dsn: %w", err)
	}
	if parsed.User == "" || parsed.Addr == "" || parsed.DBName == "" {
		return errors.New("database: dsn needs a user, address and database name")
	}
	if !parsed.ParseTime {
		return errors.New("database: dsn must set parseTime=true")
	}
	// multiStatements lets one query string run several statements. Every
	// query in this module is a single statement with placeholders.
	if parsed.MultiStatements {
		return errors.New("database: multiStatements is not allowed")
	}
	// clientFoundRows makes INSERT ... ON DUPLICATE KEY UPDATE report 1 for
	// both an insert and a no-op update, which idempotency uses to tell those
	// cases apart.
	if parsed.ClientFoundRows {
		return errors.New("database: clientFoundRows is not allowed")
	}
	return nil
}

func applyPool(db *sql.DB, cfg Config) {
	maxOpen := cfg.MaxOpenConns
	if maxOpen <= 0 {
		maxOpen = defaultMaxOpenConns
	}
	maxIdle := cfg.MaxIdleConns
	if maxIdle <= 0 {
		maxIdle = defaultMaxIdleConns
	}
	if maxIdle > maxOpen {
		maxIdle = maxOpen
	}
	lifetime := cfg.ConnMaxLifetime
	if lifetime <= 0 {
		lifetime = defaultConnMaxLifetime
	}
	idleTime := cfg.ConnMaxIdleTime
	if idleTime <= 0 {
		idleTime = defaultConnMaxIdleTime
	}
	db.SetMaxOpenConns(maxOpen)
	db.SetMaxIdleConns(maxIdle)
	db.SetConnMaxLifetime(lifetime)
	db.SetConnMaxIdleTime(idleTime)
}

// WithinTransaction runs fn in one transaction and rolls it back unless fn
// returns nil. Read committed avoids gap-lock deadlocks between the relay and
// writers; correctness comes from row locks and unique keys, not from a
// repeatable snapshot.
func WithinTransaction(ctx context.Context, db *sql.DB, fn func(ctx context.Context, tx *sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return fmt.Errorf("database: begin: %w", err)
	}
	if err := fn(ctx, tx); err != nil {
		if rbErr := tx.Rollback(); rbErr != nil && !errors.Is(rbErr, sql.ErrTxDone) {
			return fmt.Errorf("%w; rollback: %w", err, rbErr)
		}
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("database: commit: %w", err)
	}
	return nil
}

// WithinTransactionRetry runs fn in a transaction and, when MySQL aborts it
// with 1213 or 1205, tries again up to attempts times. attempts below 1 uses
// DefaultTxAttempts. fn must be safe to run again after a rollback.
func WithinTransactionRetry(ctx context.Context, db *sql.DB, attempts int, fn func(ctx context.Context, tx *sql.Tx) error) error {
	if attempts < 1 {
		attempts = DefaultTxAttempts
	}
	var err error
	for attempt := 1; attempt <= attempts; attempt++ {
		err = WithinTransaction(ctx, db, fn)
		if err == nil || !IsTransient(err) || attempt == attempts {
			return err
		}
	}
	return err
}

// DurationMicros converts d for a MySQL INTERVAL ? MICROSECOND placeholder.
func DurationMicros(d time.Duration) int64 {
	if d <= 0 {
		return 0
	}
	return d.Microseconds()
}
