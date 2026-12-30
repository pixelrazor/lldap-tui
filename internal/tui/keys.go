// Package tui implements the Bubble Tea v2 terminal interface for lldap-tui.
package tui

import "charm.land/bubbles/v2/key"

// KeyMap defines the keyboard bindings for the main application shell.
// It implements [charm.land/bubbles/v2/help.KeyMap].
type KeyMap struct {
	Up             key.Binding
	Down           key.Binding
	PrevTab        key.Binding
	NextTab        key.Binding
	TabUsers       key.Binding
	TabGroups      key.Binding
	TabSchema      key.Binding
	Filter         key.Binding
	Create         key.Binding
	NewObjectClass key.Binding
	Edit           key.Binding
	Attributes     key.Binding
	Delete         key.Binding
	Members        key.Binding
	SetPassword    key.Binding
	CycleTheme     key.Binding
	ThemePicker    key.Binding
	Refresh        key.Binding
	Logout         key.Binding
	CommandPalette key.Binding
	LogDrawer      key.Binding
	Help           key.Binding
	Quit           key.Binding
}

// DefaultKeyMap returns the default [KeyMap] bindings.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Up: key.NewBinding(
			key.WithKeys("k", "up"),
			key.WithHelp("↑/k", "up"),
		),
		Down: key.NewBinding(
			key.WithKeys("j", "down"),
			key.WithHelp("↓/j", "down"),
		),
		PrevTab: key.NewBinding(
			key.WithKeys("shift+tab", "h", "left"),
			key.WithHelp("shift+tab/h", "prev tab"),
		),
		NextTab: key.NewBinding(
			key.WithKeys("tab", "l", "right"),
			key.WithHelp("tab/l", "next tab"),
		),
		TabUsers: key.NewBinding(
			key.WithKeys("1"),
			key.WithHelp("1", "users"),
		),
		TabGroups: key.NewBinding(
			key.WithKeys("2"),
			key.WithHelp("2", "groups"),
		),
		TabSchema: key.NewBinding(
			key.WithKeys("3"),
			key.WithHelp("3", "schema"),
		),
		Filter: key.NewBinding(
			key.WithKeys("/"),
			key.WithHelp("/", "filter"),
		),
		Create: key.NewBinding(
			key.WithKeys("n"),
			key.WithHelp("n", "new"),
		),
		NewObjectClass: key.NewBinding(
			key.WithKeys("o"),
			key.WithHelp("o", "new class"),
		),
		Edit: key.NewBinding(
			key.WithKeys("e"),
			key.WithHelp("e", "edit"),
		),
		Attributes: key.NewBinding(
			key.WithKeys("a"),
			key.WithHelp("a", "attrs"),
		),
		Delete: key.NewBinding(
			key.WithKeys("d"),
			key.WithHelp("d", "del"),
		),
		Members: key.NewBinding(
			key.WithKeys("m", "g"),
			key.WithHelp("m", "members"),
		),
		SetPassword: key.NewBinding(
			key.WithKeys("p"),
			key.WithHelp("p", "pass"),
		),
		CycleTheme: key.NewBinding(
			key.WithKeys("t"),
			key.WithHelp("t", "cycle theme"),
		),
		ThemePicker: key.NewBinding(
			key.WithKeys("T"),
			key.WithHelp("T", "themes"),
		),
		Refresh: key.NewBinding(
			key.WithKeys("r"),
			key.WithHelp("r", "refresh"),
		),
		Logout: key.NewBinding(
			key.WithKeys("L"),
			key.WithHelp("L", "logout"),
		),
		CommandPalette: key.NewBinding(
			key.WithKeys("ctrl+p", ":"),
			key.WithHelp("ctrl+p", "commands"),
		),
		LogDrawer: key.NewBinding(
			key.WithKeys("~"),
			key.WithHelp("~", "logs"),
		),
		Help: key.NewBinding(
			key.WithKeys("?"),
			key.WithHelp("?", "help"),
		),
		Quit: key.NewBinding(
			key.WithKeys("q", "ctrl+c"),
			key.WithHelp("q", "quit"),
		),
	}
}

// ShortHelp returns a compact list of bindings for 80-column footer bars.
func (k KeyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.Create, k.Edit, k.Delete, k.Members, k.SetPassword, k.Filter, k.Help, k.Quit}
}

// contextualKeyMap adapts [KeyMap.ShortHelp] and [KeyMap.FullHelp] to the active tab and role.
type contextualKeyMap struct {
	KeyMap
	short []key.Binding
	full  [][]key.Binding
}

func (c contextualKeyMap) ShortHelp() []key.Binding  { return c.short }
func (c contextualKeyMap) FullHelp() [][]key.Binding { return c.full }

func (k KeyMap) forContext(tab Tab, admin, selfService bool) contextualKeyMap {
	userGroups := key.NewBinding(
		key.WithKeys("g", "m"),
		key.WithHelp("g", "groups"),
	)
	newAttr := key.NewBinding(
		key.WithKeys("n"),
		key.WithHelp("n", "new attr"),
	)

	if !admin {
		if selfService {
			return contextualKeyMap{
				KeyMap: k,
				short:  []key.Binding{k.Edit, k.Attributes, k.SetPassword, k.Refresh, k.ThemePicker, k.Logout, k.Help, k.Quit},
				full: [][]key.Binding{
					{k.Edit, k.Attributes, k.SetPassword, k.Refresh},
					{k.CommandPalette, k.LogDrawer, k.CycleTheme, k.ThemePicker, k.Logout, k.Help, k.Quit},
				},
			}
		}
		// Password managers only have the Users view (no Groups/Schema tabs),
		// but can browse/filter users and change passwords.
		return contextualKeyMap{
			KeyMap: k,
			short:  []key.Binding{k.Edit, k.SetPassword, k.Filter, k.Refresh, k.ThemePicker, k.Help, k.Quit},
			full: [][]key.Binding{
				{k.Up, k.Down, k.Filter},
				{k.Edit, k.SetPassword, k.Refresh},
				{k.CommandPalette, k.LogDrawer, k.CycleTheme, k.ThemePicker, k.Logout, k.Help, k.Quit},
			},
		}
	}

	var short []key.Binding
	var actions []key.Binding
	switch tab {
	case TabUsers:
		short = []key.Binding{k.Create, k.Edit, k.Attributes, k.Delete, userGroups, k.SetPassword, k.Filter, k.Help, k.Quit}
		actions = []key.Binding{k.Create, k.Edit, k.Attributes, k.Delete, userGroups, k.SetPassword}
	case TabGroups:
		short = []key.Binding{k.Create, k.Edit, k.Attributes, k.Delete, k.Members, k.Filter, k.Help, k.Quit}
		actions = []key.Binding{k.Create, k.Edit, k.Attributes, k.Delete, k.Members}
	default:
		short = []key.Binding{newAttr, k.NewObjectClass, k.Delete, k.Filter, k.Refresh, k.Help, k.Quit}
		actions = []key.Binding{newAttr, k.NewObjectClass, k.Delete}
	}

	return contextualKeyMap{
		KeyMap: k,
		short:  short,
		full: [][]key.Binding{
			{k.Up, k.Down, k.PrevTab, k.NextTab},
			{k.TabUsers, k.TabGroups, k.TabSchema, k.Filter},
			actions,
			{k.CommandPalette, k.LogDrawer, k.Refresh, k.CycleTheme, k.ThemePicker, k.Logout, k.Help, k.Quit},
		},
	}
}

// FullHelp returns grouped bindings for expanded help mode.
func (k KeyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.Up, k.Down, k.PrevTab, k.NextTab},
		{k.TabUsers, k.TabGroups, k.TabSchema, k.Filter},
		{k.Create, k.Edit, k.Attributes, k.Delete, k.Members, k.SetPassword},
		{k.CommandPalette, k.LogDrawer, k.Refresh, k.CycleTheme, k.ThemePicker, k.Logout, k.Help, k.Quit},
	}
}
