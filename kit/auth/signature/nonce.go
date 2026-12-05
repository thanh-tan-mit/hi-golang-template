package signature

import (
	"context"
	"errors"
	"sync"
	"time"
)

// NonceStore remembers nonces to stop replays. SaveNonce reports false when the
// nonce was already used. Back it with Redis (SET NX PX) when a service runs
// more than one instance.
type NonceStore interface {
	SaveNonce(ctx context.Context, key string, ttl time.Duration) (bool, error)
}

// MemoryNonceStore is for a single instance and for tests. It fails closed
// when full.
type MemoryNonceStore struct {
	mu       sync.Mutex
	expiries map[string]time.Time
	capacity int
}

// NewMemoryNonceStore keeps at most capacity live nonces.
func NewMemoryNonceStore(capacity int) *MemoryNonceStore {
	return &MemoryNonceStore{expiries: make(map[string]time.Time), capacity: capacity}
}

// SaveNonce implements NonceStore.
func (s *MemoryNonceStore) SaveNonce(_ context.Context, key string, ttl time.Duration) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	if expiry, ok := s.expiries[key]; ok && now.Before(expiry) {
		return false, nil
	}
	if len(s.expiries) >= s.capacity {
		for k, expiry := range s.expiries {
			if !now.Before(expiry) {
				delete(s.expiries, k)
			}
		}
		if len(s.expiries) >= s.capacity {
			return false, errors.New("nonce store is full")
		}
	}
	s.expiries[key] = now.Add(ttl)
	return true, nil
}
