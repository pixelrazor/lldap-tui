package tui

import "github.com/pixelrazor/lldap-tui/internal/lldap"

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
