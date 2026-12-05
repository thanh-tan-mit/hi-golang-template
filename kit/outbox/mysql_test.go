//go:build integration

package outbox

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/thanh-tan-mit/hi-golang-template/kit/database"
)

func openOutboxDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("MYSQL_TEST_DSN")
	if dsn == "" {
		t.Fatal("MYSQL_TEST_DSN is required")
	}
	db, err := database.Open(context.Background(), database.Config{DSN: dsn})
	if err != nil {
		t.Fatal(err)
	}
	prepareOutboxDB(t, db)
	return db
}

func prepareOutboxDB(t *testing.T, db *sql.DB) {
	t.Helper()
	lockSchema(t, db)
	for _, table := range []string{"inbox", "outbox_events"} {
		if _, err := db.ExecContext(context.Background(), "DROP TABLE IF EXISTS "+table); err != nil {
			t.Fatal(err)
		}
	}
	if err := ApplySchema(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(context.Background(), `DELETE FROM inbox`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(context.Background(), `DELETE FROM outbox_events`); err != nil {
		t.Fatal(err)
	}
}

func insertEvent(t *testing.T, ctx context.Context, db *sql.DB, id, aggregate string, created time.Time) {
	t.Helper()
	err := (Store{}).Insert(ctx, db, Event{
		ID:            id,
		AggregateType: "order",
		AggregateID:   aggregate,
		Type:          "order.created",
		Payload:       []byte(`{"ok":true}`),
		CreatedAt:     created,
	})
	if err != nil {
		t.Fatal(err)
	}
}

func statusOf(t *testing.T, ctx context.Context, db *sql.DB, id string) string {
	t.Helper()
	var status string
	if err := db.QueryRowContext(ctx, `SELECT status FROM outbox_events WHERE id = ?`, id).Scan(&status); err != nil {
		t.Fatal(err)
	}
	return status
}

func attemptsOf(t *testing.T, ctx context.Context, db *sql.DB, id string) int {
	t.Helper()
	var attempts int
	if err := db.QueryRowContext(ctx, `SELECT attempts FROM outbox_events WHERE id = ?`, id).Scan(&attempts); err != nil {
		t.Fatal(err)
	}
	return attempts
}

type publisherFunc func(context.Context, Event) error

func (f publisherFunc) Publish(ctx context.Context, event Event) error { return f(ctx, event) }

func lockSchema(t *testing.T, db *sql.DB) {
	t.Helper()
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var locked int
	if err := conn.QueryRowContext(context.Background(), `SELECT GET_LOCK('go_service_kit_it', 60)`).Scan(&locked); err != nil || locked != 1 {
		t.Fatalf("lock: %v (%d)", err, locked)
	}
	t.Cleanup(func() {
		_, _ = conn.ExecContext(context.Background(), `SELECT RELEASE_LOCK('go_service_kit_it')`)
		_ = conn.Close()
		_ = db.Close()
	})
}
