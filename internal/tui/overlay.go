package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/pixelrazor/lldap-tui/internal/tui/components/form"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/multiselect"
	"github.com/pixelrazor/lldap-tui/internal/tui/views/directory"
)

type overlayKind int

const (
	overlayNone overlayKind = iota
	overlayContextMenu
	overlayPalette
	overlayThemePicker
	overlayConfirm
	overlayForm
	overlayMulti
)

func (m *App) closeAllOverlays() {
	m.contextMenu.Close()
	m.palette.Close()
	m.picker.Close()
	m.confirm.Close()
	m.form.Close()
	m.multi.Close()
	m.activeOverlay = overlayNone
	m.onConfirm, m.onConfirmID = nil, ""
	m.onFormSubmit, m.onFormID = nil, ""
	m.onMultiSubmit, m.onMultiID = nil, ""
}

func (m App) hasOpenModal() bool {
	return m.contextMenu.IsOpen() ||
		m.palette.IsOpen() ||
		m.picker.IsOpen() ||
		m.confirm.IsOpen() ||
		m.form.IsOpen() ||
		m.multi.IsOpen()
}

func (m *App) openConfirm(id, title, body string, onResult func(*App, bool) tea.Cmd) {
	m.closeAllOverlays()
	m.confirm.Open(id, title, body)
	m.activeOverlay = overlayConfirm
	m.onConfirm = onResult
	m.onConfirmID = id
}

func (m *App) openForm(id, title, submitLabel string, fields []form.FieldSpec, onSubmit func(*App, map[string]string) tea.Cmd) tea.Cmd {
	m.closeAllOverlays()
	cmd := m.form.Open(id, title, submitLabel, fields)
	m.activeOverlay = overlayForm
	m.onFormSubmit = onSubmit
	m.onFormID = id
	return cmd
}

func (m *App) openMulti(id, title, subtitle string, opts []multiselect.Option, onSubmit func(*App, multiselect.SubmitMsg) tea.Cmd) {
	m.closeAllOverlays()
	m.multi.Open(id, title, subtitle, opts)
	m.activeOverlay = overlayMulti
	m.onMultiSubmit = onSubmit
	m.onMultiID = id
}

func (m *App) openThemePicker() {
	m.closeAllOverlays()
	m.pickerSaved = m.themeName
	m.picker.Open(m.themeName)
	m.activeOverlay = overlayThemePicker
}

func (m *App) openCommandPalette() tea.Cmd {
	m.closeAllOverlays()
	cmd := m.palette.Open(m.paletteCommands())
	m.activeOverlay = overlayPalette
	return cmd
}

func (m *App) openContextMenu(msg directory.ContextMenuMsg) {
	m.closeAllOverlays()
	m.contextMenu.Open(msg.X, msg.Y, m.contextMenuItems(msg.HasItem, msg.Item))
	m.activeOverlay = overlayContextMenu
}

func (m *App) syncActiveOverlay() overlayKind {
	switch m.activeOverlay {
	case overlayContextMenu:
		if !m.contextMenu.IsOpen() {
			m.activeOverlay = overlayNone
		}
	case overlayPalette:
		if !m.palette.IsOpen() {
			m.activeOverlay = overlayNone
		}
	case overlayThemePicker:
		if !m.picker.IsOpen() {
			m.activeOverlay = overlayNone
		}
	case overlayConfirm:
		if !m.confirm.IsOpen() {
			m.activeOverlay = overlayNone
		}
	case overlayForm:
		if !m.form.IsOpen() {
			m.activeOverlay = overlayNone
		}
	case overlayMulti:
		if !m.multi.IsOpen() {
			m.activeOverlay = overlayNone
		}
	}
	return m.activeOverlay
}

func (m *App) dispatchActiveModal(msg tea.Msg) (handled bool, cmd tea.Cmd) {
	switch m.syncActiveOverlay() {
	case overlayContextMenu:
		m.contextMenu, cmd = m.contextMenu.Update(msg, m.zones)
		if !m.contextMenu.IsOpen() {
			m.activeOverlay = overlayNone
		}
		return true, cmd
	case overlayPalette:
		m.palette, cmd = m.palette.Update(msg, m.zones)
		if !m.palette.IsOpen() {
			m.activeOverlay = overlayNone
		}
		return true, cmd
	case overlayThemePicker:
		m.picker, cmd = m.picker.Update(msg, m.zones)
		if !m.picker.IsOpen() {
			m.activeOverlay = overlayNone
		}
		return true, cmd
	case overlayConfirm:
		if _, isWheel := msg.(tea.MouseWheelMsg); !isWheel {
			m.confirm, cmd = m.confirm.Update(msg, m.zones)
			if !m.confirm.IsOpen() {
				m.activeOverlay = overlayNone
			}
		}
		return true, cmd
	case overlayForm:
		if _, isWheel := msg.(tea.MouseWheelMsg); !isWheel {
			m.form, cmd = m.form.Update(msg, m.zones)
			if !m.form.IsOpen() {
				m.activeOverlay = overlayNone
			}
		}
		return true, cmd
	case overlayMulti:
		m.multi, cmd = m.multi.Update(msg, m.zones)
		if !m.multi.IsOpen() {
			m.activeOverlay = overlayNone
		}
		return true, cmd
	default:
		return false, nil
	}
}

func (m App) renderActiveModal(w, h int) (string, bool) {
	switch m.activeOverlay {
	case overlayPalette:
		if m.palette.IsOpen() {
			return m.palette.View(w, h, m.zones), true
		}
	case overlayThemePicker:
		if m.picker.IsOpen() {
			return m.picker.View(w, h, m.zones), true
		}
	case overlayConfirm:
		if m.confirm.IsOpen() {
			return m.confirm.View(w, h, m.zones), true
		}
	case overlayForm:
		if m.form.IsOpen() {
			return m.form.View(w, h, m.zones), true
		}
	case overlayMulti:
		if m.multi.IsOpen() {
			return m.multi.View(w, h, m.zones), true
		}
	}
	return "", false
}
