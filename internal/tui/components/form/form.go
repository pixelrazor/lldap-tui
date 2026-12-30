// Package form provides a reusable keyboard- and mouse-friendly modal form
// backed by Bubbles v2 text inputs with inline validation and click-outside dismiss.
package form

import (
	"cmp"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/pixelrazor/lldap-tui/internal/theme"
	"github.com/pixelrazor/lldap-tui/internal/tui/layout"
)

const inputWidth = 38

// FieldSpec describes a single input or read-only field in a [Model].
type FieldSpec struct {
	Key         string
	Label       string
	Placeholder string
	Value       string
	Required    bool
	ReadOnly    bool
	Password    bool
	Validate    func(string) error
}

// SubmitMsg is emitted when the user submits a valid form.
type SubmitMsg struct {
	ID     string
	Values map[string]string
}

// CancelledMsg is emitted when the user cancels or clicks outside the form modal.
type CancelledMsg struct {
	ID string
}

type fieldState struct {
	spec  FieldSpec
	input textinput.Model
}

// Model holds state for a modal form with editable and read-only fields.
type Model struct {
	open         bool
	id           string
	title        string
	submitLabel  string
	errMsg       string
	fields       []fieldState
	focusOrder   []int // indices into fields for editable inputs
	focusPos     int   // [0..len-1] editable fields, len = Cancel, len+1 = Submit
	hovered      string
	scrollOffset int
	validator    func(map[string]string) error
	styles       theme.Styles
}

// New constructs a closed [Model] styled with styles.
func New(styles theme.Styles) Model {
	return Model{styles: styles}
}

// SetStyles updates the active [theme.Styles] and refreshes all field inputs.
func (m *Model) SetStyles(styles theme.Styles) {
	m.styles = styles
	for i := range m.fields {
		m.fields[i].input.SetStyles(styles.TextInput)
	}
}

// SetFormValidator registers an optional cross-field validator run on submit
// after individual field validators pass.
func (m *Model) SetFormValidator(fn func(map[string]string) error) {
	m.validator = fn
}

// IsOpen reports whether the form modal is currently displayed.
func (m Model) IsOpen() bool {
	return m.open
}

// Open initializes and displays the form modal for id with fields.
// It focuses the first editable field, or the Submit button if none are editable.
func (m *Model) Open(id, title, submitLabel string, fields []FieldSpec) tea.Cmd {
	m.open = true
	m.id = id
	m.title = title
	m.submitLabel = cmp.Or(submitLabel, "Save")
	m.errMsg = ""
	m.hovered = ""
	m.scrollOffset = 0
	m.validator = nil
	m.fields = make([]fieldState, len(fields))
	m.focusOrder = m.focusOrder[:0]

	for i, spec := range fields {
		in := textinput.New()
		in.Prompt = ""
		in.Placeholder = spec.Placeholder
		if spec.Password {
			in.EchoMode = textinput.EchoPassword
			in.EchoCharacter = '•'
		}
		in.SetValue(spec.Value)
		in.SetWidth(inputWidth)
		in.SetStyles(m.styles.TextInput)
		m.fields[i] = fieldState{spec: spec, input: in}
		if !spec.ReadOnly {
			m.focusOrder = append(m.focusOrder, i)
		}
	}

	if len(m.focusOrder) > 0 {
		return m.setFocusPos(0)
	}
	return m.setFocusPos(1) // Submit button
}

// Close hides the modal without emitting a message and clears all field values.
func (m *Model) Close() {
	m.open = false
	m.errMsg = ""
	m.hovered = ""
	m.scrollOffset = 0
	for i := range m.fields {
		m.fields[i].input.SetValue("")
		m.fields[i].input.Blur()
	}
	m.fields = nil
	m.focusOrder = nil
	m.validator = nil
}

func (m Model) isDirty() bool {
	for _, f := range m.fields {
		if f.spec.ReadOnly {
			continue
		}
		if f.input.Value() != f.spec.Value {
			return true
		}
	}
	return false
}

// SetError displays an inline validation or server error message inside the form.
func (m *Model) SetError(msg string) {
	m.errMsg = msg
}

func (m *Model) cancelPos() int {
	return len(m.focusOrder)
}

func (m *Model) submitPos() int {
	return len(m.focusOrder) + 1
}

func (m *Model) focusCount() int {
	return len(m.focusOrder) + 2
}

func (m *Model) setFocusPos(pos int) tea.Cmd {
	count := m.focusCount()
	m.focusPos = ((pos % count) + count) % count
	for i := range m.fields {
		m.fields[i].input.Blur()
	}
	if m.focusPos < len(m.focusOrder) {
		fieldIdx := m.focusOrder[m.focusPos]
		return m.fields[fieldIdx].input.Focus()
	}
	return nil
}

// Update handles keyboard and mouse events while the modal is open.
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

	case tea.MouseClickMsg:
		if msg.Button != tea.MouseLeft || zones == nil {
			return m, nil
		}
		id, ok := zones.Hit(msg.X, msg.Y)
		switch {
		case ok && strings.HasPrefix(id, "form.field."):
			key := strings.TrimPrefix(id, "form.field.")
			for pos, fieldIdx := range m.focusOrder {
				if m.fields[fieldIdx].spec.Key == key {
					return m, m.setFocusPos(pos)
				}
			}
			return m, nil
		case ok && id == "form.cancel":
			return m.cancel()
		case ok && id == "form.submit":
			return m.submit()
		case !ok || (id != "modal.form" && !strings.HasPrefix(id, "form.")):
			if m.isDirty() {
				m.errMsg = "Unsaved changes — press Esc or click Cancel to discard"
				return m, nil
			}
			return m.cancel()
		}
		return m, nil

	case tea.KeyPressMsg:
		switch msg.String() {
		case "esc":
			return m.cancel()
		case "tab", "down":
			return m, m.setFocusPos(m.focusPos + 1)
		case "shift+tab", "up":
			return m, m.setFocusPos(m.focusPos - 1)
		case "left", "right":
			if m.focusPos == m.cancelPos() {
				return m, m.setFocusPos(m.submitPos())
			}
			if m.focusPos == m.submitPos() {
				return m, m.setFocusPos(m.cancelPos())
			}
		case "enter":
			switch {
			case m.focusPos == m.cancelPos():
				return m.cancel()
			case m.focusPos == m.submitPos() || m.focusPos == len(m.focusOrder)-1:
				return m.submit()
			default:
				return m, m.setFocusPos(m.focusPos + 1)
			}
		}

		if m.focusPos < len(m.focusOrder) {
			fieldIdx := m.focusOrder[m.focusPos]
			before := m.fields[fieldIdx].input.Value()
			var cmd tea.Cmd
			m.fields[fieldIdx].input, cmd = m.fields[fieldIdx].input.Update(msg)
			if m.fields[fieldIdx].input.Value() != before {
				m.errMsg = ""
			}
			return m, cmd
		}

	default:
		if m.focusPos < len(m.focusOrder) {
			fieldIdx := m.focusOrder[m.focusPos]
			var cmd tea.Cmd
			m.fields[fieldIdx].input, cmd = m.fields[fieldIdx].input.Update(msg)
			return m, cmd
		}
	}

	return m, nil
}

func (m Model) cancel() (Model, tea.Cmd) {
	id := m.id
	m.Close()
	return m, func() tea.Msg { return CancelledMsg{ID: id} }
}

func (m Model) submit() (Model, tea.Cmd) {
	values := make(map[string]string, len(m.fields))
	for _, f := range m.fields {
		val := f.input.Value()
		if !f.spec.Password {
			val = strings.TrimSpace(val)
		}
		if f.spec.ReadOnly {
			values[f.spec.Key] = f.spec.Value
			continue
		}
		if f.spec.Required && val == "" {
			m.errMsg = fmt.Sprintf("%s is required", f.spec.Label)
			return m, nil
		}
		if f.spec.Validate != nil {
			if err := f.spec.Validate(val); err != nil {
				m.errMsg = err.Error()
				return m, nil
			}
		}
		values[f.spec.Key] = val
	}
	if m.validator != nil {
		if err := m.validator(values); err != nil {
			m.errMsg = err.Error()
			return m, nil
		}
	}
	id := m.id
	m.Close()
	return m, func() tea.Msg { return SubmitMsg{ID: id, Values: values} }
}

// View renders the form modal centered over width x height and registers hit-zones.
// The container zone "modal.form" is registered before field and button zones so
// reverse-order hit-testing hits individual controls first.
func (m Model) View(width, height int, zones *layout.Registry) string {
	if !m.open {
		return ""
	}

	titleLine := m.styles.ModalTitle.Render(m.title)
	lines := []string{titleLine}
	// Modal border (1) + top padding (1) + rendered title block height.
	relY := 2 + lipgloss.Height(titleLine)

	// Each field takes 2 rows (label + input) plus 1 spacer row between fields.
	// Reserve chrome: border(2) + padding(2) + title(2) + blank(1) + buttons(1) + optional err(2) + scroll hint(1).
	reserved := 11
	maxVisible := len(m.fields)
	if height > 0 {
		avail := max(height-reserved, 3)
		fit := max((avail+1)/3, 1)
		if fit < maxVisible {
			maxVisible = fit
		}
	}

	start := m.scrollOffset
	if start < 0 {
		start = 0
	}
	if start > len(m.fields)-maxVisible {
		start = len(m.fields) - maxVisible
	}
	// Keep focused editable field inside the visible window.
	if m.focusPos < len(m.focusOrder) {
		fIdx := m.focusOrder[m.focusPos]
		if fIdx < start {
			start = fIdx
		}
		if fIdx >= start+maxVisible {
			start = fIdx - maxVisible + 1
		}
	}
	end := min(start+maxVisible, len(m.fields))

	type pendingZone struct {
		id string
		y  int
		w  int
	}
	var fieldZones []pendingZone

	for i := start; i < end; i++ {
		f := m.fields[i]
		label := f.spec.Label
		if f.spec.Required && !f.spec.ReadOnly {
			label += " *"
		}
		if f.spec.ReadOnly {
			label += " (read-only)"
			lblLine := m.styles.Muted.Render(label)
			lines = append(lines, lblLine)
			relY += lipgloss.Height(lblLine)
			val := cmp.Or(f.spec.Value, "—")
			valLine := m.styles.Muted.Render(val)
			lines = append(lines, valLine)
			relY += lipgloss.Height(valLine)
		} else {
			lblLine := m.styles.DetailKey.Width(inputWidth).Render(label)
			lines = append(lines, lblLine)
			relY += lipgloss.Height(lblLine)
			rendered := f.input.View()
			lines = append(lines, rendered)
			fieldZones = append(fieldZones, pendingZone{
				id: "form.field." + f.spec.Key,
				y:  relY,
				w:  inputWidth + 2,
			})
			relY += lipgloss.Height(rendered)
		}
		if i < end-1 {
			lines = append(lines, "")
			relY++
		}
	}

	if maxVisible < len(m.fields) {
		hint := m.styles.Muted.Render(fmt.Sprintf("Fields %d–%d of %d (tab/shift+tab to scroll)", start+1, end, len(m.fields)))
		lines = append(lines, hint)
		relY += lipgloss.Height(hint)
	}

	if m.errMsg != "" {
		lines = append(lines, "")
		relY++
		errLine := lipgloss.NewStyle().Width(inputWidth + 2).Render(m.styles.BadgeErr.Render("ERR") + " " + m.styles.DetailValue.Render(m.errMsg))
		lines = append(lines, errLine)
		relY += lipgloss.Height(errLine)
	}

	lines = append(lines, "")
	relY++

	cancelStyle := m.styles.Button
	submitStyle := m.styles.Button
	if m.focusPos == m.cancelPos() {
		cancelStyle = m.styles.ButtonActive
	} else if m.hovered == "form.cancel" {
		cancelStyle = m.styles.ButtonHover
	}
	if m.focusPos == m.submitPos() {
		submitStyle = m.styles.ButtonActive
	} else if m.hovered == "form.submit" {
		submitStyle = m.styles.ButtonHover
	}

	cancelBtn := cancelStyle.Render("Cancel")
	submitBtn := submitStyle.Render(m.submitLabel)
	btnRow := lipgloss.JoinHorizontal(lipgloss.Center, cancelBtn, "  ", submitBtn)
	lines = append(lines, btnRow)
	btnRelY := relY

	box := m.styles.Modal.Render(strings.Join(lines, "\n"))
	bw, bh := lipgloss.Size(box)
	ox := max((width-bw)/2, 0)
	oy := max((height-bh)/2, 0)

	if zones != nil {
		// Register container first so child zones win in reverse z-order lookup.
		zones.Register("modal.form", layout.Rect{X: ox, Y: oy, W: bw, H: bh})
		contentX := ox + 1 + 2 // border (1) + left padding (2)
		for _, fz := range fieldZones {
			zones.Register(fz.id, layout.Rect{X: contentX, Y: oy + fz.y, W: fz.w, H: 1})
		}
		cw := lipgloss.Width(cancelBtn)
		sw := lipgloss.Width(submitBtn)
		zones.Register("form.cancel", layout.Rect{X: contentX, Y: oy + btnRelY, W: cw, H: 1})
		zones.Register("form.submit", layout.Rect{X: contentX + cw + 2, Y: oy + btnRelY, W: sw, H: 1})
	}

	return box
}
