package contextmenu

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/pixelrazor/lldap-tui/internal/theme"
	"github.com/pixelrazor/lldap-tui/internal/tui/layout"
)

func sampleItems() []Item {
	return []Item{
		{ID: "user.edit", Label: "Edit User", Shortcut: "e"},
		{ID: "user.attrs", Label: "Attributes & Avatar", Shortcut: "a"},
		{Separator: true},
		{ID: "user.delete", Label: "Delete User", Shortcut: "d", Destructive: true},
	}
}

func testStyles() theme.Styles {
	reg := theme.NewRegistry()
	return theme.BuildStyles(reg.Resolve("auto", true))
}

func TestContextMenuKeyboardNavigationAndShortcuts(t *testing.T) {
	m := New(testStyles())
	m.Open(5, 5, sampleItems())
	if !m.IsOpen() || m.cursor != 0 {
		t.Fatalf("expected open at cursor 0, open=%v cursor=%d", m.IsOpen(), m.cursor)
	}

	// Move down past item 1: must skip separator (index 2) and land on index 3.
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyDown}, nil)
	if m.cursor != 1 {
		t.Fatalf("expected cursor 1, got %d", m.cursor)
	}
	m, _ = m.Update(tea.KeyPressMsg{Text: "j"}, nil)
	if m.cursor != 3 {
		t.Fatalf("expected cursor to skip separator and land on 3, got %d", m.cursor)
	}
	// Wrap around to 0.
	m, _ = m.Update(tea.KeyPressMsg{Text: "j"}, nil)
	if m.cursor != 0 {
		t.Fatalf("expected cursor wrap to 0, got %d", m.cursor)
	}
	// Wrap backward to 3.
	m, _ = m.Update(tea.KeyPressMsg{Text: "k"}, nil)
	if m.cursor != 3 {
		t.Fatalf("expected cursor wrap backward to 3, got %d", m.cursor)
	}

	// Enter emits SelectMsg and closes.
	m, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter}, nil)
	if m.IsOpen() || cmd == nil {
		t.Fatalf("expected menu closed with SelectMsg cmd, open=%v cmd=%v", m.IsOpen(), cmd)
	}
	sel, ok := cmd().(SelectMsg)
	if !ok || sel.ID != "user.delete" {
		t.Fatalf("expected SelectMsg user.delete, got %#v", cmd())
	}

	// Direct shortcut triggers immediately.
	m.Open(5, 5, sampleItems())
	m, cmd = m.Update(tea.KeyPressMsg{Text: "a"}, nil)
	if m.IsOpen() || cmd == nil {
		t.Fatal("expected shortcut to select and close")
	}
	if sel, ok := cmd().(SelectMsg); !ok || sel.ID != "user.attrs" {
		t.Fatalf("expected SelectMsg user.attrs, got %#v", cmd())
	}

	// Esc dismisses with CancelledMsg.
	m.Open(5, 5, sampleItems())
	m, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEscape}, nil)
	if m.IsOpen() || cmd == nil {
		t.Fatal("expected esc to close with CancelledMsg")
	}
	if _, ok := cmd().(CancelledMsg); !ok {
		t.Fatalf("expected CancelledMsg, got %T", cmd())
	}
}

func TestContextMenuMouseAndScreenClamping(t *testing.T) {
	m := New(testStyles())
	m.Open(95, 28, sampleItems())

	zones := layout.NewRegistry()
	box, ox, oy, ok := m.View(100, 30, zones)
	if !ok {
		t.Fatal("expected View to return ok=true")
	}
	bw, bh := lipgloss.Size(box)
	if ox+bw > 100 || oy+bh > 30 || ox < 0 || oy < 0 {
		t.Fatalf("expected popover clamped within 100x30, got ox=%d oy=%d bw=%d bh=%d", ox, oy, bw, bh)
	}

	// Hover item 1 moves cursor and hovered.
	m, _ = m.Update(tea.MouseMotionMsg{X: ox + 3, Y: oy + 2}, zones)
	if m.hovered != 1 || m.cursor != 1 {
		t.Fatalf("expected hovered=1 cursor=1, got hovered=%d cursor=%d", m.hovered, m.cursor)
	}

	// Clicking the separator line (row offset 3) keeps the menu open.
	m, cmd := m.Update(tea.MouseClickMsg{X: ox + 3, Y: oy + 3, Button: tea.MouseLeft}, zones)
	if !m.IsOpen() || cmd != nil {
		t.Fatalf("expected separator click to keep menu open, open=%v cmd=%v", m.IsOpen(), cmd)
	}

	// Clicking item 1 selects user.attrs and closes.
	m, cmd = m.Update(tea.MouseClickMsg{X: ox + 3, Y: oy + 2, Button: tea.MouseLeft}, zones)
	if m.IsOpen() || cmd == nil {
		t.Fatal("expected item click to select and close")
	}
	if sel, ok := cmd().(SelectMsg); !ok || sel.ID != "user.attrs" {
		t.Fatalf("expected SelectMsg user.attrs, got %#v", cmd())
	}

	// Click outside dismisses with CancelledMsg.
	m.Open(10, 10, sampleItems())
	zones.Reset()
	_, _, _, _ = m.View(100, 30, zones)
	m, cmd = m.Update(tea.MouseClickMsg{X: 0, Y: 0, Button: tea.MouseLeft}, zones)
	if m.IsOpen() || cmd == nil {
		t.Fatal("expected click outside to dismiss menu")
	}
	if _, ok := cmd().(CancelledMsg); !ok {
		t.Fatalf("expected CancelledMsg, got %T", cmd())
	}

	// Right-click outside also dismisses with CancelledMsg.
	m.Open(10, 10, sampleItems())
	zones.Reset()
	_, _, _, _ = m.View(100, 30, zones)
	m, cmd = m.Update(tea.MouseClickMsg{X: 0, Y: 0, Button: tea.MouseRight}, zones)
	if m.IsOpen() || cmd == nil {
		t.Fatal("expected right-click outside to dismiss menu")
	}
	if _, ok := cmd().(CancelledMsg); !ok {
		t.Fatalf("expected CancelledMsg, got %T", cmd())
	}
}

func TestContextMenuEmptyOrSeparatorsOnlyStaysClosed(t *testing.T) {
	m := New(testStyles())
	m.Open(10, 10, []Item{{Separator: true}})
	if m.IsOpen() {
		t.Fatal("expected menu with no selectable items to stay closed")
	}
}
