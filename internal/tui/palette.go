package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/pixelrazor/lldap-tui/internal/config"
	"github.com/pixelrazor/lldap-tui/internal/lldap"
	"github.com/pixelrazor/lldap-tui/internal/session"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/toast"
)

func (m *App) openCommandPalette() tea.Cmd {
	return m.palette.Open(m.paletteCommands())
}

func (m *App) switchProfile(name string) tea.Cmd {
	if err := m.opts.Config.SelectProfile(name); err != nil {
		return m.toast.Show(err.Error(), toast.KindWarn, defaultToastWindow)
	}
	var saveCmd tea.Cmd
	if m.opts.ConfigPath != "" {
		path, fallback := m.opts.ConfigPath, m.opts.Config
		saveCmd = func() tea.Msg {
			return configPersistResultMsg{op: "active_profile", err: config.SaveActiveProfile(path, fallback, name)}
		}
	}

	m.sessionGen++
	m.opts.Client = nil
	m.backend = nil
	m.connected = false
	m.claims = lldap.JWTClaims{}
	m.mode = modeLogin
	m.activeTab = TabUsers
	m.errMsg = ""
	m.draggingDivider = false
	m.picker.Close()
	m.confirm.Close()
	m.form.Close()
	m.multi.Close()
	m.palette.Close()
	m.contextMenu.Close()
	m.logDrawer.Close()
	m.filter.Clear()
	m.rawUsers, m.rawGroups, m.rawSchema = nil, nil, nil
	m.refreshViewItems()

	m.currentURL = m.opts.Config.URL
	m.currentUser = m.opts.Config.Username
	m.loginView.SetAuthMethod(m.opts.Config.EffectiveAuthMethod())
	focusCmd := m.loginView.SetConnection(m.currentURL, m.currentUser)

	if m.currentURL != "" && m.currentUser != "" && m.opts.SessionStore.Policy() != session.PolicyNone {
		m.pendingAuth = true
		m.statusMsg = "Restoring saved session for " + m.currentUser + "..."
		return tea.Batch(saveCmd, focusCmd, m.tryCachedRefreshCmd())
	}

	m.pendingAuth = false
	m.statusMsg = "Switched to profile " + name
	return tea.Batch(saveCmd, focusCmd, m.toast.Show("Profile: "+name, toast.KindInfo, defaultToastWindow))
}

func (m *App) executePaletteCommand(id string) tea.Cmd {
	return m.executeCommand(id)
}
