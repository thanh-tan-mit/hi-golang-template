//go:build integration

package order

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/thanh-tan-mit/hi-golang-template/kit/auth"
	"github.com/thanh-tan-mit/hi-golang-template/kit/database"
	"github.com/thanh-tan-mit/hi-golang-template/kit/outbox"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/migrate"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/order/mysqlstore"
)

type fixedRate struct{}

func (fixedRate) Quote(context.Context, string, string) (RateQuote, error) {
	return RateQuote{Base: "USD", Quote: "VND", Price: decimal.RequireFromString("25000"), Source: "fake"}, nil
}

type failingOutbox struct{}

func (failingOutbox) Insert(context.Context, database.DBTX, outbox.Event) error {
	return errors.New("disk full")
}

type gateOutbox struct {
	once    sync.Once
	entered chan struct{}
	release <-chan struct{}
	inserts *atomic.Int32
}

func (g *gateOutbox) Insert(ctx context.Context, tx database.DBTX, event outbox.Event) error {
	g.inserts.Add(1)
	g.once.Do(func() { close(g.entered) })
	select {
	case <-g.release:
	case <-ctx.Done():
		return ctx.Err()
	}
	return (outbox.Store{}).Insert(ctx, tx, event)
}

func callerContext(subject string) context.Context {
	return auth.WithPrincipal(context.Background(), auth.Principal{Issuer: "test-issuer", Subject: subject})
}

func sampleCommand(key, amount string) CreateCommand {
	return CreateCommand{
		IdempotencyKey: key,
		BaseCurrency:   "USD",
		QuoteCurrency:  "VND",
		Amount:         amount,
	}
}

func openRepo(t *testing.T, db *sql.DB) *mysqlstore.Repository {
	t.Helper()
	repo, err := mysqlstore.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	return repo
}

func openOrderDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("MYSQL_TEST_DSN")
	if dsn == "" {
		t.Fatal("MYSQL_TEST_DSN is required")
	}
	db, err := database.Open(context.Background(), database.Config{DSN: dsn})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var locked int
	if err := conn.QueryRowContext(context.Background(), `SELECT GET_LOCK('go_service_kit_it', 90)`).Scan(&locked); err != nil || locked != 1 {
		t.Fatalf("lock: %v", err)
	}
	t.Cleanup(func() {
		_, _ = conn.ExecContext(context.Background(), `SELECT RELEASE_LOCK('go_service_kit_it')`)
		_ = conn.Close()
		_ = db.Close()
	})
	for _, table := range []string{"order_projections", "orders", "inbox", "outbox_events", "idempotency_records", "schema_migrations"} {
		if _, err := db.ExecContext(context.Background(), "DROP TABLE IF EXISTS "+table); err != nil {
			t.Fatal(err)
		}
	}
	if err := migrate.Apply(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"order_projections", "orders", "inbox", "outbox_events", "idempotency_records"} {
		if _, err := db.ExecContext(context.Background(), "DELETE FROM "+table); err != nil {
			t.Fatal(err)
		}
	}
	return db
}
