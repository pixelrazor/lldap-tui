package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/pixelrazor/lldap-tui/internal/tui/components/confirm"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/form"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/multiselect"
	"github.com/pixelrazor/lldap-tui/internal/tui/views/directory"
)

func TestOverlaySingleActiveAndStaleCallbackCleared(t *testing.T) {
	app := newDemoApp()
	var confirmCalled, formCalled bool

	app.openConfirm("c1", "Confirm?", "Body", func(*App, bool) tea.Cmd {
		confirmCalled = true
		return nil
	})
	if app.activeOverlay != overlayConfirm || !app.confirm.IsOpen() {
		t.Fatalf("expected overlayConfirm active, got %v", app.activeOverlay)
	}

	// Opening a form closes the confirm and clears its callback.
	app.openForm("f1", "Form", "Save", []form.FieldSpec{
		{Key: "name", Label: "Name", Value: "x"},
	}, func(*App, map[string]string) tea.Cmd {
		formCalled = true
		return nil
	})
	if app.activeOverlay != overlayForm || !app.form.IsOpen() || app.confirm.IsOpen() {
		t.Fatalf("expected only overlayForm open, active=%v confirm=%v form=%v", app.activeOverlay, app.confirm.IsOpen(), app.form.IsOpen())
	}
	if app.onConfirm != nil {
		t.Fatal("expected previous confirm callback to be cleared")
	}

	// Stale confirm result must not trigger cleared callback.
	m, _ := app.Update(confirm.ResultMsg{ID: "c1", Confirmed: true})
	app = m.(App)
	if confirmCalled {
		t.Fatal("expected cleared confirm callback not to fire")
	}

	// Form submit invokes the active callback and clears it afterward.
	m, _ = app.Update(form.SubmitMsg{ID: "f1", Values: map[string]string{"name": "y"}})
	app = m.(App)
	if !formCalled {
		t.Fatal("expected form callback to fire")
	}
	if app.onFormSubmit != nil {
		t.Fatal("expected form callback to be cleared after invocation")
	}

	// Opening context menu closes any other overlay.
	app.openMulti("m1", "Multi", "Sub", nil, func(*App, multiselect.SubmitMsg) tea.Cmd { return nil })
	app.openContextMenu(directory.ContextMenuMsg{X: 10, Y: 5, HasItem: false})
	if app.activeOverlay != overlayContextMenu || app.multi.IsOpen() || app.onMultiSubmit != nil {
		t.Fatalf("expected context menu to replace multi overlay, active=%v multiOpen=%v", app.activeOverlay, app.multi.IsOpen())
	}
}

func TestOverlayCallbacksCancelAndChainedForm(t *testing.T) {
	app := newDemoApp()
	var multiCalled, step2Called bool

	// Cancel clears multiselect callback.
	app.openMulti("m1", "Multi", "Sub", nil, func(*App, multiselect.SubmitMsg) tea.Cmd {
		multiCalled = true
		return nil
	})
	m, _ := app.Update(multiselect.CancelledMsg{ID: "m1"})
	app = m.(App)
	if app.onMultiSubmit != nil {
		t.Fatal("expected multiselect cancel to clear callback")
	}
	m, _ = app.Update(multiselect.SubmitMsg{ID: "m1"})
	app = m.(App)
	if multiCalled {
		t.Fatal("expected cancelled multiselect callback not to fire")
	}

	// Form cancel clears form callback.
	app.openForm("f1", "First", "Next", nil, func(*App, map[string]string) tea.Cmd {
		t.Fatal("cancelled form callback should not run")
		return nil
	})
	m, _ = app.Update(form.CancelledMsg{ID: "f1"})
	app = m.(App)
	if app.onFormSubmit != nil {
		t.Fatal("expected form cancel to clear callback")
	}

	// Chained form: Step 1 callback opens Step 2; Step 2 callback must be preserved and fire.
	app.openForm("step1", "Step 1", "Next", nil, func(a *App, _ map[string]string) tea.Cmd {
		return a.openForm("step2", "Step 2", "Finish", nil, func(*App, map[string]string) tea.Cmd {
			step2Called = true
			return nil
		})
	})
	m, _ = app.Update(form.SubmitMsg{ID: "step1", Values: map[string]string{}})
	app = m.(App)
	if app.activeOverlay != overlayForm || !app.form.IsOpen() || app.onFormSubmit == nil {
		t.Fatalf("expected chained step2 form to remain open with callback, active=%v open=%v hasCb=%v", app.activeOverlay, app.form.IsOpen(), app.onFormSubmit != nil)
	}
	m, _ = app.Update(form.SubmitMsg{ID: "step2", Values: map[string]string{}})
	app = m.(App)
	if !step2Called {
		t.Fatal("expected chained step2 callback to fire")
	}
}

func TestOverlayNilCallbackFallbackByID(t *testing.T) {
	app := newDemoApp()
	if len(app.rawUsers) == 0 {
		t.Fatal("expected demo users to be loaded")
	}
	targetID := app.rawUsers[0].ID

	// No callback registered: confirm.ResultMsg falls back to ID prefix dispatch.
	m, cmd := app.Update(confirm.ResultMsg{ID: confirmUserDelPrefix + targetID, Confirmed: true})
	app = m.(App)
	app = execCmds(t, app, cmd)
	if _, found := app.findUser(targetID); found {
		t.Fatalf("expected nil-callback confirm fallback to delete demo user %q", targetID)
	}
}
