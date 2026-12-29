package login

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/pixelrazor/lldap-tui/internal/session"
	"github.com/pixelrazor/lldap-tui/internal/theme"
	"github.com/pixelrazor/lldap-tui/internal/tui/layout"
)

func TestLoginMasksPasswordAndSupportsDemoClick(t *testing.T) {
	reg := theme.NewRegistry()
	styles := theme.BuildStyles(reg.Resolve("auto", true))
	m := New(Options{
		URL:           "https://ldap.example.com",
		Username:      "admin",
		StoragePolicy: session.PolicyKeyring,
		Styles:        styles,
	})

	// Starts focused on password when URL and username are pre-filled.
	m, _ = m.Update(tea.KeyPressMsg{Code: 's', Text: "s"}, nil)
	m, _ = m.Update(tea.KeyPressMsg{Code: 'e', Text: "e"}, nil)
	m, _ = m.Update(tea.KeyPressMsg{Code: 'c', Text: "c"}, nil)

	zones := layout.NewRegistry()
	rendered := m.View(100, 32, 0, zones)
	if strings.Contains(rendered, "sec") {
		t.Fatalf("expected password to be masked in View output, got:\n%s", rendered)
	}
	if !strings.Contains(rendered, "•••") {
		t.Fatalf("expected bullet mask in View output, got:\n%s", rendered)
	}

	// ctrl+d emits DemoMsg.
	_, cmd := m.Update(tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl}, zones)
	if cmd == nil {
		t.Fatal("expected DemoMsg cmd on ctrl+d")
	}
	if _, ok := cmd().(DemoMsg); !ok {
		t.Fatalf("expected DemoMsg, got %T", cmd())
	}
}
