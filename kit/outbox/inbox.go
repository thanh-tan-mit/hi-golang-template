package outbox

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/thanh-tan-mit/hi-golang-template/kit/database"
)

// Inbox records a consumer's receipt of an event. TryRecord belongs in the
// same transaction as the effect: a rollback forgets the receipt, and a
// redelivery finds the row and skips the effect.
type Inbox struct {
	Consumer string
}

// TryRecord inserts the event id. isNew is false when this consumer already
// applied the event. A false result is not an error.
func (i Inbox) TryRecord(ctx context.Context, tx database.DBTX, eventID string) (bool, error) {
	consumer := i.Consumer
	if consumer == "" {
		consumer = defaultConsumer
	}
	if eventID == "" || len(eventID) > 36 || len(consumer) > 64 {
		return false, errors.New("outbox: consumer and event id are required")
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO inbox (consumer, event_id, received_at) VALUES (?, ?, NOW(6))`,
		consumer, eventID)
	if err == nil {
		return true, nil
	}
	if database.IsDuplicateKey(err) {
		return false, nil
	}
	return false, fmt.Errorf("outbox: record inbox: %w", err)
}

// DeleteOlder removes receipts older than age, at most limit rows.
func (Inbox) DeleteOlder(ctx context.Context, db database.DBTX, age time.Duration, limit int) (int64, error) {
	if age <= 0 || limit <= 0 {
		return 0, errors.New("outbox: cleanup age and limit must be positive")
	}
	result, err := db.ExecContext(ctx, `
		DELETE FROM inbox
		WHERE received_at <= DATE_SUB(NOW(6), INTERVAL ? MICROSECOND)
		LIMIT ?`, database.DurationMicros(age), limit)
	if err != nil {
		return 0, fmt.Errorf("outbox: cleanup inbox: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("outbox: cleanup inbox: %w", err)
	}
	return n, nil
}
