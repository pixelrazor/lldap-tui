// Package schema adapts [lldap.Schema] attributes and LDAP object classes into a [directory.Model].
package schema

import (
	"fmt"
	"slices"
	"strings"

	"github.com/pixelrazor/lldap-tui/internal/lldap"
	"github.com/pixelrazor/lldap-tui/internal/theme"
	"github.com/pixelrazor/lldap-tui/internal/tui/views/directory"
)

// New constructs a Schema [directory.Model].
func New(styles theme.Styles) directory.Model {
	return directory.New("Schema", "No matching attributes or object classes.", styles)
}

// BuildItems converts schema attributes and LDAP object classes matching query
// into [directory.Item] rows.
//
// Item IDs use the form "attr:<scope>:<name>" for attributes and
// "class:<scope>:<name>" for LDAP object classes.
func BuildItems(s *lldap.Schema, query string) []directory.Item {
	if s == nil {
		return nil
	}
	q := strings.ToLower(strings.TrimSpace(query))
	var items []directory.Item

	appendList := func(scope string, list lldap.AttributeList) {
		for _, attr := range list.Attributes {
			typeLabel := attr.AttributeType
			if attr.IsList {
				typeLabel += "[]"
			}
			label := fmt.Sprintf("%s.%s (%s)", scope, attr.Name, typeLabel)
			if !attr.IsHardcoded {
				label += " [custom]"
			}
			if q != "" && !strings.Contains(strings.ToLower(label), q) {
				continue
			}
			items = append(items, directory.Item{
				ID:    "attr:" + scope + ":" + attr.Name,
				Label: label,
				Title: "Attribute Schema",
				Fields: []directory.Field{
					{Key: "Scope", Value: scope},
					{Key: "Kind", Value: "Attribute"},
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

		seen := make([]string, 0, len(list.LdapObjectClasses)+len(list.ExtraLdapObjectClasses))
		appendClass := func(oc lldap.ObjectClassInfo) {
			seen = append(seen, oc.ObjectClass)
			label := fmt.Sprintf("%s class: %s", scope, oc.ObjectClass)
			if !oc.IsHardcoded {
				label += " [custom]"
			}
			if q != "" && !strings.Contains(strings.ToLower(label), q) {
				return
			}
			items = append(items, directory.Item{
				ID:    "class:" + scope + ":" + oc.ObjectClass,
				Label: label,
				Title: "LDAP Object Class",
				Fields: []directory.Field{
					{Key: "Scope", Value: scope},
					{Key: "Kind", Value: "LDAP Object Class"},
					{Key: "Name", Value: oc.ObjectClass},
					{Key: "Hardcoded", Value: fmt.Sprintf("%t", oc.IsHardcoded)},
				},
			})
		}

		for _, oc := range list.LdapObjectClasses {
			appendClass(oc)
		}
		for _, extra := range list.ExtraLdapObjectClasses {
			if !slices.Contains(seen, extra) {
				appendClass(lldap.ObjectClassInfo{ObjectClass: extra, IsHardcoded: false})
			}
		}
	}

	appendList("user", s.UserSchema)
	appendList("group", s.GroupSchema)
	return items
}
