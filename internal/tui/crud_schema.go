package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/pixelrazor/lldap-tui/internal/lldap"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/form"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/toast"
)

const (
	formSchemaAttrCreateID      = "schema.attr.create"
	formSchemaClassCreateID     = "schema.class.create"
	confirmSchemaAttrDelPrefix  = "schema.attr.delete:"
	confirmSchemaClassDelPrefix = "schema.class.delete:"
)

func parseSchemaItemID(id string) (kind, scope, name string, ok bool) {
	parts := strings.SplitN(id, ":", 3)
	if len(parts) != 3 {
		return "", "", "", false
	}
	if (parts[0] != "attr" && parts[0] != "class") || (parts[1] != "user" && parts[1] != "group") || parts[2] == "" {
		return "", "", "", false
	}
	return parts[0], parts[1], parts[2], true
}

func (m *App) selectedSchemaScope() string {
	item, ok := m.schemaView.Selected()
	if !ok {
		return "user"
	}
	if _, scope, _, valid := parseSchemaItemID(item.ID); valid {
		return scope
	}
	return "user"
}

func (m *App) schemaListForScope(scope string) *lldap.AttributeList {
	if m.rawSchema == nil {
		return nil
	}
	if scope == "group" {
		return &m.rawSchema.GroupSchema
	}
	return &m.rawSchema.UserSchema
}

func (m *App) findSchemaAttr(scope, name string) (lldap.AttributeSchema, bool) {
	list := m.schemaListForScope(scope)
	if list == nil {
		return lldap.AttributeSchema{}, false
	}
	for _, a := range list.Attributes {
		if a.Name == name {
			return a, true
		}
	}
	return lldap.AttributeSchema{}, false
}

func (m *App) findSchemaObjectClass(scope, name string) (lldap.ObjectClassInfo, bool) {
	list := m.schemaListForScope(scope)
	if list == nil {
		return lldap.ObjectClassInfo{}, false
	}
	for _, oc := range list.LdapObjectClasses {
		if oc.ObjectClass == name {
			return oc, true
		}
	}
	if slices.Contains(list.ExtraLdapObjectClasses, name) {
		return lldap.ObjectClassInfo{ObjectClass: name, IsHardcoded: false}, true
	}
	return lldap.ObjectClassInfo{}, false
}

func validateCreateSchemaAttr(values map[string]string) error {
	scope := values["scope"]
	isVisible := values["is_visible"] == "true"
	isEditable := values["is_editable"] == "true"
	if scope == "group" && isEditable {
		return errors.New("group attributes cannot be edited by regular users")
	}
	if isEditable && !isVisible {
		return errors.New("editable attributes must also be visible to users")
	}
	return nil
}

func (m *App) openCreateSchemaAttrForm() tea.Cmd {
	cmd := m.openForm(formSchemaAttrCreateID, "New Schema Attribute", "Create", []form.FieldSpec{
		{Key: "scope", Label: "Scope", Options: []string{"user", "group"}, Value: m.selectedSchemaScope()},
		{Key: "name", Label: "Attribute Name", Placeholder: "department", Required: true, Validate: lldap.ValidateAttributeName},
		{Key: "type", Label: "Attribute Type", Options: []string{
			lldap.AttributeTypeString,
			lldap.AttributeTypeInteger,
			lldap.AttributeTypeDateTime,
			lldap.AttributeTypeJPEGPhoto,
		}, Value: lldap.AttributeTypeString},
		{Key: "is_list", Label: "Multi-value list", Checkbox: true, Value: "false"},
		{Key: "is_visible", Label: "Visible to users", Checkbox: true, Value: "true"},
		{Key: "is_editable", Label: "Editable by users (user scope only)", Checkbox: true, Value: "false"},
	}, func(a *App, vals map[string]string) tea.Cmd {
		return a.handleSchemaFormSubmit(form.SubmitMsg{ID: formSchemaAttrCreateID, Values: vals})
	})
	m.form.SetFormValidator(validateCreateSchemaAttr)
	return cmd
}

func (m *App) openCreateSchemaClassForm() tea.Cmd {
	return m.openForm(formSchemaClassCreateID, "New LDAP Object Class", "Add", []form.FieldSpec{
		{Key: "scope", Label: "Scope", Options: []string{"user", "group"}, Value: m.selectedSchemaScope()},
		{Key: "name", Label: "Object Class Name", Placeholder: "posixAccount", Required: true, Validate: lldap.ValidateAttributeName},
	}, func(a *App, vals map[string]string) tea.Cmd {
		return a.handleSchemaFormSubmit(form.SubmitMsg{ID: formSchemaClassCreateID, Values: vals})
	})
}

func (m *App) openDeleteSchemaItemConfirm() tea.Cmd {
	item, ok := m.schemaView.Selected()
	if !ok {
		return nil
	}
	kind, scope, name, valid := parseSchemaItemID(item.ID)
	if !valid {
		return nil
	}

	switch kind {
	case "attr":
		if attr, found := m.findSchemaAttr(scope, name); found && (attr.IsHardcoded || attr.IsReadonly) {
			return m.toast.Show(fmt.Sprintf("Built-in %s attribute %q cannot be deleted", scope, name), toast.KindWarn, defaultToastWindow)
		}
		confirmID := confirmSchemaAttrDelPrefix + scope + ":" + name
		m.openConfirm(
			confirmID,
			"Delete attribute?",
			fmt.Sprintf("Permanently remove %s attribute %q and all stored values?", scope, name),
			func(a *App, confirmed bool) tea.Cmd {
				if !confirmed {
					return nil
				}
				return a.handleSchemaDeleteConfirm(confirmID)
			},
		)
	case "class":
		if oc, found := m.findSchemaObjectClass(scope, name); found && oc.IsHardcoded {
			return m.toast.Show(fmt.Sprintf("Built-in %s object class %q cannot be removed", scope, name), toast.KindWarn, defaultToastWindow)
		}
		confirmID := confirmSchemaClassDelPrefix + scope + ":" + name
		m.openConfirm(
			confirmID,
			"Remove object class?",
			fmt.Sprintf("Remove extra LDAP object class %q from %s schema?", name, scope),
			func(a *App, confirmed bool) tea.Cmd {
				if !confirmed {
					return nil
				}
				return a.handleSchemaDeleteConfirm(confirmID)
			},
		)
	}
	return nil
}

func (m *App) handleSchemaFormSubmit(msg form.SubmitMsg) tea.Cmd {
	scope := msg.Values["scope"]
	if scope != "group" {
		scope = "user"
	}
	name := msg.Values["name"]

	switch msg.ID {
	case formSchemaAttrCreateID:
		if err := validateCreateSchemaAttr(msg.Values); err != nil {
			return m.toast.Show(err.Error(), toast.KindError, defaultToastWindow)
		}
		isEditable := msg.Values["is_editable"] == "true"
		if scope == "group" {
			isEditable = false
		}
		input := lldap.AddAttributeInput{
			Name:          name,
			AttributeType: msg.Values["type"],
			IsList:        msg.Values["is_list"] == "true",
			IsVisible:     msg.Values["is_visible"] == "true",
			IsEditable:    isEditable,
		}
		return m.runMutation(fmt.Sprintf("Added %s attribute %s", scope, input.Name), func(ctx context.Context, b DirectoryBackend) error {
			return b.AddAttribute(ctx, scope, input)
		})

	case formSchemaClassCreateID:
		return m.runMutation(fmt.Sprintf("Added %s object class %s", scope, name), func(ctx context.Context, b DirectoryBackend) error {
			return b.AddObjectClass(ctx, scope, name)
		})
	}
	return nil
}

func (m *App) handleSchemaDeleteConfirm(confirmID string) tea.Cmd {
	var kind, rest string
	switch {
	case strings.HasPrefix(confirmID, confirmSchemaAttrDelPrefix):
		kind = "attr"
		rest = strings.TrimPrefix(confirmID, confirmSchemaAttrDelPrefix)
	case strings.HasPrefix(confirmID, confirmSchemaClassDelPrefix):
		kind = "class"
		rest = strings.TrimPrefix(confirmID, confirmSchemaClassDelPrefix)
	default:
		return nil
	}
	parts := strings.SplitN(rest, ":", 2)
	if len(parts) != 2 || (parts[0] != "user" && parts[0] != "group") || parts[1] == "" {
		return nil
	}
	scope, name := parts[0], parts[1]

	if kind == "attr" {
		return m.runMutation(fmt.Sprintf("Deleted %s attribute %s", scope, name), func(ctx context.Context, b DirectoryBackend) error {
			return b.DeleteAttribute(ctx, scope, name)
		})
	}
	return m.runMutation(fmt.Sprintf("Removed %s object class %s", scope, name), func(ctx context.Context, b DirectoryBackend) error {
		return b.DeleteObjectClass(ctx, scope, name)
	})
}
