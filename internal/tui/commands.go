package tui

import (
	"fmt"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/pixelrazor/lldap-tui/internal/tui/components/contextmenu"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/palette"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/toast"
	"github.com/pixelrazor/lldap-tui/internal/tui/views/directory"
)

type actionSpec struct {
	ID             string
	Key            string
	ExtraKeys      []string
	FooterLabel    string
	MenuLabel      string
	MenuLabelFn    func(App) string
	EmptyMenuLabel string
	PaletteTitle   string
	PaletteTitleFn func(App) string
	Destructive    bool
	MenuGroup      int
	InContext      bool
	InEmptyMenu    bool
	InPalette      bool
	Available      func(App) bool
	KeyScope       func(App) bool // when non-nil, governs hotkey matching (so non-admins still get denial toasts)
	InFooter       func(App) bool
	ItemVisible    func(App, directory.Item) bool
	Run            func(*App) tea.Cmd
}

func inWorkspace(m App) bool      { return m.mode == modeWorkspace }
func inAdminWorkspace(m App) bool { return m.mode == modeWorkspace && m.isAdmin() }
func onAdminTab(tab Tab) func(App) bool {
	return func(m App) bool { return m.mode == modeWorkspace && m.isAdmin() && m.activeTab == tab }
}

func onTab(tab Tab) func(App) bool {
	return func(m App) bool { return m.mode == modeWorkspace && m.activeTab == tab }
}
func onUsersOrSelf(m App) bool { return m.mode == modeWorkspace && m.activeTab == TabUsers }

func canSeeUserProfileMenu(m App, item directory.Item) bool {
	return m.isAdmin() || m.isSelfService() || m.isSelf(item.ID)
}

func workspaceActionSpecs() []actionSpec {
	return []actionSpec{
		// Tab switching (admin only, palette + keys).
		{
			ID: "tab.users", Key: "1", PaletteTitle: "View Users",
			InPalette: true, Available: inAdminWorkspace,
			Run: func(m *App) tea.Cmd {
				if m.isAdmin() {
					m.activeTab = TabUsers
				}
				return nil
			},
		},
		{
			ID: "tab.groups", Key: "2", PaletteTitle: "View Groups",
			InPalette: true, Available: inAdminWorkspace,
			Run: func(m *App) tea.Cmd {
				if m.isAdmin() {
					m.activeTab = TabGroups
				}
				return nil
			},
		},
		{
			ID: "tab.schema", Key: "3", PaletteTitle: "View Schema & Object Classes",
			InPalette: true, Available: inAdminWorkspace,
			Run: func(m *App) tea.Cmd {
				if m.isAdmin() {
					m.activeTab = TabSchema
				}
				return nil
			},
		},

		// Users tab actions.
		{
			ID: "user.new", Key: "n", FooterLabel: "new", MenuLabel: "New User", PaletteTitle: "New User",
			MenuGroup: 1, InContext: true, InEmptyMenu: true, InPalette: true,
			Available: onAdminTab(TabUsers),
			KeyScope:  onTab(TabUsers),
			InFooter:  onAdminTab(TabUsers),
			Run: func(m *App) tea.Cmd {
				if ok, reason := m.canManageDirectory(); !ok {
					return m.toast.Show(reason, toast.KindWarn, defaultToastWindow)
				}
				return m.openCreateUserForm()
			},
		},
		{
			ID: "user.edit", Key: "e", FooterLabel: "edit", PaletteTitle: "Edit Selected User",
			MenuLabelFn: func(m App) string {
				if !m.isAdmin() {
					return "Edit Profile"
				}
				return "Edit User"
			},
			MenuGroup: 0, InContext: true, InPalette: true,
			Available:   onUsersOrSelf,
			InFooter:    onUsersOrSelf,
			ItemVisible: canSeeUserProfileMenu,
			Run: func(m *App) tea.Cmd {
				if item, ok := m.usersView.Selected(); ok {
					if allowed, reason := m.canEditUser(item.ID); !allowed {
						return m.toast.Show(reason, toast.KindWarn, defaultToastWindow)
					}
					return m.openEditUserForm(item.ID)
				}
				return nil
			},
		},
		{
			ID: "user.attrs", Key: "a", FooterLabel: "attrs", MenuLabel: "Attributes & Avatar", PaletteTitle: "Edit Attributes & Avatar",
			MenuGroup: 0, InContext: true, InPalette: true,
			Available:   onUsersOrSelf,
			InFooter:    func(m App) bool { return onUsersOrSelf(m) && (m.isAdmin() || m.isSelfService()) },
			ItemVisible: canSeeUserProfileMenu,
			Run: func(m *App) tea.Cmd {
				if item, ok := m.usersView.Selected(); ok {
					return m.openUserAttributesForm(item.ID)
				}
				return nil
			},
		},
		{
			ID: "user.delete", Key: "d", FooterLabel: "del", MenuLabel: "Delete User", PaletteTitle: "Delete Selected User",
			Destructive: true, MenuGroup: 1, InContext: true, InPalette: true,
			Available: onAdminTab(TabUsers),
			KeyScope:  onTab(TabUsers),
			InFooter:  onAdminTab(TabUsers),
			Run: func(m *App) tea.Cmd {
				if ok, reason := m.canManageDirectory(); !ok {
					return m.toast.Show(reason, toast.KindWarn, defaultToastWindow)
				}
				m.openDeleteUserConfirm()
				return nil
			},
		},
		{
			ID: "user.groups", Key: "g", ExtraKeys: []string{"m"}, FooterLabel: "groups", MenuLabel: "Manage Groups", PaletteTitle: "Manage Selected User Groups",
			MenuGroup: 0, InContext: true, InPalette: true,
			Available: onAdminTab(TabUsers),
			KeyScope:  onTab(TabUsers),
			InFooter:  onAdminTab(TabUsers),
			Run: func(m *App) tea.Cmd {
				if ok, reason := m.canManageDirectory(); !ok {
					return m.toast.Show(reason, toast.KindWarn, defaultToastWindow)
				}
				return m.openUserMembershipsModal()
			},
		},
		{
			ID: "user.password", Key: "p", FooterLabel: "pass", MenuLabel: "Change Password", PaletteTitle: "Change / Set Password",
			MenuGroup: 0, InContext: true, InPalette: true,
			Available: onUsersOrSelf,
			InFooter:  onUsersOrSelf,
			Run: func(m *App) tea.Cmd {
				if item, ok := m.usersView.Selected(); ok {
					return m.openSetPasswordModal(item.ID)
				}
				return nil
			},
		},

		// Groups tab actions.
		{
			ID: "group.new", Key: "n", FooterLabel: "new", MenuLabel: "New Group", PaletteTitle: "New Group",
			MenuGroup: 1, InContext: true, InEmptyMenu: true, InPalette: true,
			Available: onAdminTab(TabGroups),
			KeyScope:  onTab(TabGroups),
			InFooter:  onAdminTab(TabGroups),
			Run: func(m *App) tea.Cmd {
				if ok, reason := m.canManageDirectory(); !ok {
					return m.toast.Show(reason, toast.KindWarn, defaultToastWindow)
				}
				return m.openCreateGroupForm()
			},
		},
		{
			ID: "group.edit", Key: "e", FooterLabel: "edit", MenuLabel: "Rename Group", PaletteTitle: "Rename Selected Group",
			MenuGroup: 0, InContext: true, InPalette: true,
			Available: onAdminTab(TabGroups),
			KeyScope:  onTab(TabGroups),
			InFooter:  onAdminTab(TabGroups),
			Run: func(m *App) tea.Cmd {
				if ok, reason := m.canManageDirectory(); !ok {
					return m.toast.Show(reason, toast.KindWarn, defaultToastWindow)
				}
				if item, ok := m.groupsView.Selected(); ok {
					if gid, err := strconv.Atoi(item.ID); err == nil {
						return m.openEditGroupForm(gid)
					}
				}
				return nil
			},
		},
		{
			ID: "group.attrs", Key: "a", FooterLabel: "attrs", MenuLabel: "Group Attributes", PaletteTitle: "Edit Group Attributes",
			MenuGroup: 0, InContext: true, InPalette: true,
			Available: onAdminTab(TabGroups),
			KeyScope:  onTab(TabGroups),
			InFooter:  onAdminTab(TabGroups),
			Run: func(m *App) tea.Cmd {
				if item, ok := m.groupsView.Selected(); ok {
					if gid, err := strconv.Atoi(item.ID); err == nil {
						return m.openGroupAttributesForm(gid)
					}
				}
				return nil
			},
		},
		{
			ID: "group.delete", Key: "d", FooterLabel: "del", MenuLabel: "Delete Group", PaletteTitle: "Delete Selected Group",
			Destructive: true, MenuGroup: 1, InContext: true, InPalette: true,
			Available: onAdminTab(TabGroups),
			KeyScope:  onTab(TabGroups),
			InFooter:  onAdminTab(TabGroups),
			Run: func(m *App) tea.Cmd {
				if ok, reason := m.canManageDirectory(); !ok {
					return m.toast.Show(reason, toast.KindWarn, defaultToastWindow)
				}
				return m.openDeleteGroupConfirm()
			},
		},
		{
			ID: "group.members", Key: "m", ExtraKeys: []string{"g"}, FooterLabel: "members", MenuLabel: "Manage Members", PaletteTitle: "Manage Group Members",
			MenuGroup: 0, InContext: true, InPalette: true,
			Available: onAdminTab(TabGroups),
			KeyScope:  onTab(TabGroups),
			InFooter:  onAdminTab(TabGroups),
			Run: func(m *App) tea.Cmd {
				if ok, reason := m.canManageDirectory(); !ok {
					return m.toast.Show(reason, toast.KindWarn, defaultToastWindow)
				}
				return m.openGroupMembersModal()
			},
		},

		// Schema tab actions.
		{
			ID: "schema.attr.new", Key: "n", FooterLabel: "new attr", MenuLabel: "New Attribute", PaletteTitle: "New Schema Attribute",
			MenuGroup: 0, InContext: true, InEmptyMenu: true, InPalette: true,
			Available: onAdminTab(TabSchema),
			KeyScope:  onTab(TabSchema),
			InFooter:  onAdminTab(TabSchema),
			Run: func(m *App) tea.Cmd {
				if ok, reason := m.canManageDirectory(); !ok {
					return m.toast.Show(reason, toast.KindWarn, defaultToastWindow)
				}
				return m.openCreateSchemaAttrForm()
			},
		},
		{
			ID: "schema.class.new", Key: "o", FooterLabel: "new class", MenuLabel: "New Object Class", PaletteTitle: "New LDAP Object Class",
			MenuGroup: 0, InContext: true, InEmptyMenu: true, InPalette: true,
			Available: onAdminTab(TabSchema),
			KeyScope:  onTab(TabSchema),
			InFooter:  onAdminTab(TabSchema),
			Run: func(m *App) tea.Cmd {
				if ok, reason := m.canManageDirectory(); !ok {
					return m.toast.Show(reason, toast.KindWarn, defaultToastWindow)
				}
				return m.openCreateSchemaClassForm()
			},
		},
		{
			ID: "schema.delete", Key: "d", FooterLabel: "del", MenuLabel: "Delete Schema Item", PaletteTitle: "Delete Selected Schema Item",
			Destructive: true, MenuGroup: 1, InContext: true, InPalette: true,
			Available: onAdminTab(TabSchema),
			KeyScope:  onTab(TabSchema),
			InFooter:  onAdminTab(TabSchema),
			Run: func(m *App) tea.Cmd {
				if ok, reason := m.canManageDirectory(); !ok {
					return m.toast.Show(reason, toast.KindWarn, defaultToastWindow)
				}
				return m.openDeleteSchemaItemConfirm()
			},
		},

		// Workspace global actions.
		{
			ID: "filter", Key: "/", FooterLabel: "filter", PaletteTitle: "Filter Current List",
			EmptyMenuLabel: "Filter",
			MenuLabelFn: func(m App) string {
				if !m.isAdmin() {
					return "Filter Users"
				}
				return "Filter " + m.activeTab.String()
			},
			MenuGroup: 1, InEmptyMenu: true, InPalette: true,
			Available: inWorkspace,
			InFooter:  func(m App) bool { return inWorkspace(m) && (m.isAdmin() || !m.isSelfService()) },
			Run:       func(m *App) tea.Cmd { return m.filter.Activate() },
		},
		{
			ID: "refresh", Key: "r", FooterLabel: "refresh", MenuLabel: "Refresh", PaletteTitle: "Refresh Data from LLDAP",
			MenuGroup: 1, InEmptyMenu: true, InPalette: true,
			InContext: true,
			ItemVisible: func(m App, _ directory.Item) bool {
				return !m.isAdmin()
			},
			Available: inWorkspace,
			InFooter:  func(m App) bool { return inWorkspace(m) && (!m.isAdmin() || m.activeTab == TabSchema) },
			Run: func(m *App) tea.Cmd {
				if !m.connected {
					return m.toast.Show("Demo mode — sign in to refresh live data", toast.KindWarn, defaultToastWindow)
				}
				m.statusMsg = "Refreshing..."
				return m.fetchDataCmd()
			},
		},
		{
			ID: "logs.toggle", Key: "~", PaletteTitleFn: func(m App) string {
				if m.logDrawer.IsOpen() {
					return "Hide Debug Log Drawer"
				}
				return "Show Debug Log Drawer"
			},
			InPalette: true, Available: inWorkspace,
			Run: func(m *App) tea.Cmd { m.logDrawer.Toggle(); return nil },
		},
		{
			ID: "logs.clear", PaletteTitle: "Clear Debug Logs",
			InPalette: true,
			Available: func(m App) bool { return inWorkspace(m) && m.logDrawer.IsOpen() },
			Run:       func(m *App) tea.Cmd { m.logDrawer.Clear(); return nil },
		},
		{
			ID: "theme.picker", Key: "T", FooterLabel: "themes", PaletteTitle: "Open Theme Picker",
			InPalette: true,
			Available: func(App) bool { return true },
			InFooter:  func(m App) bool { return inWorkspace(m) && !m.isAdmin() },
			Run:       func(m *App) tea.Cmd { m.openThemePicker(); return nil },
		},
		{
			ID: "theme.cycle", Key: "t", PaletteTitle: "Cycle Next Theme",
			InPalette: true,
			Available: func(App) bool { return true },
			KeyScope:  inWorkspace,
			Run: func(m *App) tea.Cmd {
				next := m.opts.Registry.Next(m.themeName)
				m.applyTheme(next)
				m.statusMsg = "Theme: " + next.DisplayName
				return tea.Batch(m.persistTheme(next.Name), m.toast.Show("Theme: "+next.DisplayName, toast.KindInfo, defaultToastWindow))
			},
		},
		{
			ID: "logout", Key: "L", FooterLabel: "logout", PaletteTitle: "Sign Out / Switch Server",
			InPalette: true, Available: inWorkspace,
			InFooter: func(m App) bool { return inWorkspace(m) && m.isSelfService() },
			Run: func(m *App) tea.Cmd {
				if m.connected {
					m.openConfirm(confirmLogoutID, "Sign out?", "Revoke this session token and return to the login screen.", func(a *App, confirmed bool) tea.Cmd {
						if !confirmed {
							return nil
						}
						return a.logoutCmd()
					})
				} else {
					m.mode = modeLogin
				}
				return nil
			},
		},
		{
			ID: "help.toggle", Key: "?", FooterLabel: "help",
			Available: inWorkspace, InFooter: inWorkspace,
			Run: func(m *App) tea.Cmd { m.help.ShowAll = !m.help.ShowAll; return nil },
		},
		{
			ID: "quit", Key: "q", ExtraKeys: []string{"ctrl+c"}, FooterLabel: "quit", PaletteTitle: "Quit lldap-tui",
			InPalette: true, Available: func(App) bool { return true }, InFooter: inWorkspace,
			Run: func(*App) tea.Cmd { return tea.Quit },
		},
	}
}

func (m App) footerActions() []footerAction {
	specs := workspaceActionSpecs()
	out := make([]footerAction, 0, 10)
	for _, spec := range specs {
		if spec.InFooter != nil && spec.InFooter(m) && spec.FooterLabel != "" {
			out = append(out, footerAction{
				ID:          spec.ID,
				Key:         spec.Key,
				Label:       spec.FooterLabel,
				Destructive: spec.Destructive,
			})
		}
	}
	return out
}

func (m App) contextMenuItems(hasItem bool, item directory.Item) []contextmenu.Item {
	specs := workspaceActionSpecs()
	var group0, group1 []contextmenu.Item
	for _, spec := range specs {
		if spec.Available != nil && !spec.Available(m) {
			continue
		}
		if hasItem {
			if !spec.InContext {
				continue
			}
			if spec.ItemVisible != nil && !spec.ItemVisible(m, item) {
				continue
			}
		} else {
			if !spec.InEmptyMenu {
				continue
			}
		}
		label := spec.MenuLabel
		if spec.MenuLabelFn != nil {
			label = spec.MenuLabelFn(m)
		}
		if !hasItem && spec.EmptyMenuLabel != "" {
			label = spec.EmptyMenuLabel
		}
		entry := contextmenu.Item{
			ID:          spec.ID,
			Label:       label,
			Shortcut:    spec.Key,
			Destructive: spec.Destructive,
		}
		if spec.MenuGroup == 0 {
			group0 = append(group0, entry)
		} else {
			group1 = append(group1, entry)
		}
	}
	// Preserve conventional desktop order: primary actions, separator, secondary/destructive.
	if len(group0) == 0 {
		return group1
	}
	if len(group1) == 0 {
		return group0
	}
	out := make([]contextmenu.Item, 0, len(group0)+1+len(group1))
	out = append(out, group0...)
	out = append(out, contextmenu.Item{Separator: true})
	out = append(out, group1...)
	return out
}

func (m App) paletteCommands() []palette.Command {
	specs := workspaceActionSpecs()
	cmds := make([]palette.Command, 0, len(specs)+len(m.opts.Config.Profiles))
	profilesInserted := false
	insertProfiles := func() {
		if profilesInserted {
			return
		}
		profilesInserted = true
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
	}

	for _, spec := range specs {
		if spec.ID == "theme.picker" {
			insertProfiles()
		}
		if !spec.InPalette {
			continue
		}
		if spec.Available != nil && !spec.Available(m) {
			continue
		}
		title := spec.PaletteTitle
		if spec.PaletteTitleFn != nil {
			title = spec.PaletteTitleFn(m)
		}
		cmds = append(cmds, palette.Command{
			ID:       spec.ID,
			Title:    title,
			Shortcut: spec.Key,
		})
	}
	insertProfiles()
	return cmds
}

func (m *App) executeCommand(id string) tea.Cmd {
	if name, ok := strings.CutPrefix(id, "profile:"); ok {
		return m.switchProfile(name)
	}
	for _, spec := range workspaceActionSpecs() {
		if spec.ID == id && spec.Run != nil {
			return spec.Run(m)
		}
	}
	return nil
}

func (m *App) matchWorkspaceAction(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	pressed := msg.String()
	for _, spec := range workspaceActionSpecs() {
		if spec.Run == nil {
			continue
		}
		if spec.KeyScope != nil {
			if !spec.KeyScope(*m) {
				continue
			}
		} else if spec.Available != nil && !spec.Available(*m) {
			continue
		}
		if pressed == spec.Key {
			return spec.Run(m), true
		}
		for _, extra := range spec.ExtraKeys {
			if pressed == extra {
				return spec.Run(m), true
			}
		}
	}
	return nil, false
}
