// Package schema adapts [lldap.Schema] attributes into a [directory.Model].
package schema

import (
	"fmt"
	"strings"

	"github.com/pixelrazor/lldap-tui/internal/lldap"
	"github.com/pixelrazor/lldap-tui/internal/theme"
	"github.com/pixelrazor/lldap-tui/internal/tui/views/directory"
)

// New constructs a Schema [directory.Model].
func New(styles theme.Styles) directory.Model {
	return directory.New("Schema", "No matching attributes.", styles)
}

// BuildItems converts schema attributes matching query into [directory.Item] rows.
func BuildItems(s *lldap.Schema, query string) []directory.Item {
	if s == nil {
		return nil
	}
	q := strings.ToLower(strings.TrimSpace(query))
	var items []directory.Item
	appendAttrs := func(scope string, attrs []lldap.AttributeSchema) {
		for _, attr := range attrs {
			label := fmt.Sprintf("%s.%s (%s)", scope, attr.Name, attr.AttributeType)
			if q != "" && !strings.Contains(strings.ToLower(label), q) {
				continue
			}
			items = append(items, directory.Item{
				ID:    scope + "." + attr.Name,
				Label: label,
				Title: "Attribute Schema",
				Fields: []directory.Field{
					{Key: "Scope", Value: scope},
					{Key: "Name", Value: attr.Name},
					{Key: "Type", Value: attr.AttributeType},
					{Key: "List", Value: fmt.Sprintf("%t", attr.IsList)},
					{Key: "Visible", Value: fmt.Sprintf("%t", attr.IsVisible)},
					{Key: "Editable", Value: fmt.Sprintf("%t", attr.IsEditable)},
					{Key: "Hardcoded", Value: fmt.Sprintf("%t", attr.IsHardcoded)},
					{Key: "Readonly", Value: fmt.Sprintf("%t", attr.IsReadonly)},
				},
			})
		}
	}
	appendAttrs("user", s.UserSchema.Attributes)
	appendAttrs("group", s.GroupSchema.Attributes)
	return items
}
