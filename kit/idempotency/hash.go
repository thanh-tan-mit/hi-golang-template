package idempotency

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
)

// NewScope binds a key to one caller and one operation. callerID may contain
// any characters, including a SPIFFE id such as "spiffe://prod/billing". The
// caller is hashed so the stored scope stays inside the column and cannot be
// split on ':'.
func NewScope(callerID, operation string) (string, error) {
	if callerID == "" || operation == "" {
		return "", errors.New("idempotency: caller and operation are required")
	}
	if strings.ContainsAny(operation, " \n:") {
		return "", errors.New("idempotency: operation must be a single token")
	}
	sum := sha256.Sum256([]byte(callerID))
	scope := hex.EncodeToString(sum[:]) + ":" + operation
	if len(scope) > maxScopeLength {
		return "", errors.New("idempotency: scope is too long")
	}
	return scope, nil
}

// HashBody is the SHA-256 of the canonical request bytes.
func HashBody(body []byte) []byte {
	sum := sha256.Sum256(body)
	return sum[:]
}
