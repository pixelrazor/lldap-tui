// Package logdrawer provides a toggleable, scrollable in-app debug log drawer
// backed by a [logging.RingBuffer].
package logdrawer

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/pixelrazor/lldap-tui/internal/logging"
	"github.com/pixelrazor/lldap-tui/internal/theme"
	"github.com/pixelrazor/lldap-tui/internal/tui/layout"
)

// Model holds state for the debug log drawer panel.
type Model struct {
	buf        *logging.RingBuffer
	styles     theme.Styles
	open       bool
	scrollBack int // lines scrolled up from bottom (0 = follow newest)
}

// New constructs a closed [Model] reading from buf.
func New(buf *logging.RingBuffer, styles theme.Styles) Model {
	return Model{
		buf:    buf,
		styles: styles,
	}
}

// SetStyles updates the active [theme.Styles].
func (m *Model) SetStyles(styles theme.Styles) {
	m.styles = styles
}

// SetBuffer updates the underlying [logging.RingBuffer].
func (m *Model) SetBuffer(buf *logging.RingBuffer) {
	m.buf = buf
}

// IsOpen reports whether the drawer is visible.
func (m Model) IsOpen() bool {
	return m.open
}

// Toggle flips the drawer open/closed and resets scroll to follow newest lines.
func (m *Model) Toggle() {
	m.open = !m.open
	if m.open {
		m.scrollBack = 0
	}
}

// Close hides the drawer.
func (m *Model) Close() {
	m.open = false
	m.scrollBack = 0
}

// Clear empties the attached [logging.RingBuffer].
func (m *Model) Clear() {
	if m.buf != nil {
		m.buf.Clear()
	}
	m.scrollBack = 0
}

// Update handles wheel scrolling when the cursor hovers over "drawer.logs".
func (m Model) Update(msg tea.Msg, _ *layout.Registry) (Model, tea.Cmd) {
	if !m.open || m.buf == nil {
		return m, nil
	}
	switch msg := msg.(type) {
	case tea.MouseWheelMsg:
		switch msg.Button {
		case tea.MouseWheelUp:
			m.scrollBack = min(m.scrollBack+2, max(m.buf.Len()-1, 0))
		case tea.MouseWheelDown:
			m.scrollBack = max(m.scrollBack-2, 0)
		}
	}
	return m, nil
}

// View renders the drawer inside width x height at terminal row originY and
// registers the "drawer.logs" hit-zone.
func (m Model) View(width, height, originY int, zones *layout.Registry) string {
	if !m.open || height <= 0 || width <= 0 {
		return ""
	}
	if zones != nil {
		zones.Register("drawer.logs", layout.Rect{X: 0, Y: originY, W: width, H: height})
	}

	var lines []string
	if m.buf != nil {
		lines = m.buf.Lines()
	}

	innerW := max(width-4, 10)
	innerH := max(height-3, 1) // border(2) + title(1)

	title := m.styles.SectionTitle.Render(fmt.Sprintf("◈ Debug Logs (%d)", len(lines))) +
		"  " + m.styles.Muted.Render("wheel scroll • ~ close")

	rows := []string{title}
	if len(lines) == 0 {
		rows = append(rows, m.styles.Muted.Render("No log entries yet."))
	} else {
		end := max(len(lines)-m.scrollBack, 0)
		start := max(end-innerH, 0)
		for _, line := range lines[start:end] {
			if len(line) > innerW {
				line = line[:innerW-1] + "…"
			}
			rows = append(rows, m.styles.Muted.Render(line))
		}
	}

	content := strings.Join(rows, "\n")
	return m.styles.Panel.Width(width).Height(height).Render(lipgloss.NewStyle().Width(innerW).Render(content))
}
