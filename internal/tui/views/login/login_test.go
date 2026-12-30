package login

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/pixelrazor/lldap-tui/internal/config"
	"github.com/pixelrazor/lldap-tui/internal/session"
	"github.com/pixelrazor/lldap-tui/internal/theme"
	"github.com/pixelrazor/lldap-tui/internal/tui/layout"
)

func TestLoginMasksPasswordAndSupportsDemoClick(t *testing.T) {
	reg := theme.NewRegistry()
	styles := theme.BuildStyles(reg.Resolve("auto", true))
	m := New(Options{
		URL:           "https://ldap.example.com",
		Username:      "admin",
		StoragePolicy: session.PolicyKeyring,
		Styles:        styles,
	})

	// Starts focused on password when URL and username are pre-filled.
	m, _ = m.Update(tea.KeyPressMsg{Code: 's', Text: "s"}, nil)
	m, _ = m.Update(tea.KeyPressMsg{Code: 'e', Text: "e"}, nil)
	m, _ = m.Update(tea.KeyPressMsg{Code: 'c', Text: "c"}, nil)

	zones := layout.NewRegistry()
	rendered := m.View(100, 32, 0, zones)
	if strings.Contains(rendered, "sec") {
		t.Fatalf("expected password to be masked in View output, got:\n%s", rendered)
	}
	if !strings.Contains(rendered, "•••") {
		t.Fatalf("expected bullet mask in View output, got:\n%s", rendered)
	}

	// ctrl+d emits DemoMsg.
	_, cmd := m.Update(tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl}, zones)
	if cmd == nil {
		t.Fatal("expected DemoMsg cmd on ctrl+d")
	}
	if _, ok := cmd().(DemoMsg); !ok {
		t.Fatalf("expected DemoMsg, got %T", cmd())
	}
}

func TestLoginQuitControls(t *testing.T) {
	reg := theme.NewRegistry()
	styles := theme.BuildStyles(reg.Resolve("auto", true))
	m := New(Options{
		URL:           "https://ldap.example.com",
		Username:      "admin",
		StoragePolicy: session.PolicyNone,
		Styles:        styles,
	})

	// Typing 'q' inside the password field must append to the password, not quit.
	m, cmd := m.Update(tea.KeyPressMsg{Code: 'q', Text: "q"}, nil)
	if cmd != nil {
		if _, ok := cmd().(QuitMsg); ok {
			t.Fatal("expected 'q' while editing password not to emit QuitMsg")
		}
	}
	if m.passInput.Value() != "q" {
		t.Fatalf("expected password value %q, got %q", "q", m.passInput.Value())
	}

	// 'esc' quits even from a text input field.
	_, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEscape}, nil)
	if cmd == nil {
		t.Fatal("expected QuitMsg cmd on esc")
	}
	raw := cmd()
	if _, ok := raw.(QuitMsg); !ok {
		t.Fatalf("expected QuitMsg on esc, got %T", raw)
	}

	// 'q' quits when focused on a checkbox/button.
	m.setFocus(fieldRemember)
	_, cmd = m.Update(tea.KeyPressMsg{Code: 'q', Text: "q"}, nil)
	if cmd == nil {
		t.Fatal("expected QuitMsg cmd on 'q' outside text fields")
	}
	raw = cmd()
	if _, ok := raw.(QuitMsg); !ok {
		t.Fatalf("expected QuitMsg on 'q' outside text fields, got %T", raw)
	}

	// Clicking the Quit button emits QuitMsg even while busy.
	m.SetBusy(true)
	zones := layout.NewRegistry()
	_ = m.View(100, 32, 0, zones)
	var qx, qy int
	var found bool
	for y := 0; y < 32 && !found; y++ {
		for x := range 100 {
			if id, ok := zones.Hit(x, y); ok && id == "login.quit" {
				qx, qy, found = x, y, true
				break
			}
		}
	}
	if !found {
		t.Fatal("expected login.quit hit-zone to be registered")
	}
	_, cmd = m.Update(tea.MouseClickMsg{X: qx, Y: qy, Button: tea.MouseLeft}, zones)
	if cmd == nil {
		t.Fatal("expected QuitMsg cmd when clicking login.quit")
	}
	raw = cmd()
	if _, ok := raw.(QuitMsg); !ok {
		t.Fatalf("expected QuitMsg on login.quit click, got %T", raw)
	}
}

func TestLoginEmitsSubmitMsgWithDefaultOPAQUEAndNoCheckbox(t *testing.T) {
	reg := theme.NewRegistry()
	styles := theme.BuildStyles(reg.Resolve("auto", true))
	m := New(Options{
		URL:           "https://ldap.example.com/",
		Username:      "admin",
		StoragePolicy: session.PolicyKeyring,
		Styles:        styles,
	})

	zones := layout.NewRegistry()
	rendered := m.View(100, 32, 0, zones)
	if strings.Contains(rendered, "Use OPAQUE login") {
		t.Fatal("expected login screen not to render OPAQUE toggle checkbox")
	}
	for y := range 32 {
		for x := range 100 {
			if id, ok := zones.Hit(x, y); ok && id == "login.opaque" {
				t.Fatal("expected login.opaque hit-zone not to be registered")
			}
		}
	}

	// Empty password fails validation inline without emitting SubmitMsg.
	m, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter}, nil)
	if cmd != nil {
		if _, ok := cmd().(SubmitMsg); ok {
			t.Fatal("expected empty password not to emit SubmitMsg")
		}
	}
	if !strings.Contains(m.errMsg, "Password is required") {
		t.Fatalf("expected password required error, got %q", m.errMsg)
	}

	// Valid submit emits normalized SubmitMsg defaulting to OPAQUE and enters busy state.
	m, _ = m.Update(tea.KeyPressMsg{Code: 'p', Text: "p"}, nil)
	m, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter}, nil)
	if cmd == nil {
		t.Fatal("expected SubmitMsg command on enter")
	}
	got, ok := cmd().(SubmitMsg)
	if !ok {
		t.Fatalf("expected SubmitMsg, got %T", cmd())
	}
	if got.URL != "https://ldap.example.com" || got.Username != "admin" || got.Password != "p" {
		t.Fatalf("unexpected SubmitMsg: %+v", got)
	}
	if got.AuthMethod != config.AuthMethodOpaque || !got.Remember {
		t.Fatalf("expected opaque + remember=true, got %+v", got)
	}
	if !m.busy || !strings.Contains(m.View(100, 32, 0, nil), "Signing in...") {
		t.Fatal("expected login view to render busy state after submit")
	}

	// SetBusy(false) clears busy indicator and SetBusy(true) clears stale errors.
	m.SetError("boom")
	m.SetBusy(true)
	if m.errMsg != "" || !m.busy {
		t.Fatalf("expected SetBusy(true) to clear errMsg and set busy, err=%q busy=%v", m.errMsg, m.busy)
	}
	m.SetBusy(false)
	if m.busy {
		t.Fatal("expected SetBusy(false) to clear busy")
	}
}

func TestLoginEmitsSimpleAuthMethodWhenConfigured(t *testing.T) {
	reg := theme.NewRegistry()
	styles := theme.BuildStyles(reg.Resolve("auto", true))
	m := New(Options{
		URL:           "https://ldap.example.com",
		Username:      "admin",
		AuthMethod:    config.AuthMethodSimple,
		StoragePolicy: session.PolicyNone,
		Styles:        styles,
	})

	m, _ = m.Update(tea.KeyPressMsg{Code: 'p', Text: "p"}, nil)
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter}, nil)
	if cmd == nil {
		t.Fatal("expected SubmitMsg command on enter")
	}
	got, ok := cmd().(SubmitMsg)
	if !ok {
		t.Fatalf("expected SubmitMsg, got %T", cmd())
	}
	if got.AuthMethod != config.AuthMethodSimple || got.Remember {
		t.Fatalf("expected simple + remember=false, got %+v", got)
	}
}

func TestLoginRememberSessionLabelIsConcise(t *testing.T) {
	reg := theme.NewRegistry()
	styles := theme.BuildStyles(reg.Resolve("auto", true))

	for _, policy := range []session.Policy{session.PolicyFile, session.PolicyKeyring} {
		m := New(Options{
			URL:           "https://ldap.example.com",
			Username:      "admin",
			StoragePolicy: policy,
			Styles:        styles,
		})
		out := m.View(100, 32, 0, layout.NewRegistry())
		if !strings.Contains(out, "[x] Remember session") {
			t.Fatalf("policy %s: expected '[x] Remember session', got:\n%s", policy, out)
		}
		for _, forbidden := range []string{"0600", "OS keyring", "opt-in"} {
			if strings.Contains(out, forbidden) {
				t.Fatalf("policy %s: expected label not to contain %q, got:\n%s", policy, forbidden, out)
			}
		}
	}

	m := New(Options{
		URL:           "https://ldap.example.com",
		Username:      "admin",
		StoragePolicy: session.PolicyNone,
		Styles:        styles,
	})
	out := m.View(100, 32, 0, layout.NewRegistry())
	if !strings.Contains(out, "[ ] Remember session (disabled)") {
		t.Fatalf("expected disabled remember label for PolicyNone, got:\n%s", out)
	}
	m.setFocus(fieldRemember)
	m, _ = m.Update(tea.KeyPressMsg{Code: ' ', Text: " "}, nil)
	if m.remember {
		t.Fatal("expected PolicyNone to prevent toggling remember on")
	}
}
