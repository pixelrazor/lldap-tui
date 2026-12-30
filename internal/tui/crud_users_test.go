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
	m, _ = app.Update(form.SubmitMsg{
		ID: formUserCreateID,
		Values: map[string]string{
			"id":           "carol",
			"email":        "carol@example.com",
			"display_name": "Carol",
			"first_name":   "Carol",
			"last_name":    "Lee",
		},
	})
	app = m.(App)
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
	m, _ = app.Update(form.SubmitMsg{
		ID: formUserEditID,
		Values: map[string]string{
			"id":           "carol",
			"email":        "carol.lee@example.com",
			"display_name": "Carol Lee",
		},
	})
	app = m.(App)
	u, ok := app.findUser("carol")
	if !ok || u.Email != "carol.lee@example.com" || u.DisplayName != "Carol Lee" {
		t.Fatalf("unexpected edited user: %+v", u)
	}

	// Cancel delete keeps user.
	m, _ = app.Update(confirm.ResultMsg{ID: confirmUserDelPrefix + "carol", Confirmed: false})
	app = m.(App)
	if _, ok := app.findUser("carol"); !ok {
		t.Fatal("expected cancelled delete to keep user")
	}

	// Confirm delete removes user.
	m, _ = app.Update(confirm.ResultMsg{ID: confirmUserDelPrefix + "carol", Confirmed: true})
	app = m.(App)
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
			t.Fatalf("decode gql: %v", err)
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
	if res, ok := cmd().(mutationDoneMsg); !ok || res.err != nil {
		t.Fatalf("unexpected create mutation result: %#v", cmd())
	}

	// Edit
	cmd = app.handleUserFormSubmit(form.SubmitMsg{
		ID:     formUserEditID,
		Values: map[string]string{"id": "dave", "email": "dave2@example.com"},
	})
	if res, ok := cmd().(mutationDoneMsg); !ok || res.err != nil {
		t.Fatalf("unexpected update mutation result: %#v", cmd())
	}

	// Delete
	cmd = app.handleUserDeleteConfirm("dave")
	if res, ok := cmd().(mutationDoneMsg); !ok || res.err != nil {
		t.Fatalf("unexpected delete mutation result: %#v", cmd())
	}

	for _, name := range []string{"createUser", "updateUser", "deleteUser"} {
		if !seen[name] {
			t.Fatalf("expected live mutation %q to be called", name)
		}
	}
}
