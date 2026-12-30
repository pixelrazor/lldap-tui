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
	res := cmd().(SubmitMsg)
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
		for x := 0; x < 100; x++ {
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
		for x := 0; x < 100; x++ {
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
	sub := cmd().(SubmitMsg)
	if sub.Values["id"] != "alice" || sub.Values["display_name"] != "Alice" {
		t.Fatalf("expected read-only id and editable value preserved, got %+v", sub.Values)
	}

	// Clicking outside cancels.
	m.Open("user.edit", "Edit User", "Save", []FieldSpec{
		{Key: "id", Label: "Username", Value: "alice", ReadOnly: true},
	})
	zones.Reset()
	_ = m.View(100, 30, zones)
	got, cmd = m.Update(tea.MouseClickMsg{X: 0, Y: 0, Button: tea.MouseLeft}, zones)
	if got.IsOpen() || cmd == nil {
		t.Fatal("expected click outside to cancel modal")
	}
	if _, ok := cmd().(CancelledMsg); !ok {
		t.Fatalf("expected CancelledMsg, got %T", cmd())
	}
}
