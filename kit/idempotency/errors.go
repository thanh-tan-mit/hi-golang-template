package idempotency

import "errors"

// ErrConflict means this key was already stored for a different request body.
var ErrConflict = errors.New("idempotency: request hash mismatch")
