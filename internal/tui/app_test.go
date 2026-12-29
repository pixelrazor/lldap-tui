package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/pixelrazor/lldap-tui/internal/config"
	"github.com/pixelrazor/lldap-tui/internal/theme"
)

func keyPress(r rune, text string) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, Text: text}
}

func TestTabSwitching(t *testing.T) {
	app := NewApp(Options{Config: config.DefaultConfig(), Registry: theme.NewRegistry()})

	m, _ := app.Update(keyPress('2', "2"))
	got := m.(App)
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
}

func TestThemeCycleAndPickerLivePreview(t *testing.T) {
	app := NewApp(Options{Config: config.DefaultConfig(), Registry: theme.NewRegistry()})
	initial := app.themeName

	// Cycle forward with 't'.
	m, _ := app.Update(keyPress('t', "t"))
	got := m.(App)
	if got.themeName == initial {
		t.Fatalf("expected theme to change from %q after pressing t", initial)
	}

	// Open picker, preview next, cancel with esc -> reverts to before picker opened.
	beforePicker := got.themeName
	m, _ = got.Update(keyPress('T', "T"))
	got = m.(App)
	if !got.showThemePicker {
		t.Fatal("expected theme picker to open")
	}

	m, _ = got.Update(keyPress('j', "j"))
	got = m.(App)
	previewed := got.themeName
	if previewed == beforePicker {
		t.Fatalf("expected live preview to switch away from %q", beforePicker)
	}

	m, _ = got.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	got = m.(App)
	if got.showThemePicker {
		t.Fatal("expected theme picker to close on esc")
	}
	if got.themeName != beforePicker {
		t.Fatalf("expected esc to revert theme to %q, got %q", beforePicker, got.themeName)
	}

	// Open picker again, move down, confirm with enter -> keeps new theme.
	m, _ = got.Update(keyPress('T', "T"))
	got = m.(App)
	m, _ = got.Update(keyPress('j', "j"))
	got = m.(App)
	want := got.themeName
	m, _ = got.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	got = m.(App)
	if got.showThemePicker {
		t.Fatal("expected theme picker to close on enter")
	}
	if got.themeName != want {
		t.Fatalf("expected enter to keep theme %q, got %q", want, got.themeName)
	}
}

func TestViewSetsAltScreenAndRendersContent(t *testing.T) {
	app := NewApp(Options{Config: config.DefaultConfig(), Registry: theme.NewRegistry()})
	m, _ := app.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	view := m.(App).View()
	if !view.AltScreen {
		t.Fatal("expected View.AltScreen to be true")
	}
	if view.Content == "" {
		t.Fatal("expected non-empty rendered content")
	}
}
