package directory

import (
	"regexp"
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

var ansiRE = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)

func stripANSI(s string) string {
	return ansiRE.ReplaceAllString(s, "")
}

// extractDetailInnerLines returns the plain interior text lines of the right-hand detail pane.
func extractDetailInnerLines(out string) []string {
	lines := strings.Split(stripANSI(out), "\n")
	var inner []string
	// Skip top border (line 0) and bottom border (last line).
	for _, line := range lines[1 : len(lines)-1] {
		// Split on the pane divider "│" that separates left and right panes.
		// Left pane has left border, content, right border, then divider, then detail left border.
		parts := strings.Split(line, "│")
		if len(parts) < 5 {
			continue
		}
		// parts[len-2] is the interior of the detail pane (with 1-col padding on each side).
		cell := parts[len(parts)-2]
		if len(cell) >= 2 {
			cell = cell[1 : len(cell)-1]
		}
		inner = append(inner, cell)
	}
	return inner
}

func assertSplitPaneFrame(t *testing.T, out string, wantHeight int) {
	t.Helper()
	if got := lipgloss.Height(out); got != wantHeight {
		t.Fatalf("expected View height %d, got %d\n%s", wantHeight, got, stripANSI(out))
	}
	lines := strings.Split(stripANSI(out), "\n")
	last := lines[len(lines)-1]
	if !strings.Contains(last, "╰") || !strings.Contains(last, "╯") {
		t.Fatalf("expected split-pane bottom border intact, got last line %q", last)
	}
}

func TestDirectoryDetailKeyWrappingAndAlignment(t *testing.T) {
	reg := theme.NewRegistry()
	styles := theme.BuildStyles(reg.Resolve("auto", true))

	t.Run("password_modified_date stays intact inline", func(t *testing.T) {
		for _, width := range []int{80, 100} {
			m := New("Users", "No users.", styles)
			m.SetItems([]Item{{
				ID:    "alice",
				Label: "alice",
				Title: "User Details",
				Fields: []Field{
					{Key: "ID", Value: "alice"},
					{Key: "password_modified_date", Value: "2026-12-30T20:00:00Z"},
				},
			}})

			out := m.View(width, 16, 2, 0.38, false, layout.NewRegistry())
			assertSplitPaneFrame(t, out, 16)

			inner := extractDetailInnerLines(out)
			found := false
			for _, line := range inner {
				if strings.Contains(line, "password_modified_date") && strings.Contains(line, "2026-12-30T20:00:00Z") {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("width=%d: expected password_modified_date and timestamp intact on one line, got:\n%s", width, strings.Join(inner, "\n"))
			}
		}
	})

	t.Run("wrapped value aligns under value column", func(t *testing.T) {
		m := New("Users", "No users.", styles)
		m.SetItems([]Item{{
			ID:    "alice",
			Label: "alice",
			Title: "User Details",
			Fields: []Field{
				{Key: "password_modified_date", Value: "2026-12-30T20:00:00Z"},
				{Key: "Groups", Value: "lldap_admin, engineering, platform, security, operations"},
			},
		}})

		out := m.View(100, 18, 2, 0.38, false, layout.NewRegistry())
		assertSplitPaneFrame(t, out, 18)

		inner := extractDetailInnerLines(out)
		wantCol := len("password_modified_date") + detailKeyGap
		wantIndent := strings.Repeat(" ", wantCol)

		groupIdx := -1
		for i, line := range inner {
			if strings.HasPrefix(line, "Groups") {
				groupIdx = i
				break
			}
		}
		if groupIdx < 0 || groupIdx+1 >= len(inner) {
			t.Fatalf("expected wrapped Groups value line, got:\n%s", strings.Join(inner, "\n"))
		}
		if valIdx := strings.Index(inner[groupIdx], "lldap_admin"); valIdx != wantCol {
			t.Fatalf("expected Groups value at column %d, got %d in %q", wantCol, valIdx, inner[groupIdx])
		}
		contLine := inner[groupIdx+1]
		if !strings.HasPrefix(contLine, wantIndent) || strings.TrimSpace(contLine) == "" {
			t.Fatalf("expected continuation line indented by %d spaces, got %q", wantCol, contLine)
		}
	})

	t.Run("ultra-long custom key stacks without inflating inline column", func(t *testing.T) {
		ultraLongKey := "organization_external_federation_source_id" // 42 chars > detailMaxKeyWidth
		m := New("Users", "No users.", styles)
		m.SetItems([]Item{{
			ID:    "alice",
			Label: "alice",
			Title: "User Details",
			Fields: []Field{
				{Key: "ID", Value: "alice"},
				{Key: ultraLongKey, Value: "okta-prod-01"},
			},
		}})

		out := m.View(100, 18, 2, 0.38, false, layout.NewRegistry())
		assertSplitPaneFrame(t, out, 18)

		inner := extractDetailInnerLines(out)
		idIdx, longIdx := -1, -1
		for i, line := range inner {
			if strings.HasPrefix(line, "ID") {
				idIdx = i
			}
			if strings.Contains(line, ultraLongKey) {
				longIdx = i
			}
		}
		if idIdx < 0 {
			t.Fatalf("expected ID row in detail pane, got:\n%s", strings.Join(inner, "\n"))
		}
		if gotCol := strings.Index(inner[idIdx], "alice"); gotCol != detailMinKeyWidth {
			t.Fatalf("expected ID value at min key column %d (not inflated by ultra-long key), got %d in %q", detailMinKeyWidth, gotCol, inner[idIdx])
		}
		if longIdx < 0 || longIdx+1 >= len(inner) {
			t.Fatalf("expected ultra-long key intact with stacked value line, got:\n%s", strings.Join(inner, "\n"))
		}
		if !strings.HasPrefix(inner[longIdx+1], "  okta-prod-01") {
			t.Fatalf("expected stacked value indented by 2 spaces, got %q", inner[longIdx+1])
		}
	})

	t.Run("narrow detail pane stacks keys cleanly", func(t *testing.T) {
		m := New("Users", "No users.", styles)
		m.SetItems([]Item{{
			ID:    "alice",
			Label: "alice",
			Title: "User Details",
			Fields: []Field{
				{Key: "ID", Value: "alice"},
				{Key: "password_modified_date", Value: "2026-12-30T20:00:00Z"},
			},
		}})

		// width=80, splitRatio=0.65 -> listWidth=52, detailWidth=27, detailInnerW=23 (< 14+18).
		out := m.View(80, 18, 2, 0.65, false, layout.NewRegistry())
		assertSplitPaneFrame(t, out, 18)

		inner := extractDetailInnerLines(out)
		longIdx := -1
		for i, line := range inner {
			if strings.Contains(line, "password_modified_date") {
				longIdx = i
				break
			}
		}
		if longIdx < 0 || longIdx+1 >= len(inner) {
			t.Fatalf("expected password_modified_date intact in narrow stacked mode, got:\n%s", strings.Join(inner, "\n"))
		}
		if !strings.HasPrefix(inner[longIdx+1], "  2026-12-30T20:00:00Z") {
			t.Fatalf("expected timestamp stacked and indented on next line, got %q", inner[longIdx+1])
		}
	})
}

func TestDirectoryRightClickContextMenu(t *testing.T) {
	reg := theme.NewRegistry()
	m := New("Users", "No users.", theme.BuildStyles(reg.Resolve("auto", true)))
	m.SetItems([]Item{
		{ID: "admin", Label: "admin", Title: "User Details", Fields: []Field{{Key: "ID", Value: "admin"}}},
		{ID: "alice", Label: "alice", Title: "User Details", Fields: []Field{{Key: "ID", Value: "alice"}}},
	})

	zones := layout.NewRegistry()
	_ = m.View(100, 20, 2, 0.38, false, zones)

	// Right-clicking unselected row 1 (Y=6: originY=2 + border/title/blank=3 + row=1) selects it and emits ContextMenuMsg.
	m, cmd := m.Update(tea.MouseClickMsg{X: 5, Y: 6, Button: tea.MouseRight}, zones)
	if m.Cursor() != 1 {
		t.Fatalf("expected right-click on row 1 to move cursor to 1, got %d", m.Cursor())
	}
	if cmd == nil {
		t.Fatal("expected ContextMenuMsg cmd on right-click row")
	}
	ctxMsg, ok := cmd().(ContextMenuMsg)
	if !ok || !ctxMsg.HasItem || ctxMsg.Item.ID != "alice" || ctxMsg.X != 5 || ctxMsg.Y != 6 {
		t.Fatalf("unexpected ContextMenuMsg for row 1: %#v", ctxMsg)
	}

	// Right-clicking the detail pane emits ContextMenuMsg for the selected item.
	m, cmd = m.Update(tea.MouseClickMsg{X: 70, Y: 5, Button: tea.MouseRight}, zones)
	if cmd == nil {
		t.Fatal("expected ContextMenuMsg cmd on right-click detail pane")
	}
	ctxMsg, ok = cmd().(ContextMenuMsg)
	if !ok || !ctxMsg.HasItem || ctxMsg.Item.ID != "alice" {
		t.Fatalf("unexpected ContextMenuMsg for detail pane: %#v", ctxMsg)
	}

	// Right-clicking empty space in the list pane emits HasItem=false.
	m, cmd = m.Update(tea.MouseClickMsg{X: 5, Y: 15, Button: tea.MouseRight}, zones)
	if cmd == nil {
		t.Fatal("expected ContextMenuMsg cmd on right-click empty list area")
	}
	ctxMsg, ok = cmd().(ContextMenuMsg)
	if !ok || ctxMsg.HasItem {
		t.Fatalf("expected HasItem=false for empty list right-click, got %#v", ctxMsg)
	}
}
