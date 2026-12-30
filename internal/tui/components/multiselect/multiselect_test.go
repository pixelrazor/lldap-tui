package multiselect

import (
	"fmt"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/pixelrazor/lldap-tui/internal/theme"
	"github.com/pixelrazor/lldap-tui/internal/tui/layout"
)

func TestMultiSelectKeyboardDiff(t *testing.T) {
	reg := theme.NewRegistry()
	m := New(theme.BuildStyles(reg.Resolve("auto", true)))
	m.Open("members.user:alice", "Manage Groups", "User: alice", []Option{
		{ID: "1", Label: "lldap_admin", Selected: true},
		{ID: "2", Label: "developers", Selected: false},
		{ID: "3", Label: "ops", Selected: true},
	})

	// Uncheck item 0, move to item 1 and check it, then apply.
	m, _ = m.Update(tea.KeyPressMsg{Code: ' ', Text: " "}, nil)
	m, _ = m.Update(tea.KeyPressMsg{Code: 'j', Text: "j"}, nil)
	m, _ = m.Update(tea.KeyPressMsg{Code: ' ', Text: " "}, nil)
	m, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter}, nil)

	if m.IsOpen() || cmd == nil {
		t.Fatal("expected Enter to close modal and emit SubmitMsg")
	}
	raw := cmd()
	res, ok := raw.(SubmitMsg)
	if !ok {
		t.Fatalf("expected SubmitMsg, got %T", raw)
	}
	if !slices.Equal(res.Added, []string{"2"}) || !slices.Equal(res.Removed, []string{"1"}) || !slices.Equal(res.Selected, []string{"2", "3"}) {
		t.Fatalf("unexpected diff: %+v", res)
	}
}

func TestMultiSelectMouseScrollToggleAndDismiss(t *testing.T) {
	reg := theme.NewRegistry()
	m := New(theme.BuildStyles(reg.Resolve("auto", true)))
	opts := make([]Option, 12)
	for i := range opts {
		opts[i] = Option{ID: fmt.Sprintf("%d", i), Label: fmt.Sprintf("item-%d", i)}
	}
	m.Open("test", "Pick Items", "Select any", opts)

	zones := layout.NewRegistry()
	_ = m.View(100, 30, zones)

	// Wheel down moves cursor.
	m, _ = m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelDown}, zones)
	if m.cursor != 1 {
		t.Fatalf("expected cursor 1 after wheel down, got %d", m.cursor)
	}

	// Click item 0 to toggle it on.
	var ix, iy int
	var found bool
	for y := 0; y < 30 && !found; y++ {
		for x := range 100 {
			if id, ok := zones.Hit(x, y); ok && id == "multiselect.item.0" {
				ix, iy, found = x, y, true
				break
			}
		}
	}
	if !found {
		t.Fatal("expected multiselect.item.0 hit-zone")
	}
	m, _ = m.Update(tea.MouseClickMsg{X: ix, Y: iy, Button: tea.MouseLeft}, zones)
	if !m.options[0].Selected {
		t.Fatal("expected clicking item 0 to toggle selection")
	}

	// Click outside cancels.
	got, cmd := m.Update(tea.MouseClickMsg{X: 0, Y: 0, Button: tea.MouseLeft}, zones)
	if got.IsOpen() || cmd == nil {
		t.Fatal("expected click outside to cancel modal")
	}
	raw := cmd()
	if _, ok := raw.(CancelledMsg); !ok {
		t.Fatalf("expected CancelledMsg, got %T", raw)
	}
}

func TestMultiSelectArrowKeyButtonNavigation(t *testing.T) {
	reg := theme.NewRegistry()
	m := New(theme.BuildStyles(reg.Resolve("auto", true)))
	m.Open("test", "Groups", "User: alice", []Option{
		{ID: "1", Label: "admins"},
		{ID: "2", Label: "devs"},
	})

	// Down advances through list items, then onto Cancel.
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyDown}, nil)
	if m.focus != focusList || m.cursor != 1 {
		t.Fatalf("expected focusList cursor=1, got focus=%d cursor=%d", m.focus, m.cursor)
	}
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyDown}, nil)
	if m.focus != focusCancel {
		t.Fatalf("expected down past last item to focus Cancel, got %d", m.focus)
	}

	// Right/left switch between Cancel and Apply; down from Cancel moves to Apply.
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyRight}, nil)
	if m.focus != focusApply {
		t.Fatalf("expected right from Cancel to focus Apply, got %d", m.focus)
	}
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyLeft}, nil)
	if m.focus != focusCancel {
		t.Fatalf("expected left from Apply to focus Cancel, got %d", m.focus)
	}
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyDown}, nil)
	if m.focus != focusApply {
		t.Fatalf("expected down from Cancel to focus Apply, got %d", m.focus)
	}

	// Up from Apply returns to the list.
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyUp}, nil)
	if m.focus != focusList {
		t.Fatalf("expected up from Apply to return to focusList, got %d", m.focus)
	}

	// Empty list moves straight to Cancel on down.
	m.Open("empty", "Empty", "", nil)
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyDown}, nil)
	if m.focus != focusCancel {
		t.Fatalf("expected down on empty list to focus Cancel, got %d", m.focus)
	}
}
