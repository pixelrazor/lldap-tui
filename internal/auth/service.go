// Package auth centralizes LLDAP authentication, session refresh, token
// persistence callbacks, and user-facing login error formatting.
package auth

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/pixelrazor/lldap-tui/internal/config"
	"github.com/pixelrazor/lldap-tui/internal/lldap"
	"github.com/pixelrazor/lldap-tui/internal/session"
)

// Login validates baseURL and authMethod, creates an [lldap.Client] configured
// with timeout, and authenticates using either [lldap.Client.Login] (when
// authMethod is [config.AuthMethodSimple]) or [lldap.Client.LoginOPAQUE]
// (default when authMethod is empty or [config.AuthMethodOpaque]).
func Login(ctx context.Context, baseURL, username, password, authMethod string, timeout time.Duration) (*lldap.Client, lldap.AuthTokens, error) {
	normalizedURL, err := lldap.ValidateBaseURL(baseURL)
	if err != nil {
		return nil, lldap.AuthTokens{}, err
	}
	if authMethod == "" {
		authMethod = config.AuthMethodOpaque
	}
	method, err := config.ParseAuthMethod(authMethod)
	if err != nil {
		return nil, lldap.AuthTokens{}, err
	}

	client := lldap.NewClient(normalizedURL, lldap.WithTimeout(timeout))
	var tokens lldap.AuthTokens
	if method == config.AuthMethodSimple {
		tokens, err = client.Login(ctx, username, password)
	} else {
		tokens, err = client.LoginOPAQUE(ctx, username, password)
	}
	if err != nil {
		return nil, lldap.AuthTokens{}, err
	}
	return client, tokens, nil
}

// AttachTokenRefreshCallback registers a callback on client that persists
// rotated refresh tokens to store whenever client refreshes its session.
// It is a no-op when client or store is nil or when store uses [session.PolicyNone].
func AttachTokenRefreshCallback(client *lldap.Client, store session.Store, url, username string) {
	if client == nil || store == nil || store.Policy() == session.PolicyNone {
		return
	}
	client.SetOnTokenRefreshed(func(tok lldap.AuthTokens) {
		if tok.RefreshToken == "" {
			return
		}
		sctx, scancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer scancel()
		_ = store.Set(sctx, url, username, tok.RefreshToken)
	})
}

// RefreshFromStore loads a saved refresh token from store for baseURL and
// username, constructs an [lldap.Client] with [AttachTokenRefreshCallback], and
// calls [lldap.Client.Refresh]. Store errors such as [session.ErrNotFound] and
// [session.ErrKeyringUnavailable] are returned unmodified.
func RefreshFromStore(ctx context.Context, store session.Store, baseURL, username string, timeout time.Duration) (*lldap.Client, lldap.AuthTokens, error) {
	rt, err := store.Get(ctx, baseURL, username)
	if err != nil {
		return nil, lldap.AuthTokens{}, err
	}

	client := lldap.NewClient(
		baseURL,
		lldap.WithTimeout(timeout),
		lldap.WithRefreshToken(rt),
	)
	AttachTokenRefreshCallback(client, store, baseURL, username)

	tokens, err := client.Refresh(ctx)
	if err != nil {
		return nil, lldap.AuthTokens{}, err
	}
	return client, tokens, nil
}

// FormatLoginError returns a user-facing error message for a failed login.
// When authMethod is not [config.AuthMethodSimple] and err indicates an
// unsupported OPAQUE endpoint (HTTP 404, 405, or 501), it appends a hint to
// retry with --auth-method simple.
func FormatLoginError(err error, authMethod string) string {
	if err == nil {
		return ""
	}
	errText := err.Error()
	if authMethod != config.AuthMethodSimple {
		var statusErr *lldap.HTTPStatusError
		if errors.As(err, &statusErr) {
			switch statusErr.StatusCode {
			case http.StatusNotFound, http.StatusMethodNotAllowed, http.StatusNotImplemented:
				errText += " (if this server does not support OPAQUE, retry with --auth-method simple)"
			}
		}
	}
	return errText
}
