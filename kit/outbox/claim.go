package outbox

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/thanh-tan-mit/hi-golang-template/kit/database"
)

// claimQuery locks the oldest not-yet-sent event of each aggregate when that
// event is due. seq is assigned by MySQL at insert, so a clock skew between
// writers cannot publish a later event first. SKIP LOCKED lets another relay
// take a different aggregate instead of waiting. A dead head is not selected,
// and NOT EXISTS keeps a newer event of that aggregate out of this batch.
const claimQuery = `
SELECT o.id, o.aggregate_type, o.aggregate_id, o.event_type, o.payload, o.attempts
FROM outbox_events AS o
WHERE (
    (o.status = ? AND o.available_at <= NOW(6))
    OR (o.status = ? AND o.lease_until <= NOW(6))
)
AND NOT EXISTS (
    SELECT 1 FROM outbox_events AS earlier
    WHERE earlier.aggregate_type = o.aggregate_type
      AND earlier.aggregate_id = o.aggregate_id
      AND earlier.status <> ?
      AND earlier.seq < o.seq
)
ORDER BY o.seq
LIMIT ?
FOR UPDATE SKIP LOCKED`

func (Store) claim(ctx context.Context, db *sql.DB, cfg Config) ([]claimed, error) {
	cfg = withDefaults(cfg)
	var batch []claimed
	err := database.WithinTransactionRetry(ctx, db, database.DefaultTxAttempts, func(ctx context.Context, tx *sql.Tx) error {
		batch = nil
		rows, err := tx.QueryContext(ctx, claimQuery, StatusPending, StatusSending, StatusSent, cfg.BatchSize)
		if err != nil {
			return fmt.Errorf("outbox: select: %w", err)
		}
		picked, err := scanClaimed(rows)
		if err != nil {
			return err
		}
		kept := make([]claimed, 0, len(picked))
		for i := range picked {
			if picked[i].Attempts >= cfg.MaxAttempts {
				if _, err := tx.ExecContext(ctx, `
					UPDATE outbox_events
					SET status = ?, claim_token = NULL, lease_until = NULL
					WHERE id = ?`, StatusDead, picked[i].ID); err != nil {
					return fmt.Errorf("outbox: dead: %w", err)
				}
				continue
			}
			token, err := newToken(nil)
			if err != nil {
				return fmt.Errorf("outbox: claim token: %w", err)
			}
			picked[i].Token = token
			picked[i].Attempts++
			if _, err := tx.ExecContext(ctx, `
				UPDATE outbox_events
				SET status = ?, claim_token = ?, attempts = ?,
					lease_until = DATE_ADD(NOW(6), INTERVAL ? MICROSECOND)
				WHERE id = ?`,
				StatusSending, token, picked[i].Attempts, database.DurationMicros(cfg.Lease), picked[i].ID,
			); err != nil {
				return fmt.Errorf("outbox: claim: %w", err)
			}
			kept = append(kept, picked[i])
		}
		batch = kept
		return nil
	})
	if err != nil {
		return nil, err
	}
	return batch, nil
}

func scanClaimed(rows *sql.Rows) ([]claimed, error) {
	defer func() { _ = rows.Close() }()
	var picked []claimed
	for rows.Next() {
		var item claimed
		if err := rows.Scan(&item.ID, &item.AggregateType, &item.AggregateID, &item.Type, &item.Payload, &item.Attempts); err != nil {
			return nil, fmt.Errorf("outbox: scan: %w", err)
		}
		picked = append(picked, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("outbox: select: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("outbox: select: %w", err)
	}
	return picked, nil
}
