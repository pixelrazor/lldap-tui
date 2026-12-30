package tui

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/pixelrazor/lldap-tui/internal/lldap"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/form"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/multiselect"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/toast"
)

const (
	formGroupCreateID     = "group.create"
	formGroupEditPrefix   = "group.edit:"
	confirmGroupDelPrefix = "group.delete:"
	multiUserPrefix       = "members.user:"
	multiGroupPrefix      = "members.group:"
)

func (m *App) findGroup(groupID int) (lldap.Group, bool) {
	for _, g := range m.rawGroups {
		if g.ID == groupID {
			return g, true
		}
	}
	return lldap.Group{}, false
}

func (m *App) openCreateGroupForm() tea.Cmd {
	return m.form.Open(formGroupCreateID, "New Group", "Create", []form.FieldSpec{
		{Key: "display_name", Label: "Group Name", Placeholder: "engineering", Required: true},
	})
}

func (m *App) openEditGroupForm(groupID int) tea.Cmd {
	g, ok := m.findGroup(groupID)
	if !ok {
		return m.toast.Show(fmt.Sprintf("Group not found: %d", groupID), toast.KindWarn, defaultToastWindow)
	}
	if lldap.IsProtectedGroup(g.DisplayName) {
		return m.toast.Show("Built-in group "+g.DisplayName+" cannot be renamed", toast.KindWarn, defaultToastWindow)
	}
	return m.form.Open(formGroupEditPrefix+strconv.Itoa(g.ID), "Rename Group", "Save", []form.FieldSpec{
		{Key: "id", Label: "Group ID", Value: strconv.Itoa(g.ID), ReadOnly: true},
		{Key: "display_name", Label: "Group Name", Value: g.DisplayName, Required: true},
	})
}

func (m *App) openDeleteGroupConfirm() tea.Cmd {
	item, ok := m.groupsView.Selected()
	if !ok {
		return nil
	}
	groupID, err := strconv.Atoi(item.ID)
	if err != nil {
		return m.toast.Show("Invalid group ID: "+item.ID, toast.KindError, defaultToastWindow)
	}
	g, ok := m.findGroup(groupID)
	if !ok {
		return m.toast.Show("Group not found: "+item.ID, toast.KindWarn, defaultToastWindow)
	}
	if lldap.IsProtectedGroup(g.DisplayName) {
		return m.toast.Show("Built-in group "+g.DisplayName+" cannot be deleted", toast.KindWarn, defaultToastWindow)
	}
	m.confirm.Open(
		confirmGroupDelPrefix+strconv.Itoa(g.ID),
		"Delete group?",
		fmt.Sprintf("Permanently delete group %q? This cannot be undone.", g.DisplayName),
	)
	return nil
}

func (m *App) openUserMembershipsModal() tea.Cmd {
	item, ok := m.usersView.Selected()
	if !ok {
		return nil
	}
	u, ok := m.findUser(item.ID)
	if !ok {
		return m.toast.Show("User not found: "+item.ID, toast.KindWarn, defaultToastWindow)
	}
	memberOf := make(map[int]bool, len(u.Groups))
	for _, g := range u.Groups {
		memberOf[g.ID] = true
	}
	opts := make([]multiselect.Option, len(m.rawGroups))
	for i, g := range m.rawGroups {
		detail := ""
		if lldap.IsProtectedGroup(g.DisplayName) {
			detail = "(built-in)"
		}
		opts[i] = multiselect.Option{
			ID:       strconv.Itoa(g.ID),
			Label:    g.DisplayName,
			Detail:   detail,
			Selected: memberOf[g.ID],
		}
	}
	m.multi.Open(multiUserPrefix+u.ID, "Manage Groups", "User: "+u.ID, opts)
	return nil
}

func (m *App) openGroupMembersModal() tea.Cmd {
	item, ok := m.groupsView.Selected()
	if !ok {
		return nil
	}
	groupID, err := strconv.Atoi(item.ID)
	if err != nil {
		return m.toast.Show("Invalid group ID: "+item.ID, toast.KindError, defaultToastWindow)
	}
	g, ok := m.findGroup(groupID)
	if !ok {
		return m.toast.Show("Group not found: "+item.ID, toast.KindWarn, defaultToastWindow)
	}
	hasUser := make(map[string]bool, len(g.Users))
	for _, u := range g.Users {
		hasUser[u.ID] = true
	}
	opts := make([]multiselect.Option, len(m.rawUsers))
	for i, u := range m.rawUsers {
		opts[i] = multiselect.Option{
			ID:       u.ID,
			Label:    u.ID,
			Detail:   u.DisplayName,
			Selected: hasUser[u.ID],
		}
	}
	m.multi.Open(multiGroupPrefix+strconv.Itoa(g.ID), "Manage Members", "Group: "+g.DisplayName, opts)
	return nil
}

func (m *App) handleGroupFormSubmit(msg form.SubmitMsg) tea.Cmd {
	switch {
	case msg.ID == formGroupCreateID:
		name := msg.Values["display_name"]
		if !m.connected || m.opts.Client == nil {
			nextID := 1
			for _, g := range m.rawGroups {
				if g.ID >= nextID {
					nextID = g.ID + 1
				}
			}
			m.rawGroups = append(m.rawGroups, lldap.Group{
				ID:           nextID,
				DisplayName:  name,
				CreationDate: time.Now().UTC().Format(time.RFC3339),
			})
			m.refreshViewItems()
			m.statusMsg = "Created group " + name
			return m.toast.Show("Created group "+name, toast.KindInfo, defaultToastWindow)
		}
		client := m.opts.Client
		timeout := m.requestTimeout()
		gen := m.sessionGen
		return func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), timeout)
			defer cancel()
			_, err := client.CreateGroup(ctx, name)
			return mutationDoneMsg{summary: "Created group " + name, err: err, refresh: err == nil, sessionGen: gen}
		}

	case strings.HasPrefix(msg.ID, formGroupEditPrefix):
		groupID, err := strconv.Atoi(strings.TrimPrefix(msg.ID, formGroupEditPrefix))
		if err != nil {
			return m.toast.Show("Invalid group ID", toast.KindError, defaultToastWindow)
		}
		if g, ok := m.findGroup(groupID); ok && lldap.IsProtectedGroup(g.DisplayName) {
			return m.toast.Show("Built-in group "+g.DisplayName+" cannot be renamed", toast.KindWarn, defaultToastWindow)
		}
		name := msg.Values["display_name"]
		if lldap.IsProtectedGroup(name) {
			return m.toast.Show("Group name cannot use the reserved lldap_ prefix", toast.KindWarn, defaultToastWindow)
		}
		if !m.connected || m.opts.Client == nil {
			for i := range m.rawGroups {
				if m.rawGroups[i].ID == groupID {
					m.rawGroups[i].DisplayName = name
					break
				}
			}
			for ui := range m.rawUsers {
				for gi := range m.rawUsers[ui].Groups {
					if m.rawUsers[ui].Groups[gi].ID == groupID {
						m.rawUsers[ui].Groups[gi].DisplayName = name
					}
				}
			}
			m.refreshViewItems()
			m.statusMsg = "Renamed group to " + name
			return m.toast.Show("Renamed group to "+name, toast.KindInfo, defaultToastWindow)
		}
		client := m.opts.Client
		timeout := m.requestTimeout()
		gen := m.sessionGen
		input := lldap.UpdateGroupInput{ID: groupID, DisplayName: &name}
		return func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), timeout)
			defer cancel()
			err := client.UpdateGroup(ctx, input)
			return mutationDoneMsg{summary: "Renamed group to " + name, err: err, refresh: err == nil, sessionGen: gen}
		}
	}
	return nil
}

func (m *App) handleGroupDeleteConfirm(groupID int) tea.Cmd {
	if g, ok := m.findGroup(groupID); ok && lldap.IsProtectedGroup(g.DisplayName) {
		return m.toast.Show("Built-in group "+g.DisplayName+" cannot be deleted", toast.KindWarn, defaultToastWindow)
	}
	if !m.connected || m.opts.Client == nil {
		filtered := m.rawGroups[:0]
		for _, g := range m.rawGroups {
			if g.ID != groupID {
				filtered = append(filtered, g)
			}
		}
		m.rawGroups = filtered
		for ui := range m.rawUsers {
			groups := m.rawUsers[ui].Groups[:0]
			for _, g := range m.rawUsers[ui].Groups {
				if g.ID != groupID {
					groups = append(groups, g)
				}
			}
			m.rawUsers[ui].Groups = groups
		}
		m.refreshViewItems()
		summary := fmt.Sprintf("Deleted group %d", groupID)
		m.statusMsg = summary
		return m.toast.Show(summary, toast.KindInfo, defaultToastWindow)
	}
	client := m.opts.Client
	timeout := m.requestTimeout()
	gen := m.sessionGen
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		err := client.DeleteGroup(ctx, groupID)
		return mutationDoneMsg{summary: fmt.Sprintf("Deleted group %d", groupID), err: err, refresh: err == nil, sessionGen: gen}
	}
}

func (m *App) handleMembershipSubmit(msg multiselect.SubmitMsg) tea.Cmd {
	if len(msg.Added) == 0 && len(msg.Removed) == 0 {
		return nil
	}

	switch {
	case strings.HasPrefix(msg.ID, multiUserPrefix):
		userID := strings.TrimPrefix(msg.ID, multiUserPrefix)
		if !m.connected || m.opts.Client == nil {
			var appliedAdd, appliedRem int
			for _, rawID := range msg.Added {
				if gid, err := strconv.Atoi(rawID); err == nil {
					m.setMembershipDemo(userID, gid, true)
					appliedAdd++
				}
			}
			for _, rawID := range msg.Removed {
				if gid, err := strconv.Atoi(rawID); err == nil {
					m.setMembershipDemo(userID, gid, false)
					appliedRem++
				}
			}
			m.refreshViewItems()
			summary := fmt.Sprintf("Updated groups for %s (+%d / -%d)", userID, appliedAdd, appliedRem)
			m.statusMsg = summary
			return m.toast.Show(summary, toast.KindInfo, defaultToastWindow)
		}
		client := m.opts.Client
		timeout := m.requestTimeout()
		gen := m.sessionGen
		added := append([]string(nil), msg.Added...)
		removed := append([]string(nil), msg.Removed...)
		return func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), timeout)
			defer cancel()
			var appliedAdd, appliedRem int
			var errs []error
			for _, rawID := range added {
				gid, err := strconv.Atoi(rawID)
				if err != nil {
					errs = append(errs, fmt.Errorf("invalid group id %q: %w", rawID, err))
					continue
				}
				if err := client.AddUserToGroup(ctx, userID, gid); err != nil {
					errs = append(errs, fmt.Errorf("add to group %d: %w", gid, err))
					continue
				}
				appliedAdd++
			}
			for _, rawID := range removed {
				gid, err := strconv.Atoi(rawID)
				if err != nil {
					errs = append(errs, fmt.Errorf("invalid group id %q: %w", rawID, err))
					continue
				}
				if err := client.RemoveUserFromGroup(ctx, userID, gid); err != nil {
					errs = append(errs, fmt.Errorf("remove from group %d: %w", gid, err))
					continue
				}
				appliedRem++
			}
			summary := fmt.Sprintf("Updated groups for %s (+%d / -%d)", userID, appliedAdd, appliedRem)
			if len(errs) > 0 {
				return mutationDoneMsg{
					summary:    summary,
					err:        fmt.Errorf("partial membership update (+%d / -%d applied): %w", appliedAdd, appliedRem, errors.Join(errs...)),
					refresh:    appliedAdd+appliedRem > 0,
					sessionGen: gen,
				}
			}
			return mutationDoneMsg{summary: summary, refresh: true, sessionGen: gen}
		}

	case strings.HasPrefix(msg.ID, multiGroupPrefix):
		groupID, err := strconv.Atoi(strings.TrimPrefix(msg.ID, multiGroupPrefix))
		if err != nil {
			return m.toast.Show("Invalid group ID", toast.KindError, defaultToastWindow)
		}
		if !m.connected || m.opts.Client == nil {
			for _, userID := range msg.Added {
				m.setMembershipDemo(userID, groupID, true)
			}
			for _, userID := range msg.Removed {
				m.setMembershipDemo(userID, groupID, false)
			}
			m.refreshViewItems()
			summary := fmt.Sprintf("Updated members (+%d / -%d)", len(msg.Added), len(msg.Removed))
			m.statusMsg = summary
			return m.toast.Show(summary, toast.KindInfo, defaultToastWindow)
		}
		client := m.opts.Client
		timeout := m.requestTimeout()
		gen := m.sessionGen
		added := append([]string(nil), msg.Added...)
		removed := append([]string(nil), msg.Removed...)
		return func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), timeout)
			defer cancel()
			var appliedAdd, appliedRem int
			var errs []error
			for _, userID := range added {
				if err := client.AddUserToGroup(ctx, userID, groupID); err != nil {
					errs = append(errs, fmt.Errorf("add %s: %w", userID, err))
					continue
				}
				appliedAdd++
			}
			for _, userID := range removed {
				if err := client.RemoveUserFromGroup(ctx, userID, groupID); err != nil {
					errs = append(errs, fmt.Errorf("remove %s: %w", userID, err))
					continue
				}
				appliedRem++
			}
			summary := fmt.Sprintf("Updated members (+%d / -%d)", appliedAdd, appliedRem)
			if len(errs) > 0 {
				return mutationDoneMsg{
					summary:    summary,
					err:        fmt.Errorf("partial membership update (+%d / -%d applied): %w", appliedAdd, appliedRem, errors.Join(errs...)),
					refresh:    appliedAdd+appliedRem > 0,
					sessionGen: gen,
				}
			}
			return mutationDoneMsg{summary: summary, refresh: true, sessionGen: gen}
		}
	}
	return nil
}

func (m *App) setMembershipDemo(userID string, groupID int, add bool) {
	uIdx, gIdx := -1, -1
	for i := range m.rawUsers {
		if m.rawUsers[i].ID == userID {
			uIdx = i
			break
		}
	}
	for i := range m.rawGroups {
		if m.rawGroups[i].ID == groupID {
			gIdx = i
			break
		}
	}
	if uIdx < 0 || gIdx < 0 {
		return
	}

	if add {
		hasGroup := false
		for _, g := range m.rawUsers[uIdx].Groups {
			if g.ID == groupID {
				hasGroup = true
				break
			}
		}
		if !hasGroup {
			m.rawUsers[uIdx].Groups = append(m.rawUsers[uIdx].Groups, lldap.Group{
				ID:          m.rawGroups[gIdx].ID,
				DisplayName: m.rawGroups[gIdx].DisplayName,
			})
		}
		hasUser := false
		for _, u := range m.rawGroups[gIdx].Users {
			if u.ID == userID {
				hasUser = true
				break
			}
		}
		if !hasUser {
			m.rawGroups[gIdx].Users = append(m.rawGroups[gIdx].Users, lldap.User{
				ID:          m.rawUsers[uIdx].ID,
				DisplayName: m.rawUsers[uIdx].DisplayName,
				Email:       m.rawUsers[uIdx].Email,
			})
		}
		return
	}

	groups := m.rawUsers[uIdx].Groups[:0]
	for _, g := range m.rawUsers[uIdx].Groups {
		if g.ID != groupID {
			groups = append(groups, g)
		}
	}
	m.rawUsers[uIdx].Groups = groups

	users := m.rawGroups[gIdx].Users[:0]
	for _, u := range m.rawGroups[gIdx].Users {
		if u.ID != userID {
			users = append(users, u)
		}
	}
	m.rawGroups[gIdx].Users = users
}
