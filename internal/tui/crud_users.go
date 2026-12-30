package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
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
	return m.form.Open(formUserCreateID, "New User", "Create", []form.FieldSpec{
		{Key: "id", Label: "Username", Placeholder: "jdoe", Required: true, Validate: validateUserID},
		{Key: "email", Label: "Email", Placeholder: "jdoe@example.com", Required: true},
		{Key: "display_name", Label: "Display Name", Placeholder: "Jane Doe"},
		{Key: "first_name", Label: "First Name", Placeholder: "Jane"},
		{Key: "last_name", Label: "Last Name", Placeholder: "Doe"},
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
	return m.form.Open(formUserEditID, "Edit User", "Save", []form.FieldSpec{
		{Key: "id", Label: "Username", Value: u.ID, ReadOnly: true},
		{Key: "email", Label: "Email", Value: u.Email, Required: canEmail, ReadOnly: !canEmail},
		{Key: "display_name", Label: "Display Name", Value: u.DisplayName, ReadOnly: !canDisplay},
		{Key: "first_name", Label: "First Name", Value: u.FirstName, ReadOnly: !canFirst},
		{Key: "last_name", Label: "Last Name", Value: u.LastName, ReadOnly: !canLast},
	})
}

func (m *App) openDeleteUserConfirm() {
	item, ok := m.usersView.Selected()
	if !ok {
		return
	}
	m.confirm.Open(
		confirmUserDelPrefix+item.ID,
		"Delete user?",
		fmt.Sprintf("Permanently delete user %q? This cannot be undone.", item.ID),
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
		if m.isDemo() {
			if _, exists := m.findUser(input.ID); exists {
				return m.toast.Show("User already exists: "+input.ID, toast.KindError, defaultToastWindow)
			}
			m.rawUsers = append(m.rawUsers, lldap.User{
				ID:           input.ID,
				Email:        input.Email,
				DisplayName:  input.DisplayName,
				FirstName:    input.FirstName,
				LastName:     input.LastName,
				CreationDate: time.Now().UTC().Format(time.RFC3339),
			})
			m.refreshViewItems()
			return m.notifyInfo("Created user " + input.ID)
		}
		client := m.opts.Client
		timeout := m.requestTimeout()
		gen := m.sessionGen
		return func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), timeout)
			defer cancel()
			_, err := client.CreateUser(ctx, input)
			return mutationDoneMsg{summary: "Created user " + input.ID, err: err, refresh: err == nil, sessionGen: gen}
		}

	case formUserEditID:
		id := msg.Values["id"]
		existing, hasExisting := m.findUser(id)
		email, hasEmail := msg.Values["email"]
		display, hasDisplay := msg.Values["display_name"]
		first, hasFirst := msg.Values["first_name"]
		last, hasLast := msg.Values["last_name"]
		if m.isDemo() {
			for i := range m.rawUsers {
				if m.rawUsers[i].ID == id {
					if hasEmail {
						m.rawUsers[i].Email = email
					}
					if hasDisplay {
						m.rawUsers[i].DisplayName = display
					}
					if hasFirst {
						m.rawUsers[i].FirstName = first
					}
					if hasLast {
						m.rawUsers[i].LastName = last
					}
					break
				}
			}
			m.refreshViewItems()
			return m.notifyInfo("Updated user " + id)
		}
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
		client := m.opts.Client
		timeout := m.requestTimeout()
		gen := m.sessionGen
		return func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), timeout)
			defer cancel()
			err := client.UpdateUser(ctx, input)
			return mutationDoneMsg{summary: "Updated user " + id, err: err, refresh: err == nil, sessionGen: gen}
		}
	}
	return nil
}

func (m *App) handleUserDeleteConfirm(userID string) tea.Cmd {
	if m.isDemo() {
		m.rawUsers = slices.DeleteFunc(m.rawUsers, func(u lldap.User) bool { return u.ID == userID })
		for gi := range m.rawGroups {
			m.rawGroups[gi].Users = slices.DeleteFunc(m.rawGroups[gi].Users, func(u lldap.User) bool { return u.ID == userID })
		}
		m.refreshViewItems()
		return m.notifyInfo("Deleted user " + userID)
	}
	client := m.opts.Client
	timeout := m.requestTimeout()
	gen := m.sessionGen
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		err := client.DeleteUser(ctx, userID)
		return mutationDoneMsg{summary: "Deleted user " + userID, err: err, refresh: err == nil, sessionGen: gen}
	}
}
