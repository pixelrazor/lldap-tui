package tui

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/pixelrazor/lldap-tui/internal/config"
	"github.com/pixelrazor/lldap-tui/internal/session"
	"github.com/pixelrazor/lldap-tui/internal/theme"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/palette"
)

func TestProfileSwitchingViaPalette(t *testing.T) {
	adminJWT := testJWT(`{"user":"admin","groups":["lldap_admin"]}`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/auth/refresh" {
			_, _ = w.Write([]byte(`{"token":"` + adminJWT + `","refreshToken":"rt-work-2"}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":{"users":[],"groups":[],"schema":{"userSchema":{"attributes":[]},"groupSchema":{"attributes":[]}}}}`))
	}))
	defer srv.Close()

	tmpDir := t.TempDir()
	cfgPath := filepath.Join(tmpDir, "config.json")
	store := session.NewFileStore(filepath.Join(tmpDir, "session.json"))
	if err := store.Set(context.Background(), srv.URL, "admin", "rt-work-1"); err != nil {
		t.Fatalf("seed refresh token: %v", err)
	}

	cfg := config.DefaultConfig()
	cfg.TokenStorage = "file"
	cfg.ActiveProfile = "homelab"
	cfg.URL = "http://127.0.0.1:17170"
	cfg.Username = "alice"
	cfg.Profiles = map[string]config.Profile{
		"homelab": {URL: "http://127.0.0.1:17170", Username: "alice"},
		"work":    {URL: srv.URL, Username: "admin"},
	}
	if err := config.Save(cfgPath, cfg); err != nil {
		t.Fatalf("save initial config: %v", err)
	}

	app := NewApp(Options{
		Config:       cfg,
		ConfigPath:   cfgPath,
		Registry:     theme.NewRegistry(),
		SessionStore: store,
	})

	// ctrl+p opens palette on login screen with profile commands.
	m, _ := app.Update(tea.KeyPressMsg{Code: 'p', Mod: tea.ModCtrl})
	app = m.(App)
	if !app.palette.IsOpen() {
		t.Fatal("expected ctrl+p on login screen to open palette")
	}
	if !strings.Contains(app.View().Content, "Switch Profile: work") {
		t.Fatalf("expected work profile command in palette view, got:\n%s", app.View().Content)
	}

	// Execute switch to "work" profile -> persists active_profile and restores cached session.
	m, cmd := app.Update(palette.ExecuteMsg{ID: "profile:work"})
	app = m.(App)
	for _, msg := range collectMsgs(cmd) {
		m, nextCmd := app.Update(msg)
		app = m.(App)
		for _, msg2 := range collectMsgs(nextCmd) {
			m, _ = app.Update(msg2)
			app = m.(App)
		}
	}
	if app.mode != modeWorkspace || !app.connected || app.currentURL != srv.URL || app.currentUser != "admin" {
		t.Fatalf("expected switched profile to auto-login, mode=%v connected=%v url=%q user=%q", app.mode, app.connected, app.currentURL, app.currentUser)
	}
	saved, err := config.Load(cfgPath)
	if err != nil {
		t.Fatalf("load config after switch: %v", err)
	}
	if saved.ActiveProfile != "work" {
		t.Fatalf("expected persisted active_profile=work, got %q", saved.ActiveProfile)
	}
}
