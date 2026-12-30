package form

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/pixelrazor/lldap-tui/internal/theme"
	"github.com/pixelrazor/lldap-tui/internal/tui/layout"
)

func TestFormKeyboardValidationAndSubmit(t *testing.T) {
	reg := theme.NewRegistry()
	m := New(theme.BuildStyles(reg.Resolve("auto", true)))
	m.Open("user.create", "New User", "Create", []FieldSpec{
		{
			Key:      "id",
			Label:    "Username",
			Required: true,
			Validate: func(s string) error {
				if strings.ContainsRune(s, ' ') {
					return errors.New("username must not contain spaces")
				}
				return nil
			},
		},
		{Key: "email", Label: "Email", Required: true},
	})

	// Type invalid username with space and try to submit from last field.
	for _, r := range "bob smith" {
		m, _ = m.Update(tea.KeyPressMsg{Code: r, Text: string(r)}, nil)
	}
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyTab}, nil)
	for _, r := range "bob@example.com" {
		m, _ = m.Update(tea.KeyPressMsg{Code: r, Text: string(r)}, nil)
	}
	m, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter}, nil)
	if !m.IsOpen() || cmd != nil || !strings.Contains(m.errMsg, "spaces") {
		t.Fatalf("expected validation error keeping modal open, open=%v err=%q", m.IsOpen(), m.errMsg)
	}

	// Fix username and submit.
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}, nil)
	m.fields[0].input.SetValue("bob")
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyTab}, nil)
	m, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter}, nil)
	if m.IsOpen() || cmd == nil {
		t.Fatal("expected valid submit to close modal and emit SubmitMsg")
	}
	raw := cmd()
	res, ok := raw.(SubmitMsg)
	if !ok {
		t.Fatalf("expected SubmitMsg, got %T", raw)
	}
	if res.ID != "user.create" || res.Values["id"] != "bob" || res.Values["email"] != "bob@example.com" {
		t.Fatalf("unexpected SubmitMsg: %+v", res)
	}
}

func TestFormReadOnlyPreservedAndMouseInteractions(t *testing.T) {
	reg := theme.NewRegistry()
	m := New(theme.BuildStyles(reg.Resolve("auto", true)))
	m.Open("user.edit", "Edit User", "Save", []FieldSpec{
		{Key: "id", Label: "Username", Value: "alice", ReadOnly: true},
		{Key: "email", Label: "Email", Value: "alice@example.com", Required: true},
		{Key: "display_name", Label: "Display Name", Value: "Alice"},
	})

	zones := layout.NewRegistry()
	_ = m.View(100, 30, zones)

	// Locate display_name field rect and click it to focus.
	var displayX, displayY int
	var found bool
	for y := 0; y < 30 && !found; y++ {
		for x := range 100 {
			if id, ok := zones.Hit(x, y); ok && id == "form.field.display_name" {
				displayX, displayY, found = x, y, true
				break
			}
		}
	}
	if !found {
		t.Fatal("expected form.field.display_name hit-zone to be registered")
	}
	m, _ = m.Update(tea.MouseClickMsg{X: displayX, Y: displayY, Button: tea.MouseLeft}, zones)
	if m.focusPos != 1 {
		t.Fatalf("expected clicking display_name to focus pos 1, got %d", m.focusPos)
	}

	// Click Submit button.
	var subX, subY int
	found = false
	for y := 0; y < 30 && !found; y++ {
		for x := range 100 {
			if id, ok := zones.Hit(x, y); ok && id == "form.submit" {
				subX, subY, found = x, y, true
				break
			}
		}
	}
	if !found {
		t.Fatal("expected form.submit hit-zone to be registered")
	}
	got, cmd := m.Update(tea.MouseClickMsg{X: subX, Y: subY, Button: tea.MouseLeft}, zones)
	if got.IsOpen() || cmd == nil {
		t.Fatal("expected clicking submit to emit SubmitMsg")
	}
	raw := cmd()
	sub, ok := raw.(SubmitMsg)
	if !ok {
		t.Fatalf("expected SubmitMsg, got %T", raw)
	}
	if sub.Values["id"] != "alice" || sub.Values["display_name"] != "Alice" {
		t.Fatalf("expected read-only id and editable value preserved, got %+v", sub.Values)
	}

	// Clicking outside a clean form cancels.
	m.Open("user.edit", "Edit User", "Save", []FieldSpec{
		{Key: "id", Label: "Username", Value: "alice", ReadOnly: true},
	})
	zones.Reset()
	_ = m.View(100, 30, zones)
	got, cmd = m.Update(tea.MouseClickMsg{X: 0, Y: 0, Button: tea.MouseLeft}, zones)
	if got.IsOpen() || cmd == nil {
		t.Fatal("expected click outside to cancel clean modal")
	}
	raw = cmd()
	if _, ok := raw.(CancelledMsg); !ok {
		t.Fatalf("expected CancelledMsg, got %T", raw)
	}
}

func TestFormPasswordValidatorDirtyAndClose(t *testing.T) {
	reg := theme.NewRegistry()
	m := New(theme.BuildStyles(reg.Resolve("auto", true)))
	m.Open("pw", "Set Password", "Save", []FieldSpec{
		{Key: "pw", Label: "Password", Required: true, Password: true},
		{Key: "confirm", Label: "Confirm", Required: true, Password: true},
	})
	m.SetFormValidator(func(vals map[string]string) error {
		if vals["pw"] != vals["confirm"] {
			return errors.New("passwords do not match")
		}
		return nil
	})

	// Passwords with leading/trailing spaces must not be trimmed.
	m.fields[0].input.SetValue("  secret pw  ")
	m.fields[1].input.SetValue("mismatch")

	zones := layout.NewRegistry()
	_ = m.View(100, 30, zones)

	// Clicking outside when dirty must keep form open with warning.
	got, cmd := m.Update(tea.MouseClickMsg{X: 0, Y: 0, Button: tea.MouseLeft}, zones)
	if !got.IsOpen() || cmd != nil || !strings.Contains(got.errMsg, "Unsaved") {
		t.Fatalf("expected dirty click-outside guard, open=%v err=%q", got.IsOpen(), got.errMsg)
	}

	// Cross-field validator rejects mismatch.
	got, cmd = got.submit()
	if !got.IsOpen() || cmd != nil || !strings.Contains(got.errMsg, "match") {
		t.Fatalf("expected validator error, open=%v err=%q", got.IsOpen(), got.errMsg)
	}

	// Matching password preserves whitespace.
	got.fields[1].input.SetValue("  secret pw  ")
	got, cmd = got.submit()
	if got.IsOpen() || cmd == nil {
		t.Fatal("expected valid submit to close modal")
	}
	raw := cmd()
	sub, ok := raw.(SubmitMsg)
	if !ok {
		t.Fatalf("expected SubmitMsg, got %T", raw)
	}
	if sub.Values["pw"] != "  secret pw  " {
		t.Fatalf("expected password whitespace preserved, got %q", sub.Values["pw"])
	}
	if got.fields != nil || got.validator != nil {
		t.Fatal("expected Close to release fields and validator")
	}
}
