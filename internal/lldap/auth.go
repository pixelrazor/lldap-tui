package lldap

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

const (
	// GroupAdmin is the LLDAP built-in administrator group name.
	GroupAdmin = "lldap_admin"
	// GroupPasswordManager is the LLDAP built-in password manager group name.
	GroupPasswordManager = "lldap_password_manager"
)

// AuthProvider defines the authentication seam implemented by [Client].
// Future authentication transports (such as client-side OPAQUE login) implement
// the same interface without changing callers.
type AuthProvider interface {
	Login(ctx context.Context, username, password string) (AuthTokens, error)
	Refresh(ctx context.Context) (AuthTokens, error)
	Logout(ctx context.Context) error
}

// ServerSettings holds public runtime flags returned by GET /settings.
type ServerSettings struct {
	PasswordResetEnabled bool `json:"password_reset_enabled"`
}

// JWTClaims represents the subset of LLDAP JWT payload fields used by the TUI
// for role-aware controls and expiry checks. Claims are decoded without signature
// verification (matching the LLDAP Web UI); the server always enforces authority.
type JWTClaims struct {
	Exp           int64    `json:"exp"`
	Iat           int64    `json:"iat"`
	JTI           string   `json:"jti"`
	User          string   `json:"user"`
	Groups        []string `json:"groups"`
	PasswordReset bool     `json:"password_reset"`
}

// IsAdmin reports whether the token carries the [GroupAdmin] group.
func (c JWTClaims) IsAdmin() bool {
	return slices.Contains(c.Groups, GroupAdmin)
}

// IsPasswordManager reports whether the token carries the [GroupPasswordManager] group.
func (c JWTClaims) IsPasswordManager() bool {
	return slices.Contains(c.Groups, GroupPasswordManager)
}

// IsExpired reports whether the token's expiry timestamp is at or before now.
// A zero Exp returns false.
func (c JWTClaims) IsExpired(now time.Time) bool {
	if c.Exp == 0 {
		return false
	}
	return !now.Before(time.Unix(c.Exp, 0))
}

// ParseJWTClaims decodes the payload segment of a JWT into [JWTClaims].
// It does not verify the cryptographic signature.
func ParseJWTClaims(token string) (JWTClaims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 || parts[1] == "" {
		return JWTClaims{}, errors.New("malformed JWT: expected 3 dot-separated segments")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return JWTClaims{}, fmt.Errorf("decode JWT payload: %w", err)
	}
	var claims JWTClaims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return JWTClaims{}, fmt.Errorf("parse JWT claims: %w", err)
	}
	return claims, nil
}
