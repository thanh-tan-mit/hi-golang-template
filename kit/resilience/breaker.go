// Package resilience is a small circuit breaker safe for concurrent callers.
package resilience

import (
	"context"
	"errors"
	"sync"
	"time"
)

// ErrOpen means the breaker rejected the call without running it.
var ErrOpen = errors.New("circuit breaker is open")

// Breaker counts consecutive failures. The zero value is not usable; call New.
type Breaker struct {
	mu           sync.Mutex
	cfg          Config
	state        State
	failures     int
	openedAt     time.Time
	halfOpenBusy bool
	now          func() time.Time
}

// New rejects a threshold below 1 or a non-positive open interval.
func New(cfg Config) (*Breaker, error) {
	if cfg.FailureThreshold < 1 || cfg.OpenFor <= 0 {
		return nil, errors.New("resilience: failure threshold and open interval are required")
	}
	return &Breaker{cfg: cfg, now: time.Now}, nil
}

// State reports the state, moving from open to half-open once OpenFor has elapsed.
func (b *Breaker) State() State {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.advance(b.now())
	return b.state
}

// Do runs fn when the breaker is closed, or when it is the single half-open trial.
// A cancelled context is not counted as a downstream failure.
func (b *Breaker) Do(ctx context.Context, fn func(context.Context) error) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := b.allow(); err != nil {
		return err
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			b.record(errors.New("panic"))
			panic(recovered)
		}
		b.record(err)
	}()
	err = fn(ctx)
	return err
}

func (b *Breaker) allow() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.advance(b.now())
	switch b.state {
	case StateClosed:
		return nil
	case StateOpen:
		return ErrOpen
	default:
		if b.halfOpenBusy {
			return ErrOpen
		}
		b.halfOpenBusy = true
		return nil
	}
}

func (b *Breaker) advance(now time.Time) {
	if b.state == StateOpen && !now.Before(b.openedAt.Add(b.cfg.OpenFor)) {
		b.state = StateHalfOpen
		b.halfOpenBusy = false
	}
}

func (b *Breaker) record(err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err == nil {
		b.state = StateClosed
		b.failures = 0
		b.halfOpenBusy = false
		return
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		if b.state == StateHalfOpen {
			b.halfOpenBusy = false
		}
		return
	}
	if b.state == StateHalfOpen || b.failures+1 >= b.cfg.FailureThreshold {
		b.trip(b.now())
		return
	}
	b.failures++
}

func (b *Breaker) trip(now time.Time) {
	b.state = StateOpen
	b.openedAt = now
	b.failures = 0
	b.halfOpenBusy = false
}
