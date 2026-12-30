package tui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/pixelrazor/lldap-tui/internal/config"
	"github.com/pixelrazor/lldap-tui/internal/lldap"
	"github.com/pixelrazor/lldap-tui/internal/theme"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/confirm"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/form"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/multiselect"
	"github.com/pixelrazor/lldap-tui/internal/tui/views/directory"
)

func TestGroupsCRUDAndProtectedGuardDemoMode(t *testing.T) {
	app := NewApp(Options{
		Config:   config.DefaultConfig(),
		Registry: theme.NewRegistry(),
		DemoMode: true,
	})
	app.activeTab = TabGroups
	initial := len(app.rawGroups)

	// Protected group lldap_admin cannot be renamed or deleted.
	_ = app.openEditGroupForm(1)
	if app.form.IsOpen() {
		t.Fatal("expected built-in lldap_admin rename to be blocked")
	}
	_ = app.openDeleteGroupConfirm()
	if app.confirm.IsOpen() {
		t.Fatal("expected built-in lldap_admin delete to be blocked")
	}

	// Create group.
	m, _ := app.Update(tea.KeyPressMsg{Code: 'n', Text: "n"})
	app = m.(App)
	if !app.form.IsOpen() {
		t.Fatal("expected create group form to open on 'n'")
	}
	m, cmd := app.Update(form.SubmitMsg{
		ID:     formGroupCreateID,
		Values: map[string]string{"display_name": "platform"},
	})
	app = execCmds(t, m.(App), cmd)
	if len(app.rawGroups) != initial+1 {
		t.Fatalf("expected %d groups after create, got %d", initial+1, len(app.rawGroups))
	}
	createdID := app.rawGroups[len(app.rawGroups)-1].ID

	// Rename group via ActivateMsg.
	m, _ = app.Update(directory.ActivateMsg{Item: directory.Item{ID: strconv.Itoa(createdID)}})
	app = m.(App)
	if !app.form.IsOpen() {
		t.Fatal("expected rename group form to open on ActivateMsg")
	}
	m, cmd = app.Update(form.SubmitMsg{
		ID:     formGroupEditPrefix + strconv.Itoa(createdID),
		Values: map[string]string{"display_name": "sre"},
	})
	app = execCmds(t, m.(App), cmd)
	g, ok := app.findGroup(createdID)
	if !ok || g.DisplayName != "sre" {
		t.Fatalf("expected renamed group 'sre', got %+v", g)
	}

	// Delete group.
	m, cmd = app.Update(confirm.ResultMsg{ID: confirmGroupDelPrefix + strconv.Itoa(createdID), Confirmed: true})
	app = execCmds(t, m.(App), cmd)
	if _, ok := app.findGroup(createdID); ok {
		t.Fatal("expected deleted group to be removed")
	}
}

func TestBidirectionalMembershipSyncDemoMode(t *testing.T) {
	app := NewApp(Options{
		Config:   config.DefaultConfig(),
		Registry: theme.NewRegistry(),
		DemoMode: true,
	})

	// Open memberships modal from Users tab ('m') for admin (group 1).
	m, _ := app.Update(tea.KeyPressMsg{Code: 'm', Text: "m"})
	app = m.(App)
	if !app.multi.IsOpen() {
		t.Fatal("expected multiselect modal to open on 'm'")
	}

	// Add admin to group 2 (developers).
	m, cmd := app.Update(multiselect.SubmitMsg{
		ID:    multiUserPrefix + "admin",
		Added: []string{"2"},
	})
	app = execCmds(t, m.(App), cmd)
	admin, _ := app.findUser("admin")
	devs, _ := app.findGroup(2)
	var adminHasDevs, devsHasAdmin bool
	for _, g := range admin.Groups {
		if g.ID == 2 {
			adminHasDevs = true
		}
	}
	for _, u := range devs.Users {
		if u.ID == "admin" {
			devsHasAdmin = true
		}
	}
	if !adminHasDevs || !devsHasAdmin {
		t.Fatalf("expected bidirectional add sync: adminHasDevs=%v devsHasAdmin=%v", adminHasDevs, devsHasAdmin)
	}

	// Remove admin from group 2 from Groups side.
	m, cmd = app.Update(multiselect.SubmitMsg{
		ID:      multiGroupPrefix + "2",
		Removed: []string{"admin"},
	})
	app = execCmds(t, m.(App), cmd)
	admin, _ = app.findUser("admin")
	devs, _ = app.findGroup(2)
	for _, g := range admin.Groups {
		if g.ID == 2 {
			t.Fatal("expected admin to be removed from developers")
		}
	}
	for _, u := range devs.Users {
		if u.ID == "admin" {
			t.Fatal("expected developers to no longer contain admin")
		}
	}
}

func TestGroupsAndMembershipLiveMode(t *testing.T) {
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
		case strings.Contains(req.Query, "createGroup"):
			seen["createGroup"] = true
			_, _ = w.Write([]byte(`{"data":{"createGroup":{"id":5,"displayName":"ops"}}}`))
		case strings.Contains(req.Query, "updateGroup"):
			seen["updateGroup"] = true
			_, _ = w.Write([]byte(`{"data":{"updateGroup":{"ok":true}}}`))
		case strings.Contains(req.Query, "deleteGroup"):
			seen["deleteGroup"] = true
			_, _ = w.Write([]byte(`{"data":{"deleteGroup":{"ok":true}}}`))
		case strings.Contains(req.Query, "addUserToGroup"):
			seen["addUserToGroup"] = true
			_, _ = w.Write([]byte(`{"data":{"addUserToGroup":{"ok":true}}}`))
		case strings.Contains(req.Query, "removeUserFromGroup"):
			seen["removeUserFromGroup"] = true
			_, _ = w.Write([]byte(`{"data":{"removeUserFromGroup":{"ok":true}}}`))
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

	for _, cmd := range []tea.Cmd{
		app.handleGroupFormSubmit(form.SubmitMsg{ID: formGroupCreateID, Values: map[string]string{"display_name": "ops"}}),
		app.handleGroupFormSubmit(form.SubmitMsg{ID: formGroupEditPrefix + "5", Values: map[string]string{"display_name": "sre"}}),
		app.handleGroupDeleteConfirm(5),
		app.handleMembershipSubmit(multiselect.SubmitMsg{ID: multiUserPrefix + "alice", Added: []string{"2"}, Removed: []string{"1"}}),
	} {
		raw := cmd()
		res, ok := raw.(mutationDoneMsg)
		if !ok || res.err != nil {
			t.Fatalf("unexpected mutation result: %#v", raw)
		}
	}

	for _, name := range []string{"createGroup", "updateGroup", "deleteGroup", "addUserToGroup", "removeUserFromGroup"} {
		if !seen[name] {
			t.Fatalf("expected live mutation %q to be called", name)
		}
	}
}

func TestPartialMembershipFailureRefreshes(t *testing.T) {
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
		if strings.Contains(req.Query, "addUserToGroup") {
			_, _ = w.Write([]byte(`{"data":{"addUserToGroup":{"ok":true}}}`))
			return
		}
		_, _ = w.Write([]byte(`{"errors":[{"message":"cannot remove last admin"}]}`))
	}))
	defer srv.Close()

	app := NewApp(Options{
		Config:   config.DefaultConfig(),
		Registry: theme.NewRegistry(),
		Client:   lldap.NewClient(srv.URL, lldap.WithToken("tok")),
	})
	cmd := app.handleMembershipSubmit(multiselect.SubmitMsg{
		ID:      multiUserPrefix + "alice",
		Added:   []string{"2"},
		Removed: []string{"1"},
	})
	raw := cmd()
	res, ok := raw.(mutationDoneMsg)
	if !ok {
		t.Fatalf("expected mutationDoneMsg, got %T", raw)
	}
	if res.err == nil || !strings.Contains(res.err.Error(), "cannot remove last admin") {
		t.Fatalf("expected partial failure error, got %v", res.err)
	}
	if !res.refresh {
		t.Fatal("expected refresh=true when at least one membership change succeeded")
	}
}

func TestUserGroupsKeyAndContextualHelp(t *testing.T) {
	app := NewApp(Options{
		Config:   config.DefaultConfig(),
		Registry: theme.NewRegistry(),
		DemoMode: true,
	})

	// Admin Users tab shows "g groups" instead of "m members", and 'g' opens the modal.
	usersHelp := app.help.View(app.keys.forContext(TabUsers, true, false))
	if !strings.Contains(usersHelp, "groups") || strings.Contains(usersHelp, "members") {
		t.Fatalf("expected Users tab help to mention 'groups' not 'members', got %q", usersHelp)
	}
	groupsHelp := app.help.View(app.keys.forContext(TabGroups, true, false))
	if !strings.Contains(groupsHelp, "members") {
		t.Fatalf("expected Groups tab help to mention 'members', got %q", groupsHelp)
	}

	m, _ := app.Update(tea.KeyPressMsg{Code: 'g', Text: "g"})
	app = m.(App)
	if !app.multi.IsOpen() {
		t.Fatal("expected pressing 'g' on Users tab to open user's groups multiselect modal")
	}
}
