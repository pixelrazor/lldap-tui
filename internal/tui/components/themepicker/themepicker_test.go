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

func TestThemePickerLightThemeFillsRowBackground(t *testing.T) {
	reg := theme.NewRegistry()
	styles := theme.BuildStyles(reg.Resolve("catppuccin-latte", false))
	if styles.ModalListItem.GetBackground() != styles.Modal.GetBackground() {
		t.Fatalf("expected ModalListItem bg (%v) to match Modal bg (%v)", styles.ModalListItem.GetBackground(), styles.Modal.GetBackground())
	}
	if styles.ListItem.GetBackground() != styles.Panel.GetBackground() {
		t.Fatalf("expected ListItem bg (%v) to match Panel bg (%v)", styles.ListItem.GetBackground(), styles.Panel.GetBackground())
	}

	m := New(reg, styles)
	m.Open("catppuccin-latte")

	zones := layout.NewRegistry()
	_ = m.View(100, 30, zones)

	// Find row 0 hit-zone and verify it spans the full modal inner width (>= 50 cols)
	// and clicking near its right end selects row 0.
	minX, maxX, rowY := 100, -1, -1
	for y := range 30 {
		for x := range 100 {
			if id, ok := zones.Hit(x, y); ok && id == "themepicker.item.0" {
				if x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
				rowY = y
			}
		}
	}
	if maxX < 0 {
		t.Fatal("expected themepicker.item.0 hit-zone to be registered")
	}
	span := maxX - minX + 1
	if span < 50 {
		t.Fatalf("expected themepicker row width >= 50, got %d", span)
	}
	_, cmd := m.Update(tea.MouseClickMsg{X: maxX, Y: rowY, Button: tea.MouseLeft}, zones)
	if cmd == nil {
		t.Fatal("expected SelectedMsg cmd when clicking right edge of row 0")
	}
	if _, ok := cmd().(SelectedMsg); !ok {
		t.Fatalf("expected SelectedMsg, got %T", cmd())
	}
}
