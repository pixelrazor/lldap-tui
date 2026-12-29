// Package toast provides an auto-dismissing status notification component.
package toast

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/pixelrazor/lldap-tui/internal/theme"
)

// Kind determines the visual styling of a toast notification.
type Kind int

const (
	// KindInfo renders a neutral or success notification.
	KindInfo Kind = iota
	// KindWarn renders a warning notification.
	KindWarn
	// KindError renders an error notification.
	KindError

	defaultDuration = 4 * time.Second
)

// DismissMsg clears the toast matching its sequence number.
type DismissMsg struct {
	seq int
}

// Model holds transient notification state.
type Model struct {
	text   string
	kind   Kind
	active bool
	seq    int
	styles theme.Styles
}

// New constructs a [Model] styled with styles.
func New(styles theme.Styles) Model {
	return Model{styles: styles}
}

// SetStyles updates the active [theme.Styles].
func (m *Model) SetStyles(styles theme.Styles) {
	m.styles = styles
}

// Active reports whether a toast is currently visible.
func (m Model) Active() bool {
	return m.active
}

// Text returns the currently displayed message text.
func (m Model) Text() string {
	return m.text
}

// Show displays text with kind for duration (defaulting to 4s) and returns a
// [tea.Cmd] that dismisses it automatically.
func (m *Model) Show(text string, kind Kind, duration time.Duration) tea.Cmd {
	if duration <= 0 {
		duration = defaultDuration
	}
	m.seq++
	seq := m.seq
	m.text = text
	m.kind = kind
	m.active = true
	return tea.Tick(duration, func(time.Time) tea.Msg {
		return DismissMsg{seq: seq}
	})
}

// Update handles [DismissMsg] messages matching the most recent toast.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	if dm, ok := msg.(DismissMsg); ok && dm.seq == m.seq {
		m.active = false
		m.text = ""
	}
	return m, nil
}

// View renders the toast banner, or an empty string when inactive.
func (m Model) View() string {
	if !m.active || m.text == "" {
		return ""
	}
	switch m.kind {
	case KindWarn:
		return m.styles.ToastWarn.Render(m.text)
	case KindError:
		return m.styles.ToastErr.Render(m.text)
	default:
		return m.styles.ToastOK.Render(m.text)
	}
}
