package session

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/zalando/go-keyring"
)

func TestParsePolicy(t *testing.T) {
	cases := []struct {
		in   string
		want Policy
		err  bool
	}{
		{"", PolicyKeyring, false},
		{"keyring", PolicyKeyring, false},
		{"FILE", PolicyFile, false},
		{"none", PolicyNone, false},
		{"plain", "", true},
	}
	for _, tc := range cases {
		got, err := ParsePolicy(tc.in)
		if tc.err && err == nil {
			t.Fatalf("ParsePolicy(%q): expected error, got nil", tc.in)
		}
		if !tc.err && (err != nil || got != tc.want) {
			t.Fatalf("ParsePolicy(%q): got (%q, %v), want (%q, nil)", tc.in, got, err, tc.want)
		}
	}
}

func TestMemoryStoreLifecycle(t *testing.T) {
	ctx := context.Background()
	s := NewMemoryStore()
	if s.Policy() != PolicyNone {
		t.Fatalf("expected PolicyNone, got %q", s.Policy())
	}
	if _, err := s.Get(ctx, "https://ldap.example.com", "admin"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	if err := s.Set(ctx, "https://ldap.example.com/", "admin", "rt-1"); err != nil {
		t.Fatalf("Set failed: %v", err)
	}
	got, err := s.Get(ctx, "https://ldap.example.com", "admin")
	if err != nil || got != "rt-1" {
		t.Fatalf("Get mismatch: got (%q, %v)", got, err)
	}
	if err := s.Delete(ctx, "https://ldap.example.com", "admin"); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if _, err := s.Get(ctx, "https://ldap.example.com", "admin"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}
}

func TestFileStorePermissionsAndLifecycle(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "state", "session.json")
	s, err := NewStore(PolicyFile, path)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	if _, err := s.Get(ctx, "https://ldap.example.com", "alice"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for missing file, got %v", err)
	}
	if err := s.Set(ctx, "https://ldap.example.com", "alice", "rt-file"); err != nil {
		t.Fatalf("Set failed: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat failed: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("expected mode 0600, got %o", perm)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatalf("ReadDir failed: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "session.json" {
		t.Fatalf("expected no leftover temp files, got %v", entries)
	}
	got, err := s.Get(ctx, "https://ldap.example.com", "alice")
	if err != nil || got != "rt-file" {
		t.Fatalf("Get mismatch: got (%q, %v)", got, err)
	}
	if err := s.Delete(ctx, "https://ldap.example.com", "alice"); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if _, err := s.Get(ctx, "https://ldap.example.com", "alice"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}
}

type fakeKeyring struct {
	data  map[string]string
	err   error
	block chan struct{}
}

func (f *fakeKeyring) Get(service, user string) (string, error) {
	if f.block != nil {
		<-f.block
	}
	if f.err != nil {
		return "", f.err
	}
	v, ok := f.data[service+":"+user]
	if !ok {
		return "", keyring.ErrNotFound
	}
	return v, nil
}

func (f *fakeKeyring) Set(service, user, secret string) error {
	if f.block != nil {
		<-f.block
	}
	if f.err != nil {
		return f.err
	}
	f.data[service+":"+user] = secret
	return nil
}

func (f *fakeKeyring) Delete(service, user string) error {
	if f.block != nil {
		<-f.block
	}
	if f.err != nil {
		return f.err
	}
	delete(f.data, service+":"+user)
	return nil
}

func TestKeyringStoreRoundTripAndErrors(t *testing.T) {
	ctx := context.Background()
	fake := &fakeKeyring{data: map[string]string{}}
	s := &KeyringStore{provider: fake, timeout: 100 * time.Millisecond}

	if _, err := s.Get(ctx, "https://ldap.example.com", "admin"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	if err := s.Set(ctx, "https://ldap.example.com", "admin", "rt-kr"); err != nil {
		t.Fatalf("Set failed: %v", err)
	}
	got, err := s.Get(ctx, "https://ldap.example.com", "admin")
	if err != nil || got != "rt-kr" {
		t.Fatalf("Get mismatch: got (%q, %v)", got, err)
	}
	if err := s.Delete(ctx, "https://ldap.example.com", "admin"); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}

	fake.err = errors.New("dbus unavailable")
	if _, err := s.Get(ctx, "https://ldap.example.com", "admin"); !errors.Is(err, ErrKeyringUnavailable) {
		t.Fatalf("expected ErrKeyringUnavailable, got %v", err)
	}
}

func TestKeyringStoreTimeout(t *testing.T) {
	block := make(chan struct{})
	defer close(block)

	s := &KeyringStore{
		provider: &fakeKeyring{data: map[string]string{}, block: block},
		timeout:  25 * time.Millisecond,
	}
	if _, err := s.Get(context.Background(), "https://ldap.example.com", "admin"); !errors.Is(err, ErrKeyringUnavailable) {
		t.Fatalf("expected ErrKeyringUnavailable on timeout, got %v", err)
	}
}

func TestKeyringStoreProbe(t *testing.T) {
	ctx := context.Background()
	fake := &fakeKeyring{data: map[string]string{}}
	s := &KeyringStore{provider: fake, timeout: 100 * time.Millisecond}

	// Empty keyring (ErrNotFound) still counts as reachable.
	if err := s.Probe(ctx); err != nil {
		t.Fatalf("expected Probe to return nil when ErrNotFound, got %v", err)
	}

	// D-Bus or backend error returns ErrKeyringUnavailable.
	fake.err = errors.New("dbus unavailable")
	if err := s.Probe(ctx); !errors.Is(err, ErrKeyringUnavailable) {
		t.Fatalf("expected ErrKeyringUnavailable, got %v", err)
	}

	// Hanging provider times out with ErrKeyringUnavailable.
	block := make(chan struct{})
	defer close(block)
	slow := &KeyringStore{
		provider: &fakeKeyring{data: map[string]string{}, block: block},
		timeout:  25 * time.Millisecond,
	}
	if err := slow.Probe(ctx); !errors.Is(err, ErrKeyringUnavailable) {
		t.Fatalf("expected ErrKeyringUnavailable on timeout, got %v", err)
	}
}
