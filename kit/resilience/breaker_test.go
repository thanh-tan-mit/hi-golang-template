package resilience

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestBreakerOpensAndAllowsOneTrial(t *testing.T) {
	breaker, err := New(Config{FailureThreshold: 2, OpenFor: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	boom := errors.New("down")
	if err := breaker.Do(ctx, func(context.Context) error { return boom }); !errors.Is(err, boom) {
		t.Fatal(err)
	}
	if breaker.State() != StateClosed {
		t.Fatal("still closed after one failure")
	}
	if err := breaker.Do(ctx, func(context.Context) error { return boom }); !errors.Is(err, boom) {
		t.Fatal(err)
	}
	if breaker.State() != StateOpen {
		t.Fatalf("state = %s", breaker.State())
	}
	if err := breaker.Do(ctx, func(context.Context) error { return nil }); !errors.Is(err, ErrOpen) {
		t.Fatalf("open call = %v", err)
	}

	breaker.mu.Lock()
	breaker.now = func() time.Time { return time.Now().Add(2 * time.Hour) }
	breaker.mu.Unlock()

	entered := make(chan struct{})
	release := make(chan struct{})
	go func() {
		_ = breaker.Do(ctx, func(context.Context) error {
			close(entered)
			<-release
			return nil
		})
	}()
	<-entered
	if err := breaker.Do(ctx, func(context.Context) error {
		t.Error("second half-open call ran")
		return nil
	}); !errors.Is(err, ErrOpen) {
		t.Fatalf("second trial = %v", err)
	}
	close(release)
	waitUntil(t, func() bool { return breaker.State() == StateClosed })
}

func TestBreakerHalfOpenFailureReopens(t *testing.T) {
	breaker, err := New(Config{FailureThreshold: 1, OpenFor: time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	if err := breaker.Do(context.Background(), func(context.Context) error { return errors.New("down") }); err == nil {
		t.Fatal("expected error")
	}
	time.Sleep(2 * time.Millisecond)
	if err := breaker.Do(context.Background(), func(context.Context) error { return errors.New("still down") }); err == nil {
		t.Fatal("expected error")
	}
	if breaker.State() != StateOpen {
		t.Fatalf("state = %s", breaker.State())
	}
}

func TestBreakerIgnoresCancellation(t *testing.T) {
	breaker, err := New(Config{FailureThreshold: 1, OpenFor: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := breaker.Do(ctx, func(context.Context) error { return nil }); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if breaker.State() != StateClosed {
		t.Fatal("cancellation counted as a failure")
	}
}

func TestBreakerConcurrentFailuresTripOnce(t *testing.T) {
	breaker, err := New(Config{FailureThreshold: 5, OpenFor: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	var calls sync.WaitGroup
	start := make(chan struct{})
	for range 32 {
		calls.Add(1)
		go func() {
			defer calls.Done()
			<-start
			_ = breaker.Do(context.Background(), func(context.Context) error {
				return errors.New("down")
			})
		}()
	}
	close(start)
	calls.Wait()
	if breaker.State() != StateOpen {
		t.Fatalf("state = %s", breaker.State())
	}
}

func TestNewRejectsInvalidConfig(t *testing.T) {
	if _, err := New(Config{}); err == nil {
		t.Fatal("expected error")
	}
}

func waitUntil(t *testing.T, ready func() bool) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if ready() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("timed out")
}
