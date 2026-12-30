package tui

import (
	"testing"

	"github.com/pixelrazor/lldap-tui/internal/config"
	"github.com/pixelrazor/lldap-tui/internal/theme"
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
