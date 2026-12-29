// Package filter provides a reusable live filter bar powered by Bubbles v2 textinput.
package filter

import (
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/pixelrazor/lldap-tui/internal/theme"
)

// Model wraps a [textinput.Model] for live list filtering.
type Model struct {
	input  textinput.Model
	active bool
	styles theme.Styles
}

// New constructs a filter bar styled with styles.
func New(styles theme.Styles) Model {
	in := textinput.New()
	in.Prompt = "/ "
	in.Placeholder = "filter..."
	in.SetStyles(styles.TextInput)
	return Model{
		input:  in,
		styles: styles,
	}
}

// SetStyles updates the active [theme.Styles].
func (m *Model) SetStyles(styles theme.Styles) {
	m.styles = styles
	m.input.SetStyles(styles.TextInput)
}

// SetWidth updates the input width.
func (m *Model) SetWidth(w int) {
	m.input.SetWidth(max(w-4, 10))
}

// Activate focuses the filter bar.
func (m *Model) Activate() tea.Cmd {
	m.active = true
	return m.input.Focus()
}

// Deactivate blurs the filter bar while keeping its current query value.
func (m *Model) Deactivate() {
	m.active = false
	m.input.Blur()
}

// Clear resets the filter query and blurs the input.
func (m *Model) Clear() {
	m.active = false
	m.input.SetValue("")
	m.input.Blur()
}

// Active reports whether the filter input currently holds keyboard focus.
func (m Model) Active() bool {
	return m.active
}

// Value returns the current filter query string.
func (m Model) Value() string {
	return m.input.Value()
}

// Update forwards events to the underlying [textinput.Model] when active.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	if !m.active {
		return m, nil
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

// View renders the filter bar.
func (m Model) View() string {
	return m.styles.StatusBar.Render(m.input.View())
}
