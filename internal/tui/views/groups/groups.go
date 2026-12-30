// Package groups adapts [lldap.Group] records into a [directory.Model].
package groups

import (
	"fmt"
	"strings"

	"github.com/pixelrazor/lldap-tui/internal/lldap"
	"github.com/pixelrazor/lldap-tui/internal/theme"
	"github.com/pixelrazor/lldap-tui/internal/tui/views/directory"
)

// New constructs a Groups [directory.Model].
func New(styles theme.Styles) directory.Model {
	return directory.New("Groups", "No matching groups.", styles)
}

func isBuiltinGroupAttr(name string) bool {
	switch name {
	case "group_id", "display_name", "creation_date", "uuid":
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

// BuildItems converts groups matching query into [directory.Item] rows.
// When groupSchema is non-nil, custom JPEG_PHOTO attributes are rendered as
// compact size summaries rather than raw base64.
func BuildItems(groups []lldap.Group, groupSchema *lldap.AttributeList, query string) []directory.Item {
	q := strings.ToLower(strings.TrimSpace(query))
	var schemaByName map[string]lldap.AttributeSchema
	if groupSchema != nil {
		schemaByName = make(map[string]lldap.AttributeSchema, len(groupSchema.Attributes))
		for _, a := range groupSchema.Attributes {
			schemaByName[a.Name] = a
		}
	}
	items := make([]directory.Item, 0, len(groups))
	for _, g := range groups {
		if q != "" && !strings.Contains(strings.ToLower(g.DisplayName), q) {
			continue
		}
		members := make([]string, len(g.Users))
		for i, u := range g.Users {
			members[i] = u.ID
		}
		memberStr := "—"
		if len(members) > 0 {
			memberStr = strings.Join(members, ", ")
		}
		summaryOnly := len(g.Users) == 0 && g.CreationDate == "" && g.UUID == ""
		label := fmt.Sprintf("%s  [%d]", g.DisplayName, len(g.Users))
		fields := []directory.Field{
			{Key: "ID", Value: fmt.Sprintf("%d", g.ID)},
			{Key: "Display Name", Value: g.DisplayName},
		}
		if summaryOnly {
			label = g.DisplayName
		} else {
			fields = append(fields,
				directory.Field{Key: "Created", Value: g.CreationDate},
				directory.Field{Key: "UUID", Value: g.UUID},
				directory.Field{Key: "Members", Value: memberStr},
			)
			for _, attr := range g.Attributes {
				if isBuiltinGroupAttr(attr.Name) {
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
		}
		items = append(items, directory.Item{
			ID:     fmt.Sprintf("%d", g.ID),
			Label:  label,
			Title:  "Group Details",
			Fields: fields,
		})
	}
	return items
}
