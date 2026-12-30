package lldap

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPasswordResetEndpoints(t *testing.T) {
	var sawStep1, sawStep2 bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth/reset/step1/alice@example.com":
			if r.Method != http.MethodPost {
				t.Fatalf("expected POST step1, got %s", r.Method)
			}
			sawStep1 = true
			w.WriteHeader(http.StatusOK)
		case "/auth/reset/step2/tok-xyz":
			if r.Method != http.MethodGet {
				t.Fatalf("expected GET step2, got %s", r.Method)
			}
			sawStep2 = true
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"userId":"alice","token":"reset-jwt"}`))
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	client := NewClient(srv.URL)
	if err := client.RequestPasswordReset(context.Background(), "alice@example.com"); err != nil {
		t.Fatalf("RequestPasswordReset failed: %v", err)
	}
	info, err := client.ValidateResetToken(context.Background(), "tok-xyz")
	if err != nil {
		t.Fatalf("ValidateResetToken failed: %v", err)
	}
	if info.UserID != "alice" || info.Token != "reset-jwt" {
		t.Fatalf("unexpected reset info: %+v", info)
	}
	if !sawStep1 || !sawStep2 {
		t.Fatalf("expected both reset endpoints to be called: step1=%v step2=%v", sawStep1, sawStep2)
	}
}

func TestSetPasswordWithTokenWireAuth(t *testing.T) {
	var seenStartAuth, seenFinishAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth/opaque/register/start":
			seenStartAuth = r.Header.Get("Authorization")
			var req struct {
				Username string `json:"username"`
				StartReq string `json:"registration_start_request"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Fatalf("decode start req: %v", err)
			}
			if req.Username != "alice" || len(req.StartReq) == 0 {
				t.Fatalf("unexpected register start req: %+v", req)
			}
			// Return generator point (compressed basepoint) as both beta and server_s_pk.
			base := []byte{
				0xe2, 0xf2, 0xae, 0x0a, 0x6a, 0xbc, 0x4e, 0x71,
				0xa8, 0x84, 0xa9, 0x61, 0xc5, 0x00, 0x51, 0x5f,
				0x58, 0xe3, 0x0b, 0x6a, 0xa5, 0x82, 0xdd, 0x8d,
				0xb6, 0xa6, 0x59, 0x45, 0xe0, 0x8d, 0x2d, 0x76,
			}
			resp := append(append([]byte(nil), base...), base...)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{
				"server_data":           "opaque-state",
				"registration_response": base64.StdEncoding.EncodeToString(resp),
			})
		case "/auth/opaque/register/finish":
			seenFinishAuth = r.Header.Get("Authorization")
			var req struct {
				ServerData string `json:"server_data"`
				Upload     string `json:"registration_upload"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Fatalf("decode finish req: %v", err)
			}
			if req.ServerData != "opaque-state" {
				t.Fatalf("unexpected server_data: %q", req.ServerData)
			}
			raw, err := base64.StdEncoding.DecodeString(req.Upload)
			if err != nil || len(raw) != 192 {
				t.Fatalf("expected 192-byte registration_upload, got len=%d err=%v", len(raw), err)
			}
			w.WriteHeader(http.StatusOK)
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	client := NewClient(srv.URL, WithToken("existing-session"))
	if err := client.SetPasswordWithToken(context.Background(), "reset-jwt", "alice", "new-password-123"); err != nil {
		t.Fatalf("SetPasswordWithToken failed: %v", err)
	}
	if seenStartAuth != "Bearer reset-jwt" || seenFinishAuth != "Bearer reset-jwt" {
		t.Fatalf("expected Bearer reset-jwt override, got start=%q finish=%q", seenStartAuth, seenFinishAuth)
	}
	if client.Token() != "existing-session" {
		t.Fatalf("expected existing session token unchanged, got %q", client.Token())
	}
}
