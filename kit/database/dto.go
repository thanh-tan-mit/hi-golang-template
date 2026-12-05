package database

import "time"

// Config opens one MySQL pool. Zero pool fields receive safe defaults.
// DSN must set parseTime=true and must not set multiStatements.
type Config struct {
	DSN             string
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
	ConnMaxIdleTime time.Duration
	PingTimeout     time.Duration
}
