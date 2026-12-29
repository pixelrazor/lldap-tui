package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/pixelrazor/lldap-tui/internal/config"
	"github.com/pixelrazor/lldap-tui/internal/theme"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/themepicker"
)

func keyPress(r rune, text string) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, Text: text}
}

func newDemoApp() App {
	return NewApp(Options{
		Config:   config.DefaultConfig(),
		Registry: theme.NewRegistry(),
		DemoMode: true,
	})
}

func TestTabSwitchingByKeyAndMouse(t *testing.T) {
	app := newDemoApp()
	m, _ := app.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	got := m.(App)
	_ = got.View()

	m, _ = got.Update(keyPress('2', "2"))
	got = m.(App)
	if got.activeTab != TabGroups {
		t.Fatalf("expected TabGroups, got %v", got.activeTab)
	}

	m, _ = got.Update(keyPress('3', "3"))
	got = m.(App)
	if got.activeTab != TabSchema {
		t.Fatalf("expected TabSchema, got %v", got.activeTab)
	}

	m, _ = got.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	got = m.(App)
	if got.activeTab != TabUsers {
		t.Fatalf("expected TabUsers after wrap-around, got %v", got.activeTab)
	}

	// Click tab 1 (Groups) using registered zone coordinates.
	_ = got.View()
	m, _ = got.Update(tea.MouseClickMsg{X: 14, Y: 1, Button: tea.MouseLeft})
	got = m.(App)
	if got.activeTab != TabGroups {
		t.Fatalf("expected clicking tab.1 to select TabGroups, got %v", got.activeTab)
	}
}

func TestThemeCycleAndPickerLivePreview(t *testing.T) {
	app := newDemoApp()
	initial := app.themeName

	m, _ := app.Update(keyPress('t', "t"))
	got := m.(App)
	if got.themeName == initial {
		t.Fatalf("expected theme to change from %q after pressing t", initial)
	}

	beforePicker := got.themeName
	m, _ = got.Update(keyPress('T', "T"))
	got = m.(App)
	if !got.picker.IsOpen() {
		t.Fatal("expected theme picker to open")
	}

	m, cmd := got.Update(keyPress('j', "j"))
	got = m.(App)
	if msg := cmd(); msg != nil {
		if pm, ok := msg.(themepicker.PreviewMsg); ok {
			m, _ = got.Update(pm)
			got = m.(App)
		}
	}
	if got.themeName == beforePicker {
		t.Fatalf("expected live preview to switch away from %q", beforePicker)
	}

	m, cmd = got.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	got = m.(App)
	if cmd != nil {
		if cm, ok := cmd().(themepicker.CancelledMsg); ok {
			m, _ = got.Update(cm)
			got = m.(App)
		}
	}
	if got.picker.IsOpen() {
		t.Fatal("expected theme picker to close on esc")
	}
	if got.themeName != beforePicker {
		t.Fatalf("expected esc to revert theme to %q, got %q", beforePicker, got.themeName)
	}
}

func TestDefaultStartsAtLoginAndSetsMouseMode(t *testing.T) {
	app := NewApp(Options{Config: config.DefaultConfig(), Registry: theme.NewRegistry()})
	if app.mode != modeLogin {
		t.Fatalf("expected unauthenticated startup to show login view, got mode=%v", app.mode)
	}
	view := app.View()
	if !view.AltScreen {
		t.Fatal("expected View.AltScreen to be true")
	}
	if view.MouseMode != tea.MouseModeAllMotion {
		t.Fatalf("expected MouseModeAllMotion by default, got %v", view.MouseMode)
	}
}
