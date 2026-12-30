package tui

import (
	"context"
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/pixelrazor/lldap-tui/internal/lldap"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/form"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/toast"
	"github.com/pixelrazor/lldap-tui/internal/tui/views/login"
)

const (
	formResetStep1ID = "reset.step1"
	formResetStep2ID = "reset.step2"
)

type resetSettingsMsg struct {
	url      string
	username string
	enabled  bool
	err      error
}

type resetStep1DoneMsg struct {
	url string
	err error
}

type resetDoneMsg struct {
	userID string
	err    error
}

func (m *App) handleResetRequested(msg login.ResetRequestedMsg) tea.Cmd {
	rawURL := strings.TrimSpace(msg.URL)
	if rawURL == "" {
		rawURL = m.currentURL
	}
	if rawURL == "" {
		m.loginView.SetNotice("Enter a server URL first to reset your password.", true)
		return m.toast.Show("Enter a server URL first to reset your password", toast.KindWarn, defaultToastWindow)
	}
	normalizedURL, err := lldap.ValidateBaseURL(rawURL)
	if err != nil {
		m.loginView.SetError(err.Error())
		return m.toast.Show(err.Error(), toast.KindError, defaultToastWindow)
	}
	m.loginView.SetResetBusy(true)
	timeout := m.requestTimeout()
	username := strings.TrimSpace(msg.Username)
	logger := m.opts.Logger
	return func() tea.Msg {
		if logger != nil {
			logger.Debug("checking server password reset settings", "url", normalizedURL)
		}
		client := lldap.NewClient(normalizedURL, lldap.WithTimeout(timeout))
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		settings, err := client.GetSettings(ctx)
		return resetSettingsMsg{
			url:      normalizedURL,
			username: username,
			enabled:  settings.PasswordResetEnabled,
			err:      err,
		}
	}
}

func (m *App) openResetStep1Form(url, username string) tea.Cmd {
	cmd := m.openForm(formResetStep1ID, "Reset Password (Step 1/2)", "Continue", []form.FieldSpec{
		{Key: "url", Label: "Server URL", Value: url, ReadOnly: true},
		{Key: "username", Label: "Username or Email", Value: username, Placeholder: "alice or alice@example.com"},
		{Key: "token", Label: "Reset Token (if you already have one)", Placeholder: "optional — skips email step", Password: true},
	}, func(a *App, vals map[string]string) tea.Cmd {
		return a.handleResetFormSubmit(form.SubmitMsg{ID: formResetStep1ID, Values: vals})
	})
	m.form.SetFormValidator(func(vals map[string]string) error {
		if strings.TrimSpace(vals["username"]) == "" && vals["token"] == "" {
			return errors.New("enter a username/email or an existing reset token")
		}
		return nil
	})
	return cmd
}

func (m *App) openResetStep2Form(url, token string) tea.Cmd {
	cmd := m.openForm(formResetStep2ID, "Reset Password (Step 2/2)", "Set New Password", []form.FieldSpec{
		{Key: "url", Label: "Server URL", Value: url, ReadOnly: true},
		{Key: "token", Label: "Reset Token", Value: token, Placeholder: "token from email", Required: true, Password: true},
		{Key: "new_password", Label: "New Password", Placeholder: "min 8 characters", Required: true, Password: true, Validate: validateNewPassword},
		{Key: "confirm_password", Label: "Confirm Password", Placeholder: "repeat new password", Required: true, Password: true},
	}, func(a *App, vals map[string]string) tea.Cmd {
		return a.handleResetFormSubmit(form.SubmitMsg{ID: formResetStep2ID, Values: vals})
	})
	m.form.SetFormValidator(validatePasswordMatch)
	return cmd
}

func (m *App) handleResetFormSubmit(msg form.SubmitMsg) tea.Cmd {
	normalizedURL, err := lldap.ValidateBaseURL(msg.Values["url"])
	if err != nil {
		return m.toast.Show(err.Error(), toast.KindError, defaultToastWindow)
	}
	timeout := m.requestTimeout()

	switch msg.ID {
	case formResetStep1ID:
		if token := msg.Values["token"]; token != "" {
			return m.openResetStep2Form(normalizedURL, token)
		}
		username := msg.Values["username"]
		return func() tea.Msg {
			client := lldap.NewClient(normalizedURL, lldap.WithTimeout(timeout))
			ctx, cancel := context.WithTimeout(context.Background(), timeout)
			defer cancel()
			err := client.RequestPasswordReset(ctx, username)
			return resetStep1DoneMsg{url: normalizedURL, err: err}
		}

	case formResetStep2ID:
		token := msg.Values["token"]
		newPW := msg.Values["new_password"]
		return func() tea.Msg {
			client := lldap.NewClient(normalizedURL, lldap.WithTimeout(timeout))
			ctx, cancel := context.WithTimeout(context.Background(), timeout)
			defer cancel()
			info, err := client.ValidateResetToken(ctx, token)
			if err != nil {
				return resetDoneMsg{err: err}
			}
			if info.Token == "" || info.UserID == "" {
				return resetDoneMsg{err: errors.New("server returned an incomplete reset token response")}
			}
			err = client.SetPasswordWithToken(ctx, info.Token, info.UserID, newPW)
			return resetDoneMsg{userID: info.UserID, err: err}
		}
	}
	return nil
}
