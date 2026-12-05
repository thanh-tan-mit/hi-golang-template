//go:build integration

package outbox

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/thanh-tan-mit/hi-golang-template/kit/database"
)

func TestTwoRelaysNeverClaimTheSameRow(t *testing.T) {
	entered := make(chan struct{}, 2)
	release := make(chan struct{})
	// afterLock runs after this claim has locked and updated its rows, and
	// before that transaction commits. The other claim skips those locks.
	// If it waited on them, this callback would not run and the test times out.
	db := openOutboxDBAfterLock(t, func() {
		entered <- struct{}{}
		<-release
	})
	ctx := context.Background()
	for i := range 12 {
		insertEvent(t, ctx, db, fmt.Sprintf("10000000-0000-4000-8000-%012d", i), fmt.Sprintf("agg-%d", i), time.Time{})
	}

	var mu sync.Mutex
	var ids []string
	errCh := make(chan error, 2)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			batch, err := (Store{}).claim(ctx, db, Config{BatchSize: 12, Lease: time.Minute})
			if err != nil {
				errCh <- err
				return
			}
			mu.Lock()
			for _, item := range batch {
				ids = append(ids, item.ID)
			}
			mu.Unlock()
		}()
	}
	close(start)

	timeout := time.NewTimer(5 * time.Second)
	defer timeout.Stop()
	for range 2 {
		select {
		case <-entered:
		case err := <-errCh:
			close(release)
			t.Fatal(err)
		case <-timeout.C:
			close(release)
			wg.Wait()
			t.Fatal("second relay blocked instead of skipping locked rows")
		}
	}
	close(release)
	wg.Wait()
	select {
	case err := <-errCh:
		t.Fatal(err)
	default:
	}
	seen := map[string]struct{}{}
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			t.Fatalf("row claimed twice: %s", id)
		}
		seen[id] = struct{}{}
	}
	if len(seen) != 12 {
		t.Fatalf("claimed %d of 12", len(seen))
	}
}

func TestStaleClaimTokenCannotMarkSent(t *testing.T) {
	db := openOutboxDB(t)
	ctx := context.Background()
	id := "20000000-0000-4000-8000-000000000001"
	insertEvent(t, ctx, db, id, "agg", time.Time{})
	batch, err := (Store{}).claim(ctx, db, Config{Lease: time.Minute})
	if err != nil || len(batch) != 1 {
		t.Fatalf("claim: %v %d", err, len(batch))
	}
	ok, err := (Store{}).MarkSent(ctx, db, id, "ffffffff-ffff-4fff-8fff-ffffffffffff")
	if err != nil || ok {
		t.Fatalf("stale token marked sent: ok=%v err=%v", ok, err)
	}
	if status := statusOf(t, ctx, db, id); status != StatusSending {
		t.Fatalf("status = %s", status)
	}

	if _, err := db.ExecContext(ctx, `UPDATE outbox_events SET lease_until = DATE_SUB(NOW(6), INTERVAL 1 SECOND) WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}
	again, err := (Store{}).claim(ctx, db, Config{Lease: time.Minute})
	if err != nil || len(again) != 1 {
		t.Fatalf("reclaim: %v", err)
	}
	if again[0].Token == batch[0].Token {
		t.Fatal("reclaim reused the claim token")
	}
	ok, err = (Store{}).MarkSent(ctx, db, id, batch[0].Token)
	if err != nil || ok {
		t.Fatalf("old token after reclaim: ok=%v err=%v", ok, err)
	}
	ok, err = (Store{}).MarkSent(ctx, db, id, again[0].Token)
	if err != nil || !ok {
		t.Fatalf("owner token: ok=%v err=%v", ok, err)
	}
	if status := statusOf(t, ctx, db, id); status != StatusSent {
		t.Fatalf("status = %s", status)
	}
}

func TestOnlyOldestUnsentEventIsEligible(t *testing.T) {
	db := openOutboxDB(t)
	ctx := context.Background()
	older := "30000000-0000-4000-8000-000000000001"
	newer := "30000000-0000-4000-8000-000000000002"
	insertEvent(t, ctx, db, older, "same", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	insertEvent(t, ctx, db, newer, "same", time.Date(2026, 1, 1, 0, 0, 1, 0, time.UTC))

	log := slog.New(slog.DiscardHandler)
	var published []string
	relay, err := NewRelay(db, publisherFunc(func(_ context.Context, event Event) error {
		published = append(published, event.ID)
		return nil
	}), log, Config{BatchSize: 10, Lease: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	n, err := relay.Dispatch(ctx)
	if err != nil || n != 1 || len(published) != 1 || published[0] != older {
		t.Fatalf("first dispatch n=%d published=%v err=%v", n, published, err)
	}
	n, err = relay.Dispatch(ctx)
	if err != nil || n != 1 || published[1] != newer {
		t.Fatalf("second dispatch n=%d published=%v err=%v", n, published, err)
	}
}

func TestDeadEventHoldsTheAggregateUntilRedrive(t *testing.T) {
	db := openOutboxDB(t)
	ctx := context.Background()
	older := "40000000-0000-4000-8000-000000000001"
	newer := "40000000-0000-4000-8000-000000000002"
	insertEvent(t, ctx, db, older, "same", time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC))
	insertEvent(t, ctx, db, newer, "same", time.Date(2026, 1, 2, 0, 0, 1, 0, time.UTC))

	relay, err := NewRelay(db, publisherFunc(func(context.Context, Event) error {
		return fmt.Errorf("downstream down")
	}), slog.New(slog.DiscardHandler), Config{BatchSize: 10, Lease: time.Minute, MaxAttempts: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := relay.Dispatch(ctx); err != nil {
		t.Fatal(err)
	}
	if status := statusOf(t, ctx, db, older); status != StatusDead {
		t.Fatalf("older status = %s", status)
	}
	n, err := relay.Dispatch(ctx)
	if err != nil || n != 0 {
		t.Fatalf("newer was claimed: n=%d err=%v", n, err)
	}
	if err := (Store{}).Redrive(ctx, db, older); err != nil {
		t.Fatal(err)
	}
	var gotID string
	if err := db.QueryRowContext(ctx, `SELECT id FROM outbox_events WHERE id = ? AND status = ?`, older, StatusPending).Scan(&gotID); err != nil {
		t.Fatal(err)
	}
	if gotID != older {
		t.Fatal("redrive changed the event id")
	}
}

func TestInboxDedupesInTheSameTransaction(t *testing.T) {
	db := openOutboxDB(t)
	ctx := context.Background()
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS inbox_effect (event_id CHAR(36) PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`DROP TABLE IF EXISTS inbox_effect`) })
	inbox := Inbox{Consumer: "orders"}
	const eventID = "50000000-0000-4000-8000-000000000001"
	apply := func() (bool, error) {
		var isNew bool
		err := database.WithinTransaction(ctx, db, func(ctx context.Context, tx *sql.Tx) error {
			var err error
			isNew, err = inbox.TryRecord(ctx, tx, eventID)
			if err != nil || !isNew {
				return err
			}
			_, err = tx.ExecContext(ctx, `INSERT INTO inbox_effect (event_id) VALUES (?)`, eventID)
			return err
		})
		return isNew, err
	}
	isNew, err := apply()
	if err != nil || !isNew {
		t.Fatalf("first: new=%v err=%v", isNew, err)
	}
	isNew, err = apply()
	if err != nil || isNew {
		t.Fatalf("second: new=%v err=%v", isNew, err)
	}
	var n int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM inbox_effect`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("effects = %d", n)
	}
}

func TestSequenceIgnoresApplicationClock(t *testing.T) {
	db := openOutboxDB(t)
	ctx := context.Background()
	first := "60000000-0000-4000-8000-000000000001"
	second := "60000000-0000-4000-8000-000000000002"
	insertEvent(t, ctx, db, first, "same", time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC))
	insertEvent(t, ctx, db, second, "same", time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC))
	batch, err := (Store{}).claim(ctx, db, Config{BatchSize: 10, Lease: time.Minute})
	if err != nil || len(batch) != 1 || batch[0].ID != first {
		t.Fatalf("claimed %+v %v", batch, err)
	}
}

func TestPublisherPanicBecomesDead(t *testing.T) {
	db := openOutboxDB(t)
	ctx := context.Background()
	id := "70000000-0000-4000-8000-000000000001"
	insertEvent(t, ctx, db, id, "agg", time.Time{})
	relay, err := NewRelay(db, publisherFunc(func(context.Context, Event) error {
		panic("publisher exploded")
	}), slog.New(slog.DiscardHandler), Config{Lease: time.Minute, MaxAttempts: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := relay.Dispatch(ctx); err != nil {
		t.Fatal(err)
	}
	if status := statusOf(t, ctx, db, id); status != StatusDead {
		t.Fatalf("status = %s", status)
	}
}

func TestPublishTimeoutDoesNotBlock(t *testing.T) {
	db := openOutboxDB(t)
	ctx := context.Background()
	id := "71000000-0000-4000-8000-000000000001"
	insertEvent(t, ctx, db, id, "agg", time.Time{})
	relay, err := NewRelay(db, publisherFunc(func(ctx context.Context, _ Event) error {
		<-ctx.Done()
		return ctx.Err()
	}), slog.New(slog.DiscardHandler), Config{Lease: time.Minute, PublishTimeout: 200 * time.Millisecond, MaxAttempts: 3})
	if err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	if _, err := relay.Dispatch(ctx); err != nil {
		t.Fatal(err)
	}
	if time.Since(started) > 2*time.Second {
		t.Fatalf("dispatch blocked for %s", time.Since(started))
	}
	if status := statusOf(t, ctx, db, id); status != StatusPending {
		t.Fatalf("status = %s", status)
	}
}

func TestMarkSentSurvivesCallerCancel(t *testing.T) {
	db := openOutboxDB(t)
	ctx, cancel := context.WithCancel(context.Background())
	id := "72000000-0000-4000-8000-000000000001"
	insertEvent(t, ctx, db, id, "agg", time.Time{})
	relay, err := NewRelay(db, publisherFunc(func(context.Context, Event) error {
		cancel()
		return nil
	}), slog.New(slog.DiscardHandler), Config{Lease: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := relay.Dispatch(ctx); err != nil {
		t.Fatal(err)
	}
	if status := statusOf(t, context.Background(), db, id); status != StatusSent {
		t.Fatalf("status = %s", status)
	}
}

func TestSlowBatchStopsAtTheLease(t *testing.T) {
	db := openOutboxDB(t)
	ctx := context.Background()
	first := "73000000-0000-4000-8000-000000000001"
	second := "73000000-0000-4000-8000-000000000002"
	insertEvent(t, ctx, db, first, "a", time.Time{})
	insertEvent(t, ctx, db, second, "b", time.Time{})
	var published int
	relay, err := NewRelay(db, publisherFunc(func(context.Context, Event) error {
		published++
		return nil
	}), slog.New(slog.DiscardHandler), Config{BatchSize: 10, Lease: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	relay.now = func() time.Time {
		if published == 0 {
			return started
		}
		return started.Add(time.Hour)
	}
	n, err := relay.Dispatch(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if published != 1 || n != 2 {
		t.Fatalf("published=%d claimed=%d", published, n)
	}
	if statusOf(t, ctx, db, first) != StatusSent {
		t.Fatalf("first=%s", statusOf(t, ctx, db, first))
	}
	if status := statusOf(t, ctx, db, second); status != StatusPending {
		t.Fatalf("second=%s", status)
	}
	if attempts := attemptsOf(t, ctx, db, second); attempts != 0 {
		t.Fatalf("second attempts=%d", attempts)
	}
}

// TestLeaseExpiryReleasesTheUnpublishedTail is the six-event case: three
// publishes fit, then the lease check fails. The three claimed rows that were
// not published go back to pending and the claim attempt is returned.
func TestLeaseExpiryReleasesTheUnpublishedTail(t *testing.T) {
	db := openOutboxDB(t)
	ctx := context.Background()
	ids := make([]string, 6)
	for i := range ids {
		ids[i] = fmt.Sprintf("84000000-0000-4000-8000-%012d", i)
		insertEvent(t, ctx, db, ids[i], fmt.Sprintf("agg-%d", i), time.Time{})
	}
	var published int
	relay, err := NewRelay(db, publisherFunc(func(context.Context, Event) error {
		published++
		return nil
	}), slog.New(slog.DiscardHandler), Config{BatchSize: 6, Lease: time.Second, PublishTimeout: 600 * time.Millisecond, MaxAttempts: 8})
	if err != nil {
		t.Fatal(err)
	}
	base := time.Now()
	calls := 0
	relay.now = func() time.Time {
		calls++
		// The first call stamps the batch. The next three are the lease checks
		// for the publishes that still fit. The fourth check is past the lease.
		if calls <= 4 {
			return base
		}
		return base.Add(time.Hour)
	}
	n, err := relay.Dispatch(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if published != 3 || n != 6 {
		t.Fatalf("published=%d claimed=%d", published, n)
	}
	for i, id := range ids {
		status := statusOf(t, ctx, db, id)
		attempts := attemptsOf(t, ctx, db, id)
		if i < 3 {
			if status != StatusSent {
				t.Fatalf("%s status=%s", id, status)
			}
			continue
		}
		if status != StatusPending || attempts != 0 {
			t.Fatalf("%s status=%s attempts=%d", id, status, attempts)
		}
	}
	var again int
	next, err := NewRelay(db, publisherFunc(func(context.Context, Event) error {
		again++
		return nil
	}), slog.New(slog.DiscardHandler), Config{BatchSize: 6, Lease: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := next.Dispatch(ctx); err != nil {
		t.Fatal(err)
	}
	if again != 3 {
		t.Fatalf("reclaimed %d", again)
	}
}

func TestCrashedClaimBecomesDead(t *testing.T) {
	db := openOutboxDB(t)
	ctx := context.Background()
	id := "74000000-0000-4000-8000-000000000001"
	insertEvent(t, ctx, db, id, "agg", time.Time{})
	if _, err := db.ExecContext(ctx, `
		UPDATE outbox_events
		SET status = ?, attempts = ?, lease_until = DATE_SUB(NOW(6), INTERVAL 1 SECOND)
		WHERE id = ?`, StatusSending, 8, id); err != nil {
		t.Fatal(err)
	}
	var published int
	relay, err := NewRelay(db, publisherFunc(func(context.Context, Event) error {
		published++
		return nil
	}), slog.New(slog.DiscardHandler), Config{Lease: time.Minute, MaxAttempts: 8})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := relay.Dispatch(ctx); err != nil {
		t.Fatal(err)
	}
	if published != 0 || statusOf(t, ctx, db, id) != StatusDead {
		t.Fatalf("published=%d status=%s", published, statusOf(t, ctx, db, id))
	}
}

func TestCleanupDropsOldSentAndInboxRows(t *testing.T) {
	db := openOutboxDB(t)
	ctx := context.Background()
	id := "75000000-0000-4000-8000-000000000001"
	insertEvent(t, ctx, db, id, "agg", time.Time{})
	batch, err := (Store{}).claim(ctx, db, Config{Lease: time.Minute})
	if err != nil || len(batch) != 1 {
		t.Fatal(err)
	}
	if ok, err := (Store{}).MarkSent(ctx, db, id, batch[0].Token); err != nil || !ok {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE outbox_events SET sent_at = DATE_SUB(NOW(6), INTERVAL 2 DAY) WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO inbox (consumer, event_id, received_at) VALUES ('c', ?, DATE_SUB(NOW(6), INTERVAL 2 DAY))`, id); err != nil {
		t.Fatal(err)
	}
	n, err := (Store{}).DeleteSent(ctx, db, 24*time.Hour, 10)
	if err != nil || n != 1 {
		t.Fatalf("sent deleted %d: %v", n, err)
	}
	n, err = (Inbox{}).DeleteOlder(ctx, db, 24*time.Hour, 10)
	if err != nil || n != 1 {
		t.Fatalf("inbox deleted %d: %v", n, err)
	}
}

func TestRedeliveryAfterCrashAppliesOnce(t *testing.T) {
	db := openOutboxDB(t)
	ctx := context.Background()
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS crash_effect (event_id CHAR(36) PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`DROP TABLE IF EXISTS crash_effect`) })
	id := "76000000-0000-4000-8000-000000000001"
	insertEvent(t, ctx, db, id, "agg", time.Time{})
	batch, err := (Store{}).claim(ctx, db, Config{Lease: time.Minute})
	if err != nil || len(batch) != 1 {
		t.Fatal(err)
	}
	apply := func(event Event) error {
		return database.WithinTransaction(ctx, db, func(ctx context.Context, tx *sql.Tx) error {
			isNew, err := (Inbox{Consumer: "crash"}).TryRecord(ctx, tx, event.ID)
			if err != nil || !isNew {
				return err
			}
			_, err = tx.ExecContext(ctx, `INSERT INTO crash_effect (event_id) VALUES (?)`, event.ID)
			return err
		})
	}
	if err := apply(batch[0].Event); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE outbox_events SET lease_until = DATE_SUB(NOW(6), INTERVAL 1 SECOND) WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}
	relay, err := NewRelay(db, publisherFunc(func(_ context.Context, event Event) error {
		return apply(event)
	}), slog.New(slog.DiscardHandler), Config{Lease: time.Minute, MaxAttempts: 5})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := relay.Dispatch(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM crash_effect`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 || statusOf(t, ctx, db, id) != StatusSent {
		t.Fatalf("effects=%d status=%s", n, statusOf(t, ctx, db, id))
	}
}

func TestCancelMidBatchReleasesTheRest(t *testing.T) {
	db := openOutboxDB(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ids := make([]string, 10)
	base := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	for i := range ids {
		ids[i] = fmt.Sprintf("81000000-0000-4000-8000-%012d", i)
		insertEvent(t, ctx, db, ids[i], fmt.Sprintf("agg-%d", i), base.Add(time.Duration(i)*time.Second))
	}
	var published atomic.Int32
	relay, err := NewRelay(db, publisherFunc(func(context.Context, Event) error {
		if published.Add(1) == 1 {
			cancel()
		}
		time.Sleep(300 * time.Millisecond)
		return nil
	}), slog.New(slog.DiscardHandler), Config{BatchSize: 16, Lease: time.Minute, PublishTimeout: 10 * time.Second, MaxAttempts: 8})
	if err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	if _, err := relay.Dispatch(ctx); err != nil && err != context.Canceled {
		t.Fatal(err)
	}
	elapsed := time.Since(started)
	if published.Load() != 1 {
		t.Fatalf("published %d events in %s", published.Load(), elapsed)
	}
	if elapsed > 1500*time.Millisecond {
		t.Fatalf("dispatch took %s", elapsed)
	}
	readCtx := context.Background()
	if statusOf(t, readCtx, db, ids[0]) != StatusSent {
		t.Fatalf("first status = %s", statusOf(t, readCtx, db, ids[0]))
	}
	for _, id := range ids[1:] {
		if status := statusOf(t, readCtx, db, id); status != StatusPending {
			t.Fatalf("%s status = %s", id, status)
		}
		if n := attemptsOf(t, readCtx, db, id); n != 0 {
			t.Fatalf("%s attempts = %d", id, n)
		}
	}
	var again atomic.Int32
	next, err := NewRelay(db, publisherFunc(func(context.Context, Event) error {
		again.Add(1)
		return nil
	}), slog.New(slog.DiscardHandler), Config{BatchSize: 16, Lease: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := next.Dispatch(readCtx); err != nil {
		t.Fatal(err)
	}
	if again.Load() != 9 {
		t.Fatalf("reclaimed %d", again.Load())
	}
}

func TestRepeatedShutdownDoesNotDeadLetter(t *testing.T) {
	db := openOutboxDB(t)
	ctx := context.Background()
	id := "82000000-0000-4000-8000-000000000001"
	insertEvent(t, ctx, db, id, "agg", time.Time{})
	for range 5 {
		runCtx, cancel := context.WithCancel(context.Background())
		relay, err := NewRelay(db, publisherFunc(func(context.Context, Event) error {
			t.Errorf("published during shutdown")
			return nil
		}), slog.New(slog.DiscardHandler), Config{Lease: time.Minute, MaxAttempts: 2})
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		// now runs after the claim commits and before any publish.
		relay.now = func() time.Time {
			cancel()
			return time.Now()
		}
		_, err = relay.Dispatch(runCtx)
		cancel()
		if err != nil && err != context.Canceled {
			t.Fatal(err)
		}
		if statusOf(t, ctx, db, id) == StatusDead {
			t.Fatal("shutdowns marked the event dead")
		}
		if n := attemptsOf(t, ctx, db, id); n != 0 {
			t.Fatalf("attempts = %d", n)
		}
		if statusOf(t, ctx, db, id) != StatusPending {
			t.Fatalf("status = %s", statusOf(t, ctx, db, id))
		}
	}
}

func TestReleaseIgnoresStaleToken(t *testing.T) {
	db := openOutboxDB(t)
	ctx := context.Background()
	id := "83000000-0000-4000-8000-000000000001"
	insertEvent(t, ctx, db, id, "agg", time.Time{})
	batch, err := (Store{}).claim(ctx, db, Config{Lease: time.Minute})
	if err != nil || len(batch) != 1 || batch[0].Attempts != 1 {
		t.Fatalf("claim: %+v %v", batch, err)
	}
	ok, err := (Store{}).Release(ctx, db, id, "ffffffff-ffff-4fff-8fff-ffffffffffff")
	if err != nil || ok {
		t.Fatalf("stale release ok=%v err=%v", ok, err)
	}
	if statusOf(t, ctx, db, id) != StatusSending || attemptsOf(t, ctx, db, id) != 1 {
		t.Fatalf("status=%s attempts=%d", statusOf(t, ctx, db, id), attemptsOf(t, ctx, db, id))
	}
	ok, err = (Store{}).Release(ctx, db, id, batch[0].Token)
	if err != nil || !ok {
		t.Fatalf("release ok=%v err=%v", ok, err)
	}
	if statusOf(t, ctx, db, id) != StatusPending || attemptsOf(t, ctx, db, id) != 0 {
		t.Fatalf("status=%s attempts=%d", statusOf(t, ctx, db, id), attemptsOf(t, ctx, db, id))
	}
	again, err := (Store{}).claim(ctx, db, Config{Lease: time.Minute})
	if err != nil || len(again) != 1 || again[0].Token == batch[0].Token {
		t.Fatalf("reclaim: %+v %v", again, err)
	}
}
