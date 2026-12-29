package themepicker

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/pixelrazor/lldap-tui/internal/theme"
	"github.com/pixelrazor/lldap-tui/internal/tui/layout"
)

func TestThemePickerKeyboardPreviewAndCancel(t *testing.T) {
	reg := theme.NewRegistry()
	m := New(reg, theme.BuildStyles(reg.Resolve("auto", true)))
	m.Open("catppuccin-mocha")

	zones := layout.NewRegistry()
	_ = m.View(100, 30, zones)

	got, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyDown}, zones)
	msg, ok := cmd().(PreviewMsg)
	if !ok || msg.Theme.Name == "catppuccin-mocha" {
		t.Fatalf("expected PreviewMsg for next theme, got %T (%+v)", msg, msg)
	}

	got, cmd = got.Update(tea.KeyPressMsg{Code: tea.KeyEscape}, zones)
	if got.IsOpen() {
		t.Fatal("expected picker to close on esc")
	}
	if _, ok := cmd().(CancelledMsg); !ok {
		t.Fatalf("expected CancelledMsg on esc")
	}
}

func TestThemePickerClickOutsideCancels(t *testing.T) {
	reg := theme.NewRegistry()
	m := New(reg, theme.BuildStyles(reg.Resolve("auto", true)))
	m.Open("nord")

	zones := layout.NewRegistry()
	_ = m.View(100, 30, zones)

	got, cmd := m.Update(tea.MouseClickMsg{X: 0, Y: 0, Button: tea.MouseLeft}, zones)
	if got.IsOpen() {
		t.Fatal("expected click outside to close picker")
	}
	if _, ok := cmd().(CancelledMsg); !ok {
		t.Fatalf("expected CancelledMsg on outside click")
	}
}
