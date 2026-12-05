package bootstrap

import (
	"context"
	"log/slog"
	"time"

	"github.com/thanh-tan-mit/hi-golang-template/kit/database"
	"github.com/thanh-tan-mit/hi-golang-template/kit/idempotency"
	"github.com/thanh-tan-mit/hi-golang-template/kit/lifecycle"
	"github.com/thanh-tan-mit/hi-golang-template/kit/outbox"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/config"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/order/consumer"
)

// RunWorker relays the outbox to the order consumer and deletes expired
// idempotency rows. It does not migrate.
func RunWorker(ctx context.Context, log *slog.Logger, settings config.Settings) error {
	if err := outbox.ValidateShutdown(settings.ShutdownTimeout, outbox.Config{}); err != nil {
		return err
	}
	db, err := database.Open(ctx, database.Config{DSN: settings.MySQLDSN})
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	orders := consumer.New(db)
	relay, err := outbox.NewRelay(db, publisherFunc(orders.Handle), log, outbox.Config{})
	if err != nil {
		return err
	}
	relayComponent := lifecycle.Component{Name: "outbox-relay", Start: relay.Run}
	cleaner := lifecycle.Component{Name: "idempotency-cleanup", Start: func(ctx context.Context) error {
		ticker := time.NewTicker(cleanupInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-ticker.C:
				if _, err := (idempotency.Store{}).DeleteExpired(ctx, db, cleanupBatch); err != nil && ctx.Err() == nil {
					log.ErrorContext(ctx, "idempotency cleanup", "error", err)
				}
				if _, err := (outbox.Store{}).DeleteSent(ctx, db, outboxRetention, cleanupBatch); err != nil && ctx.Err() == nil {
					log.ErrorContext(ctx, "outbox cleanup", "error", err)
				}
				if _, err := (outbox.Inbox{}).DeleteOlder(ctx, db, outboxRetention, cleanupBatch); err != nil && ctx.Err() == nil {
					log.ErrorContext(ctx, "inbox cleanup", "error", err)
				}
			}
		}
	}}
	return lifecycle.Run(ctx, log, settings.ShutdownTimeout, relayComponent, cleaner)
}

type publisherFunc func(context.Context, outbox.Event) error

func (f publisherFunc) Publish(ctx context.Context, event outbox.Event) error { return f(ctx, event) }
