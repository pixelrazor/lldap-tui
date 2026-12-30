// Package users adapts [lldap.User] records into a [directory.Model].
package users

import (
	"fmt"
	"strings"

	"github.com/pixelrazor/lldap-tui/internal/lldap"
	"github.com/pixelrazor/lldap-tui/internal/theme"
	"github.com/pixelrazor/lldap-tui/internal/tui/views/directory"
)

// New constructs a Users [directory.Model].
func New(styles theme.Styles) directory.Model {
	return directory.New("Users", "No matching users.", styles)
}

func isBuiltinUserAttr(name string) bool {
	switch name {
	case "user_id", "mail", "display_name", "first_name", "last_name", "creation_date", "uuid":
		return true
	default:
		return false
	}
}

func formatAvatarSummary(values []string) string {
	if len(values) == 0 || values[0] == "" {
		return "—"
	}
	approxBytes := (len(values[0]) * 3) / 4
	if approxBytes >= 1024 {
		return fmt.Sprintf("Set (%d KB)", approxBytes/1024)
	}
	return fmt.Sprintf("Set (%d B)", approxBytes)
}

// BuildItems converts users matching query into [directory.Item] rows.
func BuildItems(users []lldap.User, query string) []directory.Item {
	q := strings.ToLower(strings.TrimSpace(query))
	items := make([]directory.Item, 0, len(users))
	for _, u := range users {
		label := u.ID
		if u.DisplayName != "" {
			label = fmt.Sprintf("%s  (%s)", u.ID, u.DisplayName)
		}
		if q != "" && !strings.Contains(strings.ToLower(u.ID+" "+u.DisplayName+" "+u.Email), q) {
			continue
		}
		groups := make([]string, len(u.Groups))
		for i, g := range u.Groups {
			groups[i] = g.DisplayName
		}
		groupStr := "—"
		if len(groups) > 0 {
			groupStr = strings.Join(groups, ", ")
		}
		fields := []directory.Field{
			{Key: "ID", Value: u.ID},
			{Key: "Display Name", Value: u.DisplayName},
			{Key: "Email", Value: u.Email},
			{Key: "First Name", Value: u.FirstName},
			{Key: "Last Name", Value: u.LastName},
			{Key: "Created", Value: u.CreationDate},
			{Key: "UUID", Value: u.UUID},
			{Key: "Groups", Value: groupStr},
		}
		hasAvatar := false
		for _, attr := range u.Attributes {
			if isBuiltinUserAttr(attr.Name) {
				continue
			}
			if attr.Name == "avatar" {
				hasAvatar = true
				fields = append(fields, directory.Field{Key: "Avatar", Value: formatAvatarSummary(attr.Value)})
				continue
			}
			val := "—"
			if len(attr.Value) > 0 {
				val = strings.Join(attr.Value, ", ")
			}
			fields = append(fields, directory.Field{Key: attr.Name, Value: val})
		}
		if !hasAvatar && u.Avatar != "" {
			fields = append(fields, directory.Field{Key: "Avatar", Value: formatAvatarSummary([]string{u.Avatar})})
		}
		items = append(items, directory.Item{
			ID:     u.ID,
			Label:  label,
			Title:  "User Details",
			Fields: fields,
		})
	}
	return items
}
