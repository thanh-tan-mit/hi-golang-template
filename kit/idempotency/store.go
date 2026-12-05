package idempotency

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/thanh-tan-mit/hi-golang-template/kit/database"
)

// Store implements Execute, Lookup and DeleteExpired.
type Store struct{}

// Lookup reads a completed record without locking. ok is false when the key is
// absent, expired or still in progress: the caller must Execute, which stays
// the authority. A completed row with a different hash returns ErrConflict.
func (Store) Lookup(ctx context.Context, db *sql.DB, req Request) (Response, bool, error) {
	if err := validate(req); err != nil {
		return Response{}, false, err
	}
	storedHash, status, body, expired, err := load(ctx, db, req)
	if errors.Is(err, sql.ErrNoRows) {
		return Response{}, false, nil
	}
	if err != nil {
		return Response{}, false, err
	}
	if expired || status == 0 {
		return Response{}, false, nil
	}
	if !sameHash(storedHash, req.Hash) {
		return Response{}, false, ErrConflict
	}
	return Response{Status: status, Body: append([]byte(nil), body...), IsReplay: true}, true, nil
}

// Execute inserts the idempotency row, runs fn and stores fn's response in one
// transaction. A duplicate key waits on that row, then replays or conflicts.
// The whole transaction is retried when MySQL reports a deadlock or a lock wait
// timeout.
func (Store) Execute(ctx context.Context, db *sql.DB, req Request, fn func(context.Context, *sql.Tx) (Response, error)) (Response, error) {
	if err := validate(req); err != nil {
		return Response{}, err
	}
	var result Response
	err := database.WithinTransactionRetry(ctx, db, database.DefaultTxAttempts, func(ctx context.Context, tx *sql.Tx) error {
		result = Response{}
		replay, stored, err := lockOrCreate(ctx, tx, req)
		if err != nil {
			return err
		}
		if replay {
			result = stored
			result.IsReplay = true
			return nil
		}
		response, err := fn(ctx, tx)
		if err != nil {
			return err
		}
		if err := saveResponse(ctx, tx, req, response); err != nil {
			return err
		}
		result = response
		return nil
	})
	if err != nil {
		return Response{}, err
	}
	return result, nil
}

func lockOrCreate(ctx context.Context, tx *sql.Tx, req Request) (bool, Response, error) {
	// A plain INSERT that hits the primary key takes a shared lock and leaves
	// it held. The following SELECT FOR UPDATE then tries to upgrade that lock,
	// and two waiters deadlock (MySQL 1213). ON DUPLICATE KEY UPDATE takes the
	// exclusive lock on the existing row instead. RowsAffected is 1 only for a
	// fresh insert when clientFoundRows is off.
	inserted, err := upsertPlaceholder(ctx, tx, req)
	if err != nil {
		return false, Response{}, err
	}
	if inserted {
		return false, Response{}, nil
	}
	storedHash, status, body, expired, err := loadLocked(ctx, tx, req)
	if err != nil {
		return false, Response{}, err
	}
	if expired {
		if _, err := tx.ExecContext(ctx, `DELETE FROM idempotency_records WHERE scope = ? AND idem_key = ?`, req.Scope, req.Key); err != nil {
			return false, Response{}, fmt.Errorf("idempotency: delete expired: %w", err)
		}
		if err := insertPlaceholder(ctx, tx, req); err != nil {
			return false, Response{}, fmt.Errorf("idempotency: insert: %w", err)
		}
		return false, Response{}, nil
	}
	if status == 0 {
		return false, Response{}, errors.New("idempotency: stored response is missing")
	}
	if !sameHash(storedHash, req.Hash) {
		return false, Response{}, ErrConflict
	}
	return true, Response{Status: status, Body: append([]byte(nil), body...)}, nil
}

func upsertPlaceholder(ctx context.Context, tx *sql.Tx, req Request) (bool, error) {
	result, err := tx.ExecContext(ctx, `
		INSERT INTO idempotency_records (
			scope, idem_key, request_hash, response_status, response_body, created_at, expires_at
		) VALUES (?, ?, ?, 0, 'null', NOW(6), DATE_ADD(NOW(6), INTERVAL ? MICROSECOND))
		ON DUPLICATE KEY UPDATE scope = scope`,
		req.Scope, req.Key, hex.EncodeToString(req.Hash), database.DurationMicros(req.TTL))
	if err != nil {
		return false, fmt.Errorf("idempotency: insert: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("idempotency: insert: %w", err)
	}
	return n == 1, nil
}

func insertPlaceholder(ctx context.Context, tx *sql.Tx, req Request) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO idempotency_records (
			scope, idem_key, request_hash, response_status, response_body, created_at, expires_at
		) VALUES (?, ?, ?, 0, 'null', NOW(6), DATE_ADD(NOW(6), INTERVAL ? MICROSECOND))`,
		req.Scope, req.Key, hex.EncodeToString(req.Hash), database.DurationMicros(req.TTL))
	return err
}

func load(ctx context.Context, db *sql.DB, req Request) (string, int, []byte, bool, error) {
	return scanRecord(db.QueryRowContext(ctx, `
		SELECT request_hash, response_status, response_body, IF(expires_at <= NOW(6), 1, 0)
		FROM idempotency_records
		WHERE scope = ? AND idem_key = ?`, req.Scope, req.Key))
}

func loadLocked(ctx context.Context, tx *sql.Tx, req Request) (string, int, []byte, bool, error) {
	return scanRecord(tx.QueryRowContext(ctx, `
		SELECT request_hash, response_status, response_body, IF(expires_at <= NOW(6), 1, 0)
		FROM idempotency_records
		WHERE scope = ? AND idem_key = ?
		FOR UPDATE`, req.Scope, req.Key))
}

func scanRecord(row *sql.Row) (string, int, []byte, bool, error) {
	var storedHash string
	var status int
	var body []byte
	var expired int
	if err := row.Scan(&storedHash, &status, &body, &expired); err != nil {
		return "", 0, nil, false, err
	}
	return storedHash, status, body, expired == 1, nil
}

func sameHash(stored string, hash []byte) bool {
	encoded := hex.EncodeToString(hash)
	return len(stored) == len(encoded) && subtle.ConstantTimeCompare([]byte(stored), []byte(encoded)) == 1
}

func saveResponse(ctx context.Context, tx *sql.Tx, req Request, response Response) error {
	if response.Status < 100 || response.Status > 599 {
		return errors.New("idempotency: response status is invalid")
	}
	if len(response.Body) == 0 || len(response.Body) > maxBodyBytes || !json.Valid(response.Body) {
		return errors.New("idempotency: response body must be json")
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE idempotency_records
		SET response_status = ?, response_body = ?
		WHERE scope = ? AND idem_key = ? AND response_status = 0`,
		response.Status, response.Body, req.Scope, req.Key)
	if err != nil {
		return fmt.Errorf("idempotency: save response: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("idempotency: save response: %w", err)
	}
	if n != 1 {
		return errors.New("idempotency: response was not stored")
	}
	return nil
}

// DeleteExpired removes rows whose TTL has passed so the key can be reused.
func (Store) DeleteExpired(ctx context.Context, db *sql.DB, limit int) (int64, error) {
	if limit <= 0 {
		return 0, errors.New("idempotency: cleanup limit must be positive")
	}
	result, err := db.ExecContext(ctx, `DELETE FROM idempotency_records WHERE expires_at <= NOW(6) LIMIT ?`, limit)
	if err != nil {
		return 0, fmt.Errorf("idempotency: cleanup: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("idempotency: cleanup: %w", err)
	}
	return n, nil
}

func validate(req Request) error {
	if req.Scope == "" || req.Key == "" || req.TTL <= 0 {
		return errors.New("idempotency: scope, key and ttl are required")
	}
	if len(req.Scope) > maxScopeLength || len(req.Key) > maxKeyLength || !containsColon(req.Scope) {
		return errors.New("idempotency: scope must come from NewScope")
	}
	if len(req.Hash) != hashBytes {
		return errors.New("idempotency: hash must be 32 bytes")
	}
	return nil
}

func containsColon(value string) bool {
	for _, r := range value {
		if r == ':' {
			return true
		}
	}
	return false
}
