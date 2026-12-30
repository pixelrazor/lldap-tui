package tui

import (
	"fmt"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/pixelrazor/lldap-tui/internal/config"
	"github.com/pixelrazor/lldap-tui/internal/lldap"
	"github.com/pixelrazor/lldap-tui/internal/session"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/palette"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/toast"
)

func (m *App) openCommandPalette() tea.Cmd {
	return m.palette.Open(m.paletteCommands())
}

func (m App) paletteCommands() []palette.Command {
	cmds := make([]palette.Command, 0, 20)

	if m.mode == modeWorkspace {
		if m.isAdmin() {
			cmds = append(cmds,
				palette.Command{ID: "tab.users", Title: "View Users", Shortcut: "1"},
				palette.Command{ID: "tab.groups", Title: "View Groups", Shortcut: "2"},
				palette.Command{ID: "tab.schema", Title: "View Schema & Object Classes", Shortcut: "3"},
			)
		}

		switch m.activeTab {
		case TabUsers:
			if m.isAdmin() {
				cmds = append(cmds,
					palette.Command{ID: "user.new", Title: "New User", Shortcut: "n"},
					palette.Command{ID: "user.groups", Title: "Manage Selected User Groups", Shortcut: "g"},
					palette.Command{ID: "user.delete", Title: "Delete Selected User", Shortcut: "d"},
				)
			}
			cmds = append(cmds,
				palette.Command{ID: "user.edit", Title: "Edit Selected User", Shortcut: "e"},
				palette.Command{ID: "user.attrs", Title: "Edit Attributes & Avatar", Shortcut: "a"},
				palette.Command{ID: "user.password", Title: "Change / Set Password", Shortcut: "p"},
			)
		case TabGroups:
			if m.isAdmin() {
				cmds = append(cmds,
					palette.Command{ID: "group.new", Title: "New Group", Shortcut: "n"},
					palette.Command{ID: "group.edit", Title: "Rename Selected Group", Shortcut: "e"},
					palette.Command{ID: "group.attrs", Title: "Edit Group Attributes", Shortcut: "a"},
					palette.Command{ID: "group.members", Title: "Manage Group Members", Shortcut: "m"},
					palette.Command{ID: "group.delete", Title: "Delete Selected Group", Shortcut: "d"},
				)
			}
		case TabSchema:
			if m.isAdmin() {
				cmds = append(cmds,
					palette.Command{ID: "schema.attr.new", Title: "New Schema Attribute", Shortcut: "n"},
					palette.Command{ID: "schema.class.new", Title: "New LDAP Object Class", Shortcut: "o"},
					palette.Command{ID: "schema.delete", Title: "Delete Selected Schema Item", Shortcut: "d"},
				)
			}
		}

		logLabel := "Show Debug Log Drawer"
		if m.logDrawer.IsOpen() {
			logLabel = "Hide Debug Log Drawer"
		}
		cmds = append(cmds,
			palette.Command{ID: "filter", Title: "Filter Current List", Shortcut: "/"},
			palette.Command{ID: "refresh", Title: "Refresh Data from LLDAP", Shortcut: "r"},
			palette.Command{ID: "logs.toggle", Title: logLabel, Shortcut: "~"},
		)
		if m.logDrawer.IsOpen() {
			cmds = append(cmds, palette.Command{ID: "logs.clear", Title: "Clear Debug Logs"})
		}
	}

	for _, name := range m.opts.Config.ProfileNames() {
		prof := m.opts.Config.Profiles[name]
		title := "Switch Profile: " + name
		if name == m.opts.Config.ActiveProfile {
			title += " (active)"
		}
		cmds = append(cmds, palette.Command{
			ID:          "profile:" + name,
			Title:       title,
			Description: fmt.Sprintf("%s (%s)", prof.URL, prof.Username),
		})
	}

	cmds = append(cmds,
		palette.Command{ID: "theme.picker", Title: "Open Theme Picker", Shortcut: "T"},
		palette.Command{ID: "theme.cycle", Title: "Cycle Next Theme", Shortcut: "t"},
	)
	if m.mode == modeWorkspace {
		cmds = append(cmds, palette.Command{ID: "logout", Title: "Sign Out / Switch Server", Shortcut: "L"})
	}
	cmds = append(cmds, palette.Command{ID: "quit", Title: "Quit lldap-tui", Shortcut: "q"})
	return cmds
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
	if name, ok := strings.CutPrefix(id, "profile:"); ok {
		return m.switchProfile(name)
	}

	switch id {
	case "tab.users":
		if m.isAdmin() {
			m.activeTab = TabUsers
		}
	case "tab.groups":
		if m.isAdmin() {
			m.activeTab = TabGroups
		}
	case "tab.schema":
		if m.isAdmin() {
			m.activeTab = TabSchema
		}
	case "user.new":
		if ok, reason := m.canManageDirectory(); !ok {
			return m.toast.Show(reason, toast.KindWarn, defaultToastWindow)
		}
		return m.openCreateUserForm()
	case "user.edit":
		if item, ok := m.usersView.Selected(); ok {
			if allowed, reason := m.canEditUser(item.ID); !allowed {
				return m.toast.Show(reason, toast.KindWarn, defaultToastWindow)
			}
			return m.openEditUserForm(item.ID)
		}
	case "user.attrs":
		if item, ok := m.usersView.Selected(); ok {
			return m.openUserAttributesForm(item.ID)
		}
	case "user.groups":
		if ok, reason := m.canManageDirectory(); !ok {
			return m.toast.Show(reason, toast.KindWarn, defaultToastWindow)
		}
		return m.openUserMembershipsModal()
	case "user.password":
		if item, ok := m.usersView.Selected(); ok {
			return m.openSetPasswordModal(item.ID)
		}
	case "user.delete":
		if ok, reason := m.canManageDirectory(); !ok {
			return m.toast.Show(reason, toast.KindWarn, defaultToastWindow)
		}
		m.openDeleteUserConfirm()
	case "group.new":
		if ok, reason := m.canManageDirectory(); !ok {
			return m.toast.Show(reason, toast.KindWarn, defaultToastWindow)
		}
		return m.openCreateGroupForm()
	case "group.edit":
		if ok, reason := m.canManageDirectory(); !ok {
			return m.toast.Show(reason, toast.KindWarn, defaultToastWindow)
		}
		if item, ok := m.groupsView.Selected(); ok {
			if gid, err := strconv.Atoi(item.ID); err == nil {
				return m.openEditGroupForm(gid)
			}
		}
	case "group.attrs":
		if item, ok := m.groupsView.Selected(); ok {
			if gid, err := strconv.Atoi(item.ID); err == nil {
				return m.openGroupAttributesForm(gid)
			}
		}
	case "group.members":
		if ok, reason := m.canManageDirectory(); !ok {
			return m.toast.Show(reason, toast.KindWarn, defaultToastWindow)
		}
		return m.openGroupMembersModal()
	case "group.delete":
		if ok, reason := m.canManageDirectory(); !ok {
			return m.toast.Show(reason, toast.KindWarn, defaultToastWindow)
		}
		return m.openDeleteGroupConfirm()
	case "schema.attr.new":
		if ok, reason := m.canManageDirectory(); !ok {
			return m.toast.Show(reason, toast.KindWarn, defaultToastWindow)
		}
		return m.openCreateSchemaAttrForm()
	case "schema.class.new":
		if ok, reason := m.canManageDirectory(); !ok {
			return m.toast.Show(reason, toast.KindWarn, defaultToastWindow)
		}
		return m.openCreateSchemaClassForm()
	case "schema.delete":
		if ok, reason := m.canManageDirectory(); !ok {
			return m.toast.Show(reason, toast.KindWarn, defaultToastWindow)
		}
		return m.openDeleteSchemaItemConfirm()
	case "filter":
		return m.filter.Activate()
	case "refresh":
		if !m.connected {
			return m.toast.Show("Demo mode — sign in to refresh live data", toast.KindWarn, defaultToastWindow)
		}
		m.statusMsg = "Refreshing..."
		return m.fetchDataCmd()
	case "theme.picker":
		m.openThemePicker()
	case "theme.cycle":
		next := m.opts.Registry.Next(m.themeName)
		m.applyTheme(next)
		m.statusMsg = "Theme: " + next.DisplayName
		return tea.Batch(m.persistTheme(next.Name), m.toast.Show("Theme: "+next.DisplayName, toast.KindInfo, defaultToastWindow))
	case "logs.toggle":
		m.logDrawer.Toggle()
	case "logs.clear":
		m.logDrawer.Clear()
	case "logout":
		if m.connected {
			m.confirm.Open(confirmLogoutID, "Sign out?", "Revoke this session token and return to the login screen.")
		} else {
			m.mode = modeLogin
		}
	case "help.toggle":
		m.help.ShowAll = !m.help.ShowAll
	case "quit":
		return tea.Quit
	}
	return nil
}
