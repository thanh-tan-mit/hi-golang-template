package database

import "time"

const (
	defaultMaxOpenConns    = 20
	defaultMaxIdleConns    = 10
	defaultConnMaxLifetime = 30 * time.Minute
	defaultConnMaxIdleTime = 5 * time.Minute
	defaultPingTimeout     = 3 * time.Second

	// DefaultTxAttempts bounds retries of a transaction that MySQL aborts
	// with a deadlock or a lock-wait timeout.
	DefaultTxAttempts = 3
)
