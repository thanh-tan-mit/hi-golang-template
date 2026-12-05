package gormtx

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"github.com/thanh-tan-mit/hi-golang-template/kit/database"
	"github.com/thanh-tan-mit/hi-golang-template/kit/idempotency"
	"github.com/thanh-tan-mit/hi-golang-template/kit/outbox"
)

// TestOutboxInsideGORMTransaction shows an existing GORM service calling the
// kit from the transaction it already owns. Idempotency.Execute starts the
// transaction; the callback opens GORM on that *sql.Tx and appends the outbox
// row to the same transaction.
func TestOutboxInsideGORMTransaction(t *testing.T) {
	dsn := os.Getenv("MYSQL_TEST_DSN")
	if dsn == "" {
		t.Skip("MYSQL_TEST_DSN is required")
	}
	ctx := context.Background()
	sqlDB, err := database.Open(ctx, database.Config{DSN: dsn})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	conn, err := sqlDB.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var locked int
	if err := conn.QueryRowContext(ctx, `SELECT GET_LOCK('go_service_kit_it', 90)`).Scan(&locked); err != nil || locked != 1 {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = conn.ExecContext(context.Background(), `SELECT RELEASE_LOCK('go_service_kit_it')`)
		_ = conn.Close()
	})
	for _, table := range []string{"gorm_notes", "inbox", "outbox_events", "idempotency_records"} {
		if _, err := sqlDB.ExecContext(ctx, "DROP TABLE IF EXISTS "+table); err != nil {
			t.Fatal(err)
		}
	}
	if err := outbox.ApplySchema(ctx, sqlDB); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.ExecContext(ctx, idempotency.SchemaSQL); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS gorm_notes (
			id CHAR(36) PRIMARY KEY,
			body VARCHAR(64) NOT NULL
		)`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = sqlDB.Exec(`DROP TABLE IF EXISTS gorm_notes`)
		_, _ = sqlDB.Exec(`DELETE FROM outbox_events`)
		_, _ = sqlDB.Exec(`DELETE FROM idempotency_records`)
	})

	gormDB, err := gorm.Open(mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	noteID := uuid.NewString()
	err = gormDB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`INSERT INTO gorm_notes (id, body) VALUES (?, ?)`, noteID, "hello").Error; err != nil {
			return err
		}
		dbtx, err := database.AsDBTX(tx.Statement.ConnPool)
		if err != nil {
			return err
		}
		return (outbox.Store{}).Insert(ctx, dbtx, outbox.Event{
			ID:            uuid.NewString(),
			AggregateType: "note",
			AggregateID:   noteID,
			Type:          "note.created",
			Payload:       []byte(`{"ok":true}`),
		})
	})
	if err != nil {
		t.Fatal(err)
	}

	scope, err := idempotency.NewScope("gorm-caller", "note.create")
	if err != nil {
		t.Fatal(err)
	}
	_, err = (idempotency.Store{}).Execute(ctx, sqlDB, idempotency.Request{
		Scope: scope,
		Key:   "gorm-key-1",
		Hash:  idempotency.HashBody([]byte(`{"body":"x"}`)),
		TTL:   time.Hour,
	}, func(ctx context.Context, tx *sql.Tx) (idempotency.Response, error) {
		gormTx, err := gorm.Open(mysql.New(mysql.Config{Conn: tx, SkipInitializeWithVersion: true}), &gorm.Config{})
		if err != nil {
			return idempotency.Response{}, err
		}
		id := uuid.NewString()
		if err := gormTx.WithContext(ctx).Exec(`INSERT INTO gorm_notes (id, body) VALUES (?, ?)`, id, "from-idem").Error; err != nil {
			return idempotency.Response{}, err
		}
		if err := (outbox.Store{}).Insert(ctx, tx, outbox.Event{
			ID:            uuid.NewString(),
			AggregateType: "note",
			AggregateID:   id,
			Type:          "note.created",
			Payload:       []byte(`{"ok":true}`),
		}); err != nil {
			return idempotency.Response{}, err
		}
		return idempotency.Response{}, errors.New("boom")
	})
	if err == nil {
		t.Fatal("expected rollback")
	}
	var notes int
	if err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM gorm_notes WHERE body = 'from-idem'`).Scan(&notes); err != nil {
		t.Fatal(err)
	}
	if notes != 0 {
		t.Fatalf("rolled back note still present: %d", notes)
	}
}
