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
	cmd := m.form.Open(formSchemaAttrCreateID, "New Schema Attribute", "Create", []form.FieldSpec{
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
	})
	m.form.SetFormValidator(validateCreateSchemaAttr)
	return cmd
}

func (m *App) openCreateSchemaClassForm() tea.Cmd {
	return m.form.Open(formSchemaClassCreateID, "New LDAP Object Class", "Add", []form.FieldSpec{
		{Key: "scope", Label: "Scope", Options: []string{"user", "group"}, Value: m.selectedSchemaScope()},
		{Key: "name", Label: "Object Class Name", Placeholder: "posixAccount", Required: true, Validate: lldap.ValidateAttributeName},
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
		m.confirm.Open(
			confirmSchemaAttrDelPrefix+scope+":"+name,
			"Delete attribute?",
			fmt.Sprintf("Permanently remove %s attribute %q and all stored values?", scope, name),
		)
	case "class":
		if oc, found := m.findSchemaObjectClass(scope, name); found && oc.IsHardcoded {
			return m.toast.Show(fmt.Sprintf("Built-in %s object class %q cannot be removed", scope, name), toast.KindWarn, defaultToastWindow)
		}
		m.confirm.Open(
			confirmSchemaClassDelPrefix+scope+":"+name,
			"Remove object class?",
			fmt.Sprintf("Remove extra LDAP object class %q from %s schema?", name, scope),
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
		if m.isDemo() {
			if m.rawSchema == nil {
				m.rawSchema = &lldap.Schema{}
			}
			if _, exists := m.findSchemaAttr(scope, input.Name); exists {
				return m.toast.Show(fmt.Sprintf("Attribute %s.%s already exists", scope, input.Name), toast.KindError, defaultToastWindow)
			}
			list := m.schemaListForScope(scope)
			list.Attributes = append(list.Attributes, lldap.AttributeSchema{
				Name:          input.Name,
				AttributeType: input.AttributeType,
				IsList:        input.IsList,
				IsVisible:     input.IsVisible,
				IsEditable:    input.IsEditable,
			})
			m.refreshViewItems()
			return m.notifyInfo(fmt.Sprintf("Added %s attribute %s", scope, input.Name))
		}
		client := m.opts.Client
		timeout := m.requestTimeout()
		gen := m.sessionGen
		return func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), timeout)
			defer cancel()
			var err error
			if scope == "group" {
				err = client.AddGroupAttribute(ctx, input)
			} else {
				err = client.AddUserAttribute(ctx, input)
			}
			return mutationDoneMsg{
				summary:    fmt.Sprintf("Added %s attribute %s", scope, input.Name),
				err:        err,
				refresh:    err == nil,
				sessionGen: gen,
			}
		}

	case formSchemaClassCreateID:
		if m.isDemo() {
			if m.rawSchema == nil {
				m.rawSchema = &lldap.Schema{}
			}
			if _, exists := m.findSchemaObjectClass(scope, name); exists {
				return m.toast.Show(fmt.Sprintf("Object class %q already exists on %s schema", name, scope), toast.KindError, defaultToastWindow)
			}
			list := m.schemaListForScope(scope)
			list.ExtraLdapObjectClasses = append(list.ExtraLdapObjectClasses, name)
			list.LdapObjectClasses = append(list.LdapObjectClasses, lldap.ObjectClassInfo{
				ObjectClass: name,
				IsHardcoded: false,
			})
			m.refreshViewItems()
			return m.notifyInfo(fmt.Sprintf("Added %s object class %s", scope, name))
		}
		client := m.opts.Client
		timeout := m.requestTimeout()
		gen := m.sessionGen
		return func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), timeout)
			defer cancel()
			var err error
			if scope == "group" {
				err = client.AddGroupObjectClass(ctx, name)
			} else {
				err = client.AddUserObjectClass(ctx, name)
			}
			return mutationDoneMsg{
				summary:    fmt.Sprintf("Added %s object class %s", scope, name),
				err:        err,
				refresh:    err == nil,
				sessionGen: gen,
			}
		}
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

	if m.isDemo() {
		list := m.schemaListForScope(scope)
		if list == nil {
			return nil
		}
		if kind == "attr" {
			list.Attributes = slices.DeleteFunc(list.Attributes, func(a lldap.AttributeSchema) bool {
				return a.Name == name
			})
			m.refreshViewItems()
			return m.notifyInfo(fmt.Sprintf("Deleted %s attribute %s", scope, name))
		}
		list.ExtraLdapObjectClasses = slices.DeleteFunc(list.ExtraLdapObjectClasses, func(c string) bool {
			return c == name
		})
		list.LdapObjectClasses = slices.DeleteFunc(list.LdapObjectClasses, func(oc lldap.ObjectClassInfo) bool {
			return oc.ObjectClass == name
		})
		m.refreshViewItems()
		return m.notifyInfo(fmt.Sprintf("Removed %s object class %s", scope, name))
	}

	client := m.opts.Client
	timeout := m.requestTimeout()
	gen := m.sessionGen
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		var (
			err     error
			summary string
		)
		if kind == "attr" {
			summary = fmt.Sprintf("Deleted %s attribute %s", scope, name)
			if scope == "group" {
				err = client.DeleteGroupAttribute(ctx, name)
			} else {
				err = client.DeleteUserAttribute(ctx, name)
			}
		} else {
			summary = fmt.Sprintf("Removed %s object class %s", scope, name)
			if scope == "group" {
				err = client.DeleteGroupObjectClass(ctx, name)
			} else {
				err = client.DeleteUserObjectClass(ctx, name)
			}
		}
		return mutationDoneMsg{summary: summary, err: err, refresh: err == nil, sessionGen: gen}
	}
}
