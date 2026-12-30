package palette

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/pixelrazor/lldap-tui/internal/theme"
	"github.com/pixelrazor/lldap-tui/internal/tui/layout"
)

func TestPaletteFilterKeyboardAndMouse(t *testing.T) {
	reg := theme.NewRegistry()
	styles := theme.BuildStyles(reg.Resolve("auto", true))
	m := New(styles)
	m.Open([]Command{
		{ID: "tab.users", Title: "Go to Users", Shortcut: "1"},
		{ID: "theme.picker", Title: "Open Theme Picker", Shortcut: "T"},
		{ID: "logs.toggle", Title: "Toggle Debug Logs", Shortcut: "~"},
	})

	// Filter to "theme" and press Enter.
	for _, r := range "theme" {
		m, _ = m.Update(tea.KeyPressMsg{Code: r, Text: string(r)}, nil)
	}
	if len(m.filtered) != 1 || m.filtered[0].ID != "theme.picker" {
		t.Fatalf("expected filtered=[theme.picker], got %+v", m.filtered)
	}
	m, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter}, nil)
	if m.IsOpen() || cmd == nil {
		t.Fatal("expected enter to close palette and emit ExecuteMsg")
	}
	if exec, ok := cmd().(ExecuteMsg); !ok || exec.ID != "theme.picker" {
		t.Fatalf("expected ExecuteMsg{theme.picker}, got %#v", cmd())
	}

	// Re-open, click item 2 via hit-zone.
	m.Open([]Command{
		{ID: "a", Title: "Alpha", Shortcut: "1"},
		{ID: "b", Title: "Beta", Shortcut: "2"},
	})
	zones := layout.NewRegistry()
	_ = m.View(100, 30, zones)
	var bx, by int
	var found bool
	for y := 0; y < 30 && !found; y++ {
		for x := range 100 {
			if id, ok := zones.Hit(x, y); ok && id == "palette.item.1" {
				bx, by, found = x, y, true
				break
			}
		}
	}
	if !found {
		t.Fatal("expected palette.item.1 hit-zone")
	}
	m, cmd = m.Update(tea.MouseClickMsg{X: bx, Y: by, Button: tea.MouseLeft}, zones)
	if m.IsOpen() || cmd == nil {
		t.Fatal("expected click to execute item")
	}
	if exec, ok := cmd().(ExecuteMsg); !ok || exec.ID != "b" {
		t.Fatalf("expected ExecuteMsg{b}, got %#v", cmd())
	}

	// Click outside cancels.
	m.Open([]Command{{ID: "a", Title: "Alpha"}})
	zones.Reset()
	_ = m.View(100, 30, zones)
	m, cmd = m.Update(tea.MouseClickMsg{X: 0, Y: 0, Button: tea.MouseLeft}, zones)
	if m.IsOpen() || cmd == nil {
		t.Fatal("expected outside click to cancel")
	}
	if _, ok := cmd().(CancelledMsg); !ok {
		t.Fatalf("expected CancelledMsg, got %T", cmd())
	}
}
