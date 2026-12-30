package tui

import (
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/pixelrazor/lldap-tui/internal/tui/components/contextmenu"
	"github.com/pixelrazor/lldap-tui/internal/tui/layout"
	"github.com/pixelrazor/lldap-tui/internal/tui/views/directory"
)

type footerAction struct {
	ID          string
	Key         string
	Label       string
	Destructive bool
}

func (m App) footerActions() []footerAction {
	if !m.isAdmin() {
		if m.isSelfService() {
			return []footerAction{
				{ID: "user.edit", Key: "e", Label: "edit"},
				{ID: "user.attrs", Key: "a", Label: "attrs"},
				{ID: "user.password", Key: "p", Label: "pass"},
				{ID: "refresh", Key: "r", Label: "refresh"},
				{ID: "theme.picker", Key: "T", Label: "themes"},
				{ID: "logout", Key: "L", Label: "logout"},
				{ID: "help.toggle", Key: "?", Label: "help"},
				{ID: "quit", Key: "q", Label: "quit"},
			}
		}
		return []footerAction{
			{ID: "user.edit", Key: "e", Label: "edit"},
			{ID: "user.password", Key: "p", Label: "pass"},
			{ID: "filter", Key: "/", Label: "filter"},
			{ID: "refresh", Key: "r", Label: "refresh"},
			{ID: "theme.picker", Key: "T", Label: "themes"},
			{ID: "help.toggle", Key: "?", Label: "help"},
			{ID: "quit", Key: "q", Label: "quit"},
		}
	}

	switch m.activeTab {
	case TabUsers:
		return []footerAction{
			{ID: "user.new", Key: "n", Label: "new"},
			{ID: "user.edit", Key: "e", Label: "edit"},
			{ID: "user.attrs", Key: "a", Label: "attrs"},
			{ID: "user.delete", Key: "d", Label: "del", Destructive: true},
			{ID: "user.groups", Key: "g", Label: "groups"},
			{ID: "user.password", Key: "p", Label: "pass"},
			{ID: "filter", Key: "/", Label: "filter"},
			{ID: "help.toggle", Key: "?", Label: "help"},
			{ID: "quit", Key: "q", Label: "quit"},
		}
	case TabGroups:
		return []footerAction{
			{ID: "group.new", Key: "n", Label: "new"},
			{ID: "group.edit", Key: "e", Label: "edit"},
			{ID: "group.attrs", Key: "a", Label: "attrs"},
			{ID: "group.delete", Key: "d", Label: "del", Destructive: true},
			{ID: "group.members", Key: "m", Label: "members"},
			{ID: "filter", Key: "/", Label: "filter"},
			{ID: "help.toggle", Key: "?", Label: "help"},
			{ID: "quit", Key: "q", Label: "quit"},
		}
	default:
		return []footerAction{
			{ID: "schema.attr.new", Key: "n", Label: "new attr"},
			{ID: "schema.class.new", Key: "o", Label: "new class"},
			{ID: "schema.delete", Key: "d", Label: "del", Destructive: true},
			{ID: "filter", Key: "/", Label: "filter"},
			{ID: "refresh", Key: "r", Label: "refresh"},
			{ID: "help.toggle", Key: "?", Label: "help"},
			{ID: "quit", Key: "q", Label: "quit"},
		}
	}
}

func (m App) renderFooterActions(width, y int) string {
	actions := m.footerActions()
	availW := max(width-2, 1) // StatusBar has Padding(0, 1).
	sep := m.styles.FooterSep.Render(" • ")
	sepW := lipgloss.Width(sep)
	ellipsis := m.styles.FooterSep.Render(" …")
	ellipsisW := lipgloss.Width(ellipsis)

	var b strings.Builder
	curX := 1
	usedW := 0

	for i, act := range actions {
		plain := act.Key + " " + act.Label
		chipW := lipgloss.Width(plain)
		addSep := i > 0
		needed := chipW
		if addSep {
			needed += sepW
		}
		reserve := 0
		if i < len(actions)-1 {
			reserve = ellipsisW
		}
		if usedW+needed+reserve > availW && i > 0 {
			b.WriteString(ellipsis)
			break
		}
		if addSep {
			b.WriteString(sep)
			curX += sepW
			usedW += sepW
		}

		zoneID := "footer.action." + act.ID
		var chip string
		if m.hoveredZone == zoneID {
			if act.Destructive {
				chip = m.styles.FooterDangerHover.Render(plain)
			} else {
				chip = m.styles.FooterHover.Render(plain)
			}
		} else {
			chip = m.styles.FooterKey.Render(act.Key) + m.styles.FooterDesc.Render(" "+act.Label)
		}
		b.WriteString(chip)
		if m.zones != nil {
			m.zones.Register(zoneID, layout.Rect{X: curX, Y: y, W: chipW, H: 1})
		}
		curX += chipW
		usedW += chipW
	}

	return m.styles.StatusBar.Width(width).Render(b.String())
}

func (m App) contextMenuItems(hasItem bool, item directory.Item) []contextmenu.Item {
	if !m.isAdmin() {
		if m.isSelfService() {
			if hasItem {
				return []contextmenu.Item{
					{ID: "user.edit", Label: "Edit Profile", Shortcut: "e"},
					{ID: "user.attrs", Label: "Attributes & Avatar", Shortcut: "a"},
					{ID: "user.password", Label: "Change Password", Shortcut: "p"},
					{Separator: true},
					{ID: "refresh", Label: "Refresh", Shortcut: "r"},
				}
			}
			return []contextmenu.Item{
				{ID: "refresh", Label: "Refresh", Shortcut: "r"},
			}
		}
		// Password manager role.
		if hasItem {
			items := make([]contextmenu.Item, 0, 5)
			if m.isSelf(item.ID) {
				items = append(items,
					contextmenu.Item{ID: "user.edit", Label: "Edit Profile", Shortcut: "e"},
					contextmenu.Item{ID: "user.attrs", Label: "Attributes & Avatar", Shortcut: "a"},
				)
			}
			items = append(items,
				contextmenu.Item{ID: "user.password", Label: "Change Password", Shortcut: "p"},
				contextmenu.Item{Separator: true},
				contextmenu.Item{ID: "refresh", Label: "Refresh", Shortcut: "r"},
			)
			return items
		}
		return []contextmenu.Item{
			{ID: "filter", Label: "Filter Users", Shortcut: "/"},
			{ID: "refresh", Label: "Refresh", Shortcut: "r"},
		}
	}

	switch m.activeTab {
	case TabUsers:
		if hasItem {
			return []contextmenu.Item{
				{ID: "user.edit", Label: "Edit User", Shortcut: "e"},
				{ID: "user.attrs", Label: "Attributes & Avatar", Shortcut: "a"},
				{ID: "user.groups", Label: "Manage Groups", Shortcut: "g"},
				{ID: "user.password", Label: "Change Password", Shortcut: "p"},
				{Separator: true},
				{ID: "user.new", Label: "New User", Shortcut: "n"},
				{ID: "user.delete", Label: "Delete User", Shortcut: "d", Destructive: true},
			}
		}
		return []contextmenu.Item{
			{ID: "user.new", Label: "New User", Shortcut: "n"},
			{ID: "filter", Label: "Filter Users", Shortcut: "/"},
			{ID: "refresh", Label: "Refresh", Shortcut: "r"},
		}

	case TabGroups:
		if hasItem {
			return []contextmenu.Item{
				{ID: "group.edit", Label: "Rename Group", Shortcut: "e"},
				{ID: "group.attrs", Label: "Group Attributes", Shortcut: "a"},
				{ID: "group.members", Label: "Manage Members", Shortcut: "m"},
				{Separator: true},
				{ID: "group.new", Label: "New Group", Shortcut: "n"},
				{ID: "group.delete", Label: "Delete Group", Shortcut: "d", Destructive: true},
			}
		}
		return []contextmenu.Item{
			{ID: "group.new", Label: "New Group", Shortcut: "n"},
			{ID: "filter", Label: "Filter Groups", Shortcut: "/"},
			{ID: "refresh", Label: "Refresh", Shortcut: "r"},
		}

	default: // TabSchema
		if hasItem {
			return []contextmenu.Item{
				{ID: "schema.attr.new", Label: "New Attribute", Shortcut: "n"},
				{ID: "schema.class.new", Label: "New Object Class", Shortcut: "o"},
				{Separator: true},
				{ID: "schema.delete", Label: "Delete Schema Item", Shortcut: "d", Destructive: true},
			}
		}
		return []contextmenu.Item{
			{ID: "schema.attr.new", Label: "New Attribute", Shortcut: "n"},
			{ID: "schema.class.new", Label: "New Object Class", Shortcut: "o"},
			{ID: "filter", Label: "Filter Schema", Shortcut: "/"},
			{ID: "refresh", Label: "Refresh", Shortcut: "r"},
		}
	}
}

func (m *App) openContextMenu(msg directory.ContextMenuMsg) {
	m.contextMenu.Open(msg.X, msg.Y, m.contextMenuItems(msg.HasItem, msg.Item))
}
