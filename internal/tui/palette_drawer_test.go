package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/pixelrazor/lldap-tui/internal/config"
	"github.com/pixelrazor/lldap-tui/internal/logging"
	"github.com/pixelrazor/lldap-tui/internal/theme"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/palette"
)

func TestCommandPaletteAndLogDrawerIntegration(t *testing.T) {
	buf := logging.NewRingBuffer(50)
	logger, closeFn, err := logging.NewTUI(logging.Options{Level: "debug", Ring: buf})
	if err != nil {
		t.Fatalf("NewTUI failed: %v", err)
	}
	defer func() { _ = closeFn() }()
	logger.Info("hello-from-debug-drawer")

	app := NewApp(Options{
		Config:    config.DefaultConfig(),
		Registry:  theme.NewRegistry(),
		Logger:    logger,
		LogBuffer: buf,
		DemoMode:  true,
	})
	app.width, app.height = 100, 32

	// Toggle log drawer with '~'.
	m, _ := app.Update(keyPress('~', "~"))
	app = m.(App)
	if !app.logDrawer.IsOpen() {
		t.Fatal("expected '~' to open debug log drawer")
	}
	rendered := app.View().Content
	if !strings.Contains(rendered, "Debug Logs") || !strings.Contains(rendered, "hello-from-debug-drawer") {
		t.Fatalf("expected log drawer content in View, got:\n%s", rendered)
	}

	// Open command palette with ctrl+p.
	m, _ = app.Update(tea.KeyPressMsg{Code: 'p', Mod: tea.ModCtrl})
	app = m.(App)
	if !app.palette.IsOpen() {
		t.Fatal("expected ctrl+p to open command palette")
	}
	if !strings.Contains(app.View().Content, "Command Palette") {
		t.Fatal("expected Command Palette modal rendered in View")
	}

	// Esc closes palette; ':' re-opens it.
	m, cmd := app.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	app = m.(App)
	if app.palette.IsOpen() {
		t.Fatal("expected esc to close palette")
	}
	for _, msg := range collectMsgs(cmd) {
		m, _ = app.Update(msg)
		app = m.(App)
	}
	m, _ = app.Update(keyPress(':', ":"))
	app = m.(App)
	if !app.palette.IsOpen() {
		t.Fatal("expected ':' to open command palette")
	}
	app.palette.Close()

	// Execute tab.schema command switches active tab.
	m, _ = app.Update(palette.ExecuteMsg{ID: "tab.schema"})
	app = m.(App)
	if app.activeTab != TabSchema {
		t.Fatalf("expected TabSchema after palette execute, got %v", app.activeTab)
	}
}
