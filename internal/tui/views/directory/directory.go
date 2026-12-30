// Package directory implements the reusable split-pane list + detail view with
// scroll-under-cursor, hover highlights, single-click selection, double-click
// activation, and hit-zone registration.
package directory

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/pixelrazor/lldap-tui/internal/theme"
	"github.com/pixelrazor/lldap-tui/internal/tui/layout"
)

const (
	doubleClickWindow = 400 * time.Millisecond
	detailMinKeyWidth = 14
	detailMaxKeyWidth = 32
	detailMinValWidth = 18
	detailKeyGap      = 2
)

// Field represents a single key-value entry in the detail pane.
type Field struct {
	Key   string
	Value string
}

// Item is a displayable row inside the [Model] list pane.
type Item struct {
	ID     string
	Label  string
	Title  string
	Fields []Field
}

// ActivateMsg is emitted when the user presses Enter or double-clicks an [Item].
type ActivateMsg struct {
	Item Item
}

// ContextMenuMsg is emitted when the user right-clicks a row or pane in [Model].
type ContextMenuMsg struct {
	Item    Item
	HasItem bool
	X       int
	Y       int
}

// Model holds selection, hover, and independent scroll state for a directory tab.
type Model struct {
	title        string
	emptyMsg     string
	items        []Item
	cursor       int
	listOffset   int
	detailOffset int
	hoveredRow   int
	lastClickRow int
	lastClickAt  time.Time
	styles       theme.Styles
}

// New constructs a directory [Model].
func New(title, emptyMsg string, styles theme.Styles) Model {
	return Model{
		title:        title,
		emptyMsg:     emptyMsg,
		hoveredRow:   -1,
		lastClickRow: -1,
		styles:       styles,
	}
}

// SetStyles updates the active [theme.Styles].
func (m *Model) SetStyles(styles theme.Styles) {
	m.styles = styles
}

// SetEmptyMessage updates the message shown when no items are present.
func (m *Model) SetEmptyMessage(msg string) {
	m.emptyMsg = msg
}

// SetItems replaces the displayed [Item] list and clamps cursor and scroll offsets.
func (m *Model) SetItems(items []Item) {
	m.items = items
	if len(items) == 0 {
		m.cursor = 0
		m.listOffset = 0
		m.detailOffset = 0
		return
	}
	if m.cursor >= len(items) {
		m.cursor = len(items) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.listOffset > m.cursor {
		m.listOffset = m.cursor
	}
}

// ResetCursor moves selection and scroll back to the top.
func (m *Model) ResetCursor() {
	m.cursor = 0
	m.listOffset = 0
	m.detailOffset = 0
}

// Cursor returns the selected row index.
func (m Model) Cursor() int {
	return m.cursor
}

// Selected returns the currently selected [Item], if any.
func (m Model) Selected() (Item, bool) {
	if len(m.items) == 0 || m.cursor < 0 || m.cursor >= len(m.items) {
		return Item{}, false
	}
	return m.items[m.cursor], true
}

// Update handles keyboard navigation, row hover, single/double click, and
// scroll-under-cursor wheel events.
func (m Model) Update(msg tea.Msg, zones *layout.Registry) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.MouseMotionMsg:
		m.hoveredRow = -1
		if zones != nil {
			if id, ok := zones.Hit(msg.X, msg.Y); ok && strings.HasPrefix(id, "list.row.") {
				if idx, err := strconv.Atoi(strings.TrimPrefix(id, "list.row.")); err == nil && idx >= 0 && idx < len(m.items) {
					m.hoveredRow = idx
				}
			}
		}
		return m, nil

	case tea.MouseWheelMsg:
		delta := 0
		switch msg.Button {
		case tea.MouseWheelDown:
			delta = 1
		case tea.MouseWheelUp:
			delta = -1
		default:
			return m, nil
		}
		// Scroll whichever pane lies under the cursor without requiring focus first.
		target := "pane.list"
		if zones != nil {
			if id, ok := zones.Hit(msg.X, msg.Y); ok {
				if id == "pane.detail" {
					target = "pane.detail"
				}
			}
		}
		if target == "pane.detail" {
			m.detailOffset = max(m.detailOffset+delta, 0)
			if item, ok := m.Selected(); ok {
				maxOff := max(len(item.Fields)-1, 0)
				if m.detailOffset > maxOff {
					m.detailOffset = maxOff
				}
			}
			return m, nil
		}
		m.moveCursor(delta)
		return m, nil

	case tea.MouseClickMsg:
		if zones == nil {
			return m, nil
		}
		if msg.Button == tea.MouseRight {
			id, ok := zones.Hit(msg.X, msg.Y)
			if !ok {
				return m, nil
			}
			switch {
			case strings.HasPrefix(id, "list.row."):
				idx, err := strconv.Atoi(strings.TrimPrefix(id, "list.row."))
				if err != nil || idx < 0 || idx >= len(m.items) {
					return m, nil
				}
				if m.cursor != idx {
					m.cursor = idx
					m.detailOffset = 0
				}
				item := m.items[idx]
				x, y := msg.X, msg.Y
				return m, func() tea.Msg {
					return ContextMenuMsg{Item: item, HasItem: true, X: x, Y: y}
				}
			case id == "pane.detail":
				x, y := msg.X, msg.Y
				if item, ok := m.Selected(); ok {
					return m, func() tea.Msg {
						return ContextMenuMsg{Item: item, HasItem: true, X: x, Y: y}
					}
				}
				return m, func() tea.Msg {
					return ContextMenuMsg{HasItem: false, X: x, Y: y}
				}
			case id == "pane.list":
				x, y := msg.X, msg.Y
				return m, func() tea.Msg {
					return ContextMenuMsg{HasItem: false, X: x, Y: y}
				}
			}
			return m, nil
		}
		if msg.Button != tea.MouseLeft {
			return m, nil
		}
		if id, ok := zones.Hit(msg.X, msg.Y); ok && strings.HasPrefix(id, "list.row.") {
			idx, err := strconv.Atoi(strings.TrimPrefix(id, "list.row."))
			if err != nil || idx < 0 || idx >= len(m.items) {
				return m, nil
			}
			now := time.Now()
			isDouble := idx == m.lastClickRow && now.Sub(m.lastClickAt) <= doubleClickWindow
			m.lastClickRow = idx
			m.lastClickAt = now
			if m.cursor != idx {
				m.cursor = idx
				m.detailOffset = 0
			}
			if isDouble {
				item := m.items[idx]
				return m, func() tea.Msg { return ActivateMsg{Item: item} }
			}
		}
		return m, nil

	case tea.KeyPressMsg:
		switch msg.String() {
		case "j", "down":
			m.moveCursor(1)
		case "k", "up":
			m.moveCursor(-1)
		case "enter":
			if item, ok := m.Selected(); ok {
				return m, func() tea.Msg { return ActivateMsg{Item: item} }
			}
		}
	}

	return m, nil
}

func (m *Model) moveCursor(delta int) {
	if len(m.items) == 0 {
		return
	}
	next := m.cursor + delta
	if next < 0 {
		next = 0
	}
	if next >= len(m.items) {
		next = len(m.items) - 1
	}
	if next != m.cursor {
		m.cursor = next
		m.detailOffset = 0
	}
}

// View renders the split pane (or single pane on narrow screens) starting at
// terminal row originY and registers hit-zones for mouse interaction.
func (m Model) View(width, height, originY int, splitRatio float64, dividerHovered bool, zones *layout.Registry) string {
	innerRows := max(height-4, 1) // border(2) + title line + blank line
	innerMaxH := max(height-2, 1) // border(2)
	m.ensureVisible(innerRows)

	if width >= 80 {
		if splitRatio < 0.22 {
			splitRatio = 0.22
		}
		if splitRatio > 0.65 {
			splitRatio = 0.65
		}
		listWidth := max(int(float64(width)*splitRatio), 24)
		detailWidth := max(width-listWidth-1, 20)

		if zones != nil {
			zones.Register("pane.list", layout.Rect{X: 0, Y: originY, W: listWidth, H: height})
			zones.Register("pane.detail", layout.Rect{X: listWidth + 1, Y: originY, W: detailWidth, H: height})
			// Give the divider a generous 3-column grab target so dragging feels effortless.
			zones.Register("pane.divider", layout.Rect{X: max(listWidth-1, 0), Y: originY, W: 3, H: height})
		}

		listContent := lipgloss.NewStyle().MaxHeight(innerMaxH).Render(m.renderList(listWidth-4, innerRows, 2, originY+3, zones))
		detailInnerW := max(detailWidth-4, 10)
		detailContent := lipgloss.NewStyle().Width(detailInnerW).MaxHeight(innerMaxH).Render(m.renderDetail(detailInnerW, innerRows))

		listPane := m.styles.PanelFocused.Width(listWidth).Height(height).Render(listContent)
		detailPane := m.styles.Panel.Width(detailWidth).Height(height).Render(detailContent)

		divStyle := m.styles.Divider
		if dividerHovered {
			divStyle = m.styles.DividerHover
		}
		divLines := make([]string, height)
		for i := range divLines {
			divLines[i] = divStyle.Render("│")
		}
		divider := strings.Join(divLines, "\n")

		return lipgloss.JoinHorizontal(lipgloss.Top, listPane, divider, detailPane)
	}

	if zones != nil {
		zones.Register("pane.list", layout.Rect{X: 0, Y: originY, W: width, H: height})
	}
	listContent := lipgloss.NewStyle().MaxHeight(innerMaxH).Render(m.renderList(width-4, innerRows, 2, originY+3, zones))
	return m.styles.PanelFocused.Width(width).Height(height).Render(listContent)
}

func (m *Model) ensureVisible(visibleRows int) {
	if m.cursor < m.listOffset {
		m.listOffset = m.cursor
	}
	if m.cursor >= m.listOffset+visibleRows {
		m.listOffset = m.cursor - visibleRows + 1
	}
	if m.listOffset < 0 {
		m.listOffset = 0
	}
}

func truncateLabel(s string, maxWidth int) string {
	if maxWidth <= 1 || lipgloss.Width(s) <= maxWidth {
		return s
	}
	runes := []rune(s)
	for len(runes) > 0 && lipgloss.Width(string(runes))+1 > maxWidth {
		runes = runes[:len(runes)-1]
	}
	return string(runes) + "…"
}

func (m Model) renderList(innerWidth, visibleRows, rowX, rowStartY int, zones *layout.Registry) string {
	var b strings.Builder
	b.WriteString(m.styles.SectionTitle.Render(m.title))
	b.WriteString("\n\n")

	if len(m.items) == 0 {
		b.WriteString(m.styles.Muted.Render(m.emptyMsg))
		return b.String()
	}

	rowW := max(innerWidth, 10)
	end := min(m.listOffset+visibleRows, len(m.items))
	for i := m.listOffset; i < end; i++ {
		style := m.styles.ListItem
		prefix := "  "
		switch i {
		case m.cursor:
			style = m.styles.ListSelected
			prefix = "▸ "
		case m.hoveredRow:
			style = m.styles.ListHover
		}
		// Account for style horizontal padding (2 cols) and prefix (2 cols).
		text := truncateLabel(m.items[i].Label, rowW-4)
		b.WriteString(style.Width(rowW).Render(prefix + text))
		if i < end-1 {
			b.WriteByte('\n')
		}

		if zones != nil {
			y := rowStartY + (i - m.listOffset)
			zones.Register(fmt.Sprintf("list.row.%d", i), layout.Rect{X: rowX, Y: y, W: rowW, H: 1})
		}
	}
	return b.String()
}

func (m Model) renderDetail(innerWidth, visibleRows int) string {
	item, ok := m.Selected()
	if !ok {
		return m.styles.Muted.Render("Select an item to inspect details.")
	}

	maxInlineKeyW := min(detailMaxKeyWidth, innerWidth-detailMinValWidth)
	keyColW := 0
	if maxInlineKeyW >= detailMinKeyWidth {
		keyColW = detailMinKeyWidth
		// Scan all fields (not just the visible slice) so scrolling never shifts column alignment.
		for _, f := range item.Fields {
			if needed := lipgloss.Width(f.Key) + detailKeyGap; needed <= maxInlineKeyW && needed > keyColW {
				keyColW = needed
			}
		}
	}

	var b strings.Builder
	b.WriteString(m.styles.SectionTitle.Render(item.Title))
	b.WriteString("\n\n")

	start := min(m.detailOffset, len(item.Fields))
	end := min(start+visibleRows, len(item.Fields))
	fields := item.Fields[start:end]
	for idx, f := range fields {
		if keyColW > 0 && lipgloss.Width(f.Key)+detailKeyGap <= keyColW {
			valColW := max(innerWidth-keyColW, 1)
			keyCell := m.styles.DetailKey.Width(keyColW).Render(f.Key)
			valCell := m.styles.DetailValue.Width(valColW).Render(f.Value)
			b.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, keyCell, valCell))
		} else {
			keyLine := m.styles.DetailKey.Width(innerWidth).Render(f.Key)
			valLine := lipgloss.JoinHorizontal(lipgloss.Top, "  ", m.styles.DetailValue.Width(max(innerWidth-2, 1)).Render(f.Value))
			b.WriteString(keyLine)
			b.WriteByte('\n')
			b.WriteString(valLine)
		}
		if idx < len(fields)-1 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}
