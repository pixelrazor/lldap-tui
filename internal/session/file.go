package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// FileStore persists refresh tokens as JSON inside a 0600 file in a 0700 directory.
// It is only selected when the user explicitly opts into [PolicyFile].
type FileStore struct {
	mu   sync.Mutex
	path string
}

// NewFileStore returns a [FileStore] persisting tokens to path.
func NewFileStore(path string) *FileStore {
	return &FileStore{path: path}
}

// Policy implements [Store].
func (*FileStore) Policy() Policy {
	return PolicyFile
}

// Get returns the stored refresh token for serverURL and username, or [ErrNotFound].
func (s *FileStore) Get(_ context.Context, serverURL, username string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := s.readMap()
	if err != nil {
		return "", err
	}
	token, ok := data[accountKey(serverURL, username)]
	if !ok || token == "" {
		return "", ErrNotFound
	}
	return token, nil
}

// Set writes refreshToken for serverURL and username to disk with 0600 permissions.
func (s *FileStore) Set(_ context.Context, serverURL, username, refreshToken string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := s.readMap()
	if err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	if data == nil {
		data = make(map[string]string)
	}
	data[accountKey(serverURL, username)] = refreshToken
	return s.writeMap(data)
}

// Delete removes any stored refresh token for serverURL and username.
func (s *FileStore) Delete(_ context.Context, serverURL, username string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := s.readMap()
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		return err
	}
	delete(data, accountKey(serverURL, username))
	return s.writeMap(data)
}

func (s *FileStore) readMap() (map[string]string, error) {
	// #nosec G304 -- session file path is derived from os.UserCacheDir or explicit test/user path.
	raw, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("read session file %q: %w", s.path, err)
	}
	var out map[string]string
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("parse session file %q: %w", s.path, err)
	}
	return out, nil
}

func (s *FileStore) writeMap(data map[string]string) error {
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create session dir %q: %w", dir, err)
	}
	encoded, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal session file: %w", err)
	}
	encoded = append(encoded, '\n')
	tmp, err := os.CreateTemp(dir, ".session-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp session file in %q: %w", dir, err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp session file %q: %w", tmpPath, err)
	}
	if _, err := tmp.Write(encoded); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp session file %q: %w", tmpPath, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp session file %q: %w", tmpPath, err)
	}
	if err := os.Rename(tmpPath, s.path); err != nil {
		return fmt.Errorf("replace session file %q: %w", s.path, err)
	}
	cleanup = false
	return nil
}
