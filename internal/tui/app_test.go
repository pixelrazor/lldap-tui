package tui

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/pixelrazor/lldap-tui/internal/config"
	"github.com/pixelrazor/lldap-tui/internal/lldap"
	"github.com/pixelrazor/lldap-tui/internal/session"
	"github.com/pixelrazor/lldap-tui/internal/theme"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/confirm"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/themepicker"
	"github.com/pixelrazor/lldap-tui/internal/tui/views/login"
)

func keyPress(r rune, text string) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, Text: text}
}

func newDemoApp() App {
	return NewApp(Options{
		Config:   config.DefaultConfig(),
		Registry: theme.NewRegistry(),
		DemoMode: true,
	})
}

func TestTabSwitchingByKeyAndMouse(t *testing.T) {
	app := newDemoApp()
	m, _ := app.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	got := m.(App)
	_ = got.View()

	m, _ = got.Update(keyPress('2', "2"))
	got = m.(App)
	if got.activeTab != TabGroups {
		t.Fatalf("expected TabGroups, got %v", got.activeTab)
	}

	m, _ = got.Update(keyPress('3', "3"))
	got = m.(App)
	if got.activeTab != TabSchema {
		t.Fatalf("expected TabSchema, got %v", got.activeTab)
	}

	m, _ = got.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	got = m.(App)
	if got.activeTab != TabUsers {
		t.Fatalf("expected TabUsers after wrap-around, got %v", got.activeTab)
	}

	// Click tab 1 (Groups) using registered zone coordinates.
	_ = got.View()
	m, _ = got.Update(tea.MouseClickMsg{X: 14, Y: 1, Button: tea.MouseLeft})
	got = m.(App)
	if got.activeTab != TabGroups {
		t.Fatalf("expected clicking tab.1 to select TabGroups, got %v", got.activeTab)
	}
}

func TestThemeCycleAndPickerLivePreview(t *testing.T) {
	app := newDemoApp()
	initial := app.themeName

	m, _ := app.Update(keyPress('t', "t"))
	got := m.(App)
	if got.themeName == initial {
		t.Fatalf("expected theme to change from %q after pressing t", initial)
	}

	beforePicker := got.themeName
	m, _ = got.Update(keyPress('T', "T"))
	got = m.(App)
	if !got.picker.IsOpen() {
		t.Fatal("expected theme picker to open")
	}

	m, cmd := got.Update(keyPress('j', "j"))
	got = m.(App)
	if msg := cmd(); msg != nil {
		if pm, ok := msg.(themepicker.PreviewMsg); ok {
			m, _ = got.Update(pm)
			got = m.(App)
		}
	}
	if got.themeName == beforePicker {
		t.Fatalf("expected live preview to switch away from %q", beforePicker)
	}

	m, cmd = got.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	got = m.(App)
	if cmd != nil {
		if cm, ok := cmd().(themepicker.CancelledMsg); ok {
			m, _ = got.Update(cm)
			got = m.(App)
		}
	}
	if got.picker.IsOpen() {
		t.Fatal("expected theme picker to close on esc")
	}
	if got.themeName != beforePicker {
		t.Fatalf("expected esc to revert theme to %q, got %q", beforePicker, got.themeName)
	}
}

func TestDefaultStartsAtLoginAndSetsMouseMode(t *testing.T) {
	app := NewApp(Options{Config: config.DefaultConfig(), Registry: theme.NewRegistry()})
	if app.mode != modeLogin {
		t.Fatalf("expected unauthenticated startup to show login view, got mode=%v", app.mode)
	}
	view := app.View()
	if !view.AltScreen {
		t.Fatal("expected View.AltScreen to be true")
	}
	if view.MouseMode != tea.MouseModeAllMotion {
		t.Fatalf("expected MouseModeAllMotion by default, got %v", view.MouseMode)
	}
	if strings.Contains(view.Content, "DEMO MODE") {
		t.Fatalf("expected login header not to display DEMO MODE, got:\n%s", view.Content)
	}
}

func collectMsgs(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	if msg == nil {
		return nil
	}
	if batch, ok := msg.(tea.BatchMsg); ok {
		var out []tea.Msg
		for _, sub := range batch {
			out = append(out, collectMsgs(sub)...)
		}
		return out
	}
	return []tea.Msg{msg}
}

func TestLoginFlowThroughAppUpdate(t *testing.T) {
	statusCode := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/auth/simple/login" {
			if statusCode != http.StatusOK {
				http.Error(w, "invalid credentials", statusCode)
				return
			}
			_, _ = w.Write([]byte(`{"token":"tok","refreshToken":"ref"}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":{"users":[],"groups":[],"schema":{"userSchema":{"attributes":[]},"groupSchema":{"attributes":[]}}}}`))
	}))
	defer srv.Close()

	newLoginApp := func() App {
		cfg := config.DefaultConfig()
		cfg.URL = srv.URL
		cfg.Username = "admin"
		cfg.AuthMethod = config.AuthMethodSimple
		return NewApp(Options{
			Config:       cfg,
			Registry:     theme.NewRegistry(),
			SessionStore: session.NewMemoryStore(),
		})
	}

	// Successful login transitions from modeLogin -> modeWorkspace.
	app := newLoginApp()
	if strings.Contains(app.View().Content, "DEMO MODE") {
		t.Fatal("login screen must not show DEMO MODE badge")
	}
	// Typing uppercase 'T' inside the password field must not open theme picker.
	m, _ := app.Update(keyPress('T', "T"))
	app = m.(App)
	if app.picker.IsOpen() {
		t.Fatal("expected uppercase 'T' in password field not to open theme picker")
	}
	m, cmd := app.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	app = m.(App)

	// Drain login.SubmitMsg -> loginAuthResultMsg through App.Update.
	var enteredWorkspace bool
	for _, msg := range collectMsgs(cmd) {
		m, nextCmd := app.Update(msg)
		app = m.(App)
		for _, msg2 := range collectMsgs(nextCmd) {
			m, _ = app.Update(msg2)
			app = m.(App)
			if app.mode == modeWorkspace && app.connected {
				enteredWorkspace = true
			}
		}
	}
	if !enteredWorkspace {
		t.Fatalf("expected login to transition to connected workspace, mode=%v connected=%v", app.mode, app.connected)
	}

	// Failed login (401) returns to non-busy login screen with inline error and no OPAQUE hint.
	statusCode = http.StatusUnauthorized
	app = newLoginApp()
	m, _ = app.Update(keyPress('x', "x"))
	app = m.(App)
	m, cmd = app.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	app = m.(App)
	for _, msg := range collectMsgs(cmd) {
		m, nextCmd := app.Update(msg)
		app = m.(App)
		for _, msg2 := range collectMsgs(nextCmd) {
			m, _ = app.Update(msg2)
			app = m.(App)
		}
	}
	if app.mode != modeLogin || app.connected {
		t.Fatalf("expected failed login to remain on login screen, mode=%v connected=%v", app.mode, app.connected)
	}
	rendered := app.View().Content
	if strings.Contains(rendered, "Signing in...") {
		t.Fatal("expected failed login to clear busy state")
	}
	if !strings.Contains(rendered, "ERROR") {
		t.Fatalf("expected inline error on failed login, got:\n%s", rendered)
	}
	if strings.Contains(rendered, "--auth-method simple") {
		t.Fatalf("expected 401 error not to include --auth-method simple hint, got:\n%s", rendered)
	}

	// OPAQUE 404 adds --auth-method simple hint via App.Update.
	opaqueSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "not found", http.StatusNotFound)
	}))
	defer opaqueSrv.Close()
	opaqueCfg := config.DefaultConfig()
	opaqueCfg.URL = opaqueSrv.URL
	opaqueCfg.Username = "admin"
	opaqueApp := NewApp(Options{
		Config:       opaqueCfg,
		Registry:     theme.NewRegistry(),
		SessionStore: session.NewMemoryStore(),
	})
	m, _ = opaqueApp.Update(keyPress('x', "x"))
	opaqueApp = m.(App)
	m, cmd = opaqueApp.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	opaqueApp = m.(App)
	for _, msg := range collectMsgs(cmd) {
		m, nextCmd := opaqueApp.Update(msg)
		opaqueApp = m.(App)
		for _, msg2 := range collectMsgs(nextCmd) {
			m, _ = opaqueApp.Update(msg2)
			opaqueApp = m.(App)
		}
	}
	opaqueRendered := opaqueApp.View().Content
	opaquePlain := regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]`).ReplaceAllString(opaqueRendered, "")
	opaqueCollapsed := strings.Join(strings.Fields(strings.ReplaceAll(opaquePlain, "│", " ")), " ")
	if !strings.Contains(opaqueCollapsed, "--auth-method simple") {
		t.Fatalf("expected OPAQUE 404 via App.Update to include --auth-method simple hint, got:\n%s", opaquePlain)
	}

	// login.QuitMsg exits cleanly via tea.Quit.
	_, quitCmd := app.Update(login.QuitMsg{})
	if quitCmd == nil {
		t.Fatal("expected tea.Quit cmd for login.QuitMsg")
	}
	if _, ok := quitCmd().(tea.QuitMsg); !ok {
		t.Fatalf("expected tea.QuitMsg, got %T", quitCmd())
	}
}

func testJWT(payload string) string {
	h := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	p := base64.RawURLEncoding.EncodeToString([]byte(payload))
	return h + "." + p + ".sig"
}

func TestLoginPersistsConnectionAndAutoLoginsOnRestart(t *testing.T) {
	adminJWT := testJWT(`{"user":"admin","groups":["lldap_admin"]}`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/auth/simple/login":
			_, _ = w.Write([]byte(`{"token":"` + adminJWT + `","refreshToken":"refresh-1"}`))
		case "/auth/refresh":
			if r.Header.Get("refresh-token") != "refresh-1" {
				http.Error(w, "invalid refresh token", http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`{"token":"` + adminJWT + `","refreshToken":"refresh-2"}`))
		default:
			_, _ = w.Write([]byte(`{"data":{"users":[],"groups":[],"schema":{"userSchema":{"attributes":[]},"groupSchema":{"attributes":[]}}}}`))
		}
	}))
	defer srv.Close()

	tmpDir := t.TempDir()
	cfgPath := filepath.Join(tmpDir, "config.json")
	fileStore := session.NewFileStore(filepath.Join(tmpDir, "session.json"))

	// First run: start with no URL or username configured.
	cfg := config.DefaultConfig()
	cfg.TokenStorage = "file"
	cfg.AuthMethod = config.AuthMethodSimple
	app := NewApp(Options{
		Config:       cfg,
		ConfigPath:   cfgPath,
		Registry:     theme.NewRegistry(),
		SessionStore: fileStore,
	})
	if app.pendingAuth {
		t.Fatal("expected pendingAuth to be false on fresh config")
	}

	// Type URL, Enter -> Username, Enter -> Password, Enter to submit (Remember defaults on).
	for _, r := range srv.URL {
		m, _ := app.Update(keyPress(r, string(r)))
		app = m.(App)
	}
	m, _ := app.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	app = m.(App)
	for _, r := range "admin" {
		m, _ = app.Update(keyPress(r, string(r)))
		app = m.(App)
	}
	m, _ = app.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	app = m.(App)
	for _, r := range "secret" {
		m, _ = app.Update(keyPress(r, string(r)))
		app = m.(App)
	}
	m, cmd := app.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	app = m.(App)

	var drain func(tea.Cmd, int)
	drain = func(c tea.Cmd, depth int) {
		if depth <= 0 || c == nil {
			return
		}
		for _, msg := range collectMsgs(c) {
			m, nextCmd := app.Update(msg)
			app = m.(App)
			drain(nextCmd, depth-1)
		}
	}
	drain(cmd, 3)
	if app.mode != modeWorkspace || !app.connected {
		t.Fatalf("expected first login to enter workspace, mode=%v connected=%v", app.mode, app.connected)
	}

	savedCfg, err := config.Load(cfgPath)
	if err != nil {
		t.Fatalf("config.Load failed: %v", err)
	}
	if savedCfg.URL != srv.URL || savedCfg.Username != "admin" {
		t.Fatalf("expected saved URL=%q user=%q, got %+v", srv.URL, "admin", savedCfg)
	}
	tok, err := fileStore.Get(context.Background(), srv.URL, "admin")
	if err != nil || tok != "refresh-1" {
		t.Fatalf("expected saved refresh-1 token, got %q err=%v", tok, err)
	}

	// Second run ("bare lldap-tui"): load saved config with no CLI flags.
	app2 := NewApp(Options{
		Config:       savedCfg,
		ConfigPath:   cfgPath,
		Registry:     theme.NewRegistry(),
		SessionStore: fileStore,
	})
	if !app2.pendingAuth {
		t.Fatal("expected pendingAuth to be true on restart with saved config")
	}
	for _, msg := range collectMsgs(app2.Init()) {
		m, nextCmd := app2.Update(msg)
		app2 = m.(App)
		for _, msg2 := range collectMsgs(nextCmd) {
			m, _ = app2.Update(msg2)
			app2 = m.(App)
		}
	}
	if app2.mode != modeWorkspace || !app2.connected {
		t.Fatalf("expected auto-login on restart to enter workspace, mode=%v connected=%v status=%q", app2.mode, app2.connected, app2.statusMsg)
	}
	if app2.currentURL != srv.URL || app2.currentUser != "admin" {
		t.Fatalf("unexpected restored connection: url=%q user=%q", app2.currentURL, app2.currentUser)
	}
	// Rotated refresh token from /auth/refresh should be persisted.
	tok2, err := fileStore.Get(context.Background(), srv.URL, "admin")
	if err != nil || tok2 != "refresh-2" {
		t.Fatalf("expected rotated refresh-2 token, got %q err=%v", tok2, err)
	}
}

func TestLoginReplacesPreviousSavedSessionAndRespectsUncheckedRemember(t *testing.T) {
	tmpDir := t.TempDir()
	cfgPath := filepath.Join(tmpDir, "config.json")
	fileStore := session.NewFileStore(filepath.Join(tmpDir, "session.json"))
	url := "https://ldap.example.com"

	cfg := config.DefaultConfig()
	cfg.TokenStorage = "file"
	app := NewApp(Options{
		Config:       cfg,
		ConfigPath:   cfgPath,
		Registry:     theme.NewRegistry(),
		SessionStore: fileStore,
	})

	// User A logs in with Remember: true.
	m, cmd := app.Update(loginAuthResultMsg{
		url:        url,
		username:   "alice",
		tokens:     lldap.AuthTokens{Token: testJWT(`{"user":"alice","groups":["lldap_admin"]}`), RefreshToken: "rt-alice"},
		remember:   true,
		client:     lldap.NewClient(url),
		sessionGen: app.sessionGen,
	})
	app = m.(App)
	for _, msg := range collectMsgs(cmd) {
		m, _ = app.Update(msg)
		app = m.(App)
	}

	if tok, err := fileStore.Get(context.Background(), url, "alice"); err != nil || tok != "rt-alice" {
		t.Fatalf("expected alice token stored, got %q err=%v", tok, err)
	}

	// User B logs in with Remember: true -> replaces alice's saved session.
	m, cmd = app.Update(loginAuthResultMsg{
		url:        url,
		username:   "bob",
		tokens:     lldap.AuthTokens{Token: testJWT(`{"user":"bob","groups":["lldap_admin"]}`), RefreshToken: "rt-bob"},
		remember:   true,
		client:     lldap.NewClient(url),
		sessionGen: app.sessionGen,
	})
	app = m.(App)
	for _, msg := range collectMsgs(cmd) {
		m, _ = app.Update(msg)
		app = m.(App)
	}

	if _, err := fileStore.Get(context.Background(), url, "alice"); !errors.Is(err, session.ErrNotFound) {
		t.Fatalf("expected alice token removed after bob login, got err=%v", err)
	}
	if tok, err := fileStore.Get(context.Background(), url, "bob"); err != nil || tok != "rt-bob" {
		t.Fatalf("expected bob token stored, got %q err=%v", tok, err)
	}
	savedCfg, err := config.Load(cfgPath)
	if err != nil {
		t.Fatalf("config.Load failed: %v", err)
	}
	if savedCfg.URL != url || savedCfg.Username != "bob" {
		t.Fatalf("expected config updated to bob, got %+v", savedCfg)
	}

	// User B logs in with Remember: false -> removes stored token while keeping URL/username in config.
	m, cmd = app.Update(loginAuthResultMsg{
		url:        url,
		username:   "bob",
		tokens:     lldap.AuthTokens{Token: testJWT(`{"user":"bob","groups":["lldap_admin"]}`), RefreshToken: "rt-bob-2"},
		remember:   false,
		client:     lldap.NewClient(url),
		sessionGen: app.sessionGen,
	})
	app = m.(App)
	for _, msg := range collectMsgs(cmd) {
		m, _ = app.Update(msg)
		app = m.(App)
	}
	if _, err := fileStore.Get(context.Background(), url, "bob"); !errors.Is(err, session.ErrNotFound) {
		t.Fatalf("expected bob token removed when Remember is false, got err=%v", err)
	}
	savedCfg, err = config.Load(cfgPath)
	if err != nil {
		t.Fatalf("config.Load failed: %v", err)
	}
	if savedCfg.URL != url || savedCfg.Username != "bob" {
		t.Fatalf("expected config URL/username preserved, got %+v", savedCfg)
	}
}

type unavailableKeyringStore struct{}

func (unavailableKeyringStore) Policy() session.Policy { return session.PolicyKeyring }
func (unavailableKeyringStore) Probe(context.Context) error {
	return session.ErrKeyringUnavailable
}

func (unavailableKeyringStore) Get(context.Context, string, string) (string, error) {
	return "", session.ErrKeyringUnavailable
}

func (unavailableKeyringStore) Set(context.Context, string, string, string) error {
	return session.ErrKeyringUnavailable
}

func (unavailableKeyringStore) Delete(context.Context, string, string) error {
	return session.ErrKeyringUnavailable
}

func TestKeyringUnavailablePromptsOnceAndPersistsChoice(t *testing.T) {
	t.Run("accept", func(t *testing.T) {
		cfgPath := filepath.Join(t.TempDir(), "config.json")
		app := NewApp(Options{
			Config:       config.DefaultConfig(),
			ConfigPath:   cfgPath,
			Registry:     theme.NewRegistry(),
			SessionStore: unavailableKeyringStore{},
		})

		for _, msg := range collectMsgs(app.Init()) {
			m, _ := app.Update(msg)
			app = m.(App)
		}
		if !app.confirm.IsOpen() {
			t.Fatal("expected keyring fallback prompt to open when keyring is unavailable")
		}
		rendered := app.View().Content
		if !strings.Contains(rendered, "\x1b]8;;"+configDocsHeadlessURL) {
			t.Fatalf("expected OSC 8 hyperlink to %q in prompt", configDocsHeadlessURL)
		}
		plain := regexp.MustCompile(`\x1b(?:\][^\x07\x1b]*(?:\x07|\x1b\\)|\[[0-?]*[ -/]*[@-~])`).ReplaceAllString(rendered, "")
		for _, want := range []string{"never your password", "Save to file", "Config docs ↗"} {
			if !strings.Contains(plain, want) {
				t.Fatalf("expected prompt to contain %q, got:\n%s", want, plain)
			}
		}

		m, cmd := app.Update(confirm.ResultMsg{ID: confirmKeyringFileID, Confirmed: true})
		app = m.(App)
		for _, msg := range collectMsgs(cmd) {
			m, _ = app.Update(msg)
			app = m.(App)
		}
		if app.opts.SessionStore.Policy() != session.PolicyFile {
			t.Fatalf("expected PolicyFile after accepting, got %q", app.opts.SessionStore.Policy())
		}
		saved, err := config.Load(cfgPath)
		if err != nil {
			t.Fatalf("config.Load failed: %v", err)
		}
		if saved.TokenStorage != "file" || !saved.KeyringPrompted {
			t.Fatalf("expected token_storage=file and keyring_prompted=true, got %+v", saved)
		}

		app2 := NewApp(Options{
			Config:       saved,
			ConfigPath:   cfgPath,
			Registry:     theme.NewRegistry(),
			SessionStore: unavailableKeyringStore{},
		})
		if app2.shouldPromptKeyringFallback() {
			t.Fatal("expected second launch not to prompt again after accepting")
		}
	})

	t.Run("decline", func(t *testing.T) {
		cfgPath := filepath.Join(t.TempDir(), "config.json")
		app := NewApp(Options{
			Config:       config.DefaultConfig(),
			ConfigPath:   cfgPath,
			Registry:     theme.NewRegistry(),
			SessionStore: unavailableKeyringStore{},
		})

		m, _ := app.Update(keyringProbeResultMsg{err: session.ErrKeyringUnavailable})
		app = m.(App)
		if !app.confirm.IsOpen() {
			t.Fatal("expected keyring fallback prompt to open")
		}

		m, cmd := app.Update(confirm.ResultMsg{ID: confirmKeyringFileID, Confirmed: false})
		app = m.(App)
		for _, msg := range collectMsgs(cmd) {
			m, _ = app.Update(msg)
			app = m.(App)
		}
		if app.opts.SessionStore.Policy() != session.PolicyNone {
			t.Fatalf("expected PolicyNone after declining, got %q", app.opts.SessionStore.Policy())
		}
		saved, err := config.Load(cfgPath)
		if err != nil {
			t.Fatalf("config.Load failed: %v", err)
		}
		if saved.TokenStorage != "none" || !saved.KeyringPrompted {
			t.Fatalf("expected token_storage=none and keyring_prompted=true, got %+v", saved)
		}

		app2 := NewApp(Options{
			Config:       saved,
			ConfigPath:   cfgPath,
			Registry:     theme.NewRegistry(),
			SessionStore: unavailableKeyringStore{},
		})
		if app2.shouldPromptKeyringFallback() {
			t.Fatal("expected second launch not to prompt again after declining")
		}
		m, _ = app2.Update(keyringProbeResultMsg{err: session.ErrKeyringUnavailable})
		app2 = m.(App)
		if app2.confirm.IsOpen() {
			t.Fatal("expected prompt to remain closed after prior decline")
		}
	})
}

func TestPersistThemePreservesOnDiskOverrides(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	mouseOn := true
	onDisk := config.Config{
		URL:          "https://ldap.example.com",
		Username:     "alice",
		AuthMethod:   config.AuthMethodOpaque,
		Theme:        "nord",
		TokenStorage: "keyring",
		Mouse:        &mouseOn,
	}
	if err := config.Save(cfgPath, onDisk); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	mouseOff := false
	inMem := onDisk
	inMem.URL = "http://cli-override.invalid"
	inMem.Mouse = &mouseOff
	app := NewApp(Options{
		Config:     inMem,
		ConfigPath: cfgPath,
		Registry:   theme.NewRegistry(),
		DemoMode:   true,
	})

	dracula, ok := app.opts.Registry.Get("dracula")
	if !ok {
		t.Fatal("expected dracula theme in registry")
	}
	m, cmd := app.Update(themepicker.SelectedMsg{Theme: dracula})
	app = m.(App)
	for _, msg := range collectMsgs(cmd) {
		m, _ = app.Update(msg)
		app = m.(App)
	}

	saved, err := config.Load(cfgPath)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if saved.Theme != "dracula" || saved.URL != "https://ldap.example.com" || !saved.MouseEnabled() {
		t.Fatalf("expected only theme updated on disk, got %+v", saved)
	}
}
