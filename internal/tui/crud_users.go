package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"github.com/pixelrazor/lldap-tui/internal/lldap"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/form"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/toast"
)

const (
	formUserCreateID     = "user.create"
	formUserEditID       = "user.edit"
	confirmUserDelPrefix = "user.delete:"
)

func validateUserID(s string) error {
	if strings.ContainsFunc(s, unicode.IsSpace) {
		return errors.New("username must not contain whitespace")
	}
	return nil
}

func (m *App) openCreateUserForm() tea.Cmd {
	return m.openForm(formUserCreateID, "New User", "Create", []form.FieldSpec{
		{Key: "id", Label: "Username", Placeholder: "jdoe", Required: true, Validate: validateUserID},
		{Key: "email", Label: "Email", Placeholder: "jdoe@example.com", Required: true},
		{Key: "display_name", Label: "Display Name", Placeholder: "Jane Doe"},
		{Key: "first_name", Label: "First Name", Placeholder: "Jane"},
		{Key: "last_name", Label: "Last Name", Placeholder: "Doe"},
	}, func(a *App, vals map[string]string) tea.Cmd {
		return a.handleUserFormSubmit(form.SubmitMsg{ID: formUserCreateID, Values: vals})
	})
}

func (m *App) findUser(userID string) (lldap.User, bool) {
	for _, u := range m.rawUsers {
		if u.ID == userID {
			return u, true
		}
	}
	return lldap.User{}, false
}

func (m *App) openEditUserForm(userID string) tea.Cmd {
	u, ok := m.findUser(userID)
	if !ok {
		return m.toast.Show("User not found: "+userID, toast.KindWarn, defaultToastWindow)
	}
	canEmail := m.canEditUserAttr("mail")
	canDisplay := m.canEditUserAttr("display_name")
	canFirst := m.canEditUserAttr("first_name")
	canLast := m.canEditUserAttr("last_name")
	if !canEmail && !canDisplay && !canFirst && !canLast {
		return m.toast.Show("No profile fields are editable for this account", toast.KindInfo, defaultToastWindow)
	}
	return m.openForm(formUserEditID, "Edit User", "Save", []form.FieldSpec{
		{Key: "id", Label: "Username", Value: u.ID, ReadOnly: true},
		{Key: "email", Label: "Email", Value: u.Email, Required: canEmail, ReadOnly: !canEmail},
		{Key: "display_name", Label: "Display Name", Value: u.DisplayName, ReadOnly: !canDisplay},
		{Key: "first_name", Label: "First Name", Value: u.FirstName, ReadOnly: !canFirst},
		{Key: "last_name", Label: "Last Name", Value: u.LastName, ReadOnly: !canLast},
	}, func(a *App, vals map[string]string) tea.Cmd {
		return a.handleUserFormSubmit(form.SubmitMsg{ID: formUserEditID, Values: vals})
	})
}

func (m *App) openDeleteUserConfirm() {
	item, ok := m.usersView.Selected()
	if !ok {
		return
	}
	userID := item.ID
	m.openConfirm(
		confirmUserDelPrefix+userID,
		"Delete user?",
		fmt.Sprintf("Permanently delete user %q? This cannot be undone.", userID),
		func(a *App, confirmed bool) tea.Cmd {
			if !confirmed {
				return nil
			}
			return a.handleUserDeleteConfirm(userID)
		},
	)
}

func (m *App) handleUserFormSubmit(msg form.SubmitMsg) tea.Cmd {
	switch msg.ID {
	case formUserCreateID:
		input := lldap.CreateUserInput{
			ID:          msg.Values["id"],
			Email:       msg.Values["email"],
			DisplayName: msg.Values["display_name"],
			FirstName:   msg.Values["first_name"],
			LastName:    msg.Values["last_name"],
		}
		return m.runMutation("Created user "+input.ID, func(ctx context.Context, b DirectoryBackend) error {
			return b.CreateUser(ctx, input)
		})

	case formUserEditID:
		id := msg.Values["id"]
		existing, hasExisting := m.findUser(id)
		email, hasEmail := msg.Values["email"]
		display, hasDisplay := msg.Values["display_name"]
		first, hasFirst := msg.Values["first_name"]
		last, hasLast := msg.Values["last_name"]
		input := lldap.UpdateUserInput{ID: id}
		if hasEmail && (!hasExisting || email != existing.Email) {
			input.Email = &email
		}
		if hasDisplay && (!hasExisting || display != existing.DisplayName) {
			input.DisplayName = &display
		}
		if hasFirst && (!hasExisting || first != existing.FirstName) {
			input.FirstName = &first
		}
		if hasLast && (!hasExisting || last != existing.LastName) {
			input.LastName = &last
		}
		if input.Email == nil && input.DisplayName == nil && input.FirstName == nil && input.LastName == nil {
			return m.toast.Show("No changes to save", toast.KindInfo, defaultToastWindow)
		}
		return m.runMutation("Updated user "+id, func(ctx context.Context, b DirectoryBackend) error {
			return b.UpdateUser(ctx, input)
		})
	}
	return nil
}

func (m *App) handleUserDeleteConfirm(userID string) tea.Cmd {
	return m.runMutation("Deleted user "+userID, func(ctx context.Context, b DirectoryBackend) error {
		return b.DeleteUser(ctx, userID)
	})
}
