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

// BuildItems converts groups matching query into [directory.Item] rows.
func BuildItems(groups []lldap.Group, query string) []directory.Item {
	q := strings.ToLower(strings.TrimSpace(query))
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
