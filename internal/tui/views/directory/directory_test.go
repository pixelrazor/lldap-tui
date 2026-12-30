package directory

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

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

func TestDirectoryTruncatesLongSchemaLabelsWithoutHeightOverflow(t *testing.T) {
	reg := theme.NewRegistry()
	m := New("Schema", "No schema.", theme.BuildStyles(reg.Resolve("auto", true)))
	longVal := strings.Repeat("longvalue ", 25)
	items := make([]Item, 20)
	for i := range items {
		label := "user.department (STRING) [custom]"
		if i%2 == 1 {
			label = "group class: groupOfUniqueNames [custom]"
		}
		items[i] = Item{
			ID:    label,
			Label: label,
			Title: "Schema Details",
			Fields: []Field{
				{Key: "Name", Value: label},
				{Key: "Description", Value: longVal},
			},
		}
	}
	m.SetItems(items)

	zones := layout.NewRegistry()
	out := m.View(100, 16, 2, 0.38, false, zones)
	if got := lipgloss.Height(out); got != 16 {
		t.Fatalf("expected split-pane View height 16, got %d", got)
	}
	if strings.Contains(out, "\n[custom]") {
		t.Fatalf("expected [custom] not to wrap onto its own line, got:\n%s", out)
	}
	lines := strings.Split(out, "\n")
	last := lines[len(lines)-1]
	if !strings.Contains(last, "╰") || !strings.Contains(last, "╯") {
		t.Fatalf("expected split-pane bottom border intact, got last line %q", last)
	}

	outNarrow := m.View(60, 16, 2, 0.38, false, zones)
	if got := lipgloss.Height(outNarrow); got != 16 {
		t.Fatalf("expected narrow View height 16, got %d", got)
	}
	narrowLines := strings.Split(outNarrow, "\n")
	narrowLast := narrowLines[len(narrowLines)-1]
	if !strings.Contains(narrowLast, "╰") || !strings.Contains(narrowLast, "╯") {
		t.Fatalf("expected narrow bottom border intact, got last line %q", narrowLast)
	}
}
