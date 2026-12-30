package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/pixelrazor/lldap-tui/internal/lldap"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/confirm"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/form"
)

func TestSchemaAttributeCRUDAndGuards(t *testing.T) {
	app := newDemoApp()
	app.activeTab = TabSchema

	// Create custom user attribute (INTEGER, list, visible).
	m, cmd := app.Update(form.SubmitMsg{
		ID: formSchemaAttrCreateID,
		Values: map[string]string{
			"scope":       "user",
			"name":        "employee-id",
			"type":        lldap.AttributeTypeInteger,
			"is_list":     "true",
			"is_visible":  "true",
			"is_editable": "false",
		},
	})
	app = execCmds(t, m.(App), cmd)
	attr, ok := app.findSchemaAttr("user", "employee-id")
	if !ok || attr.AttributeType != lldap.AttributeTypeInteger || !attr.IsList || !attr.IsVisible || attr.IsEditable {
		t.Fatalf("expected created employee-id attribute, got ok=%v attr=%+v", ok, attr)
	}

	// Duplicate attribute is rejected cleanly.
	before := len(app.rawSchema.UserSchema.Attributes)
	m, cmd = app.Update(form.SubmitMsg{
		ID: formSchemaAttrCreateID,
		Values: map[string]string{
			"scope": "user",
			"name":  "employee-id",
			"type":  lldap.AttributeTypeString,
		},
	})
	app = execCmds(t, m.(App), cmd)
	if len(app.rawSchema.UserSchema.Attributes) != before {
		t.Fatalf("expected duplicate attribute rejected, count %d != %d", len(app.rawSchema.UserSchema.Attributes), before)
	}

	// Hardcoded attribute ("mail" is first item in demo schema) cannot be deleted.
	item, ok := app.schemaView.Selected()
	if !ok || item.ID != "attr:user:mail" {
		t.Fatalf("expected first schema item to be attr:user:mail, got ok=%v item=%+v", ok, item)
	}
	m, _ = app.Update(keyPress('d', "d"))
	app = m.(App)
	if app.confirm.IsOpen() {
		t.Fatal("expected hardcoded attribute delete to be blocked without opening confirm modal")
	}

	// Delete custom attribute via confirm flow.
	m, cmd = app.Update(confirm.ResultMsg{
		ID:        confirmSchemaAttrDelPrefix + "user:employee-id",
		Confirmed: true,
	})
	app = execCmds(t, m.(App), cmd)
	if _, exists := app.findSchemaAttr("user", "employee-id"); exists {
		t.Fatal("expected employee-id attribute to be deleted")
	}
}

func TestSchemaObjectClassCRUDAndGuards(t *testing.T) {
	app := newDemoApp()
	app.activeTab = TabSchema

	// 'o' opens the New LDAP Object Class form.
	m, _ := app.Update(keyPress('o', "o"))
	app = m.(App)
	if !app.form.IsOpen() {
		t.Fatal("expected 'o' on Schema tab to open object class form")
	}
	app.form.Close()

	// Add custom group object class.
	m, cmd := app.Update(form.SubmitMsg{
		ID: formSchemaClassCreateID,
		Values: map[string]string{
			"scope": "group",
			"name":  "posixGroup",
		},
	})
	app = execCmds(t, m.(App), cmd)
	oc, ok := app.findSchemaObjectClass("group", "posixGroup")
	if !ok || oc.IsHardcoded {
		t.Fatalf("expected custom posixGroup object class, got ok=%v oc=%+v", ok, oc)
	}

	// Guard hardcoded object class ("person").
	for i := range 20 {
		sel, found := app.schemaView.Selected()
		if found && sel.ID == "class:user:person" {
			break
		}
		m, _ = app.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		app = m.(App)
		if i == 19 {
			t.Fatal("did not find class:user:person in schema list")
		}
	}
	m, _ = app.Update(keyPress('d', "d"))
	app = m.(App)
	if app.confirm.IsOpen() {
		t.Fatal("expected hardcoded object class removal to be blocked")
	}

	// Remove custom object class via confirm flow.
	m, cmd = app.Update(confirm.ResultMsg{
		ID:        confirmSchemaClassDelPrefix + "group:posixGroup",
		Confirmed: true,
	})
	app = execCmds(t, m.(App), cmd)
	if _, exists := app.findSchemaObjectClass("group", "posixGroup"); exists {
		t.Fatal("expected posixGroup object class to be removed")
	}
}

func TestSchemaTabContextualHelp(t *testing.T) {
	keys := DefaultKeyMap()
	ctx := keys.forContext(TabSchema, true, false)

	var joined strings.Builder
	for _, b := range ctx.ShortHelp() {
		joined.WriteString(b.Help().Key)
		joined.WriteByte(' ')
		joined.WriteString(b.Help().Desc)
		joined.WriteByte('|')
	}
	got := joined.String()
	for _, want := range []string{"n new attr", "o new class", "d del"} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected %q in TabSchema short help, got %q", want, got)
		}
	}
}

func TestSchemaCreateAttrValidation(t *testing.T) {
	invalidCases := []struct {
		name   string
		values map[string]string
	}{
		{
			name:   "user editable without visible",
			values: map[string]string{"scope": "user", "name": "hidden-edit", "type": lldap.AttributeTypeString, "is_visible": "false", "is_editable": "true"},
		},
		{
			name:   "group editable",
			values: map[string]string{"scope": "group", "name": "group-edit", "type": lldap.AttributeTypeString, "is_visible": "true", "is_editable": "true"},
		},
	}

	app := newDemoApp()
	app.activeTab = TabSchema
	beforeUser := len(app.rawSchema.UserSchema.Attributes)
	beforeGroup := len(app.rawSchema.GroupSchema.Attributes)

	for _, tc := range invalidCases {
		if err := validateCreateSchemaAttr(tc.values); err == nil {
			t.Errorf("%s: expected validateCreateSchemaAttr to fail", tc.name)
		}
		m, _ := app.Update(form.SubmitMsg{ID: formSchemaAttrCreateID, Values: tc.values})
		app = m.(App)
	}
	if len(app.rawSchema.UserSchema.Attributes) != beforeUser || len(app.rawSchema.GroupSchema.Attributes) != beforeGroup {
		t.Fatalf("expected invalid schema attribute submissions not to mutate schema")
	}

	validCases := []map[string]string{
		{"scope": "user", "is_visible": "true", "is_editable": "true"},
		{"scope": "group", "is_visible": "true", "is_editable": "false"},
	}
	for _, vals := range validCases {
		if err := validateCreateSchemaAttr(vals); err != nil {
			t.Errorf("expected valid values %+v to pass, got %v", vals, err)
		}
	}
}
