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

func formatPhotoSummary(values []string) string {
	count := 0
	approxBytes := 0
	for _, v := range values {
		if v == "" {
			continue
		}
		count++
		approxBytes += (len(v) * 3) / 4
	}
	if count == 0 {
		return "—"
	}
	if count == 1 {
		if approxBytes >= 1024 {
			return fmt.Sprintf("Set (%d KB)", approxBytes/1024)
		}
		return fmt.Sprintf("Set (%d B)", approxBytes)
	}
	if approxBytes >= 1024 {
		return fmt.Sprintf("%d images (%d KB total)", count, approxBytes/1024)
	}
	return fmt.Sprintf("%d images (%d B total)", count, approxBytes)
}

// BuildItems converts users matching query into [directory.Item] rows.
// When userSchema is non-nil, custom JPEG_PHOTO attributes are rendered as
// compact size summaries rather than raw base64.
func BuildItems(users []lldap.User, userSchema *lldap.AttributeList, query string) []directory.Item {
	q := strings.ToLower(strings.TrimSpace(query))
	var schemaByName map[string]lldap.AttributeSchema
	if userSchema != nil {
		schemaByName = make(map[string]lldap.AttributeSchema, len(userSchema.Attributes))
		for _, a := range userSchema.Attributes {
			schemaByName[a.Name] = a
		}
	}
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
				fields = append(fields, directory.Field{Key: "Avatar", Value: formatPhotoSummary(attr.Value)})
				continue
			}
			isPhoto := (attr.Schema != nil && attr.Schema.AttributeType == lldap.AttributeTypeJPEGPhoto) ||
				schemaByName[attr.Name].AttributeType == lldap.AttributeTypeJPEGPhoto
			if isPhoto {
				fields = append(fields, directory.Field{Key: attr.Name, Value: formatPhotoSummary(attr.Value)})
				continue
			}
			val := "—"
			if len(attr.Value) > 0 {
				val = strings.Join(attr.Value, ", ")
			}
			fields = append(fields, directory.Field{Key: attr.Name, Value: val})
		}
		if !hasAvatar && u.Avatar != "" {
			fields = append(fields, directory.Field{Key: "Avatar", Value: formatPhotoSummary([]string{u.Avatar})})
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
