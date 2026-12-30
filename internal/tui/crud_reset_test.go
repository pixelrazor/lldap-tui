package tui

import (
	"errors"
	"strings"
	"testing"

	"github.com/pixelrazor/lldap-tui/internal/config"
	"github.com/pixelrazor/lldap-tui/internal/theme"
	"github.com/pixelrazor/lldap-tui/internal/tui/views/login"
)

func TestPasswordResetGatingOnSettings(t *testing.T) {
	app := NewApp(Options{Config: config.DefaultConfig(), Registry: theme.NewRegistry()})

	// Disabled on server -> warns and does not open form.
	m, _ := app.Update(resetSettingsMsg{url: "https://ldap.example.com", username: "alice", enabled: false})
	app = m.(App)
	if app.form.IsOpen() {
		t.Fatal("expected reset form NOT to open when disabled on server")
	}

	// Enabled on server -> opens step 1 form.
	m, _ = app.Update(resetSettingsMsg{url: "https://ldap.example.com", username: "alice", enabled: true})
	app = m.(App)
	if !app.form.IsOpen() {
		t.Fatal("expected reset step 1 form to open when enabled")
	}

	// Step 1 success -> opens step 2 form.
	app.form.Close()
	m, _ = app.Update(resetStep1DoneMsg{url: "https://ldap.example.com"})
	app = m.(App)
	if !app.form.IsOpen() {
		t.Fatal("expected reset step 2 form to open after step 1 succeeds")
	}

	// Step 2 success -> updates status message.
	app.form.Close()
	m, _ = app.Update(resetDoneMsg{userID: "alice"})
	app = m.(App)
	if app.statusMsg != "Password reset complete for alice" {
		t.Fatalf("unexpected statusMsg: %q", app.statusMsg)
	}
}

func TestPasswordResetFeedbackVisibleOnLoginView(t *testing.T) {
	app := NewApp(Options{Config: config.DefaultConfig(), Registry: theme.NewRegistry()})

	// Missing URL shows inline notice on login view.
	m, _ := app.Update(login.ResetRequestedMsg{URL: ""})
	app = m.(App)
	rendered := app.View().Content
	if !strings.Contains(rendered, "Enter a server URL first") {
		t.Fatalf("expected missing URL notice in login View, got:\n%s", rendered)
	}

	// Disabled on server shows NOTICE inline and clears Checking... busy label.
	m, _ = app.Update(resetSettingsMsg{url: "https://ldap.example.com", username: "alice", enabled: false})
	app = m.(App)
	rendered = app.View().Content
	if strings.Contains(rendered, "Checking...") {
		t.Fatalf("expected Checking... to clear after settings response, got:\n%s", rendered)
	}
	if !strings.Contains(rendered, "NOTICE") || !strings.Contains(rendered, "Password reset is not enabled on this server") {
		t.Fatalf("expected disabled reset NOTICE in login View, got:\n%s", rendered)
	}

	// Error fetching settings shows ERROR inline.
	m, _ = app.Update(resetSettingsMsg{url: "https://ldap.example.com", username: "alice", err: errors.New("connection refused")})
	app = m.(App)
	rendered = app.View().Content
	if !strings.Contains(rendered, "ERROR") || !strings.Contains(rendered, "Could not check server settings") {
		t.Fatalf("expected settings fetch ERROR in login View, got:\n%s", rendered)
	}

	// Successful reset completion shows confirmation inline.
	m, _ = app.Update(resetDoneMsg{userID: "alice"})
	app = m.(App)
	rendered = app.View().Content
	if !strings.Contains(rendered, "Password reset complete for alice") {
		t.Fatalf("expected reset completion message in login View, got:\n%s", rendered)
	}
}
