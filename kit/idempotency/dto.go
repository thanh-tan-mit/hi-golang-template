package idempotency

import "time"

// Request identifies one mutation. Scope is NewScope(caller, operation).
// Hash is HashBody of the canonical command bytes.
type Request struct {
	Scope string
	Key   string
	Hash  []byte
	TTL   time.Duration
}

// Response is what the first caller stored. Replays return the same bytes.
type Response struct {
	Status   int
	Body     []byte
	IsReplay bool
}
