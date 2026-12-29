package session

import (
	"context"
	"sync"
)

// MemoryStore keeps refresh tokens in memory for the current process only.
type MemoryStore struct {
	mu     sync.RWMutex
	tokens map[string]string
}

// NewMemoryStore creates an empty [MemoryStore].
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		tokens: make(map[string]string),
	}
}

// Policy implements [Store].
func (*MemoryStore) Policy() Policy {
	return PolicyNone
}

// Get returns the stored refresh token for serverURL and username, or [ErrNotFound].
func (s *MemoryStore) Get(_ context.Context, serverURL, username string) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	token, ok := s.tokens[accountKey(serverURL, username)]
	if !ok || token == "" {
		return "", ErrNotFound
	}
	return token, nil
}

// Set stores refreshToken in memory for serverURL and username.
func (s *MemoryStore) Set(_ context.Context, serverURL, username, refreshToken string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.tokens[accountKey(serverURL, username)] = refreshToken
	return nil
}

// Delete removes any stored refresh token for serverURL and username.
func (s *MemoryStore) Delete(_ context.Context, serverURL, username string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.tokens, accountKey(serverURL, username))
	return nil
}
