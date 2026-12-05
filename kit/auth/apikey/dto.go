package apikey

import "time"

// Record is what gets stored. The secret itself is never persisted.
type Record struct {
	ID         string
	SecretHash [32]byte
	Owner      string
	Scopes     []string
	ExpiresAt  time.Time // zero means no expiry
	IsRevoked  bool
}
