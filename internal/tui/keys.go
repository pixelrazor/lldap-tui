// Package tui implements the Bubble Tea v2 terminal interface for lldap-tui.
package tui

import "charm.land/bubbles/v2/key"

// KeyMap defines the keyboard bindings for the main application shell.
// It implements [charm.land/bubbles/v2/help.KeyMap].
type KeyMap struct {
	Up          key.Binding
	Down        key.Binding
	PrevTab     key.Binding
	NextTab     key.Binding
	TabUsers    key.Binding
	TabGroups   key.Binding
	TabSchema   key.Binding
	Filter      key.Binding
	Create      key.Binding
	Edit        key.Binding
	Delete      key.Binding
	Members     key.Binding
	SetPassword key.Binding
	CycleTheme  key.Binding
	ThemePicker key.Binding
	Refresh     key.Binding
	Logout      key.Binding
	Help        key.Binding
	Quit        key.Binding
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
		Edit: key.NewBinding(
			key.WithKeys("e"),
			key.WithHelp("e", "edit"),
		),
		Delete: key.NewBinding(
			key.WithKeys("d"),
			key.WithHelp("d", "delete"),
		),
		Members: key.NewBinding(
			key.WithKeys("m"),
			key.WithHelp("m", "members"),
		),
		SetPassword: key.NewBinding(
			key.WithKeys("p"),
			key.WithHelp("p", "password"),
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

// ShortHelp returns a compact list of bindings for the footer bar.
func (k KeyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.Up, k.Down, k.Create, k.Edit, k.Delete, k.Members, k.SetPassword, k.Filter, k.Help, k.Quit}
}

// FullHelp returns grouped bindings for expanded help mode.
func (k KeyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.Up, k.Down, k.PrevTab, k.NextTab},
		{k.TabUsers, k.TabGroups, k.TabSchema, k.Filter},
		{k.Create, k.Edit, k.Delete, k.Members, k.SetPassword},
		{k.Refresh, k.CycleTheme, k.ThemePicker, k.Logout, k.Help, k.Quit},
	}
}
