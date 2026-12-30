package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pixelrazor/lldap-tui/internal/config"
	"github.com/pixelrazor/lldap-tui/internal/lldap"
	"github.com/pixelrazor/lldap-tui/internal/session"
)

type stubStore struct {
	policy session.Policy
	getErr error
	got    string
	saved  map[string]string
}

func (s *stubStore) Policy() session.Policy { return s.policy }

func (s *stubStore) Get(_ context.Context, url, user string) (string, error) {
	if s.getErr != nil {
		return "", s.getErr
	}
	if s.saved != nil {
		if tok, ok := s.saved[url+"|"+user]; ok {
			return tok, nil
		}
	}
	return s.got, nil
}

func (s *stubStore) Set(_ context.Context, url, user, token string) error {
	if s.saved == nil {
		s.saved = make(map[string]string)
	}
	s.saved[url+"|"+user] = token
	return nil
}

func (s *stubStore) Delete(_ context.Context, url, user string) error {
	delete(s.saved, url+"|"+user)
	return nil
}

func TestLoginSimpleAndOPAQUERouting(t *testing.T) {
	var sawSimple, sawOpaqueStart bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth/simple/login":
			sawSimple = true
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"token":"tok-1","refreshToken":"ref-1"}`))
		case "/auth/opaque/login/start":
			sawOpaqueStart = true
			http.Error(w, "not found", http.StatusNotFound)
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	// Simple login succeeds and returns client + tokens.
	client, tokens, err := Login(context.Background(), srv.URL, "admin", "secret", config.AuthMethodSimple, 5*time.Second)
	if err != nil {
		t.Fatalf("simple Login failed: %v", err)
	}
	if !sawSimple {
		t.Fatal("expected simple login endpoint to be called")
	}
	if client == nil || tokens.Token != "tok-1" || tokens.RefreshToken != "ref-1" {
		t.Fatalf("unexpected login result: client=%v tokens=%+v", client, tokens)
	}

	// Empty authMethod defaults to OPAQUE.
	_, _, err = Login(context.Background(), srv.URL, "admin", "secret", "", 5*time.Second)
	if err == nil {
		t.Fatal("expected OPAQUE login against 404 server to fail")
	}
	if !sawOpaqueStart {
		t.Fatal("expected default login to call /auth/opaque/login/start")
	}
	if got := FormatLoginError(err, config.AuthMethodOpaque); !strings.Contains(got, "--auth-method simple") {
		t.Fatalf("expected 404 OPAQUE error to include hint, got %q", got)
	}

	// Validation errors.
	if _, _, err := Login(context.Background(), "ftp://bad.example.com", "admin", "secret", config.AuthMethodSimple, 5*time.Second); err == nil {
		t.Fatal("expected invalid URL error")
	}
	if _, _, err := Login(context.Background(), srv.URL, "admin", "secret", "kerberos", 5*time.Second); err == nil {
		t.Fatal("expected invalid auth method error")
	}
}

func TestAttachTokenRefreshCallbackAndRefreshFromStore(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/auth/refresh" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("refresh-token") != "ref-old" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"token":"tok-new","refreshToken":"ref-rotated"}`))
	}))
	defer srv.Close()

	// PolicyNone must be a no-op.
	noneStore := &stubStore{policy: session.PolicyNone}
	c := lldap.NewClient(srv.URL, lldap.WithRefreshToken("ref-old"))
	AttachTokenRefreshCallback(c, noneStore, srv.URL, "alice")
	if _, err := c.Refresh(context.Background()); err != nil {
		t.Fatalf("Refresh with PolicyNone failed: %v", err)
	}
	if len(noneStore.saved) != 0 {
		t.Fatalf("expected PolicyNone not to persist tokens, got %+v", noneStore.saved)
	}

	// FileStore persists rotated token via RefreshFromStore.
	fileStore := session.NewFileStore(filepath.Join(t.TempDir(), "session.json"))
	if err := fileStore.Set(context.Background(), srv.URL, "alice", "ref-old"); err != nil {
		t.Fatalf("seed fileStore failed: %v", err)
	}
	client, tokens, err := RefreshFromStore(context.Background(), fileStore, srv.URL, "alice", 5*time.Second)
	if err != nil {
		t.Fatalf("RefreshFromStore failed: %v", err)
	}
	if client == nil || tokens.Token != "tok-new" || tokens.RefreshToken != "ref-rotated" {
		t.Fatalf("unexpected refresh result: client=%v tokens=%+v", client, tokens)
	}
	gotTok, err := fileStore.Get(context.Background(), srv.URL, "alice")
	if err != nil || gotTok != "ref-rotated" {
		t.Fatalf("expected rotated token persisted, got %q err=%v", gotTok, err)
	}

	// Store errors propagate unmodified.
	for _, wantErr := range []error{session.ErrNotFound, session.ErrKeyringUnavailable} {
		store := &stubStore{policy: session.PolicyKeyring, getErr: wantErr}
		if _, _, err := RefreshFromStore(context.Background(), store, srv.URL, "alice", 5*time.Second); !errors.Is(err, wantErr) {
			t.Fatalf("expected error %v, got %v", wantErr, err)
		}
	}
}

func TestFormatLoginError(t *testing.T) {
	if got := FormatLoginError(nil, config.AuthMethodOpaque); got != "" {
		t.Fatalf("expected empty string for nil error, got %q", got)
	}
	for _, code := range []int{http.StatusNotFound, http.StatusMethodNotAllowed, http.StatusNotImplemented} {
		err := &lldap.HTTPStatusError{StatusCode: code, Body: "nope"}
		if got := FormatLoginError(err, config.AuthMethodOpaque); !strings.Contains(got, "--auth-method simple") {
			t.Fatalf("status %d opaque: expected hint, got %q", code, got)
		}
		if got := FormatLoginError(err, config.AuthMethodSimple); strings.Contains(got, "--auth-method simple") {
			t.Fatalf("status %d simple: unexpected hint in %q", code, got)
		}
	}
	unauth := &lldap.HTTPStatusError{StatusCode: http.StatusUnauthorized, Body: "bad password"}
	if got := FormatLoginError(unauth, config.AuthMethodOpaque); strings.Contains(got, "--auth-method simple") {
		t.Fatalf("401 opaque: unexpected hint in %q", got)
	}
	generic := fmt.Errorf("network down")
	if got := FormatLoginError(generic, config.AuthMethodOpaque); got != "network down" {
		t.Fatalf("expected generic error unchanged, got %q", got)
	}
}
