package tui

import (
	"github.com/pixelrazor/lldap-tui/internal/lldap"
	"github.com/pixelrazor/lldap-tui/internal/theme"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/toast"
)

// LoginSuccessMsg is emitted by the login view once authentication succeeds.
type LoginSuccessMsg struct {
	URL      string
	Username string
	Tokens   lldap.AuthTokens
	Remember bool
	Client   *lldap.Client
}

// EnterDemoModeMsg switches the app from the login screen into demo mode.
type EnterDemoModeMsg struct{}

// LogoutRequestedMsg triggers the logout confirmation flow.
type LogoutRequestedMsg struct{}

// ThemePreviewMsg requests a temporary theme change during picker navigation.
type ThemePreviewMsg struct {
	Theme theme.Theme
}

// ThemeSelectedMsg commits the user's chosen [theme.Theme].
type ThemeSelectedMsg struct {
	Theme theme.Theme
}

// ThemeCancelledMsg cancels theme selection and restores the previous theme.
type ThemeCancelledMsg struct{}

// ToastMsg displays a transient notification via [toast.Model].
type ToastMsg struct {
	Text string
	Kind toast.Kind
}

// ConfirmResultMsg reports the outcome of a confirmation modal prompt.
type ConfirmResultMsg struct {
	ID        string
	Confirmed bool
}

// DataLoadedMsg delivers asynchronously fetched LLDAP directory data.
type DataLoadedMsg struct {
	Users      []lldap.User
	Groups     []lldap.Group
	Schema     *lldap.Schema
	Err        error
	sessionGen uint64
}

type sessionRefreshResultMsg struct {
	tokens     lldap.AuthTokens
	client     *lldap.Client
	err        error
	sessionGen uint64
}

type logoutDoneMsg struct {
	err error
}

type mutationDoneMsg struct {
	summary    string
	err        error
	refresh    bool
	sessionGen uint64
}
