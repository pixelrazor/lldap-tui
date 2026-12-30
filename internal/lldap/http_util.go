package lldap

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"regexp"
	"strings"
)

const (
	maxResponseBytes  = 4 << 20 // 4 MiB cap on HTTP JSON responses
	maxErrorTextBytes = 512
)

var ansiEscapeRe = regexp.MustCompile(`\x1b(?:\][^\x07\x1b]*(?:\x07|\x1b\\)|\[[0-?]*[ -/]*[@-~]|[@-Z\\-_])`)

// HTTPStatusError represents a non-2xx HTTP response returned by LLDAP.
type HTTPStatusError struct {
	StatusCode int
	Body       string
}

func (e *HTTPStatusError) Error() string {
	if e.Body == "" {
		return fmt.Sprintf("HTTP %d", e.StatusCode)
	}
	return fmt.Sprintf("HTTP %d: %s", e.StatusCode, e.Body)
}

// ValidateBaseURL parses and normalizes an LLDAP server base URL.
// Only http and https URLs with a host and no userinfo, query, or fragment are accepted.
func ValidateBaseURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("server URL must not be empty")
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("invalid server URL: %w", err)
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
	default:
		return "", fmt.Errorf("unsupported URL scheme %q (expected http or https)", u.Scheme)
	}
	if u.Host == "" {
		return "", errors.New("server URL must include a host")
	}
	if u.User != nil {
		return "", errors.New("server URL must not include embedded credentials")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("server URL must not include query parameters or fragments")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	return strings.TrimRight(u.String(), "/"), nil
}

// IsLoopbackURL reports whether raw uses a loopback host (localhost, 127.0.0.1, ::1).
func IsLoopbackURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" {
		return true
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback()
	}
	return false
}

// IsInsecureRemoteURL reports whether raw uses plain http:// against a non-loopback host.
func IsInsecureRemoteURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	return strings.EqualFold(u.Scheme, "http") && u.Host != "" && !IsLoopbackURL(raw)
}

func validatePathSegment(label, raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" || s == "." || s == ".." {
		return "", fmt.Errorf("invalid %s", label)
	}
	return url.PathEscape(s), nil
}

func readBounded(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("response body exceeds %d bytes", limit)
	}
	return data, nil
}

func sanitizeErrorText(raw []byte) string {
	s := ansiEscapeRe.ReplaceAllString(string(raw), "")
	var b strings.Builder
	b.Grow(min(len(s), maxErrorTextBytes))
	for _, r := range s {
		if r == '\n' || r == '\r' || r == '\t' {
			b.WriteByte(' ')
			continue
		}
		if r < 0x20 || r == 0x7f {
			continue
		}
		if b.Len() >= maxErrorTextBytes {
			break
		}
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}

func newHTTPStatusError(statusCode int, body []byte) error {
	return &HTTPStatusError{
		StatusCode: statusCode,
		Body:       sanitizeErrorText(body),
	}
}
