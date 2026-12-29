package confirm

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/pixelrazor/lldap-tui/internal/theme"
	"github.com/pixelrazor/lldap-tui/internal/tui/layout"
)

func TestConfirmKeyboardAndMouse(t *testing.T) {
	reg := theme.NewRegistry()
	m := New(theme.BuildStyles(reg.Resolve("auto", true)))
	m.Open("logout", "Log out?", "End current session.")

	zones := layout.NewRegistry()
	_ = m.View(80, 24, zones)

	// Clicking outside cancels.
	got, cmd := m.Update(tea.MouseClickMsg{X: 0, Y: 0, Button: tea.MouseLeft}, zones)
	if got.IsOpen() {
		t.Fatal("expected click outside to close modal")
	}
	res := cmd().(ResultMsg)
	if res.ID != "logout" || res.Confirmed {
		t.Fatalf("unexpected cancel result: %+v", res)
	}

	// Pressing 'y' confirms.
	m.Open("logout", "Log out?", "End current session.")
	got, cmd = m.Update(tea.KeyPressMsg{Code: 'y', Text: "y"}, zones)
	if got.IsOpen() {
		t.Fatal("expected y to close modal")
	}
	res = cmd().(ResultMsg)
	if res.ID != "logout" || !res.Confirmed {
		t.Fatalf("expected confirmed result, got %+v", res)
	}
}
