package tui

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/pixelrazor/lldap-tui/internal/avatar"
	"github.com/pixelrazor/lldap-tui/internal/lldap"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/form"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/toast"
)

const (
	formUserAttrsPrefix  = "attrs.user:"
	formGroupAttrsPrefix = "attrs.group:"
)

func parseAttributeInput(attr lldap.AttributeSchema, raw string) ([]string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	var parts []string
	if attr.IsList {
		for _, seg := range strings.Split(trimmed, ",") {
			if s := strings.TrimSpace(seg); s != "" {
				parts = append(parts, s)
			}
		}
		if len(parts) == 0 {
			return nil, nil
		}
	} else {
		parts = []string{trimmed}
	}

	out := make([]string, len(parts))
	for i, v := range parts {
		switch attr.AttributeType {
		case lldap.AttributeTypeInteger:
			if _, err := strconv.ParseInt(v, 10, 64); err != nil {
				return nil, fmt.Errorf("%s must be a 64-bit integer (got %q)", attr.Name, v)
			}
			out[i] = v
		case lldap.AttributeTypeDateTime:
			if t, err := time.Parse(time.RFC3339, v); err == nil {
				out[i] = t.UTC().Format(time.RFC3339)
			} else if t, err := time.Parse(time.DateOnly, v); err == nil {
				out[i] = t.UTC().Format(time.RFC3339)
			} else {
				return nil, fmt.Errorf("%s must be RFC 3339 or YYYY-MM-DD (got %q)", attr.Name, v)
			}
		case lldap.AttributeTypeJPEGPhoto:
			b64, err := avatar.LoadJPEGBase64(v)
			if err != nil {
				return nil, err
			}
			out[i] = b64
		default:
			out[i] = v
		}
	}
	return out, nil
}

func placeholderForAttr(attr lldap.AttributeSchema) string {
	var base string
	switch attr.AttributeType {
	case lldap.AttributeTypeInteger:
		base = "integer"
	case lldap.AttributeTypeDateTime:
		base = "YYYY-MM-DD or RFC3339"
	case lldap.AttributeTypeJPEGPhoto:
		base = "path/to/image (jpg/png/gif/webp, blank keeps)"
	default:
		base = "value"
	}
	if attr.IsList {
		return base + " (comma-separated)"
	}
	return base
}

func attrValuesMap(attrs []lldap.AttributeValue) map[string][]string {
	m := make(map[string][]string, len(attrs))
	for _, a := range attrs {
		m[a.Name] = a.Value
	}
	return m
}

func hasNonEmptyValue(values []string) bool {
	for _, v := range values {
		if v != "" {
			return true
		}
	}
	return false
}

// canEditUserAttr reports whether the signed-in user may edit the named user
// attribute according to LLDAP's schema rules:
// (isAdmin || (isVisible && isEditable)) && !isReadonly.
// If the schema has not been loaded or does not define name, it defaults to true
// and relies on server-side enforcement.
func (m *App) canEditUserAttr(name string) bool {
	attr, ok := m.findSchemaAttr("user", name)
	if !ok {
		return true
	}
	if attr.IsReadonly {
		return false
	}
	if m.isAdmin() {
		return true
	}
	return attr.IsVisible && attr.IsEditable
}

func (m *App) customUserAttrSchemas() []lldap.AttributeSchema {
	if m.rawSchema == nil {
		return nil
	}
	admin := m.isAdmin()
	var out []lldap.AttributeSchema
	for _, attr := range m.rawSchema.UserSchema.Attributes {
		if lldap.IsManagedUserAttribute(attr.Name) || attr.IsReadonly {
			continue
		}
		if !admin && (!attr.IsVisible || !attr.IsEditable) {
			continue
		}
		out = append(out, attr)
	}
	return out
}

func (m *App) customGroupAttrSchemas() []lldap.AttributeSchema {
	if m.rawSchema == nil {
		return nil
	}
	var out []lldap.AttributeSchema
	for _, attr := range m.rawSchema.GroupSchema.Attributes {
		if lldap.IsCoreGroupAttribute(attr.Name) || attr.IsReadonly {
			continue
		}
		out = append(out, attr)
	}
	return out
}

func (m *App) userHasAvatar(u lldap.User) bool {
	if u.Avatar != "" {
		return true
	}
	for _, a := range u.Attributes {
		if a.Name == "avatar" && len(a.Value) > 0 && a.Value[0] != "" {
			return true
		}
	}
	return false
}

func (m *App) openUserAttributesForm(userID string) tea.Cmd {
	if allowed, reason := m.canEditUser(userID); !allowed {
		return m.toast.Show(reason, toast.KindWarn, defaultToastWindow)
	}
	u, ok := m.findUser(userID)
	if !ok {
		return m.toast.Show("User not found: "+userID, toast.KindWarn, defaultToastWindow)
	}

	existing := attrValuesMap(u.Attributes)
	schemas := m.customUserAttrSchemas()
	fields := make([]form.FieldSpec, 0, len(schemas)*2+2)

	for _, attr := range schemas {
		val := ""
		if attr.AttributeType != lldap.AttributeTypeJPEGPhoto {
			val = strings.Join(existing[attr.Name], ", ")
		}
		schemaCopy := attr
		fields = append(fields, form.FieldSpec{
			Key:         "attr." + attr.Name,
			Label:       fmt.Sprintf("%s (%s)", attr.Name, attr.AttributeType),
			Value:       val,
			Placeholder: placeholderForAttr(attr),
			Validate: func(s string) error {
				_, err := parseAttributeInput(schemaCopy, s)
				return err
			},
		})
		if attr.AttributeType == lldap.AttributeTypeJPEGPhoto && hasNonEmptyValue(existing[attr.Name]) {
			fields = append(fields, form.FieldSpec{
				Key:      "clear." + attr.Name,
				Label:    fmt.Sprintf("Remove current %s", attr.Name),
				Checkbox: true,
				Value:    "false",
			})
		}
	}

	if m.canEditUserAttr("avatar") {
		fields = append(fields, form.FieldSpec{
			Key:         "avatar_path",
			Label:       "Avatar Image Path",
			Placeholder: "/path/to/image (jpg/png/gif/webp, blank keeps)",
			Validate: func(s string) error {
				if strings.TrimSpace(s) == "" {
					return nil
				}
				_, err := avatar.LoadJPEGBase64(s)
				return err
			},
		})
		if m.userHasAvatar(u) {
			fields = append(fields, form.FieldSpec{
				Key:      "clear_avatar",
				Label:    "Remove current avatar",
				Checkbox: true,
				Value:    "false",
			})
		}
	}

	if len(fields) == 0 {
		return m.toast.Show("No editable attributes available for this account", toast.KindInfo, defaultToastWindow)
	}

	return m.form.Open(formUserAttrsPrefix+userID, "Attributes & Avatar: "+userID, "Save", fields)
}

func (m *App) openGroupAttributesForm(groupID int) tea.Cmd {
	if allowed, reason := m.canManageDirectory(); !allowed {
		return m.toast.Show(reason, toast.KindWarn, defaultToastWindow)
	}
	g, ok := m.findGroup(groupID)
	if !ok {
		return m.toast.Show(fmt.Sprintf("Group not found: %d", groupID), toast.KindWarn, defaultToastWindow)
	}

	schemas := m.customGroupAttrSchemas()
	if len(schemas) == 0 {
		return m.toast.Show("No custom group attributes defined — add one in the Schema tab", toast.KindInfo, defaultToastWindow)
	}

	existing := attrValuesMap(g.Attributes)
	fields := make([]form.FieldSpec, 0, len(schemas)*2)
	for _, attr := range schemas {
		val := ""
		if attr.AttributeType != lldap.AttributeTypeJPEGPhoto {
			val = strings.Join(existing[attr.Name], ", ")
		}
		schemaCopy := attr
		fields = append(fields, form.FieldSpec{
			Key:         "attr." + attr.Name,
			Label:       fmt.Sprintf("%s (%s)", attr.Name, attr.AttributeType),
			Value:       val,
			Placeholder: placeholderForAttr(attr),
			Validate: func(s string) error {
				_, err := parseAttributeInput(schemaCopy, s)
				return err
			},
		})
		if attr.AttributeType == lldap.AttributeTypeJPEGPhoto && hasNonEmptyValue(existing[attr.Name]) {
			fields = append(fields, form.FieldSpec{
				Key:      "clear." + attr.Name,
				Label:    fmt.Sprintf("Remove current %s", attr.Name),
				Checkbox: true,
				Value:    "false",
			})
		}
	}

	return m.form.Open(fmt.Sprintf("%s%d", formGroupAttrsPrefix, groupID), "Attributes: "+g.DisplayName, "Save", fields)
}

func diffCustomAttributes(schemas []lldap.AttributeSchema, existing map[string][]string, values map[string]string) (insert []lldap.AttributeValueInput, remove []string, err error) {
	for _, attr := range schemas {
		raw := values["attr."+attr.Name]
		parsed, parseErr := parseAttributeInput(attr, raw)
		if parseErr != nil {
			return nil, nil, parseErr
		}
		prev := existing[attr.Name]
		if len(parsed) == 0 {
			if attr.AttributeType == lldap.AttributeTypeJPEGPhoto {
				if values["clear."+attr.Name] == "true" && hasNonEmptyValue(prev) {
					remove = append(remove, attr.Name)
				}
			} else if len(prev) > 0 {
				remove = append(remove, attr.Name)
			}
			continue
		}
		if !slices.Equal(parsed, prev) {
			insert = append(insert, lldap.AttributeValueInput{Name: attr.Name, Value: parsed})
		}
	}
	return insert, remove, nil
}

func applyDemoAttributes(current []lldap.AttributeValue, insert []lldap.AttributeValueInput, remove []string) []lldap.AttributeValue {
	out := slices.DeleteFunc(slices.Clone(current), func(a lldap.AttributeValue) bool {
		return slices.Contains(remove, a.Name)
	})
	for _, ins := range insert {
		replaced := false
		for i := range out {
			if out[i].Name == ins.Name {
				out[i].Value = ins.Value
				replaced = true
				break
			}
		}
		if !replaced {
			out = append(out, lldap.AttributeValue{Name: ins.Name, Value: ins.Value})
		}
	}
	return out
}

func (m *App) handleAttributesFormSubmit(msg form.SubmitMsg) tea.Cmd {
	switch {
	case strings.HasPrefix(msg.ID, formUserAttrsPrefix):
		userID := strings.TrimPrefix(msg.ID, formUserAttrsPrefix)
		u, ok := m.findUser(userID)
		if !ok {
			return m.toast.Show("User not found: "+userID, toast.KindWarn, defaultToastWindow)
		}
		insert, remove, err := diffCustomAttributes(m.customUserAttrSchemas(), attrValuesMap(u.Attributes), msg.Values)
		if err != nil {
			return m.toast.Show(err.Error(), toast.KindError, defaultToastWindow)
		}

		var avatarPtr *string
		clearAvatar := msg.Values["clear_avatar"] == "true"
		if avatarPath := strings.TrimSpace(msg.Values["avatar_path"]); avatarPath != "" {
			b64, loadErr := avatar.LoadJPEGBase64(avatarPath)
			if loadErr != nil {
				return m.toast.Show(loadErr.Error(), toast.KindError, defaultToastWindow)
			}
			avatarPtr = &b64
		} else if clearAvatar {
			remove = append(remove, "avatar")
		}

		if len(insert) == 0 && len(remove) == 0 && avatarPtr == nil {
			return m.toast.Show("No attribute changes to save", toast.KindInfo, defaultToastWindow)
		}

		if m.isDemo() {
			for i := range m.rawUsers {
				if m.rawUsers[i].ID == userID {
					m.rawUsers[i].Attributes = applyDemoAttributes(m.rawUsers[i].Attributes, insert, remove)
					if avatarPtr != nil {
						m.rawUsers[i].Avatar = *avatarPtr
					} else if clearAvatar {
						m.rawUsers[i].Avatar = ""
					}
					break
				}
			}
			m.refreshViewItems()
			return m.notifyInfo("Updated attributes for " + userID)
		}

		input := lldap.UpdateUserInput{
			ID:               userID,
			Avatar:           avatarPtr,
			RemoveAttributes: remove,
			InsertAttributes: insert,
		}
		client := m.opts.Client
		timeout := m.requestTimeout()
		gen := m.sessionGen
		return func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), timeout)
			defer cancel()
			err := client.UpdateUser(ctx, input)
			return mutationDoneMsg{summary: "Updated attributes for " + userID, err: err, refresh: err == nil, sessionGen: gen}
		}

	case strings.HasPrefix(msg.ID, formGroupAttrsPrefix):
		gid, err := strconv.Atoi(strings.TrimPrefix(msg.ID, formGroupAttrsPrefix))
		if err != nil {
			return nil
		}
		g, ok := m.findGroup(gid)
		if !ok {
			return m.toast.Show(fmt.Sprintf("Group not found: %d", gid), toast.KindWarn, defaultToastWindow)
		}
		insert, remove, err := diffCustomAttributes(m.customGroupAttrSchemas(), attrValuesMap(g.Attributes), msg.Values)
		if err != nil {
			return m.toast.Show(err.Error(), toast.KindError, defaultToastWindow)
		}
		if len(insert) == 0 && len(remove) == 0 {
			return m.toast.Show("No attribute changes to save", toast.KindInfo, defaultToastWindow)
		}

		if m.isDemo() {
			for i := range m.rawGroups {
				if m.rawGroups[i].ID == gid {
					m.rawGroups[i].Attributes = applyDemoAttributes(m.rawGroups[i].Attributes, insert, remove)
					break
				}
			}
			m.refreshViewItems()
			return m.notifyInfo("Updated attributes for " + g.DisplayName)
		}

		input := lldap.UpdateGroupInput{
			ID:               gid,
			RemoveAttributes: remove,
			InsertAttributes: insert,
		}
		client := m.opts.Client
		timeout := m.requestTimeout()
		gen := m.sessionGen
		return func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), timeout)
			defer cancel()
			err := client.UpdateGroup(ctx, input)
			return mutationDoneMsg{summary: "Updated attributes for " + g.DisplayName, err: err, refresh: err == nil, sessionGen: gen}
		}
	}
	return nil
}
