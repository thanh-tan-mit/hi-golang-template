package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/thanh-tan-mit/hi-golang-template/kit/database"
)

// Store writes outbox rows. Methods that must share the business transaction
// take a database.DBTX; the relay uses *sql.DB for its own transactions.
type Store struct{}

// Insert adds one pending event. Call it in the business transaction.
func (Store) Insert(ctx context.Context, tx database.DBTX, event Event) error {
	if err := validateEvent(event); err != nil {
		return err
	}
	var created any
	if !event.CreatedAt.IsZero() {
		created = event.CreatedAt.UTC()
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO outbox_events (
			id, aggregate_type, aggregate_id, event_type, payload, status,
			attempts, available_at, created_at
		) VALUES (?, ?, ?, ?, ?, ?, 0, NOW(6), COALESCE(?, NOW(6)))`,
		event.ID, event.AggregateType, event.AggregateID, event.Type, event.Payload,
		StatusPending, created,
	)
	if err != nil {
		return fmt.Errorf("outbox: insert: %w", err)
	}
	return nil
}

func validateEvent(event Event) error {
	if event.ID == "" || event.AggregateType == "" || event.AggregateID == "" || event.Type == "" {
		return errors.New("outbox: id, aggregate and type are required")
	}
	if len(event.ID) > 36 || len(event.AggregateType) > 64 || len(event.AggregateID) > 64 || len(event.Type) > 128 {
		return errors.New("outbox: id or type is too long")
	}
	if !json.Valid(event.Payload) {
		return errors.New("outbox: payload must be json")
	}
	return nil
}

type claimed struct {
	Event
	Token    string
	Attempts int
}

// MarkSent completes a claim. A stale token matches no row and returns false:
// the worker that lost the lease must not record success.
func (Store) MarkSent(ctx context.Context, db database.DBTX, id, token string) (bool, error) {
	return fenceUpdate(ctx, db, `
		UPDATE outbox_events
		SET status = ?, claim_token = NULL, lease_until = NULL, sent_at = NOW(6)
		WHERE id = ? AND claim_token = ? AND status = ?`,
		StatusSent, id, token, StatusSending)
}

// Release returns a claimed event to pending immediately and gives back the
// attempt the claim recorded. A stale token matches no row. Repeated releases
// across process restarts therefore cannot push the event to dead.
func (Store) Release(ctx context.Context, db database.DBTX, id, token string) (bool, error) {
	return fenceUpdate(ctx, db, `
		UPDATE outbox_events
		SET status = ?, claim_token = NULL, lease_until = NULL,
			available_at = NOW(6),
			attempts = IF(attempts > 0, attempts - 1, 0)
		WHERE id = ? AND claim_token = ? AND status = ?`,
		StatusPending, id, token, StatusSending)
}

// Reschedule returns a failed claim to pending at NOW(6) plus delay, or marks
// it dead when attempts are exhausted. The token fence is the same as MarkSent.
func (Store) Reschedule(ctx context.Context, db database.DBTX, id, token string, attempts, maxAttempts int, delay time.Duration) (bool, error) {
	if attempts >= maxAttempts {
		return fenceUpdate(ctx, db, `
			UPDATE outbox_events
			SET status = ?, claim_token = NULL, lease_until = NULL
			WHERE id = ? AND claim_token = ? AND status = ?`,
			StatusDead, id, token, StatusSending)
	}
	return fenceUpdate(ctx, db, `
		UPDATE outbox_events
		SET status = ?, claim_token = NULL, lease_until = NULL,
			available_at = DATE_ADD(NOW(6), INTERVAL ? MICROSECOND)
		WHERE id = ? AND claim_token = ? AND status = ?`,
		StatusPending, database.DurationMicros(delay), id, token, StatusSending)
}

// DeleteSent removes sent rows older than age, at most limit rows.
func (Store) DeleteSent(ctx context.Context, db database.DBTX, age time.Duration, limit int) (int64, error) {
	if age <= 0 || limit <= 0 {
		return 0, errors.New("outbox: cleanup age and limit must be positive")
	}
	result, err := db.ExecContext(ctx, `
		DELETE FROM outbox_events
		WHERE status = ? AND sent_at IS NOT NULL
		  AND sent_at <= DATE_SUB(NOW(6), INTERVAL ? MICROSECOND)
		LIMIT ?`,
		StatusSent, database.DurationMicros(age), limit)
	if err != nil {
		return 0, fmt.Errorf("outbox: cleanup: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("outbox: cleanup: %w", err)
	}
	return n, nil
}

// Redrive queues a dead event again under the same id.
func (Store) Redrive(ctx context.Context, db database.DBTX, id string) error {
	result, err := db.ExecContext(ctx, `
		UPDATE outbox_events
		SET status = ?, attempts = 0, claim_token = NULL, lease_until = NULL, available_at = NOW(6)
		WHERE id = ? AND status = ?`,
		StatusPending, id, StatusDead)
	if err != nil {
		return fmt.Errorf("outbox: redrive: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("outbox: redrive: %w", err)
	}
	if n != 1 {
		return fmt.Errorf("outbox: event %s is not dead", id)
	}
	return nil
}

func fenceUpdate(ctx context.Context, db database.DBTX, query string, args ...any) (bool, error) {
	result, err := db.ExecContext(ctx, query, args...)
	if err != nil {
		return false, fmt.Errorf("outbox: update: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("outbox: update: %w", err)
	}
	return n == 1, nil
}
