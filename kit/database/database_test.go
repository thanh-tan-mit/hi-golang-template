package database

import (
	"database/sql"
	"strings"
	"testing"
	"time"
)

func TestValidateDSN(t *testing.T) {
	ok := "user:secret@tcp(127.0.0.1:3306)/app?parseTime=true"
	if err := validateDSN(ok); err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"empty":             "",
		"multi statements":  "user@tcp(127.0.0.1:3306)/app?parseTime=true&multiStatements=true",
		"no parse time":     "user@tcp(127.0.0.1:3306)/app",
		"no database":       "user@tcp(127.0.0.1:3306)/?parseTime=true",
		"client found rows": "user@tcp(127.0.0.1:3306)/app?parseTime=true&clientFoundRows=true",
	}
	for name, dsn := range cases {
		t.Run(name, func(t *testing.T) {
			err := validateDSN(dsn)
			if err == nil {
				t.Fatal("expected error")
			}
		})
	}
	err := validateDSN("user:secret@tcp(127.0.0.1:3306)/app")
	if err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatalf("error = %v", err)
	}
}

func TestApplyPoolDefaults(t *testing.T) {
	db := openIdle(t)
	applyPool(db, Config{})
	if db.Stats().MaxOpenConnections != defaultMaxOpenConns {
		t.Fatalf("max open = %d", db.Stats().MaxOpenConnections)
	}
}

func TestApplyPoolClampsIdle(t *testing.T) {
	db := openIdle(t)
	applyPool(db, Config{MaxOpenConns: 2, MaxIdleConns: 10, ConnMaxLifetime: time.Minute, ConnMaxIdleTime: time.Second})
	if db.Stats().MaxOpenConnections != 2 {
		t.Fatalf("max open = %d", db.Stats().MaxOpenConnections)
	}
}

func TestAsDBTX(t *testing.T) {
	if _, err := AsDBTX(nil); err == nil {
		t.Fatal("expected error")
	}
	db := openIdle(t)
	got, err := AsDBTX(db)
	if err != nil || got == nil {
		t.Fatalf("AsDBTX: %v", err)
	}
}

func TestDurationMicros(t *testing.T) {
	if DurationMicros(-time.Second) != 0 {
		t.Fatal("negative duration")
	}
	if DurationMicros(1500*time.Microsecond) != 1500 {
		t.Fatal("microseconds")
	}
}

func openIdle(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("mysql", "user@tcp(127.0.0.1:1)/app?parseTime=true")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}
