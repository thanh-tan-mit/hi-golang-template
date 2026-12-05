//go:build integration

package idempotency

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/thanh-tan-mit/hi-golang-template/kit/database"
)

func TestConcurrentDuplicatesRunOnce(t *testing.T) {
	db := openIdemDB(t)
	ctx := context.Background()
	var calls atomic.Int32
	req := sampleRequest(t, "same-body")
	fn := func(context.Context, *sql.Tx) (Response, error) {
		calls.Add(1)
		time.Sleep(200 * time.Millisecond)
		return Response{Status: 201, Body: []byte(`{"id":"1"}`)}, nil
	}
	var wg sync.WaitGroup
	results := make([]Response, 2)
	errs := make([]error, 2)
	start := make(chan struct{})
	for i := range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			results[i], errs[i] = (Store{}).Execute(ctx, db, req, fn)
		}()
	}
	close(start)
	wg.Wait()
	for i := range 2 {
		if errs[i] != nil {
			t.Fatal(errs[i])
		}
		if string(results[i].Body) != `{"id":"1"}` || results[i].Status != 201 {
			t.Fatalf("result %d = %+v", i, results[i])
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("mutation ran %d times", calls.Load())
	}
	replays := 0
	for _, result := range results {
		if result.IsReplay {
			replays++
		}
	}
	if replays != 1 {
		t.Fatalf("replays = %d", replays)
	}
}

func TestFiftyConcurrentDuplicatesRunOnce(t *testing.T) {
	db := openIdemDB(t)
	ctx := context.Background()
	const n = 50
	var calls atomic.Int32
	req := sampleRequest(t, "fifty")
	fn := func(context.Context, *sql.Tx) (Response, error) {
		calls.Add(1)
		time.Sleep(200 * time.Millisecond)
		return Response{Status: 201, Body: []byte(`{"id":"1"}`)}, nil
	}
	var wg sync.WaitGroup
	errs := make([]error, n)
	results := make([]Response, n)
	start := make(chan struct{})
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			results[i], errs[i] = (Store{}).Execute(ctx, db, req, fn)
		}()
	}
	close(start)
	wg.Wait()
	for i := range n {
		if errs[i] != nil {
			t.Fatalf("call %d: %v", i, errs[i])
		}
		if string(results[i].Body) != `{"id":"1"}` || results[i].Status != 201 {
			t.Fatalf("result %d = %+v", i, results[i])
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("mutation ran %d times", calls.Load())
	}
}

func TestRollbackWhileOthersWait(t *testing.T) {
	db := openIdemDB(t)
	ctx := context.Background()
	const n = 50
	var calls atomic.Int32
	req := sampleRequest(t, "rollback-wait")
	fn := func(context.Context, *sql.Tx) (Response, error) {
		if calls.Add(1) == 1 {
			time.Sleep(200 * time.Millisecond)
			return Response{}, errors.New("rollback")
		}
		return Response{Status: 201, Body: []byte(`{"ok":true}`)}, nil
	}
	var wg sync.WaitGroup
	errs := make([]error, n)
	results := make([]Response, n)
	start := make(chan struct{})
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			results[i], errs[i] = (Store{}).Execute(ctx, db, req, fn)
		}()
	}
	close(start)
	wg.Wait()
	var failed int
	for i := range n {
		if errs[i] != nil {
			failed++
			continue
		}
		if string(results[i].Body) != `{"ok":true}` || results[i].Status != 201 {
			t.Fatalf("result %d = %+v", i, results[i])
		}
	}
	if failed != 1 || calls.Load() != 2 {
		t.Fatalf("failed=%d calls=%d", failed, calls.Load())
	}
}

func TestDifferentPayloadConflicts(t *testing.T) {
	db := openIdemDB(t)
	ctx := context.Background()
	var calls atomic.Int32
	fn := func(context.Context, *sql.Tx) (Response, error) {
		calls.Add(1)
		return Response{Status: 201, Body: []byte(`{"id":"1"}`)}, nil
	}
	if _, err := (Store{}).Execute(ctx, db, sampleRequest(t, "body-a"), fn); err != nil {
		t.Fatal(err)
	}
	_, err := (Store{}).Execute(ctx, db, sampleRequest(t, "body-b"), fn)
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("err = %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("calls = %d", calls.Load())
	}
}

func TestRollbackLeavesNothing(t *testing.T) {
	db := openIdemDB(t)
	ctx := context.Background()
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS idem_probe (id INT PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`DROP TABLE IF EXISTS idem_probe`) })
	req := sampleRequest(t, "rollback")
	_, err := (Store{}).Execute(ctx, db, req, func(ctx context.Context, tx *sql.Tx) (Response, error) {
		if _, err := tx.ExecContext(ctx, `INSERT INTO idem_probe (id) VALUES (1)`); err != nil {
			return Response{}, err
		}
		return Response{}, errors.New("boom")
	})
	if err == nil {
		t.Fatal("expected error")
	}
	var probes, records int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM idem_probe`).Scan(&probes); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM idempotency_records`).Scan(&records); err != nil {
		t.Fatal(err)
	}
	if probes != 0 || records != 0 {
		t.Fatalf("probes=%d records=%d", probes, records)
	}
}

func TestExpiredRecordIsNotReplayed(t *testing.T) {
	db := openIdemDB(t)
	ctx := context.Background()
	var calls atomic.Int32
	fn := func(context.Context, *sql.Tx) (Response, error) {
		n := calls.Add(1)
		body := []byte(`{"n":1}`)
		if n == 2 {
			body = []byte(`{"n":2}`)
		}
		return Response{Status: 201, Body: body}, nil
	}
	req := sampleRequest(t, "expire")
	if _, err := (Store{}).Execute(ctx, db, req, fn); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE idempotency_records SET expires_at = DATE_SUB(NOW(6), INTERVAL 1 SECOND)`); err != nil {
		t.Fatal(err)
	}
	n, err := (Store{}).DeleteExpired(ctx, db, 10)
	if err != nil || n != 1 {
		t.Fatalf("deleted %d: %v", n, err)
	}
	got, err := (Store{}).Execute(ctx, db, req, fn)
	if err != nil {
		t.Fatal(err)
	}
	if got.IsReplay || string(got.Body) != `{"n":2}` || calls.Load() != 2 {
		t.Fatalf("replayed expired record: %+v calls=%d", got, calls.Load())
	}
}

func sampleRequest(t *testing.T, body string) Request {
	t.Helper()
	scope, err := NewScope("user-1", "order.create")
	if err != nil {
		t.Fatal(err)
	}
	return Request{Scope: scope, Key: "key-12345678", Hash: HashBody([]byte(body)), TTL: time.Hour} // gitleaks:allow
}

func openIdemDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("MYSQL_TEST_DSN")
	if dsn == "" {
		t.Fatal("MYSQL_TEST_DSN is required")
	}
	db, err := database.Open(context.Background(), database.Config{DSN: dsn, MaxOpenConns: 64, MaxIdleConns: 64})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var locked int
	if err := conn.QueryRowContext(context.Background(), `SELECT GET_LOCK('go_service_kit_it', 60)`).Scan(&locked); err != nil || locked != 1 {
		t.Fatalf("lock: %v", err)
	}
	t.Cleanup(func() {
		_, _ = conn.ExecContext(context.Background(), `SELECT RELEASE_LOCK('go_service_kit_it')`)
		_ = conn.Close()
		_ = db.Close()
	})
	// Drop first so a column-type change in SchemaSQL is actually applied.
	if _, err := db.ExecContext(context.Background(), `DROP TABLE IF EXISTS idempotency_records`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(context.Background(), SchemaSQL); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(context.Background(), `DELETE FROM idempotency_records`); err != nil {
		t.Fatal(err)
	}
	return db
}
