package directory

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/pixelrazor/lldap-tui/internal/theme"
	"github.com/pixelrazor/lldap-tui/internal/tui/layout"
)

func TestDirectoryMouseClickDoubleClickAndScrollUnderCursor(t *testing.T) {
	reg := theme.NewRegistry()
	m := New("Users", "No users.", theme.BuildStyles(reg.Resolve("auto", true)))
	m.SetItems([]Item{
		{ID: "admin", Label: "admin", Title: "User Details", Fields: []Field{{Key: "A", Value: "1"}, {Key: "B", Value: "2"}, {Key: "C", Value: "3"}}},
		{ID: "alice", Label: "alice", Title: "User Details", Fields: []Field{{Key: "A", Value: "1"}, {Key: "B", Value: "2"}}},
	})

	zones := layout.NewRegistry()
	_ = m.View(100, 20, 2, 0.38, false, zones)

	// Scroll wheel over detail pane scrolls detail without moving list cursor.
	m, _ = m.Update(tea.MouseWheelMsg{X: 70, Y: 5, Button: tea.MouseWheelDown}, zones)
	if m.Cursor() != 0 || m.detailOffset != 1 {
		t.Fatalf("expected detailOffset=1 cursor=0, got detailOffset=%d cursor=%d", m.detailOffset, m.Cursor())
	}

	// Scroll wheel over list pane moves list cursor down.
	m, _ = m.Update(tea.MouseWheelMsg{X: 5, Y: 5, Button: tea.MouseWheelDown}, zones)
	if m.Cursor() != 1 {
		t.Fatalf("expected cursor=1 after wheel down over list, got %d", m.Cursor())
	}

	// Single click selects row 0; immediate second click activates it.
	m, cmd := m.Update(tea.MouseClickMsg{X: 5, Y: 5, Button: tea.MouseLeft}, zones)
	if m.Cursor() != 0 || cmd != nil {
		t.Fatalf("expected single click to select row 0 without activating, cursor=%d cmd=%v", m.Cursor(), cmd)
	}
	m, cmd = m.Update(tea.MouseClickMsg{X: 5, Y: 5, Button: tea.MouseLeft}, zones)
	if cmd == nil {
		t.Fatal("expected double click to emit ActivateMsg")
	}
	act, ok := cmd().(ActivateMsg)
	if !ok || act.Item.ID != "admin" {
		t.Fatalf("unexpected ActivateMsg: %+v", act)
	}
}
