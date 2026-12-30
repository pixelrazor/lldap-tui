// Package multiselect provides a reusable scrollable multi-select checklist
// modal with keyboard navigation, mouse toggle/scroll, and click-outside dismiss.
package multiselect

import (
	"fmt"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/pixelrazor/lldap-tui/internal/theme"
	"github.com/pixelrazor/lldap-tui/internal/tui/layout"
)

const (
	maxVisibleRows = 10
	rowWidth       = 42

	focusList = iota
	focusCancel
	focusApply
)

// Option describes a single toggleable entry inside a [Model].
type Option struct {
	ID       string
	Label    string
	Detail   string
	Selected bool
}

// SubmitMsg reports the user's confirmed selection along with the Added and
// Removed diff relative to the initial state passed to [Model.Open].
type SubmitMsg struct {
	ID       string
	Added    []string
	Removed  []string
	Selected []string
}

// CancelledMsg is emitted when the user cancels or clicks outside the modal.
type CancelledMsg struct {
	ID string
}

// Model holds state for a scrollable checkbox checklist modal.
type Model struct {
	open     bool
	id       string
	title    string
	subtitle string
	options  []Option
	initial  map[string]bool
	cursor   int
	offset   int
	focus    int
	hovered  string
	styles   theme.Styles
}

// New constructs a closed [Model] styled with styles.
func New(styles theme.Styles) Model {
	return Model{styles: styles}
}

// SetStyles updates the active [theme.Styles].
func (m *Model) SetStyles(styles theme.Styles) {
	m.styles = styles
}

// IsOpen reports whether the modal is currently displayed.
func (m Model) IsOpen() bool {
	return m.open
}

// Open displays the checklist modal populated with a copy of options.
func (m *Model) Open(id, title, subtitle string, options []Option) {
	m.open = true
	m.id = id
	m.title = title
	m.subtitle = subtitle
	m.options = make([]Option, len(options))
	m.initial = make(map[string]bool, len(options))
	for i, opt := range options {
		m.options[i] = opt
		m.initial[opt.ID] = opt.Selected
	}
	m.cursor = 0
	m.offset = 0
	m.focus = focusList
	m.hovered = ""
}

// Close hides the modal without emitting a message.
func (m *Model) Close() {
	m.open = false
	m.hovered = ""
}

func (m *Model) ensureVisible() {
	if len(m.options) == 0 {
		m.cursor = 0
		m.offset = 0
		return
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor >= len(m.options) {
		m.cursor = len(m.options) - 1
	}
	if m.offset < 0 {
		m.offset = 0
	}
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+maxVisibleRows {
		m.offset = m.cursor - maxVisibleRows + 1
	}
}

func (m *Model) moveCursor(delta int) {
	if len(m.options) == 0 {
		return
	}
	m.cursor += delta
	m.ensureVisible()
}

// Update handles keyboard, wheel, hover, and click events while open.
func (m Model) Update(msg tea.Msg, zones *layout.Registry) (Model, tea.Cmd) {
	if !m.open {
		return m, nil
	}

	switch msg := msg.(type) {
	case tea.MouseMotionMsg:
		if zones != nil {
			if id, ok := zones.Hit(msg.X, msg.Y); ok {
				m.hovered = id
			} else {
				m.hovered = ""
			}
		}
		return m, nil

	case tea.MouseWheelMsg:
		switch msg.Button {
		case tea.MouseWheelDown:
			m.moveCursor(1)
		case tea.MouseWheelUp:
			m.moveCursor(-1)
		}
		if zones != nil {
			if id, ok := zones.Hit(msg.X, msg.Y); ok {
				m.hovered = id
			} else {
				m.hovered = ""
			}
		}
		return m, nil

	case tea.MouseClickMsg:
		if msg.Button != tea.MouseLeft || zones == nil {
			return m, nil
		}
		id, ok := zones.Hit(msg.X, msg.Y)
		switch {
		case ok && strings.HasPrefix(id, "multiselect.item."):
			idxStr := strings.TrimPrefix(id, "multiselect.item.")
			if idx, err := strconv.Atoi(idxStr); err == nil && idx >= 0 && idx < len(m.options) {
				m.focus = focusList
				m.cursor = idx
				m.options[idx].Selected = !m.options[idx].Selected
			}
			return m, nil
		case ok && id == "multiselect.cancel":
			return m.cancel()
		case ok && id == "multiselect.apply":
			return m.apply()
		case !ok || (id != "modal.multiselect" && !strings.HasPrefix(id, "multiselect.")):
			return m.cancel()
		}
		return m, nil

	case tea.KeyPressMsg:
		switch msg.String() {
		case "esc":
			return m.cancel()
		case "tab":
			m.focus = (m.focus + 1) % 3
			return m, nil
		case "shift+tab":
			m.focus = (m.focus + 2) % 3
			return m, nil
		case "left", "h", "right", "l":
			switch m.focus {
			case focusCancel:
				m.focus = focusApply
			case focusApply:
				m.focus = focusCancel
			}
			return m, nil
		case "j", "down":
			switch m.focus {
			case focusList:
				if len(m.options) == 0 || m.cursor >= len(m.options)-1 {
					m.focus = focusCancel
				} else {
					m.moveCursor(1)
				}
			case focusCancel:
				m.focus = focusApply
			}
			return m, nil
		case "k", "up":
			switch m.focus {
			case focusList:
				m.moveCursor(-1)
			case focusCancel, focusApply:
				if len(m.options) > 0 {
					m.focus = focusList
				}
			}
			return m, nil
		case " ", "space":
			switch m.focus {
			case focusList:
				if m.cursor >= 0 && m.cursor < len(m.options) {
					m.options[m.cursor].Selected = !m.options[m.cursor].Selected
				}
			case focusCancel:
				return m.cancel()
			case focusApply:
				return m.apply()
			}
			return m, nil
		case "enter":
			if m.focus == focusCancel {
				return m.cancel()
			}
			return m.apply()
		}
	}

	return m, nil
}

func (m Model) cancel() (Model, tea.Cmd) {
	id := m.id
	m.Close()
	return m, func() tea.Msg { return CancelledMsg{ID: id} }
}

func (m Model) apply() (Model, tea.Cmd) {
	var added, removed, selected []string
	for _, opt := range m.options {
		was := m.initial[opt.ID]
		if opt.Selected {
			selected = append(selected, opt.ID)
			if !was {
				added = append(added, opt.ID)
			}
		} else if was {
			removed = append(removed, opt.ID)
		}
	}
	id := m.id
	m.Close()
	return m, func() tea.Msg {
		return SubmitMsg{
			ID:       id,
			Added:    added,
			Removed:  removed,
			Selected: selected,
		}
	}
}

func (m Model) diffCounts() (added, removed int) {
	for _, opt := range m.options {
		was := m.initial[opt.ID]
		if opt.Selected && !was {
			added++
		} else if !opt.Selected && was {
			removed++
		}
	}
	return added, removed
}

func truncateRow(s string, maxWidth int) string {
	if maxWidth <= 1 || lipgloss.Width(s) <= maxWidth {
		return s
	}
	runes := []rune(s)
	for len(runes) > 0 && lipgloss.Width(string(runes))+1 > maxWidth {
		runes = runes[:len(runes)-1]
	}
	return string(runes) + "…"
}

// View renders the checklist modal centered over width x height and registers
// hit-zones with "modal.multiselect" registered before child rows and buttons.
func (m Model) View(width, height int, zones *layout.Registry) string {
	if !m.open {
		return ""
	}
	m.ensureVisible()

	titleLine := m.styles.ModalTitle.Render(m.title)
	lines := []string{titleLine}
	// Modal border (1) + top padding (1) + rendered title block height.
	relY := 2 + lipgloss.Height(titleLine)

	if m.subtitle != "" {
		subLine := m.styles.Muted.Render(m.subtitle)
		lines = append(lines, subLine)
		relY += lipgloss.Height(subLine)
		lines = append(lines, "")
		relY++
	}

	type pendingZone struct {
		id string
		y  int
	}
	var itemZones []pendingZone

	if len(m.options) == 0 {
		emptyLine := m.styles.Muted.Render("No options available.")
		lines = append(lines, emptyLine)
		relY += lipgloss.Height(emptyLine)
	} else {
		end := min(m.offset+maxVisibleRows, len(m.options))
		for i := m.offset; i < end; i++ {
			opt := m.options[i]
			check := "[ ]"
			if opt.Selected {
				check = "[x]"
			}
			label := fmt.Sprintf("%s %s", check, opt.Label)
			if opt.Detail != "" {
				label += "  " + opt.Detail
			}
			label = truncateRow(label, rowWidth-2)
			zoneID := fmt.Sprintf("multiselect.item.%d", i)
			style := m.styles.ModalListItem
			switch {
			case m.focus == focusList && i == m.cursor:
				style = m.styles.ListSelected
			case m.hovered == zoneID:
				style = m.styles.ListHover
			}
			rendered := style.Width(rowWidth).Render(label)
			lines = append(lines, rendered)
			itemZones = append(itemZones, pendingZone{id: zoneID, y: relY})
			relY += lipgloss.Height(rendered)
		}
		if len(m.options) > maxVisibleRows {
			hint := m.styles.Muted.Render(fmt.Sprintf("Showing %d–%d of %d (wheel/↑/↓ to scroll)", m.offset+1, end, len(m.options)))
			lines = append(lines, hint)
			relY += lipgloss.Height(hint)
		}
	}

	if added, removed := m.diffCounts(); added > 0 || removed > 0 {
		diffLine := m.styles.SectionTitle.Render(fmt.Sprintf("Pending: +%d / -%d", added, removed))
		lines = append(lines, diffLine)
		relY += lipgloss.Height(diffLine)
	}

	lines = append(lines, "")
	relY++

	cancelStyle := m.styles.Button
	applyStyle := m.styles.Button
	if m.focus == focusCancel {
		cancelStyle = m.styles.ButtonActive
	} else if m.hovered == "multiselect.cancel" {
		cancelStyle = m.styles.ButtonHover
	}
	if m.focus == focusApply {
		applyStyle = m.styles.ButtonActive
	} else if m.hovered == "multiselect.apply" {
		applyStyle = m.styles.ButtonHover
	}

	cancelBtn := cancelStyle.Render("Cancel")
	applyBtn := applyStyle.Render("Apply")
	lines = append(lines, lipgloss.JoinHorizontal(lipgloss.Center, cancelBtn, "  ", applyBtn))
	btnRelY := relY

	box := m.styles.Modal.Render(strings.Join(lines, "\n"))
	bw, bh := lipgloss.Size(box)
	ox := max((width-bw)/2, 0)
	oy := max((height-bh)/2, 0)

	if zones != nil {
		// Register container first so reverse z-order hits items and buttons first.
		zones.Register("modal.multiselect", layout.Rect{X: ox, Y: oy, W: bw, H: bh})
		contentX := ox + 1 + 2 // border (1) + left padding (2)
		for _, iz := range itemZones {
			zones.Register(iz.id, layout.Rect{X: contentX, Y: oy + iz.y, W: rowWidth, H: 1})
		}
		cw := lipgloss.Width(cancelBtn)
		aw := lipgloss.Width(applyBtn)
		zones.Register("multiselect.cancel", layout.Rect{X: contentX, Y: oy + btnRelY, W: cw, H: 1})
		zones.Register("multiselect.apply", layout.Rect{X: contentX + cw + 2, Y: oy + btnRelY, W: aw, H: 1})
	}

	return box
}
