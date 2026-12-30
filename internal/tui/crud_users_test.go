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
	"github.com/pixelrazor/lldap-tui/internal/tui/components/confirm"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/form"
	"github.com/pixelrazor/lldap-tui/internal/tui/views/directory"
)

func TestUsersCRUDDemoMode(t *testing.T) {
	app := NewApp(Options{
		Config:   config.DefaultConfig(),
		Registry: theme.NewRegistry(),
		DemoMode: true,
	})
	initial := len(app.rawUsers)

	// Press 'n' to open create user form.
	m, _ := app.Update(tea.KeyPressMsg{Code: 'n', Text: "n"})
	app = m.(App)
	if !app.form.IsOpen() {
		t.Fatal("expected create user form to open on 'n'")
	}

	// Submit new user.
	m, cmd := app.Update(form.SubmitMsg{
		ID: formUserCreateID,
		Values: map[string]string{
			"id":           "carol",
			"email":        "carol@example.com",
			"display_name": "Carol",
			"first_name":   "Carol",
			"last_name":    "Lee",
		},
	})
	app = execCmds(t, m.(App), cmd)
	if len(app.rawUsers) != initial+1 {
		t.Fatalf("expected %d users after create, got %d", initial+1, len(app.rawUsers))
	}

	// Double-click activation opens edit form.
	m, _ = app.Update(directory.ActivateMsg{Item: directory.Item{ID: "carol"}})
	app = m.(App)
	if !app.form.IsOpen() {
		t.Fatal("expected edit user form to open on ActivateMsg")
	}

	// Submit edit.
	m, cmd = app.Update(form.SubmitMsg{
		ID: formUserEditID,
		Values: map[string]string{
			"id":           "carol",
			"email":        "carol.lee@example.com",
			"display_name": "Carol Lee",
		},
	})
	app = execCmds(t, m.(App), cmd)
	u, ok := app.findUser("carol")
	if !ok || u.Email != "carol.lee@example.com" || u.DisplayName != "Carol Lee" {
		t.Fatalf("unexpected edited user: %+v", u)
	}

	// Cancel delete keeps user.
	m, cmd = app.Update(confirm.ResultMsg{ID: confirmUserDelPrefix + "carol", Confirmed: false})
	app = execCmds(t, m.(App), cmd)
	if _, ok := app.findUser("carol"); !ok {
		t.Fatal("expected cancelled delete to keep user")
	}

	// Confirm delete removes user.
	m, cmd = app.Update(confirm.ResultMsg{ID: confirmUserDelPrefix + "carol", Confirmed: true})
	app = execCmds(t, m.(App), cmd)
	if _, ok := app.findUser("carol"); ok {
		t.Fatal("expected confirmed delete to remove user")
	}
}

func TestUsersCRUDLiveMode(t *testing.T) {
	seen := map[string]bool{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query string `json:"query"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode gql: %v", err)
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(req.Query, "createUser"):
			seen["createUser"] = true
			_, _ = w.Write([]byte(`{"data":{"createUser":{"id":"dave","email":"dave@example.com"}}}`))
		case strings.Contains(req.Query, "updateUser"):
			seen["updateUser"] = true
			_, _ = w.Write([]byte(`{"data":{"updateUser":{"ok":true}}}`))
		case strings.Contains(req.Query, "deleteUser"):
			seen["deleteUser"] = true
			_, _ = w.Write([]byte(`{"data":{"deleteUser":{"ok":true}}}`))
		default:
			_, _ = w.Write([]byte(`{"data":{"users":[],"groups":[],"schema":{"userSchema":{"attributes":[]},"groupSchema":{"attributes":[]}}}}`))
		}
	}))
	defer srv.Close()

	client := lldap.NewClient(srv.URL, lldap.WithToken("tok"))
	app := NewApp(Options{
		Config:   config.DefaultConfig(),
		Registry: theme.NewRegistry(),
		Client:   client,
	})

	// Create
	cmd := app.handleUserFormSubmit(form.SubmitMsg{
		ID:     formUserCreateID,
		Values: map[string]string{"id": "dave", "email": "dave@example.com"},
	})
	raw := cmd()
	if res, ok := raw.(mutationDoneMsg); !ok || res.err != nil {
		t.Fatalf("unexpected create mutation result: %#v", raw)
	}

	// Edit
	cmd = app.handleUserFormSubmit(form.SubmitMsg{
		ID:     formUserEditID,
		Values: map[string]string{"id": "dave", "email": "dave2@example.com"},
	})
	raw = cmd()
	if res, ok := raw.(mutationDoneMsg); !ok || res.err != nil {
		t.Fatalf("unexpected update mutation result: %#v", raw)
	}

	// Delete
	cmd = app.handleUserDeleteConfirm("dave")
	raw = cmd()
	if res, ok := raw.(mutationDoneMsg); !ok || res.err != nil {
		t.Fatalf("unexpected delete mutation result: %#v", raw)
	}

	for _, name := range []string{"createUser", "updateUser", "deleteUser"} {
		if !seen[name] {
			t.Fatalf("expected live mutation %q to be called", name)
		}
	}
}

func TestUpdateUserSendsOnlyChangedFields(t *testing.T) {
	var capturedVars map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Variables map[string]any `json:"variables"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode gql: %v", err)
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		capturedVars = req.Variables
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"updateUser":{"ok":true}}}`))
	}))
	defer srv.Close()

	client := lldap.NewClient(srv.URL, lldap.WithToken("tok"))
	app := NewApp(Options{
		Config:   config.DefaultConfig(),
		Registry: theme.NewRegistry(),
		Client:   client,
	})
	app.rawUsers = []lldap.User{
		{ID: "alice", Email: "alice@example.com", DisplayName: "Alice", FirstName: "Alice", LastName: "Smith"},
	}

	// Only email changes; display_name/first_name/last_name match existing values.
	cmd := app.handleUserFormSubmit(form.SubmitMsg{
		ID: formUserEditID,
		Values: map[string]string{
			"id":           "alice",
			"email":        "alice2@example.com",
			"display_name": "Alice",
			"first_name":   "Alice",
			"last_name":    "Smith",
		},
	})
	raw := cmd()
	if res, ok := raw.(mutationDoneMsg); !ok || res.err != nil {
		t.Fatalf("unexpected mutation result: %#v", raw)
	}
	userArg, ok := capturedVars["user"].(map[string]any)
	if !ok {
		t.Fatalf("expected variables.user map, got %#v", capturedVars)
	}
	if userArg["email"] != "alice2@example.com" {
		t.Fatalf("expected email in patch, got %#v", userArg)
	}
	for _, omitted := range []string{"displayName", "firstName", "lastName"} {
		if _, exists := userArg[omitted]; exists {
			t.Fatalf("expected unchanged field %q to be omitted, got %#v", omitted, userArg)
		}
	}
}

func TestStaleAsyncMessagesDroppedAfterLogout(t *testing.T) {
	app := NewApp(Options{
		Config:   config.DefaultConfig(),
		Registry: theme.NewRegistry(),
		Client:   lldap.NewClient("https://example.com", lldap.WithToken("tok")),
	})
	oldGen := app.sessionGen

	m, _ := app.Update(logoutDoneMsg{})
	app = m.(App)
	if app.opts.Client != nil || app.connected {
		t.Fatal("expected logout to clear client and connected state")
	}

	// Stale DataLoadedMsg and mutationDoneMsg from prior session must be ignored cleanly.
	m, _ = app.Update(DataLoadedMsg{
		Users:      []lldap.User{{ID: "leaked"}},
		sessionGen: oldGen,
	})
	app = m.(App)
	if len(app.rawUsers) != 0 {
		t.Fatalf("expected stale DataLoadedMsg to be dropped, got %+v", app.rawUsers)
	}

	m, _ = app.Update(mutationDoneMsg{
		summary:    "stale",
		refresh:    true,
		sessionGen: oldGen,
	})
	app = m.(App)
	if app.statusMsg == "stale" {
		t.Fatal("expected stale mutationDoneMsg to be dropped")
	}
}
