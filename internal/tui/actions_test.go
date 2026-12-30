package tui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/pixelrazor/lldap-tui/internal/config"
	"github.com/pixelrazor/lldap-tui/internal/lldap"
	"github.com/pixelrazor/lldap-tui/internal/theme"
	"github.com/pixelrazor/lldap-tui/internal/tui/views/directory"
)

func findZone(t *testing.T, app App, wantID string, w, h int) (int, int) {
	t.Helper()
	for y := range h {
		for x := range w {
			if id, ok := app.zones.Hit(x, y); ok && id == wantID {
				return x, y
			}
		}
	}
	t.Fatalf("hit-zone %q not found within %dx%d", wantID, w, h)
	return -1, -1
}

func runCmdMsgs(t *testing.T, app App, cmd tea.Cmd) App {
	t.Helper()
	if cmd == nil {
		return app
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, sub := range batch {
			if sub == nil {
				continue
			}
			m, nextCmd := app.Update(sub())
			app = m.(App)
			if nextCmd != nil {
				app = runCmdMsgs(t, app, nextCmd)
			}
		}
		return app
	}
	if msg == nil {
		return app
	}
	m, _ := app.Update(msg)
	return m.(App)
}

func TestClickableFooterActionsAndHoverStability(t *testing.T) {
	const w, h = 120, 36
	app := newDemoApp()
	m, _ := app.Update(tea.WindowSizeMsg{Width: w, Height: h})
	app = m.(App)
	baseView := app.View()
	baseLines := strings.Split(baseView.Content, "\n")
	baseFooterW := lipgloss.Width(baseLines[len(baseLines)-1])

	// Hovering a footer action sets hoveredZone without changing footer width.
	hx, hy := findZone(t, app, "footer.action.user.edit", w, h)
	m, _ = app.Update(tea.MouseMotionMsg{X: hx, Y: hy})
	app = m.(App)
	if app.hoveredZone != "footer.action.user.edit" {
		t.Fatalf("expected hoveredZone footer.action.user.edit, got %q", app.hoveredZone)
	}
	hoverView := app.View()
	hoverLines := strings.Split(hoverView.Content, "\n")
	if gotW := lipgloss.Width(hoverLines[len(hoverLines)-1]); gotW != baseFooterW {
		t.Fatalf("expected hover footer width unchanged (%d), got %d", baseFooterW, gotW)
	}

	// Clicking user.new opens the create user form.
	nx, ny := findZone(t, app, "footer.action.user.new", w, h)
	m, _ = app.Update(tea.MouseClickMsg{X: nx, Y: ny, Button: tea.MouseLeft})
	app = m.(App)
	if !app.form.IsOpen() {
		t.Fatal("expected clicking footer user.new to open form modal")
	}
	app.form.Close()
	_ = app.View()

	// Clicking user.edit opens the edit user form.
	ex, ey := findZone(t, app, "footer.action.user.edit", w, h)
	m, _ = app.Update(tea.MouseClickMsg{X: ex, Y: ey, Button: tea.MouseLeft})
	app = m.(App)
	if !app.form.IsOpen() {
		t.Fatal("expected clicking footer user.edit to open form modal")
	}
	app.form.Close()
	_ = app.View()

	// Clicking help.toggle toggles expanded help.
	qx, qy := findZone(t, app, "footer.action.help.toggle", w, h)
	m, _ = app.Update(tea.MouseClickMsg{X: qx, Y: qy, Button: tea.MouseLeft})
	app = m.(App)
	if !app.help.ShowAll {
		t.Fatal("expected clicking footer help.toggle to expand help")
	}
	app.help.ShowAll = false

	// Switching to Schema tab exposes clickable schema.attr.new action.
	app.activeTab = TabSchema
	_ = app.View()
	sx, sy := findZone(t, app, "footer.action.schema.attr.new", w, h)
	m, _ = app.Update(tea.MouseClickMsg{X: sx, Y: sy, Button: tea.MouseLeft})
	app = m.(App)
	if !app.form.IsOpen() {
		t.Fatal("expected clicking footer schema.attr.new to open schema attribute form")
	}
}

func TestRightClickContextMenuWorkflowAndRetargeting(t *testing.T) {
	const w, h = 120, 36
	app := newDemoApp()
	m, _ := app.Update(tea.WindowSizeMsg{Width: w, Height: h})
	app = m.(App)
	_ = app.View()

	// Right-click row 1 selects it and opens context menu.
	r1x, r1y := findZone(t, app, "list.row.1", w, h)
	m, cmd := app.Update(tea.MouseClickMsg{X: r1x, Y: r1y, Button: tea.MouseRight})
	app = runCmdMsgs(t, m.(App), cmd)
	if !app.contextMenu.IsOpen() {
		t.Fatal("expected context menu open after right-click on list.row.1")
	}
	if app.usersView.Cursor() != 1 {
		t.Fatalf("expected cursor 1 after right-click on list.row.1, got %d", app.usersView.Cursor())
	}

	// Rendered view composites both underlying workspace and floating menu.
	compView := app.View()
	if !strings.Contains(compView.Content, "User Details") || !strings.Contains(compView.Content, "Attributes & Avatar") {
		t.Fatalf("expected composited view to contain workspace and context menu items")
	}

	// Right-clicking row 0 re-targets menu cleanly in one click.
	r0x, r0y := findZone(t, app, "list.row.0", w, h)
	m, cmd = app.Update(tea.MouseClickMsg{X: r0x, Y: r0y, Button: tea.MouseRight})
	app = runCmdMsgs(t, m.(App), cmd)
	if !app.contextMenu.IsOpen() || app.usersView.Cursor() != 0 {
		t.Fatalf("expected menu re-targeted to row 0, open=%v cursor=%d", app.contextMenu.IsOpen(), app.usersView.Cursor())
	}
	_ = app.View()

	// Left-clicking menu item 0 (Edit User) closes menu and opens edit form.
	ix, iy := findZone(t, app, "contextmenu.item.0", w, h)
	m, cmd = app.Update(tea.MouseClickMsg{X: ix, Y: iy, Button: tea.MouseLeft})
	app = runCmdMsgs(t, m.(App), cmd)
	if app.contextMenu.IsOpen() {
		t.Fatal("expected context menu closed after clicking item 0")
	}
	if !app.form.IsOpen() {
		t.Fatal("expected Edit User form open after clicking contextmenu.item.0")
	}
	app.form.Close()
	_ = app.View()

	// Open menu again and verify left-clicking outside dismisses it.
	r0x, r0y = findZone(t, app, "list.row.0", w, h)
	m, cmd = app.Update(tea.MouseClickMsg{X: r0x, Y: r0y, Button: tea.MouseRight})
	app = runCmdMsgs(t, m.(App), cmd)
	if !app.contextMenu.IsOpen() {
		t.Fatal("expected context menu open")
	}
	_ = app.View()
	m, cmd = app.Update(tea.MouseClickMsg{X: w - 1, Y: h - 1, Button: tea.MouseLeft})
	app = runCmdMsgs(t, m.(App), cmd)
	if app.contextMenu.IsOpen() {
		t.Fatal("expected left-click outside to dismiss context menu")
	}
}

func TestRoleFilteringForFooterAndContextMenu(t *testing.T) {
	// Self-service user: no create/delete actions.
	selfApp := NewApp(Options{
		Config:   config.DefaultConfig(),
		Registry: theme.NewRegistry(),
		Client:   lldap.NewClient("http://example.invalid", lldap.WithToken("tok")),
	})
	selfApp.connected = true
	selfApp.claims = lldap.JWTClaims{User: "bob"}

	selfFooter := make([]string, 0)
	for _, a := range selfApp.footerActions() {
		selfFooter = append(selfFooter, a.ID)
	}
	if slices.Contains(selfFooter, "user.new") || slices.Contains(selfFooter, "user.delete") {
		t.Fatalf("self-service footer must not contain admin mutations: %v", selfFooter)
	}
	if !slices.Contains(selfFooter, "user.edit") || !slices.Contains(selfFooter, "user.password") {
		t.Fatalf("self-service footer missing expected actions: %v", selfFooter)
	}

	selfMenu := make([]string, 0)
	for _, it := range selfApp.contextMenuItems(true, directory.Item{ID: "bob"}) {
		if !it.Separator {
			selfMenu = append(selfMenu, it.ID)
		}
	}
	if slices.Contains(selfMenu, "user.new") || slices.Contains(selfMenu, "user.delete") || slices.Contains(selfMenu, "user.groups") {
		t.Fatalf("self-service context menu must not contain admin actions: %v", selfMenu)
	}

	// Password manager: can change other users' passwords, edits profile only for self.
	pmApp := NewApp(Options{
		Config:   config.DefaultConfig(),
		Registry: theme.NewRegistry(),
		Client:   lldap.NewClient("http://example.invalid", lldap.WithToken("tok")),
	})
	pmApp.connected = true
	pmApp.claims = lldap.JWTClaims{User: "pm", Groups: []string{lldap.GroupPasswordManager}}

	pmOtherMenu := make([]string, 0)
	for _, it := range pmApp.contextMenuItems(true, directory.Item{ID: "alice"}) {
		if !it.Separator {
			pmOtherMenu = append(pmOtherMenu, it.ID)
		}
	}
	if slices.Contains(pmOtherMenu, "user.edit") || slices.Contains(pmOtherMenu, "user.delete") || slices.Contains(pmOtherMenu, "user.new") {
		t.Fatalf("password manager menu for another user must not include edit/create/delete: %v", pmOtherMenu)
	}
	if !slices.Contains(pmOtherMenu, "user.password") {
		t.Fatalf("password manager menu missing user.password: %v", pmOtherMenu)
	}

	pmSelfMenu := make([]string, 0)
	for _, it := range pmApp.contextMenuItems(true, directory.Item{ID: "pm"}) {
		if !it.Separator {
			pmSelfMenu = append(pmSelfMenu, it.ID)
		}
	}
	if !slices.Contains(pmSelfMenu, "user.edit") || !slices.Contains(pmSelfMenu, "user.attrs") || !slices.Contains(pmSelfMenu, "user.password") {
		t.Fatalf("password manager menu for self missing expected actions: %v", pmSelfMenu)
	}
}
