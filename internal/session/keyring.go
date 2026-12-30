package session

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/zalando/go-keyring"
)

const defaultKeyringTimeout = 2 * time.Second

type keyringProvider interface {
	Get(service, user string) (string, error)
	Set(service, user, secret string) error
	Delete(service, user string) error
}

type osKeyringProvider struct{}

func (osKeyringProvider) Get(service, user string) (string, error) {
	return keyring.Get(service, user)
}

func (osKeyringProvider) Set(service, user, secret string) error {
	return keyring.Set(service, user, secret)
}

func (osKeyringProvider) Delete(service, user string) error {
	return keyring.Delete(service, user)
}

// KeyringStore persists refresh tokens in the OS credential store via
// [keyring.Get], [keyring.Set], and [keyring.Delete], guarding each call with
// a short timeout so headless environments without D-Bus do not hang.
type KeyringStore struct {
	provider keyringProvider
	timeout  time.Duration
}

// NewKeyringStore creates a [KeyringStore] using the platform keyring and a
// 2-second timeout per operation.
func NewKeyringStore() *KeyringStore {
	return &KeyringStore{
		provider: osKeyringProvider{},
		timeout:  defaultKeyringTimeout,
	}
}

var _ Prober = (*KeyringStore)(nil)

// Policy implements [Store].
func (*KeyringStore) Policy() Policy {
	return PolicyKeyring
}

// Probe checks whether the OS keyring is reachable within the configured
// timeout without writing any credentials.
func (s *KeyringStore) Probe(ctx context.Context) error {
	_, err := s.Get(ctx, "__probe__", "__probe__")
	if err == nil || errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

func (s *KeyringStore) withTimeout(ctx context.Context, fn func() error) error {
	tctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	done := make(chan error, 1)
	go func() {
		done <- fn()
	}()

	select {
	case err := <-done:
		return err
	case <-tctx.Done():
		return fmt.Errorf("%w: %w", ErrKeyringUnavailable, tctx.Err())
	}
}

// Get retrieves the stored refresh token for serverURL and username.
func (s *KeyringStore) Get(ctx context.Context, serverURL, username string) (string, error) {
	var token string
	err := s.withTimeout(ctx, func() error {
		v, err := s.provider.Get(serviceName, accountKey(serverURL, username))
		if err != nil {
			return err
		}
		token = v
		return nil
	})
	if err != nil {
		if errors.Is(err, keyring.ErrNotFound) {
			return "", ErrNotFound
		}
		if errors.Is(err, ErrKeyringUnavailable) {
			return "", err
		}
		return "", fmt.Errorf("%w: %w", ErrKeyringUnavailable, err)
	}
	return token, nil
}

// Set stores refreshToken for serverURL and username in the OS keyring.
func (s *KeyringStore) Set(ctx context.Context, serverURL, username, refreshToken string) error {
	err := s.withTimeout(ctx, func() error {
		return s.provider.Set(serviceName, accountKey(serverURL, username), refreshToken)
	})
	if err != nil {
		if errors.Is(err, ErrKeyringUnavailable) {
			return err
		}
		return fmt.Errorf("%w: %w", ErrKeyringUnavailable, err)
	}
	return nil
}

// Delete removes any stored refresh token for serverURL and username.
func (s *KeyringStore) Delete(ctx context.Context, serverURL, username string) error {
	err := s.withTimeout(ctx, func() error {
		return s.provider.Delete(serviceName, accountKey(serverURL, username))
	})
	if err != nil {
		if errors.Is(err, keyring.ErrNotFound) {
			return nil
		}
		if errors.Is(err, ErrKeyringUnavailable) {
			return err
		}
		return fmt.Errorf("%w: %w", ErrKeyringUnavailable, err)
	}
	return nil
}
