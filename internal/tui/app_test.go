package tui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/pixelrazor/lldap-tui/internal/config"
	"github.com/pixelrazor/lldap-tui/internal/session"
	"github.com/pixelrazor/lldap-tui/internal/theme"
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

	// Drain loginResultMsg -> login.SuccessMsg through App.Update.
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

	// Failed login (401) returns to non-busy login screen with inline error.
	statusCode = http.StatusUnauthorized
	app = newLoginApp()
	m, _ = app.Update(keyPress('x', "x"))
	app = m.(App)
	m, cmd = app.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	app = m.(App)
	for _, msg := range collectMsgs(cmd) {
		m, _ = app.Update(msg)
		app = m.(App)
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

	// login.QuitMsg exits cleanly via tea.Quit.
	_, quitCmd := app.Update(login.QuitMsg{})
	if quitCmd == nil {
		t.Fatal("expected tea.Quit cmd for login.QuitMsg")
	}
	if _, ok := quitCmd().(tea.QuitMsg); !ok {
		t.Fatalf("expected tea.QuitMsg, got %T", quitCmd())
	}
}
