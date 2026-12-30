// Package themepicker provides a live-preview modal overlay for selecting themes
// with keyboard navigation, mouse hover preview, click selection, and wheel scrolling.
package themepicker

import (
	"fmt"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/pixelrazor/lldap-tui/internal/theme"
	"github.com/pixelrazor/lldap-tui/internal/tui/layout"
)

// PreviewMsg requests a temporary preview of Theme while browsing.
type PreviewMsg struct {
	Theme theme.Theme
}

// SelectedMsg commits the user's chosen Theme.
type SelectedMsg struct {
	Theme theme.Theme
}

// CancelledMsg asks the caller to restore the previously active Theme.
type CancelledMsg struct{}

// Model holds state for the theme picker modal.
type Model struct {
	registry *theme.Registry
	styles   theme.Styles
	open     bool
	index    int
	hovered  int
}

// New constructs a closed [Model] backed by registry.
func New(registry *theme.Registry, styles theme.Styles) Model {
	return Model{
		registry: registry,
		styles:   styles,
		hovered:  -1,
	}
}

// SetStyles updates the active [theme.Styles].
func (m *Model) SetStyles(styles theme.Styles) {
	m.styles = styles
}

// IsOpen reports whether the theme picker is currently displayed.
func (m Model) IsOpen() bool {
	return m.open
}

// Open shows the modal positioned at currentName.
func (m *Model) Open(currentName string) {
	m.open = true
	m.hovered = -1
	m.index = 0
	for i, th := range m.registry.List() {
		if th.Name == currentName {
			m.index = i
			break
		}
	}
}

// Close hides the modal without emitting a message.
func (m *Model) Close() {
	m.open = false
	m.hovered = -1
}

// Update processes keyboard and mouse events while the modal is open.
func (m Model) Update(msg tea.Msg, zones *layout.Registry) (Model, tea.Cmd) {
	if !m.open {
		return m, nil
	}
	themes := m.registry.List()
	if len(themes) == 0 {
		m.open = false
		return m, nil
	}

	switch msg := msg.(type) {
	case tea.MouseMotionMsg:
		if zones == nil {
			return m, nil
		}
		if id, ok := zones.Hit(msg.X, msg.Y); ok && strings.HasPrefix(id, "themepicker.item.") {
			if idx, err := strconv.Atoi(strings.TrimPrefix(id, "themepicker.item.")); err == nil && idx >= 0 && idx < len(themes) && idx != m.index {
				m.hovered = idx
				m.index = idx
				chosen := themes[idx]
				return m, func() tea.Msg { return PreviewMsg{Theme: chosen} }
			}
		}
		return m, nil

	case tea.MouseWheelMsg:
		if msg.Button == tea.MouseWheelDown {
			return m.move(1, themes)
		}
		if msg.Button == tea.MouseWheelUp {
			return m.move(-1, themes)
		}
		return m, nil

	case tea.MouseClickMsg:
		if msg.Button != tea.MouseLeft || zones == nil {
			return m, nil
		}
		id, ok := zones.Hit(msg.X, msg.Y)
		if ok && strings.HasPrefix(id, "themepicker.item.") {
			if idx, err := strconv.Atoi(strings.TrimPrefix(id, "themepicker.item.")); err == nil && idx >= 0 && idx < len(themes) {
				m.open = false
				chosen := themes[idx]
				return m, func() tea.Msg { return SelectedMsg{Theme: chosen} }
			}
		}
		if !ok || (id != "modal.themepicker" && !strings.HasPrefix(id, "themepicker.")) {
			m.open = false
			return m, func() tea.Msg { return CancelledMsg{} }
		}
		return m, nil

	case tea.KeyPressMsg:
		switch msg.String() {
		case "esc", "T":
			m.open = false
			return m, func() tea.Msg { return CancelledMsg{} }
		case "j", "down":
			return m.move(1, themes)
		case "k", "up":
			return m.move(-1, themes)
		case "enter":
			m.open = false
			chosen := themes[m.index]
			return m, func() tea.Msg { return SelectedMsg{Theme: chosen} }
		}
	}

	return m, nil
}

func (m Model) move(delta int, themes []theme.Theme) (Model, tea.Cmd) {
	m.index = (m.index + delta + len(themes)) % len(themes)
	chosen := themes[m.index]
	return m, func() tea.Msg { return PreviewMsg{Theme: chosen} }
}

// View renders the theme picker centered within width x height and registers hit-zones.
func (m Model) View(width, height int, zones *layout.Registry) string {
	if !m.open {
		return ""
	}
	themes := m.registry.List()
	hint := "↑/↓ or hover preview • click/enter apply • esc cancel"
	rowW := max(lipgloss.Width(hint), 36)
	var b strings.Builder
	b.WriteString(m.styles.ModalTitle.Render("Select Theme"))
	b.WriteByte('\n')
	for i, th := range themes {
		label := fmt.Sprintf("%s  (%s)", th.DisplayName, th.Appearance)
		if i == m.index {
			b.WriteString(m.styles.ListSelected.Width(rowW).Render("▸ " + label))
		} else {
			b.WriteString(m.styles.ModalListItem.Width(rowW).Render("  " + label))
		}
		b.WriteByte('\n')
	}
	b.WriteByte('\n')
	b.WriteString(m.styles.Muted.Render(hint))

	box := m.styles.Modal.Render(b.String())
	bw, bh := lipgloss.Size(box)
	ox := max((width-bw)/2, 0)
	oy := max((height-bh)/2, 0)

	if zones != nil {
		zones.Register("modal.themepicker", layout.Rect{X: ox, Y: oy, W: bw, H: bh})
		// border (1) + top padding (1) + title line (1) + margin bottom (1) = 4
		itemStartY := oy + 4
		itemX := ox + 1 + 2
		for i := range themes {
			zones.Register(fmt.Sprintf("themepicker.item.%d", i), layout.Rect{
				X: itemX,
				Y: itemStartY + i,
				W: rowW,
				H: 1,
			})
		}
	}

	return box
}
