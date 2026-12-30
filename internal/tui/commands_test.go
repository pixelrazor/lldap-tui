package tui

import (
	"slices"
	"testing"

	"github.com/pixelrazor/lldap-tui/internal/config"
	"github.com/pixelrazor/lldap-tui/internal/lldap"
	"github.com/pixelrazor/lldap-tui/internal/theme"
	"github.com/pixelrazor/lldap-tui/internal/tui/views/directory"
)

func TestActionSpecsHaveUniqueIDsAndHandlers(t *testing.T) {
	seen := make(map[string]bool)
	for _, spec := range workspaceActionSpecs() {
		if spec.ID == "" {
			t.Fatal("action spec must have a non-empty ID")
		}
		if seen[spec.ID] {
			t.Fatalf("duplicate action spec ID %q", spec.ID)
		}
		seen[spec.ID] = true
		if spec.Run == nil {
			t.Fatalf("action spec %q has nil Run handler", spec.ID)
		}
	}
}

func TestActionRegistryParityAcrossTabsAndRoles(t *testing.T) {
	// Admin on Users, Groups, Schema.
	app := newDemoApp()
	for _, tab := range []Tab{TabUsers, TabGroups, TabSchema} {
		app.activeTab = tab
		footer := app.footerActions()
		paletteCmds := app.paletteCommands()
		menu := app.contextMenuItems(true, directory.Item{ID: "alice"})
		if len(footer) == 0 || len(paletteCmds) == 0 || len(menu) == 0 {
			t.Fatalf("tab %v produced empty action list: footer=%d palette=%d menu=%d", tab, len(footer), len(paletteCmds), len(menu))
		}
		// Every non-help footer action should be addressable via paletteCommands or executeCommand.
		var palIDs []string
		for _, c := range paletteCmds {
			palIDs = append(palIDs, c.ID)
		}
		for _, f := range footer {
			if f.ID == "help.toggle" {
				continue
			}
			if !slices.Contains(palIDs, f.ID) {
				t.Fatalf("tab %v: footer action %q missing from command palette %v", tab, f.ID, palIDs)
			}
		}
	}

	// Self-service user must never see admin-only mutations in any surface.
	selfApp := NewApp(Options{
		Config:   config.DefaultConfig(),
		Registry: theme.NewRegistry(),
		Client:   lldap.NewClient("http://example.invalid", lldap.WithToken("tok")),
	})
	selfApp.connected = true
	selfApp.claims = lldap.JWTClaims{User: "bob"}

	forbidden := []string{"user.new", "user.delete", "user.groups", "group.new", "schema.attr.new", "tab.groups", "tab.schema"}
	for _, f := range selfApp.footerActions() {
		if slices.Contains(forbidden, f.ID) {
			t.Fatalf("self-service footer exposed forbidden action %q", f.ID)
		}
	}
	for _, c := range selfApp.paletteCommands() {
		if slices.Contains(forbidden, c.ID) {
			t.Fatalf("self-service palette exposed forbidden action %q", c.ID)
		}
	}
	for _, it := range selfApp.contextMenuItems(true, directory.Item{ID: "bob"}) {
		if !it.Separator && slices.Contains(forbidden, it.ID) {
			t.Fatalf("self-service context menu exposed forbidden action %q", it.ID)
		}
	}
}

func TestExecuteCommandDispatchesWorkspaceActions(t *testing.T) {
	app := newDemoApp()
	_ = app.executeCommand("tab.groups")
	if app.activeTab != TabGroups {
		t.Fatalf("expected TabGroups, got %v", app.activeTab)
	}
	_ = app.executeCommand("tab.schema")
	if app.activeTab != TabSchema {
		t.Fatalf("expected TabSchema, got %v", app.activeTab)
	}
	_ = app.executeCommand("help.toggle")
	if !app.help.ShowAll {
		t.Fatal("expected help.toggle to flip ShowAll")
	}
}
