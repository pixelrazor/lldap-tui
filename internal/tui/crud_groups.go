package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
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
	if msg.ID == formGroupCreateID {
		name := msg.Values["display_name"]
		if m.isDemo() {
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
			return m.notifyInfo("Created group " + name)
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
	}

	rawID, ok := strings.CutPrefix(msg.ID, formGroupEditPrefix)
	if !ok {
		return nil
	}
	groupID, err := strconv.Atoi(rawID)
	if err != nil {
		return m.toast.Show("Invalid group ID", toast.KindError, defaultToastWindow)
	}
	if g, found := m.findGroup(groupID); found && lldap.IsProtectedGroup(g.DisplayName) {
		return m.toast.Show("Built-in group "+g.DisplayName+" cannot be renamed", toast.KindWarn, defaultToastWindow)
	}
	name := msg.Values["display_name"]
	if lldap.IsProtectedGroup(name) {
		return m.toast.Show("Group name cannot use the reserved lldap_ prefix", toast.KindWarn, defaultToastWindow)
	}
	if m.isDemo() {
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
		return m.notifyInfo("Renamed group to " + name)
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

func (m *App) handleGroupDeleteConfirm(groupID int) tea.Cmd {
	if g, ok := m.findGroup(groupID); ok && lldap.IsProtectedGroup(g.DisplayName) {
		return m.toast.Show("Built-in group "+g.DisplayName+" cannot be deleted", toast.KindWarn, defaultToastWindow)
	}
	if m.isDemo() {
		m.rawGroups = slices.DeleteFunc(m.rawGroups, func(g lldap.Group) bool { return g.ID == groupID })
		for ui := range m.rawUsers {
			m.rawUsers[ui].Groups = slices.DeleteFunc(m.rawUsers[ui].Groups, func(g lldap.Group) bool { return g.ID == groupID })
		}
		m.refreshViewItems()
		return m.notifyInfo(fmt.Sprintf("Deleted group %d", groupID))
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

type membershipChange struct {
	userID  string
	groupID int
	add     bool
}

func (m *App) applyMembershipChanges(label string, changes []membershipChange, parseErrs []error) tea.Cmd {
	if m.isDemo() {
		var added, removed int
		for _, ch := range changes {
			m.setMembershipDemo(ch.userID, ch.groupID, ch.add)
			if ch.add {
				added++
			} else {
				removed++
			}
		}
		m.refreshViewItems()
		return m.notifyInfo(fmt.Sprintf("Updated %s (+%d / -%d)", label, added, removed))
	}

	client := m.opts.Client
	timeout := m.requestTimeout()
	gen := m.sessionGen
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		var appliedAdd, appliedRem int
		errs := slices.Clone(parseErrs)
		for _, ch := range changes {
			var err error
			if ch.add {
				err = client.AddUserToGroup(ctx, ch.userID, ch.groupID)
			} else {
				err = client.RemoveUserFromGroup(ctx, ch.userID, ch.groupID)
			}
			if err != nil {
				op := "remove"
				if ch.add {
					op = "add"
				}
				errs = append(errs, fmt.Errorf("%s %s/%d: %w", op, ch.userID, ch.groupID, err))
				continue
			}
			if ch.add {
				appliedAdd++
			} else {
				appliedRem++
			}
		}
		summary := fmt.Sprintf("Updated %s (+%d / -%d)", label, appliedAdd, appliedRem)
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

func (m *App) handleMembershipSubmit(msg multiselect.SubmitMsg) tea.Cmd {
	if len(msg.Added) == 0 && len(msg.Removed) == 0 {
		return nil
	}

	if userID, ok := strings.CutPrefix(msg.ID, multiUserPrefix); ok {
		var changes []membershipChange
		var parseErrs []error
		collect := func(ids []string, add bool) {
			for _, rawID := range ids {
				gid, err := strconv.Atoi(rawID)
				if err != nil {
					parseErrs = append(parseErrs, fmt.Errorf("invalid group id %q: %w", rawID, err))
					continue
				}
				changes = append(changes, membershipChange{userID: userID, groupID: gid, add: add})
			}
		}
		collect(msg.Added, true)
		collect(msg.Removed, false)
		return m.applyMembershipChanges("groups for "+userID, changes, parseErrs)
	}

	if rawGID, ok := strings.CutPrefix(msg.ID, multiGroupPrefix); ok {
		groupID, err := strconv.Atoi(rawGID)
		if err != nil {
			return m.toast.Show("Invalid group ID", toast.KindError, defaultToastWindow)
		}
		changes := make([]membershipChange, 0, len(msg.Added)+len(msg.Removed))
		for _, userID := range msg.Added {
			changes = append(changes, membershipChange{userID: userID, groupID: groupID, add: true})
		}
		for _, userID := range msg.Removed {
			changes = append(changes, membershipChange{userID: userID, groupID: groupID, add: false})
		}
		return m.applyMembershipChanges("members", changes, nil)
	}

	return nil
}

func (m *App) setMembershipDemo(userID string, groupID int, add bool) {
	uIdx := slices.IndexFunc(m.rawUsers, func(u lldap.User) bool { return u.ID == userID })
	gIdx := slices.IndexFunc(m.rawGroups, func(g lldap.Group) bool { return g.ID == groupID })
	if uIdx < 0 || gIdx < 0 {
		return
	}

	if add {
		if !slices.ContainsFunc(m.rawUsers[uIdx].Groups, func(g lldap.Group) bool { return g.ID == groupID }) {
			m.rawUsers[uIdx].Groups = append(m.rawUsers[uIdx].Groups, lldap.Group{
				ID:          m.rawGroups[gIdx].ID,
				DisplayName: m.rawGroups[gIdx].DisplayName,
			})
		}
		if !slices.ContainsFunc(m.rawGroups[gIdx].Users, func(u lldap.User) bool { return u.ID == userID }) {
			m.rawGroups[gIdx].Users = append(m.rawGroups[gIdx].Users, lldap.User{
				ID:          m.rawUsers[uIdx].ID,
				DisplayName: m.rawUsers[uIdx].DisplayName,
				Email:       m.rawUsers[uIdx].Email,
			})
		}
		return
	}

	m.rawUsers[uIdx].Groups = slices.DeleteFunc(m.rawUsers[uIdx].Groups, func(g lldap.Group) bool { return g.ID == groupID })
	m.rawGroups[gIdx].Users = slices.DeleteFunc(m.rawGroups[gIdx].Users, func(u lldap.User) bool { return u.ID == userID })
}
