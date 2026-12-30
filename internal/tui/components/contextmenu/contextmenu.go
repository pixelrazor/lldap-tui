// Package contextmenu implements a floating right-click context menu popover
// with full keyboard and mouse encapsulation, separator skipping, direct
// shortcut triggering, and screen-edge clamping.
package contextmenu

import (
	"fmt"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/pixelrazor/lldap-tui/internal/theme"
	"github.com/pixelrazor/lldap-tui/internal/tui/layout"
)

// Item represents a single entry or horizontal separator inside a context menu.
type Item struct {
	ID          string
	Label       string
	Shortcut    string
	Destructive bool
	Separator   bool
}

// SelectMsg is emitted when the user activates a menu [Item] via click, Enter,
// or its direct shortcut key.
type SelectMsg struct {
	ID string
}

// CancelledMsg is emitted when the menu is dismissed without choosing an item.
type CancelledMsg struct{}

// Model holds state for the floating context menu popover.
type Model struct {
	styles  theme.Styles
	open    bool
	anchorX int
	anchorY int
	items   []Item
	cursor  int
	hovered int
}

// New constructs a closed [Model] styled with styles.
func New(styles theme.Styles) Model {
	return Model{
		styles:  styles,
		hovered: -1,
	}
}

// SetStyles updates the active [theme.Styles].
func (m *Model) SetStyles(styles theme.Styles) {
	m.styles = styles
}

// IsOpen reports whether the context menu is currently visible.
func (m Model) IsOpen() bool {
	return m.open
}

// Open displays the menu anchored at (x, y) with a copy of items.
// If items contains no selectable entries, the menu remains closed.
func (m *Model) Open(x, y int, items []Item) {
	copied := make([]Item, len(items))
	copy(copied, items)
	first := -1
	for i, it := range copied {
		if !it.Separator {
			first = i
			break
		}
	}
	if first < 0 {
		m.Close()
		return
	}
	m.open = true
	m.anchorX = x
	m.anchorY = y
	m.items = copied
	m.cursor = first
	m.hovered = -1
}

// Close hides the context menu without emitting a message.
func (m *Model) Close() {
	m.open = false
	m.items = nil
	m.cursor = 0
	m.hovered = -1
}

// Update processes keyboard and mouse events while the menu is open.
func (m Model) Update(msg tea.Msg, zones *layout.Registry) (Model, tea.Cmd) {
	if !m.open {
		return m, nil
	}

	switch msg := msg.(type) {
	case tea.MouseMotionMsg:
		m.hovered = -1
		if zones != nil {
			if id, ok := zones.Hit(msg.X, msg.Y); ok && strings.HasPrefix(id, "contextmenu.item.") {
				if idx, err := strconv.Atoi(strings.TrimPrefix(id, "contextmenu.item.")); err == nil && m.selectable(idx) {
					m.hovered = idx
					m.cursor = idx
				}
			}
		}
		return m, nil

	case tea.MouseWheelMsg:
		switch msg.Button {
		case tea.MouseWheelDown:
			m.move(1)
		case tea.MouseWheelUp:
			m.move(-1)
		}
		return m, nil

	case tea.MouseClickMsg:
		if zones == nil {
			return m, nil
		}
		id, ok := zones.Hit(msg.X, msg.Y)
		switch msg.Button {
		case tea.MouseLeft:
			if ok && strings.HasPrefix(id, "contextmenu.item.") {
				if idx, err := strconv.Atoi(strings.TrimPrefix(id, "contextmenu.item.")); err == nil && m.selectable(idx) {
					chosen := m.items[idx].ID
					m.Close()
					return m, func() tea.Msg { return SelectMsg{ID: chosen} }
				}
			}
			if ok && id == "modal.contextmenu" {
				// Clicking a border or separator line keeps the menu open.
				return m, nil
			}
			m.Close()
			return m, func() tea.Msg { return CancelledMsg{} }

		case tea.MouseRight:
			if !ok || (id != "modal.contextmenu" && !strings.HasPrefix(id, "contextmenu.")) {
				m.Close()
				return m, func() tea.Msg { return CancelledMsg{} }
			}
		}
		return m, nil

	case tea.KeyPressMsg:
		s := msg.String()
		switch s {
		case "esc":
			m.Close()
			return m, func() tea.Msg { return CancelledMsg{} }
		case "j", "down":
			m.move(1)
			return m, nil
		case "k", "up":
			m.move(-1)
			return m, nil
		case "enter":
			if m.selectable(m.cursor) {
				chosen := m.items[m.cursor].ID
				m.Close()
				return m, func() tea.Msg { return SelectMsg{ID: chosen} }
			}
			return m, nil
		}
		for _, it := range m.items {
			if !it.Separator && it.Shortcut != "" && s == it.Shortcut {
				chosen := it.ID
				m.Close()
				return m, func() tea.Msg { return SelectMsg{ID: chosen} }
			}
		}
	}

	return m, nil
}

func (m Model) selectable(idx int) bool {
	return idx >= 0 && idx < len(m.items) && !m.items[idx].Separator
}

func (m *Model) move(delta int) {
	if len(m.items) == 0 {
		return
	}
	for step := 1; step <= len(m.items); step++ {
		next := (m.cursor + delta*step + len(m.items)*step) % len(m.items)
		if m.selectable(next) {
			m.cursor = next
			return
		}
	}
}

// View renders the popover box clamped inside width x height, registers its
// hit-zones (container before items), and returns the box with top-left coords.
func (m Model) View(width, height int, zones *layout.Registry) (box string, ox, oy int, ok bool) {
	if !m.open || len(m.items) == 0 {
		return "", 0, 0, false
	}

	maxLabelW := 0
	maxShortcutW := 0
	for _, it := range m.items {
		if it.Separator {
			continue
		}
		if lw := lipgloss.Width(it.Label); lw > maxLabelW {
			maxLabelW = lw
		}
		if sw := lipgloss.Width(it.Shortcut); sw > maxShortcutW {
			maxShortcutW = sw
		}
	}
	innerW := max(maxLabelW+3+maxShortcutW, 20)
	rowW := innerW + 2 // Padding(0, 1) on item styles.

	lines := make([]string, len(m.items))
	for i, it := range m.items {
		if it.Separator {
			lines[i] = m.styles.ContextMenuSep.Render(strings.Repeat("─", rowW))
			continue
		}
		gap := max(innerW-lipgloss.Width(it.Label)-lipgloss.Width(it.Shortcut), 1)
		if i == m.cursor {
			text := it.Label + strings.Repeat(" ", gap) + it.Shortcut
			if it.Destructive {
				lines[i] = m.styles.ContextMenuDangerSelected.Width(rowW).Render(text)
			} else {
				lines[i] = m.styles.ListSelected.Width(rowW).Render(text)
			}
			continue
		}
		lblStyle := m.styles.ContextMenuText
		if it.Destructive {
			lblStyle = m.styles.ContextMenuDanger
		}
		inner := lblStyle.Render(it.Label+strings.Repeat(" ", gap)) + m.styles.ContextMenuKey.Render(it.Shortcut)
		lines[i] = m.styles.ModalListItem.Width(rowW).Render(inner)
	}

	box = m.styles.ContextMenu.Render(strings.Join(lines, "\n"))
	bw, bh := lipgloss.Size(box)
	ox = min(max(m.anchorX, 0), max(width-bw, 0))
	oy = min(max(m.anchorY, 0), max(height-bh, 0))

	if zones != nil {
		// Register container before child items for reverse z-order hit-testing.
		zones.Register("modal.contextmenu", layout.Rect{X: ox, Y: oy, W: bw, H: bh})
		for i, it := range m.items {
			if it.Separator {
				continue
			}
			// Outer border (1) + horizontal padding (1) = +2 X; border (1) = +1 Y.
			zones.Register(fmt.Sprintf("contextmenu.item.%d", i), layout.Rect{
				X: ox + 2,
				Y: oy + 1 + i,
				W: rowW,
				H: 1,
			})
		}
	}

	return box, ox, oy, true
}
