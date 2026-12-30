package tui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/pixelrazor/lldap-tui/internal/config"
	"github.com/pixelrazor/lldap-tui/internal/lldap"
	"github.com/pixelrazor/lldap-tui/internal/theme"
)

func TestSelfServiceFetchLoadsOnlySelfAndGroups(t *testing.T) {
	var sawUserQuery, sawAdminQuery bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query string `json:"query"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode gql: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(req.Query, "user(userId:"):
			sawUserQuery = true
			_, _ = w.Write([]byte(`{"data":{"user":{"id":"bob","email":"bob@example.com","displayName":"Bob","groups":[{"id":2,"displayName":"developers"}]}}}`))
		default:
			sawAdminQuery = true
			_, _ = w.Write([]byte(`{"data":null,"errors":[{"message":"permission denied"}]}`))
		}
	}))
	defer srv.Close()

	client := lldap.NewClient(srv.URL, lldap.WithToken("tok"))
	app := NewApp(Options{Config: config.DefaultConfig(), Registry: theme.NewRegistry(), Client: client})
	app.connected = true
	app.claims = lldap.JWTClaims{User: "bob"}

	if !app.isSelfService() {
		t.Fatal("expected bob to be in self-service mode")
	}
	msg := app.fetchDataCmd()().(DataLoadedMsg)
	if msg.Err != nil {
		t.Fatalf("expected self-service fetchDataCmd to succeed, got %v", msg.Err)
	}
	if !sawUserQuery || sawAdminQuery {
		t.Fatalf("expected only user(userId:) query, sawUser=%v sawAdmin=%v", sawUserQuery, sawAdminQuery)
	}
	if len(msg.Users) != 1 || msg.Users[0].ID != "bob" || len(msg.Groups) != 1 || msg.Groups[0].DisplayName != "developers" {
		t.Fatalf("unexpected self-service payload: users=%+v groups=%+v", msg.Users, msg.Groups)
	}
}

func TestSelfServiceGuardsAdminActions(t *testing.T) {
	app := NewApp(Options{Config: config.DefaultConfig(), Registry: theme.NewRegistry(), DemoMode: true})
	app.connected = true
	app.claims = lldap.JWTClaims{User: "bob"}

	// Create, delete, and members are blocked for non-admins.
	for _, k := range []rune{'n', 'd', 'm'} {
		m, _ := app.Update(tea.KeyPressMsg{Code: k, Text: string(k)})
		app = m.(App)
		if app.form.IsOpen() || app.confirm.IsOpen() || app.multi.IsOpen() {
			t.Fatalf("expected key %q to be blocked in self-service mode", string(k))
		}
	}

	// Editing another user is blocked; editing self is allowed.
	if ok, _ := app.canEditUser("admin"); ok {
		t.Fatal("expected bob blocked from editing admin")
	}
	if ok, _ := app.canEditUser("bob"); !ok {
		t.Fatal("expected bob allowed to edit self")
	}
}

func TestNonAdminHidesGroupsAndSchemaTabs(t *testing.T) {
	app := NewApp(Options{Config: config.DefaultConfig(), Registry: theme.NewRegistry(), DemoMode: true})
	app.connected = true
	app.claims = lldap.JWTClaims{User: "bob"}
	app.activeTab = TabGroups // even if somehow set, non-admin stays on usersView

	view := app.View()
	if strings.Contains(view.Content, "2 Groups") || strings.Contains(view.Content, "3 Schema") {
		t.Fatalf("expected Groups and Schema tabs hidden for non-admin, got:\n%s", view.Content)
	}
	if app.activeView() != &app.usersView {
		t.Fatal("expected non-admin activeView to always return usersView")
	}
	for y := range 5 {
		for x := range 100 {
			if id, ok := app.zones.Hit(x, y); ok && (id == "tab.0" || id == "tab.1" || id == "tab.2") {
				t.Fatalf("expected no tab hit-zones registered for non-admin, found %q at (%d,%d)", id, x, y)
			}
		}
	}

	app.activeTab = TabUsers
	for _, msg := range []tea.KeyPressMsg{
		{Code: '2', Text: "2"},
		{Code: '3', Text: "3"},
		{Code: tea.KeyTab},
	} {
		m, _ := app.Update(msg)
		app = m.(App)
		if app.activeTab != TabUsers {
			t.Fatalf("expected non-admin tab switch %q to remain on TabUsers, got %v", msg.String(), app.activeTab)
		}
	}

	m, _ := app.Update(DataLoadedMsg{
		Users:      []lldap.User{{ID: "bob", Email: "bob@example.com"}},
		Groups:     []lldap.Group{{ID: 2, DisplayName: "developers"}},
		sessionGen: app.sessionGen,
	})
	app = m.(App)
	if app.statusMsg != "Loaded profile for bob" {
		t.Fatalf("expected profile status message, got %q", app.statusMsg)
	}
}
