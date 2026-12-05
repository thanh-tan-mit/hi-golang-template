//go:build integration

package order

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/thanh-tan-mit/hi-golang-template/kit/apperr"
	"github.com/thanh-tan-mit/hi-golang-template/kit/auth"
	"github.com/thanh-tan-mit/hi-golang-template/kit/outbox"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/order/constants"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/order/consumer"
)

func TestConcurrentCreatesOneOrder(t *testing.T) {
	db := openOrderDB(t)
	repo := openRepo(t, db)
	release := make(chan struct{})
	entered := make(chan struct{})
	var inserts atomic.Int32
	gate := &gateOutbox{entered: entered, release: release, inserts: &inserts}
	use := CreateOrder{
		DB: db, Orders: repo, Outbox: gate, Rates: fixedRate{}, TTL: time.Hour,
		Now: func() time.Time { return time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC) },
	}
	ctx := callerContext("user-1")
	cmd := sampleCommand("idem-key-1", "10")
	var wg sync.WaitGroup
	results := make([]CreateResult, 2)
	errs := make([]error, 2)
	start := make(chan struct{})
	for i := range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			results[i], errs[i] = use.Execute(ctx, cmd)
		}()
	}
	close(start)
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("first transaction did not reach the outbox")
	}
	time.Sleep(150 * time.Millisecond)
	close(release)
	wg.Wait()
	for i := range 2 {
		if errs[i] != nil {
			t.Fatal(errs[i])
		}
	}
	if string(results[0].Body) != string(results[1].Body) {
		t.Fatalf("bodies differ %s %s", results[0].Body, results[1].Body)
	}
	if inserts.Load() != 1 {
		t.Fatalf("outbox inserts = %d", inserts.Load())
	}
	var orders int
	if err := db.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM orders`).Scan(&orders); err != nil {
		t.Fatal(err)
	}
	if orders != 1 {
		t.Fatalf("orders = %d", orders)
	}
}

func TestSameKeyDifferentBodyConflicts(t *testing.T) {
	db := openOrderDB(t)
	repo := openRepo(t, db)
	use := CreateOrder{DB: db, Orders: repo, Outbox: outbox.Store{}, Rates: fixedRate{}, TTL: time.Hour}
	ctx := callerContext("user-1")
	if _, err := use.Execute(ctx, sampleCommand("idem-key-2", "10")); err != nil {
		t.Fatal(err)
	}
	_, err := use.Execute(ctx, sampleCommand("idem-key-2", "11"))
	if !apperr.IsKind(err, apperr.KindConflict) {
		t.Fatalf("err = %v", err)
	}
	var orders int
	if err := db.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM orders`).Scan(&orders); err != nil {
		t.Fatal(err)
	}
	if orders != 1 {
		t.Fatalf("orders = %d", orders)
	}
}

func TestRollbackLeavesNothing(t *testing.T) {
	db := openOrderDB(t)
	repo := openRepo(t, db)
	use := CreateOrder{DB: db, Orders: repo, Outbox: failingOutbox{}, Rates: fixedRate{}, TTL: time.Hour}
	ctx := callerContext("user-1")
	_, err := use.Execute(ctx, sampleCommand("idem-key-3", "10"))
	if err == nil {
		t.Fatal("expected error")
	}
	var orders, records int
	if err := db.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM orders`).Scan(&orders); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM idempotency_records`).Scan(&records); err != nil {
		t.Fatal(err)
	}
	if orders != 0 || records != 0 {
		t.Fatalf("orders=%d records=%d", orders, records)
	}
}

func TestRedeliveryDoesNotApplyTwice(t *testing.T) {
	db := openOrderDB(t)
	repo := openRepo(t, db)
	use := CreateOrder{DB: db, Orders: repo, Outbox: outbox.Store{}, Rates: fixedRate{}, TTL: time.Hour}
	ctx := callerContext("user-1")
	if _, err := use.Execute(ctx, sampleCommand("idem-key-4", "10")); err != nil {
		t.Fatal(err)
	}
	var event outbox.Event
	err := db.QueryRowContext(ctx, `SELECT id, aggregate_type, aggregate_id, event_type, payload FROM outbox_events`).Scan(
		&event.ID, &event.AggregateType, &event.AggregateID, &event.Type, &event.Payload)
	if err != nil {
		t.Fatal(err)
	}
	handled := consumer.New(db)
	if err := handled.Handle(ctx, event); err != nil {
		t.Fatal(err)
	}
	if err := handled.Handle(ctx, event); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM order_projections`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("projections = %d", n)
	}
}

func TestGetHidesAnotherCaller(t *testing.T) {
	db := openOrderDB(t)
	repo := openRepo(t, db)
	create := CreateOrder{DB: db, Orders: repo, Outbox: outbox.Store{}, Rates: fixedRate{}, TTL: time.Hour}
	owner := callerContext("user-1")
	result, err := create.Execute(owner, sampleCommand("idem-key-5", "10"))
	if err != nil {
		t.Fatal(err)
	}
	var id string
	if err := db.QueryRow(`SELECT id FROM orders`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	get := GetOrder{Orders: repo}
	other := callerContext("user-2")
	if _, err := get.Execute(other, id); !apperr.IsKind(err, apperr.KindNotFound) {
		t.Fatalf("other caller err = %v body %s", err, result.Body)
	}
	if _, err := get.Execute(owner, id); err != nil {
		t.Fatal(err)
	}
}

func TestReplaySkipsTheRateProvider(t *testing.T) {
	db := openOrderDB(t)
	repo := openRepo(t, db)
	rates := &countingRate{}
	use := CreateOrder{DB: db, Orders: repo, Outbox: outbox.Store{}, Rates: rates, TTL: time.Hour}
	ctx := callerContext("user-1")
	cmd := sampleCommand("idem-key-replay", "10")
	first, err := use.Execute(ctx, cmd)
	if err != nil {
		t.Fatal(err)
	}
	rates.fail.Store(true)
	second, err := use.Execute(ctx, cmd)
	if err != nil {
		t.Fatal(err)
	}
	if !second.IsReplay || string(second.Body) != string(first.Body) || rates.calls.Load() != 1 {
		t.Fatalf("replay=%v calls=%d", second.IsReplay, rates.calls.Load())
	}
}

func TestAPIKeyDoesNotShareJWTOrder(t *testing.T) {
	db := openOrderDB(t)
	repo := openRepo(t, db)
	use := CreateOrder{DB: db, Orders: repo, Outbox: outbox.Store{}, Rates: fixedRate{}, TTL: time.Hour}
	jwt := auth.WithPrincipal(context.Background(), auth.Principal{Issuer: "https://orders.local", Subject: "alice"})
	api := auth.WithPrincipal(context.Background(), auth.Principal{Issuer: auth.IssuerAPIKey, Subject: "alice"})
	cmd := sampleCommand("idem-key-shared", "10")
	if _, err := use.Execute(jwt, cmd); err != nil {
		t.Fatal(err)
	}
	if _, err := use.Execute(api, cmd); err != nil {
		t.Fatal(err)
	}
	var orders int
	if err := db.QueryRow(`SELECT COUNT(*) FROM orders`).Scan(&orders); err != nil {
		t.Fatal(err)
	}
	if orders != 2 {
		t.Fatalf("orders = %d", orders)
	}
	var id string
	jwtID, err := auth.Principal{Issuer: "https://orders.local", Subject: "alice"}.CallerID()
	if err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT id FROM orders WHERE owner_id = ?`, jwtID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := (GetOrder{Orders: repo}).Execute(api, id); !apperr.IsKind(err, apperr.KindNotFound) {
		t.Fatalf("api key read jwt order: %v", err)
	}
}

func TestWriteFailureBeforeCommitLeavesNothing(t *testing.T) {
	db := openOrderDB(t)
	repo := openRepo(t, db)
	use := CreateOrder{DB: db, Orders: repo, Outbox: failingOutbox{}, Rates: fixedRate{}, TTL: time.Hour}
	_, err := use.Execute(callerContext("user-1"), sampleCommand("idem-key-fail", "10"))
	if err == nil {
		t.Fatal("expected error")
	}
	for _, table := range []string{"orders", "outbox_events", "idempotency_records"} {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Fatalf("%s = %d", table, n)
		}
	}
}

type countingRate struct {
	calls atomic.Int32
	fail  atomic.Bool
}

func TestInvalidCurrencySkipsTheRateProvider(t *testing.T) {
	db := openOrderDB(t)
	repo := openRepo(t, db)
	rates := &countingRate{}
	use := CreateOrder{DB: db, Orders: repo, Outbox: outbox.Store{}, Rates: rates, TTL: time.Hour}
	ctx := callerContext("user-1")
	_, err := use.Execute(ctx, CreateCommand{
		IdempotencyKey: "idem-key-badcur",
		BaseCurrency:   "U$",
		QuoteCurrency:  "VND",
		Amount:         "10",
	})
	if rates.calls.Load() != 0 {
		t.Fatalf("provider calls = %d", rates.calls.Load())
	}
	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.Kind != apperr.KindInvalid || appErr.Code != constants.CodeInvalidOrder {
		t.Fatalf("err = %v", err)
	}

	rates = &countingRate{}
	use.Rates = rates
	_, err = use.Execute(ctx, CreateCommand{
		IdempotencyKey: "idem-key-badamt",
		BaseCurrency:   "USD",
		QuoteCurrency:  "VND",
		Amount:         "nope",
	})
	if rates.calls.Load() != 0 {
		t.Fatalf("amount provider calls = %d", rates.calls.Load())
	}
	if !errors.As(err, &appErr) || appErr.Kind != apperr.KindInvalid || appErr.Code != constants.CodeInvalidOrder {
		t.Fatalf("amount err = %v", err)
	}

	_, err = use.Execute(ctx, CreateCommand{
		IdempotencyKey: "idem-key-zero",
		BaseCurrency:   "USD",
		QuoteCurrency:  "VND",
		Amount:         "0",
	})
	if !errors.As(err, &appErr) || appErr.Kind != apperr.KindInvalid || appErr.Code != constants.CodeInvalidOrder {
		t.Fatalf("zero amount err = %v", err)
	}
}

func TestWellFormedUnknownCurrencyStillAsksTheProvider(t *testing.T) {
	db := openOrderDB(t)
	repo := openRepo(t, db)
	rates := &countingRate{}
	rates.fail.Store(true)
	use := CreateOrder{DB: db, Orders: repo, Outbox: outbox.Store{}, Rates: rates, TTL: time.Hour}
	_, err := use.Execute(callerContext("user-1"), CreateCommand{
		IdempotencyKey: "idem-key-zzz",
		BaseCurrency:   "ZZZ",
		QuoteCurrency:  "USD",
		Amount:         "10",
	})
	if rates.calls.Load() != 1 || !apperr.IsKind(err, apperr.KindUnavailable) {
		t.Fatalf("calls=%d err=%v", rates.calls.Load(), err)
	}
	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.Code != constants.CodeRateUnavailable {
		t.Fatalf("err = %v", err)
	}
}

func (r *countingRate) Quote(context.Context, string, string) (RateQuote, error) {
	r.calls.Add(1)
	if r.fail.Load() {
		return RateQuote{}, errors.New("down")
	}
	return fixedRate{}.Quote(context.Background(), "USD", "VND")
}
