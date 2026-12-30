package lldap

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/pixelrazor/lldap-tui/internal/lldap/opaque"
)

// PasswordResetTokenInfo is returned by GET /auth/reset/step2/{token}.
type PasswordResetTokenInfo struct {
	UserID string `json:"userId"`
	Token  string `json:"token"`
}

// LoginOPAQUE authenticates using the 3-step OPAQUE protocol over
// /auth/opaque/login/{start,finish} without sending the password over the wire.
// On success, the returned [AuthTokens] are stored on the [Client].
// Note: OPAQUE does not replace TLS; callers should use https:// for remote servers.
func (c *Client) LoginOPAQUE(ctx context.Context, username, password string) (AuthTokens, error) {
	tokens, err := c.opaqueLogin(ctx, username, password)
	if err != nil {
		return AuthTokens{}, err
	}
	c.SetTokens(tokens)
	return tokens, nil
}

// VerifyPassword runs an OPAQUE login handshake to confirm username/password
// without modifying the [Client]'s currently stored session tokens. On success,
// the temporary server session is revoked via [Client.Logout].
func (c *Client) VerifyPassword(ctx context.Context, username, password string) error {
	tokens, err := c.opaqueLogin(ctx, username, password)
	if err != nil {
		return err
	}
	temp := NewClient(
		c.baseURL,
		WithHTTPClient(c.httpClient),
		WithToken(tokens.Token),
		WithRefreshToken(tokens.RefreshToken),
	)
	logoutCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_ = temp.Logout(logoutCtx)
	return nil
}

func (c *Client) opaqueLogin(ctx context.Context, username, password string) (AuthTokens, error) {
	startReqBytes, loginState, err := opaque.StartLogin([]byte(password), rand.Reader)
	if err != nil {
		return AuthTokens{}, fmt.Errorf("opaque login start: %w", err)
	}
	defer loginState.Zeroize()

	var startResp struct {
		ServerData         string `json:"server_data"`
		CredentialResponse string `json:"credential_response"`
	}
	err = c.postJSON(ctx, "/auth/opaque/login/start", "", map[string]string{
		"username":            username,
		"login_start_request": base64.StdEncoding.EncodeToString(startReqBytes),
	}, &startResp)
	if err != nil {
		return AuthTokens{}, fmt.Errorf("opaque login start request: %w", err)
	}

	credRespBytes, err := base64.StdEncoding.DecodeString(startResp.CredentialResponse)
	if err != nil {
		return AuthTokens{}, fmt.Errorf("decode credential_response: %w", err)
	}

	finishRes, err := opaque.FinishLogin(loginState, credRespBytes)
	if err != nil {
		return AuthTokens{}, fmt.Errorf("opaque login finish: %w", err)
	}
	defer clear(finishRes.SessionKey)
	defer clear(finishRes.ExportKey)

	var tokens AuthTokens
	err = c.postJSON(ctx, "/auth/opaque/login/finish", "", map[string]string{
		"server_data":             startResp.ServerData,
		"credential_finalization": base64.StdEncoding.EncodeToString(finishRes.Message),
	}, &tokens)
	if err != nil {
		return AuthTokens{}, fmt.Errorf("opaque login finish request: %w", err)
	}
	return tokens, nil
}

// SetPassword sets newPassword for username using OPAQUE registration with the
// [Client]'s current bearer token, retrying once via [Client.Refresh] on HTTP 401.
func (c *Client) SetPassword(ctx context.Context, username, newPassword string) error {
	err := c.SetPasswordWithToken(ctx, c.Token(), username, newPassword)
	var statusErr *HTTPStatusError
	if errors.As(err, &statusErr) && statusErr.StatusCode == http.StatusUnauthorized && c.RefreshToken() != "" {
		if _, refreshErr := c.Refresh(ctx); refreshErr == nil {
			return c.SetPasswordWithToken(ctx, c.Token(), username, newPassword)
		}
	}
	return err
}

// SetPasswordWithToken sets newPassword for username using OPAQUE registration
// authorized by bearerToken (used for both admin resets and email reset tokens).
func (c *Client) SetPasswordWithToken(ctx context.Context, bearerToken, username, newPassword string) error {
	if bearerToken == "" {
		return errors.New("opaque register: bearer token is required")
	}
	startReqBytes, regState, err := opaque.StartRegistration([]byte(newPassword), rand.Reader)
	if err != nil {
		return fmt.Errorf("opaque register start: %w", err)
	}
	defer regState.Zeroize()

	var startResp struct {
		ServerData           string `json:"server_data"`
		RegistrationResponse string `json:"registration_response"`
	}
	err = c.postJSON(ctx, "/auth/opaque/register/start", bearerToken, map[string]string{
		"username":                   username,
		"registration_start_request": base64.StdEncoding.EncodeToString(startReqBytes),
	}, &startResp)
	if err != nil {
		return fmt.Errorf("opaque register start request: %w", err)
	}

	regRespBytes, err := base64.StdEncoding.DecodeString(startResp.RegistrationResponse)
	if err != nil {
		return fmt.Errorf("decode registration_response: %w", err)
	}

	uploadBytes, err := opaque.FinishRegistration(regState, regRespBytes, rand.Reader)
	if err != nil {
		return fmt.Errorf("opaque register finish: %w", err)
	}

	err = c.postJSON(ctx, "/auth/opaque/register/finish", bearerToken, map[string]string{
		"server_data":         startResp.ServerData,
		"registration_upload": base64.StdEncoding.EncodeToString(uploadBytes),
	}, nil)
	if err != nil {
		return fmt.Errorf("opaque register finish request: %w", err)
	}
	return nil
}

// ChangeOwnPassword verifies oldPassword via [Client.VerifyPassword] and then
// registers newPassword via [Client.SetPassword].
func (c *Client) ChangeOwnPassword(ctx context.Context, username, oldPassword, newPassword string) error {
	if err := c.VerifyPassword(ctx, username, oldPassword); err != nil {
		return fmt.Errorf("verify current password: %w", err)
	}
	return c.SetPassword(ctx, username, newPassword)
}

// RequestPasswordReset triggers LLDAP's email password reset step 1
// (POST /auth/reset/step1/{user}).
func (c *Client) RequestPasswordReset(ctx context.Context, usernameOrEmail string) error {
	escaped, err := validatePathSegment("username or email", usernameOrEmail)
	if err != nil {
		return fmt.Errorf("password reset step1: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/auth/reset/step1/"+escaped, nil)
	if err != nil {
		return fmt.Errorf("build password reset request: %w", err)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("password reset step1 failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := readBounded(resp.Body, maxErrorTextBytes)
		return fmt.Errorf("password reset step1 failed: %w", newHTTPStatusError(resp.StatusCode, body))
	}
	return nil
}

// ValidateResetToken exchanges an emailed reset token via
// GET /auth/reset/step2/{token} for a [PasswordResetTokenInfo].
func (c *Client) ValidateResetToken(ctx context.Context, token string) (PasswordResetTokenInfo, error) {
	escaped, err := validatePathSegment("reset token", token)
	if err != nil {
		return PasswordResetTokenInfo{}, fmt.Errorf("validate reset token: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/auth/reset/step2/"+escaped, nil)
	if err != nil {
		return PasswordResetTokenInfo{}, fmt.Errorf("build validate reset token request: %w", err)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return PasswordResetTokenInfo{}, fmt.Errorf("validate reset token failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := readBounded(resp.Body, maxResponseBytes)
	if err != nil {
		return PasswordResetTokenInfo{}, fmt.Errorf("read reset token response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return PasswordResetTokenInfo{}, fmt.Errorf("validate reset token failed: %w", newHTTPStatusError(resp.StatusCode, body))
	}
	var info PasswordResetTokenInfo
	if err := json.Unmarshal(body, &info); err != nil {
		return PasswordResetTokenInfo{}, fmt.Errorf("decode reset token response: %w", err)
	}
	return info, nil
}

func (c *Client) postJSON(ctx context.Context, path, bearerToken string, payload any, out any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if bearerToken != "" {
		req.Header.Set("Authorization", "Bearer "+bearerToken)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("request %s failed: %w", path, err)
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := readBounded(resp.Body, maxResponseBytes)
	if err != nil {
		return fmt.Errorf("read response %s: %w", path, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return newHTTPStatusError(resp.StatusCode, respBody)
	}
	if out != nil && len(bytes.TrimSpace(respBody)) > 0 {
		if err := json.Unmarshal(respBody, out); err != nil {
			return fmt.Errorf("decode response %s: %w", path, err)
		}
	}
	return nil
}
