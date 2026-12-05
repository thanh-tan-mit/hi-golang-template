package outbox

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"
)

// Relay claims events and publishes them after the claim transaction commits.
type Relay struct {
	db        *sql.DB
	store     Store
	publisher Publisher
	cfg       Config
	log       *slog.Logger
	now       func() time.Time
}

// NewRelay requires a database, a publisher and a logger. Publish runs outside
// the claim transaction.
func NewRelay(db *sql.DB, publisher Publisher, log *slog.Logger, cfg Config) (*Relay, error) {
	if db == nil || publisher == nil || log == nil {
		return nil, errors.New("outbox: database, publisher and logger are required")
	}
	return &Relay{db: db, publisher: publisher, cfg: withDefaults(cfg), log: log, now: time.Now}, nil
}

// Run polls until ctx is cancelled.
func (r *Relay) Run(ctx context.Context) error {
	ticker := time.NewTicker(r.cfg.PollInterval)
	defer ticker.Stop()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := r.Dispatch(ctx)
		if err != nil && ctx.Err() == nil {
			r.log.ErrorContext(ctx, "outbox dispatch failed", "error", err)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err == nil && n > 0 {
			continue
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

// Dispatch claims one batch, publishes each event, then marks it sent or
// reschedules it. Those writes, and Release of anything not yet published,
// are fenced by the claim token and use a context that survives cancellation
// of ctx, so a shutdown after a successful publish still records the send.
// Once ctx is cancelled, the publish already running may finish. No later
// publish starts. A lease that runs out before the next publish releases the
// rest of the batch the same way: pending, the claim attempt returned.
func (r *Relay) Dispatch(ctx context.Context) (int, error) {
	batch, err := r.store.claim(ctx, r.db, r.cfg)
	if err != nil {
		return 0, err
	}
	started := r.now()
	for i, item := range batch {
		if err := ctx.Err(); err != nil {
			if relErr := r.release(ctx, batch[i:]); relErr != nil {
				return len(batch), relErr
			}
			return len(batch), err
		}
		remaining := r.cfg.Lease - r.now().Sub(started)
		if remaining <= 0 {
			if relErr := r.release(ctx, batch[i:]); relErr != nil {
				return len(batch), relErr
			}
			break
		}
		timeout := r.cfg.PublishTimeout
		if timeout > remaining {
			timeout = remaining
		}
		pubCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
		pubErr := r.publish(pubCtx, item.Event)
		cancel()
		writeCtx, writeCancel := context.WithTimeout(context.WithoutCancel(ctx), r.cfg.WriteTimeout)
		if pubErr != nil {
			r.log.WarnContext(ctx, "outbox publish failed", "event_id", item.ID, "error", pubErr)
			delay := Backoff(item.Attempts, r.cfg.BaseBackoff, r.cfg.MaxBackoff)
			ok, err := r.store.Reschedule(writeCtx, r.db, item.ID, item.Token, item.Attempts, r.cfg.MaxAttempts, delay)
			writeCancel()
			if err != nil {
				return len(batch), err
			}
			if !ok {
				r.log.WarnContext(ctx, "outbox claim lost before reschedule", "event_id", item.ID)
			}
			continue
		}
		ok, err := r.store.MarkSent(writeCtx, r.db, item.ID, item.Token)
		writeCancel()
		if err != nil {
			return len(batch), err
		}
		if !ok {
			r.log.WarnContext(ctx, "outbox published under a lost claim", "event_id", item.ID)
		}
	}
	return len(batch), nil
}

// release returns claimed events that were not published. One write budget
// covers the whole tail. Each update is fenced by its claim token and gives
// the attempt recorded at claim back, so a restart does not move the event
// toward dead.
func (r *Relay) release(ctx context.Context, items []claimed) error {
	if len(items) == 0 {
		return nil
	}
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), r.cfg.WriteTimeout)
	defer cancel()
	var first error
	for _, item := range items {
		ok, err := r.store.Release(writeCtx, r.db, item.ID, item.Token)
		if err != nil {
			r.log.ErrorContext(writeCtx, "outbox release failed", "event_id", item.ID, "error", err)
			if first == nil {
				first = err
			}
			continue
		}
		if !ok {
			r.log.WarnContext(writeCtx, "outbox claim lost before release", "event_id", item.ID)
		}
	}
	return first
}

func (r *Relay) publish(ctx context.Context, event Event) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("outbox: publish panic: %v", recovered)
		}
	}()
	return r.publisher.Publish(ctx, event)
}

func withDefaults(cfg Config) Config {
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = defaultBatchSize
	}
	if cfg.Lease <= 0 {
		cfg.Lease = defaultLease
	}
	if cfg.MaxAttempts <= 0 {
		cfg.MaxAttempts = defaultMaxAttempts
	}
	if cfg.BaseBackoff <= 0 {
		cfg.BaseBackoff = defaultBaseBackoff
	}
	if cfg.MaxBackoff <= 0 {
		cfg.MaxBackoff = defaultMaxBackoff
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = defaultPollInterval
	}
	if cfg.PublishTimeout <= 0 {
		cfg.PublishTimeout = defaultPublishTimeout
	}
	if cfg.WriteTimeout <= 0 {
		cfg.WriteTimeout = defaultWriteTimeout
	}
	return cfg
}

// ShutdownBudget is how long Dispatch may still run after ctx is cancelled:
// the in-flight publish, the write that records it, and one write that
// releases every claimed event that was not published.
func ShutdownBudget(cfg Config) time.Duration {
	cfg = withDefaults(cfg)
	return cfg.PublishTimeout + 2*cfg.WriteTimeout
}

// ValidateShutdown reports when timeout is not longer than ShutdownBudget.
// The shutdown timer starts when ctx is cancelled, so an equal budget can
// expire in the same moment as the last write.
func ValidateShutdown(timeout time.Duration, cfg Config) error {
	need := ShutdownBudget(cfg)
	if timeout <= need {
		return fmt.Errorf("outbox: SHUTDOWN_TIMEOUT %s must be longer than %s so an in-flight publish can be marked and the rest of the batch released", timeout, need)
	}
	return nil
}
