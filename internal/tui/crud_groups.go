package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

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
	return m.openForm(formGroupCreateID, "New Group", "Create", []form.FieldSpec{
		{Key: "display_name", Label: "Group Name", Placeholder: "engineering", Required: true},
	}, func(a *App, vals map[string]string) tea.Cmd {
		return a.handleGroupFormSubmit(form.SubmitMsg{ID: formGroupCreateID, Values: vals})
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
	formID := formGroupEditPrefix + strconv.Itoa(g.ID)
	return m.openForm(formID, "Rename Group", "Save", []form.FieldSpec{
		{Key: "id", Label: "Group ID", Value: strconv.Itoa(g.ID), ReadOnly: true},
		{Key: "display_name", Label: "Group Name", Value: g.DisplayName, Required: true},
	}, func(a *App, vals map[string]string) tea.Cmd {
		return a.handleGroupFormSubmit(form.SubmitMsg{ID: formID, Values: vals})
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
	gid := g.ID
	m.openConfirm(
		confirmGroupDelPrefix+strconv.Itoa(gid),
		"Delete group?",
		fmt.Sprintf("Permanently delete group %q? This cannot be undone.", g.DisplayName),
		func(a *App, confirmed bool) tea.Cmd {
			if !confirmed {
				return nil
			}
			return a.handleGroupDeleteConfirm(gid)
		},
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
	m.openMulti(multiUserPrefix+u.ID, "Manage Groups", "User: "+u.ID, opts, func(a *App, msg multiselect.SubmitMsg) tea.Cmd {
		return a.handleMembershipSubmit(msg)
	})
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
	m.openMulti(multiGroupPrefix+strconv.Itoa(g.ID), "Manage Members", "Group: "+g.DisplayName, opts, func(a *App, msg multiselect.SubmitMsg) tea.Cmd {
		return a.handleMembershipSubmit(msg)
	})
	return nil
}

func (m *App) handleGroupFormSubmit(msg form.SubmitMsg) tea.Cmd {
	if msg.ID == formGroupCreateID {
		name := msg.Values["display_name"]
		return m.runMutation("Created group "+name, func(ctx context.Context, b DirectoryBackend) error {
			return b.CreateGroup(ctx, name)
		})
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
	input := lldap.UpdateGroupInput{ID: groupID, DisplayName: &name}
	return m.runMutation("Renamed group to "+name, func(ctx context.Context, b DirectoryBackend) error {
		return b.UpdateGroup(ctx, input)
	})
}

func (m *App) handleGroupDeleteConfirm(groupID int) tea.Cmd {
	if g, ok := m.findGroup(groupID); ok && lldap.IsProtectedGroup(g.DisplayName) {
		return m.toast.Show("Built-in group "+g.DisplayName+" cannot be deleted", toast.KindWarn, defaultToastWindow)
	}
	return m.runMutation(fmt.Sprintf("Deleted group %d", groupID), func(ctx context.Context, b DirectoryBackend) error {
		return b.DeleteGroup(ctx, groupID)
	})
}

type membershipChange struct {
	userID  string
	groupID int
	add     bool
}

func (m *App) applyMembershipChanges(label string, changes []membershipChange, parseErrs []error) tea.Cmd {
	backend := m.backend
	timeout := m.requestTimeout()
	gen := m.sessionGen
	return func() tea.Msg {
		if backend == nil {
			return mutationDoneMsg{summary: "Updated " + label, err: errors.New("not signed in"), sessionGen: gen}
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		var appliedAdd, appliedRem int
		errs := slices.Clone(parseErrs)
		for _, ch := range changes {
			var err error
			if ch.add {
				err = backend.AddUserToGroup(ctx, ch.userID, ch.groupID)
			} else {
				err = backend.RemoveUserFromGroup(ctx, ch.userID, ch.groupID)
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
