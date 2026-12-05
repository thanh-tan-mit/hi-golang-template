package session

import (
	"context"
	"errors"
	"sync"
	"time"
)

// ErrNotFound is returned by a Store for an unknown session.
var ErrNotFound = errors.New("session not found")

// Store persists sessions in Redis or a database.
type Store interface {
	Create(ctx context.Context, session Session) error
	FindByHash(ctx context.Context, idHash string) (Session, error)
	// Touch must only update an existing row, never recreate a deleted one,
	// otherwise a concurrent request could undo a logout.
	Touch(ctx context.Context, idHash string, seenAt time.Time) error
	Delete(ctx context.Context, idHash string) error
}

// MemoryStore is for tests and local development only.
type MemoryStore struct {
	mu       sync.Mutex
	sessions map[string]Session
}

// NewMemoryStore returns an empty store.
func NewMemoryStore() *MemoryStore { return &MemoryStore{sessions: make(map[string]Session)} }

// Create implements Store.
func (s *MemoryStore) Create(_ context.Context, session Session) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions[session.IDHash] = session
	return nil
}

// FindByHash implements Store.
func (s *MemoryStore) FindByHash(_ context.Context, idHash string) (Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	session, ok := s.sessions[idHash]
	if !ok {
		return Session{}, ErrNotFound
	}
	return session, nil
}

// Touch implements Store.
func (s *MemoryStore) Touch(_ context.Context, idHash string, seenAt time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if session, ok := s.sessions[idHash]; ok {
		session.LastSeenAt = seenAt
		s.sessions[idHash] = session
	}
	return nil
}

// Delete implements Store.
func (s *MemoryStore) Delete(_ context.Context, idHash string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, idHash)
	return nil
}
