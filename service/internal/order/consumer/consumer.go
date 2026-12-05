// Package consumer applies outbox events once, recording the event id in the
// same transaction as the projection.
package consumer

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/thanh-tan-mit/hi-golang-template/kit/database"
	"github.com/thanh-tan-mit/hi-golang-template/kit/outbox"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/order/constants"
)

// Consumer is the inbox side of order events.
type Consumer struct {
	DB    *sql.DB
	inbox outbox.Inbox
}

// New returns a consumer that dedupes on constants.ConsumerName.
func New(db *sql.DB) Consumer {
	return Consumer{DB: db, inbox: outbox.Inbox{Consumer: constants.ConsumerName}}
}

// Handle applies event. A duplicate delivery returns nil and does not write again.
func (c Consumer) Handle(ctx context.Context, event outbox.Event) error {
	return database.WithinTransaction(ctx, c.DB, func(ctx context.Context, tx *sql.Tx) error {
		isNew, err := c.inbox.TryRecord(ctx, tx, event.ID)
		if err != nil || !isNew {
			return err
		}
		return apply(ctx, tx, event)
	})
}

func apply(ctx context.Context, tx *sql.Tx, event outbox.Event) error {
	if event.Type != constants.EventOrderCreated && event.Type != constants.EventOrderCancelled {
		return fmt.Errorf("unknown event type %q", event.Type)
	}
	var payload eventPayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil || payload.ID == "" {
		return fmt.Errorf("event %s payload: %w", event.ID, err)
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO order_projections (order_id, event_type, applied_at)
		VALUES (?, ?, NOW(6))`, payload.ID, event.Type)
	if err != nil {
		return fmt.Errorf("apply %s: %w", event.ID, err)
	}
	return nil
}
