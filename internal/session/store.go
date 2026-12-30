// Package session persists revocable LLDAP refresh tokens according to an
// explicit user [Policy]: OS keyring by default (with a timeout guard),
// explicit opt-in 0600 file storage, or in-memory only.
// Passwords are never stored by this package.
package session

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Policy controls where refresh tokens are persisted.
type Policy string

const (
	// PolicyKeyring stores refresh tokens in the OS keyring.
	PolicyKeyring Policy = "keyring"
	// PolicyFile stores refresh tokens in a 0600 JSON file (explicit opt-in).
	PolicyFile Policy = "file"
	// PolicyNone keeps refresh tokens in memory for the current run only.
	PolicyNone Policy = "none"

	serviceName     = "lldap-tui"
	sessionDirName  = "lldap-tui"
	sessionFileName = "session.json"
)

var (
	// ErrNotFound indicates no refresh token is stored for the server and user.
	ErrNotFound = errors.New("session token not found")
	// ErrKeyringUnavailable indicates the OS keyring could not be reached or timed out.
	ErrKeyringUnavailable = errors.New("os keyring unavailable")
)

// Store persists revocable refresh tokens keyed by server URL and username.
type Store interface {
	Get(ctx context.Context, serverURL, username string) (string, error)
	Set(ctx context.Context, serverURL, username, refreshToken string) error
	Delete(ctx context.Context, serverURL, username string) error
	Policy() Policy
}

// Prober is optionally implemented by a [Store] to verify backend availability
// without modifying stored tokens.
type Prober interface {
	Probe(ctx context.Context) error
}

// ParsePolicy parses a string into a [Policy]. An empty string defaults to [PolicyKeyring].
func ParsePolicy(s string) (Policy, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", string(PolicyKeyring):
		return PolicyKeyring, nil
	case string(PolicyFile):
		return PolicyFile, nil
	case string(PolicyNone):
		return PolicyNone, nil
	default:
		return "", fmt.Errorf("invalid token storage policy %q (expected keyring, file, or none)", s)
	}
}

// DefaultSessionPath returns the default path for opt-in [PolicyFile] storage
// under [os.UserCacheDir], separate from config.json.
func DefaultSessionPath() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("resolve user cache dir: %w", err)
	}
	return filepath.Join(dir, sessionDirName, sessionFileName), nil
}

// NewStore creates a [Store] matching policy. It never silently falls back from
// [PolicyKeyring] to plaintext file storage.
func NewStore(policy Policy, filePath string) (Store, error) {
	switch policy {
	case PolicyKeyring:
		return NewKeyringStore(), nil
	case PolicyFile:
		if filePath == "" {
			p, err := DefaultSessionPath()
			if err != nil {
				return nil, err
			}
			filePath = p
		}
		return NewFileStore(filePath), nil
	case PolicyNone:
		return NewMemoryStore(), nil
	default:
		return nil, fmt.Errorf("unsupported token storage policy %q", policy)
	}
}

func accountKey(serverURL, username string) string {
	return strings.TrimRight(strings.TrimSpace(serverURL), "/") + "|" + strings.TrimSpace(username)
}
