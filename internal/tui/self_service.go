package tui

import (
	"strings"

	"github.com/pixelrazor/lldap-tui/internal/lldap"
)

func (m App) effectiveUserID() string {
	if m.claims.User != "" {
		return m.claims.User
	}
	return m.currentUser
}

func (m App) isAdmin() bool {
	if !m.connected {
		return true
	}
	return m.claims.IsAdmin()
}

func (m App) isSelfService() bool {
	return m.connected && !m.claims.IsAdmin() && !m.claims.IsPasswordManager()
}

func (m App) isSelf(userID string) bool {
	return strings.EqualFold(m.effectiveUserID(), userID)
}

func (m App) canEditUser(userID string) (bool, string) {
	if m.isAdmin() || m.isSelf(userID) {
		return true, ""
	}
	return false, "Only administrators can edit other users"
}

func (m App) canManageDirectory() (bool, string) {
	if m.isAdmin() {
		return true, ""
	}
	return false, "Only administrators can perform this action"
}

func selfServiceGroups(u *lldap.User) []lldap.Group {
	if u == nil || len(u.Groups) == 0 {
		return nil
	}
	out := make([]lldap.Group, len(u.Groups))
	copy(out, u.Groups)
	return out
}
