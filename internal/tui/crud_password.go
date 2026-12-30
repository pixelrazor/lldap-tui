package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/pixelrazor/lldap-tui/internal/lldap"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/form"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/toast"
)

const (
	formPasswordPrefix = "user.password:"
	minPasswordLength  = 8
	maxPasswordBytes   = 4096
)

func userInGroup(u lldap.User, groupName string) bool {
	for _, g := range u.Groups {
		if strings.EqualFold(g.DisplayName, groupName) {
			return true
		}
	}
	return false
}

func (m *App) passwordChangePolicy(target lldap.User) (requiresOld bool, allowed bool, reason string) {
	if !m.connected {
		return false, true, ""
	}
	isSelf := strings.EqualFold(m.claims.User, target.ID) || (m.claims.User == "" && strings.EqualFold(m.currentUser, target.ID))
	switch {
	case m.claims.IsAdmin():
		return false, true, ""
	case isSelf:
		return true, true, ""
	case m.claims.IsPasswordManager():
		if userInGroup(target, lldap.GroupAdmin) {
			return false, false, "Password managers cannot change admin passwords"
		}
		return false, true, ""
	default:
		return false, false, "Only admins or password managers can change other users' passwords"
	}
}

func validateNewPassword(s string) error {
	if utf8.RuneCountInString(s) < minPasswordLength {
		return fmt.Errorf("password must be at least %d characters", minPasswordLength)
	}
	if len(s) > maxPasswordBytes {
		return fmt.Errorf("password must not exceed %d bytes", maxPasswordBytes)
	}
	return nil
}

func (m *App) openSetPasswordModal(userID string) tea.Cmd {
	target, ok := m.findUser(userID)
	if !ok {
		return m.toast.Show("User not found: "+userID, toast.KindWarn, defaultToastWindow)
	}
	requiresOld, allowed, reason := m.passwordChangePolicy(target)
	if !allowed {
		return m.toast.Show(reason, toast.KindWarn, defaultToastWindow)
	}

	var fields []form.FieldSpec
	if requiresOld {
		fields = append(fields, form.FieldSpec{
			Key:         "old_password",
			Label:       "Current Password",
			Placeholder: "current password",
			Required:    true,
			Password:    true,
		})
	}
	fields = append(fields,
		form.FieldSpec{
			Key:         "new_password",
			Label:       "New Password",
			Placeholder: "min 8 characters",
			Required:    true,
			Password:    true,
			Validate:    validateNewPassword,
		},
		form.FieldSpec{
			Key:         "confirm_password",
			Label:       "Confirm Password",
			Placeholder: "repeat new password",
			Required:    true,
			Password:    true,
		},
	)

	cmd := m.form.Open(formPasswordPrefix+target.ID, "Set Password: "+target.ID, "Update", fields)
	m.form.SetFormValidator(func(vals map[string]string) error {
		if vals["new_password"] != vals["confirm_password"] {
			return errors.New("passwords do not match")
		}
		return nil
	})
	return cmd
}

func (m *App) handlePasswordFormSubmit(msg form.SubmitMsg) tea.Cmd {
	userID := strings.TrimPrefix(msg.ID, formPasswordPrefix)
	newPW := msg.Values["new_password"]
	oldPW := msg.Values["old_password"]

	if !m.connected || m.opts.Client == nil {
		summary := "Password updated for " + userID + " (demo)"
		m.statusMsg = summary
		return m.toast.Show(summary, toast.KindInfo, defaultToastWindow)
	}

	client := m.opts.Client
	timeout := m.requestTimeout()
	if oldPW != "" {
		timeout *= 2 // ChangeOwnPassword runs two Argon2id handshakes plus logout.
	}
	gen := m.sessionGen
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		var err error
		if oldPW != "" {
			err = client.ChangeOwnPassword(ctx, userID, oldPW, newPW)
		} else {
			err = client.SetPassword(ctx, userID, newPW)
		}
		return mutationDoneMsg{summary: "Password updated for " + userID, err: err, sessionGen: gen}
	}
}
