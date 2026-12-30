package tui

import "github.com/pixelrazor/lldap-tui/internal/lldap"

func demoData() ([]lldap.User, []lldap.Group, *lldap.Schema) {
	admins := lldap.Group{ID: 1, DisplayName: "lldap_admin"}
	devs := lldap.Group{ID: 2, DisplayName: "developers"}
	u := []lldap.User{
		{
			ID:           "admin",
			Email:        "admin@example.com",
			DisplayName:  "Administrator",
			FirstName:    "Admin",
			LastName:     "User",
			CreationDate: "2026-01-15T10:00:00Z",
			UUID:         "00000000-0000-0000-0000-000000000001",
			Groups:       []lldap.Group{admins},
		},
		{
			ID:           "alice",
			Email:        "alice@example.com",
			DisplayName:  "Alice Chen",
			FirstName:    "Alice",
			LastName:     "Chen",
			CreationDate: "2026-03-22T14:30:00Z",
			UUID:         "00000000-0000-0000-0000-000000000002",
			Attributes: []lldap.AttributeValue{
				{Name: "department", Value: []string{"Engineering"}},
			},
			Groups: []lldap.Group{admins, devs},
		},
		{
			ID:           "bob",
			Email:        "bob@example.com",
			DisplayName:  "Bob Rivera",
			FirstName:    "Bob",
			LastName:     "Rivera",
			CreationDate: "2026-06-08T09:15:00Z",
			UUID:         "00000000-0000-0000-0000-000000000003",
			Groups:       []lldap.Group{devs},
		},
	}

	g := []lldap.Group{
		{
			ID:           1,
			DisplayName:  "lldap_admin",
			CreationDate: "2026-01-15T10:00:00Z",
			UUID:         "10000000-0000-0000-0000-000000000001",
			Users:        []lldap.User{u[0], u[1]},
		},
		{
			ID:           2,
			DisplayName:  "developers",
			CreationDate: "2026-02-01T12:00:00Z",
			UUID:         "10000000-0000-0000-0000-000000000002",
			Users:        []lldap.User{u[1], u[2]},
		},
	}

	s := &lldap.Schema{
		UserSchema: lldap.AttributeList{
			Attributes: []lldap.AttributeSchema{
				{Name: "mail", AttributeType: "STRING", IsVisible: true, IsEditable: true, IsHardcoded: true},
				{Name: "display_name", AttributeType: "STRING", IsVisible: true, IsEditable: true, IsHardcoded: true},
				{Name: "first_name", AttributeType: "STRING", IsVisible: true, IsEditable: true, IsHardcoded: true},
				{Name: "last_name", AttributeType: "STRING", IsVisible: true, IsEditable: true, IsHardcoded: true},
				{Name: "department", AttributeType: "STRING", IsVisible: true, IsEditable: true, IsHardcoded: false},
			},
			ExtraLdapObjectClasses: []string{"posixAccount"},
			LdapObjectClasses: []lldap.ObjectClassInfo{
				{ObjectClass: "person", IsHardcoded: true},
				{ObjectClass: "inetOrgPerson", IsHardcoded: true},
				{ObjectClass: "posixAccount", IsHardcoded: false},
			},
		},
		GroupSchema: lldap.AttributeList{
			Attributes: []lldap.AttributeSchema{
				{Name: "display_name", AttributeType: "STRING", IsVisible: true, IsEditable: true, IsHardcoded: true},
			},
			LdapObjectClasses: []lldap.ObjectClassInfo{
				{ObjectClass: "groupOfUniqueNames", IsHardcoded: true},
			},
		},
	}

	return u, g, s
}
