package lldap

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestLoginStoresTokens(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/auth/simple/login" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if r.Method != http.MethodPost {
			t.Fatalf("unexpected method: %s", r.Method)
		}
		var body struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if body.Username != "admin" || body.Password != "pw" {
			t.Fatalf("unexpected creds: %+v", body)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(AuthTokens{
			Token:        "jwt-token",
			RefreshToken: "refresh-token",
		})
	}))
	defer srv.Close()

	client := NewClient(srv.URL + "/")
	tokens, err := client.Login(context.Background(), "admin", "pw")
	if err != nil {
		t.Fatalf("Login failed: %v", err)
	}
	if tokens.Token != "jwt-token" || client.Token() != "jwt-token" {
		t.Fatalf("expected stored jwt-token, got %q / %q", tokens.Token, client.Token())
	}
}

func TestListUsersAndGroupsAndSchema(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/graphql" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer tok-123" {
			t.Fatalf("unexpected auth header: %q", got)
		}
		var req struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode gql body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		trimmed := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(req.Query), "query {"))
		switch {
		case strings.HasPrefix(trimmed, "users {"):
			_, _ = w.Write([]byte(`{"data":{"users":[{"id":"alice","email":"alice@example.com","displayName":"Alice"}]}}`))
		case strings.HasPrefix(trimmed, "groups {"):
			_, _ = w.Write([]byte(`{"data":{"groups":[{"id":1,"displayName":"developers"}]}}`))
		case strings.HasPrefix(trimmed, "schema {"):
			_, _ = w.Write([]byte(`{"data":{"schema":{"userSchema":{"attributes":[{"name":"mail","attributeType":"STRING","isVisible":true,"isEditable":true}]},"groupSchema":{"attributes":[]}}}}`))
		default:
			t.Fatalf("unexpected query: %s", req.Query)
		}
	}))
	defer srv.Close()

	client := NewClient(srv.URL, WithToken("tok-123"))
	ctx := context.Background()

	users, err := client.ListUsers(ctx)
	if err != nil {
		t.Fatalf("ListUsers failed: %v", err)
	}
	if len(users) != 1 || users[0].ID != "alice" {
		t.Fatalf("unexpected users: %+v", users)
	}

	groups, err := client.ListGroups(ctx)
	if err != nil {
		t.Fatalf("ListGroups failed: %v", err)
	}
	if len(groups) != 1 || groups[0].DisplayName != "developers" {
		t.Fatalf("unexpected groups: %+v", groups)
	}

	schema, err := client.GetSchema(ctx)
	if err != nil {
		t.Fatalf("GetSchema failed: %v", err)
	}
	if len(schema.UserSchema.Attributes) != 1 || schema.UserSchema.Attributes[0].Name != "mail" {
		t.Fatalf("unexpected schema: %+v", schema)
	}
}

func TestCreateUserAndAddToGroup(t *testing.T) {
	var seenCreate, seenAdd bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(req.Query, "createUser"):
			seenCreate = true
			_, _ = w.Write([]byte(`{"data":{"createUser":{"id":"bob","email":"bob@example.com","displayName":"Bob"}}}`))
		case strings.Contains(req.Query, "addUserToGroup"):
			seenAdd = true
			if req.Variables["userId"] != "bob" {
				t.Fatalf("expected userId bob, got %v", req.Variables["userId"])
			}
			_, _ = w.Write([]byte(`{"data":{"addUserToGroup":{"ok":true}}}`))
		default:
			t.Fatalf("unexpected mutation: %s", req.Query)
		}
	}))
	defer srv.Close()

	client := NewClient(srv.URL, WithToken("tok"))
	user, err := client.CreateUser(context.Background(), CreateUserInput{
		ID:          "bob",
		Email:       "bob@example.com",
		DisplayName: "Bob",
	})
	if err != nil {
		t.Fatalf("CreateUser failed: %v", err)
	}
	if user.ID != "bob" {
		t.Fatalf("unexpected created user: %+v", user)
	}
	if err := client.AddUserToGroup(context.Background(), "bob", 2); err != nil {
		t.Fatalf("AddUserToGroup failed: %v", err)
	}
	if !seenCreate || !seenAdd {
		t.Fatalf("expected both mutations to run: create=%v add=%v", seenCreate, seenAdd)
	}
}

func TestHTTPErrorAndGraphQLError(t *testing.T) {
	t.Run("http 401", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
		}))
		defer srv.Close()

		client := NewClient(srv.URL)
		_, err := client.ListUsers(context.Background())
		if err == nil || !strings.Contains(err.Error(), "401") {
			t.Fatalf("expected HTTP 401 error, got %v", err)
		}
	})

	t.Run("graphql error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":null,"errors":[{"message":"permission denied"}]}`))
		}))
		defer srv.Close()

		client := NewClient(srv.URL)
		_, err := client.ListUsers(context.Background())
		if err == nil || !strings.Contains(err.Error(), "permission denied") {
			t.Fatalf("expected graphql error, got %v", err)
		}
	})
}

func TestRefreshLogoutAndSettings(t *testing.T) {
	var sawRefresh, sawLogout bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth/refresh":
			sawRefresh = true
			if r.Header.Get("refresh-token") != "rt-old" {
				t.Fatalf("expected refresh-token rt-old, got %q", r.Header.Get("refresh-token"))
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"token":"jwt-fresh"}`))
		case "/auth/logout":
			sawLogout = true
			if r.Header.Get("refresh-token") != "rt-old" {
				t.Fatalf("expected logout refresh-token rt-old, got %q", r.Header.Get("refresh-token"))
			}
			w.WriteHeader(http.StatusOK)
		case "/settings":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"password_reset_enabled":true}`))
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	var callbackTokens AuthTokens
	client := NewClient(
		srv.URL,
		WithToken("jwt-old"),
		WithRefreshToken("rt-old"),
		WithOnTokenRefreshed(func(tok AuthTokens) { callbackTokens = tok }),
	)

	tokens, err := client.Refresh(context.Background())
	if err != nil {
		t.Fatalf("Refresh failed: %v", err)
	}
	if tokens.Token != "jwt-fresh" || tokens.RefreshToken != "rt-old" {
		t.Fatalf("unexpected refreshed tokens: %+v", tokens)
	}
	if callbackTokens.Token != "jwt-fresh" {
		t.Fatalf("expected refresh callback to run, got %+v", callbackTokens)
	}

	settings, err := client.GetSettings(context.Background())
	if err != nil {
		t.Fatalf("GetSettings failed: %v", err)
	}
	if !settings.PasswordResetEnabled {
		t.Fatal("expected PasswordResetEnabled to be true")
	}

	if err := client.Logout(context.Background()); err != nil {
		t.Fatalf("Logout failed: %v", err)
	}
	if client.Token() != "" || client.RefreshToken() != "" {
		t.Fatal("expected tokens to be cleared after logout")
	}
	if !sawRefresh || !sawLogout {
		t.Fatalf("expected refresh and logout requests: refresh=%v logout=%v", sawRefresh, sawLogout)
	}
}

func TestDoGraphQLAutoRefreshesOn401(t *testing.T) {
	var gqlCalls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/graphql":
			gqlCalls++
			if gqlCalls == 1 {
				http.Error(w, "expired", http.StatusUnauthorized)
				return
			}
			if r.Header.Get("Authorization") != "Bearer jwt-new" {
				t.Fatalf("expected retried bearer jwt-new, got %q", r.Header.Get("Authorization"))
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":{"apiVersion":"1.2.3"}}`))
		case "/auth/refresh":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"token":"jwt-new","refreshToken":"rt-new"}`))
		}
	}))
	defer srv.Close()

	client := NewClient(srv.URL, WithToken("jwt-expired"), WithRefreshToken("rt-old"))
	ver, err := client.APIVersion(context.Background())
	if err != nil {
		t.Fatalf("APIVersion failed after refresh: %v", err)
	}
	if ver != "1.2.3" || gqlCalls != 2 || client.RefreshToken() != "rt-new" {
		t.Fatalf("unexpected retry state: ver=%q calls=%d rt=%q", ver, gqlCalls, client.RefreshToken())
	}
}

func TestParseJWTClaims(t *testing.T) {
	now := time.Now().UTC()
	payload, err := json.Marshal(JWTClaims{
		Exp:    now.Add(time.Hour).Unix(),
		User:   "alice",
		Groups: []string{GroupAdmin, GroupPasswordManager},
	})
	if err != nil {
		t.Fatalf("marshal claims: %v", err)
	}
	tok := "hdr." + base64.RawURLEncoding.EncodeToString(payload) + ".sig"

	claims, err := ParseJWTClaims(tok)
	if err != nil {
		t.Fatalf("ParseJWTClaims failed: %v", err)
	}
	if claims.User != "alice" || !claims.IsAdmin() || !claims.IsPasswordManager() {
		t.Fatalf("unexpected claims: %+v", claims)
	}
	if claims.IsExpired(now) {
		t.Fatal("expected claims not to be expired")
	}
	if !claims.IsExpired(now.Add(2 * time.Hour)) {
		t.Fatal("expected claims to be expired in 2h")
	}
	if _, err := ParseJWTClaims("not-a-jwt"); err == nil {
		t.Fatal("expected error for malformed JWT")
	}
}

func TestUpdateDeleteAndGroupDetailsMutations(t *testing.T) {
	seen := map[string]bool{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(req.Query, "updateUser"):
			user, ok := req.Variables["user"].(map[string]any)
			if !ok || user["id"] != "alice" || user["displayName"] != "Alice Updated" {
				t.Fatalf("unexpected updateUser vars: %+v", req.Variables)
			}
			seen["updateUser"] = true
			_, _ = w.Write([]byte(`{"data":{"updateUser":{"ok":true}}}`))
		case strings.Contains(req.Query, "updateGroup"):
			group, ok := req.Variables["group"].(map[string]any)
			if !ok || group["id"] != float64(2) || group["displayName"] != "engineers" {
				t.Fatalf("unexpected updateGroup vars: %+v", req.Variables)
			}
			seen["updateGroup"] = true
			_, _ = w.Write([]byte(`{"data":{"updateGroup":{"ok":true}}}`))
		case strings.Contains(req.Query, "createGroupWithDetails"):
			request, ok := req.Variables["request"].(map[string]any)
			if !ok || request["displayName"] != "platform" {
				t.Fatalf("unexpected createGroupWithDetails vars: %+v", req.Variables)
			}
			seen["createGroupWithDetails"] = true
			_, _ = w.Write([]byte(`{"data":{"createGroupWithDetails":{"id":9,"displayName":"platform"}}}`))
		case strings.Contains(req.Query, "deleteUser"):
			if req.Variables["userId"] != "bob" {
				t.Fatalf("unexpected deleteUser vars: %+v", req.Variables)
			}
			seen["deleteUser"] = true
			_, _ = w.Write([]byte(`{"data":{"deleteUser":{"ok":true}}}`))
		case strings.Contains(req.Query, "deleteGroup"):
			if req.Variables["groupId"] != float64(9) {
				t.Fatalf("unexpected deleteGroup vars: %+v", req.Variables)
			}
			seen["deleteGroup"] = true
			_, _ = w.Write([]byte(`{"data":{"deleteGroup":{"ok":true}}}`))
		case strings.Contains(req.Query, "removeUserFromGroup"):
			if req.Variables["userId"] != "alice" || req.Variables["groupId"] != float64(2) {
				t.Fatalf("unexpected removeUserFromGroup vars: %+v", req.Variables)
			}
			seen["removeUserFromGroup"] = true
			_, _ = w.Write([]byte(`{"data":{"removeUserFromGroup":{"ok":true}}}`))
		default:
			t.Fatalf("unexpected mutation: %s", req.Query)
		}
	}))
	defer srv.Close()

	client := NewClient(srv.URL, WithToken("tok"))
	ctx := context.Background()

	display := "Alice Updated"
	if err := client.UpdateUser(ctx, UpdateUserInput{ID: "alice", DisplayName: &display}); err != nil {
		t.Fatalf("UpdateUser failed: %v", err)
	}
	groupName := "engineers"
	if err := client.UpdateGroup(ctx, UpdateGroupInput{ID: 2, DisplayName: &groupName}); err != nil {
		t.Fatalf("UpdateGroup failed: %v", err)
	}
	g, err := client.CreateGroupWithDetails(ctx, CreateGroupInput{DisplayName: "platform"})
	if err != nil {
		t.Fatalf("CreateGroupWithDetails failed: %v", err)
	}
	if g.ID != 9 || g.DisplayName != "platform" {
		t.Fatalf("unexpected group returned: %+v", g)
	}
	if err := client.DeleteUser(ctx, "bob"); err != nil {
		t.Fatalf("DeleteUser failed: %v", err)
	}
	if err := client.DeleteGroup(ctx, 9); err != nil {
		t.Fatalf("DeleteGroup failed: %v", err)
	}
	if err := client.RemoveUserFromGroup(ctx, "alice", 2); err != nil {
		t.Fatalf("RemoveUserFromGroup failed: %v", err)
	}

	for _, name := range []string{"updateUser", "updateGroup", "createGroupWithDetails", "deleteUser", "deleteGroup", "removeUserFromGroup"} {
		if !seen[name] {
			t.Fatalf("expected mutation %q to be called", name)
		}
	}
}

func TestIsProtectedGroup(t *testing.T) {
	cases := []struct {
		name string
		want bool
	}{
		{"lldap_admin", true},
		{"lldap_password_manager", true},
		{"LLDAP_STRICT_READONLY", true},
		{" lldap_custom ", true},
		{"developers", false},
		{"my_lldap_group", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := IsProtectedGroup(tc.name); got != tc.want {
			t.Errorf("IsProtectedGroup(%q) = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestSchemaAndObjectClassMutations(t *testing.T) {
	seen := make(map[string]map[string]any)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode graphql request: %v", err)
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		for _, op := range []string{
			"addUserAttribute", "addGroupAttribute",
			"deleteUserAttribute", "deleteGroupAttribute",
			"addUserObjectClass", "addGroupObjectClass",
			"deleteUserObjectClass", "deleteGroupObjectClass",
		} {
			if strings.Contains(req.Query, op) {
				seen[op] = req.Variables
				_, _ = w.Write([]byte(`{"data":{"` + op + `":{"ok":true}}}`))
				return
			}
		}
		t.Errorf("unexpected query: %s", req.Query)
		http.Error(w, "unexpected query", http.StatusBadRequest)
	}))
	defer srv.Close()

	client := NewClient(srv.URL, WithToken("tok"))
	ctx := context.Background()

	attr := AddAttributeInput{
		Name:          "department",
		AttributeType: AttributeTypeString,
		IsList:        true,
		IsVisible:     true,
		IsEditable:    false,
	}
	if err := client.AddUserAttribute(ctx, attr); err != nil {
		t.Fatalf("AddUserAttribute failed: %v", err)
	}
	if err := client.AddGroupAttribute(ctx, attr); err != nil {
		t.Fatalf("AddGroupAttribute failed: %v", err)
	}
	if err := client.DeleteUserAttribute(ctx, "department"); err != nil {
		t.Fatalf("DeleteUserAttribute failed: %v", err)
	}
	if err := client.DeleteGroupAttribute(ctx, "department"); err != nil {
		t.Fatalf("DeleteGroupAttribute failed: %v", err)
	}
	if err := client.AddUserObjectClass(ctx, "posixAccount"); err != nil {
		t.Fatalf("AddUserObjectClass failed: %v", err)
	}
	if err := client.AddGroupObjectClass(ctx, "posixGroup"); err != nil {
		t.Fatalf("AddGroupObjectClass failed: %v", err)
	}
	if err := client.DeleteUserObjectClass(ctx, "posixAccount"); err != nil {
		t.Fatalf("DeleteUserObjectClass failed: %v", err)
	}
	if err := client.DeleteGroupObjectClass(ctx, "posixGroup"); err != nil {
		t.Fatalf("DeleteGroupObjectClass failed: %v", err)
	}

	if got := seen["addUserAttribute"]; got["name"] != "department" || got["attributeType"] != AttributeTypeString || got["isList"] != true || got["isVisible"] != true || got["isEditable"] != false {
		t.Fatalf("unexpected addUserAttribute vars: %+v", got)
	}
	for _, op := range []string{
		"addUserAttribute", "addGroupAttribute",
		"deleteUserAttribute", "deleteGroupAttribute",
		"addUserObjectClass", "addGroupObjectClass",
		"deleteUserObjectClass", "deleteGroupObjectClass",
	} {
		if _, ok := seen[op]; !ok {
			t.Fatalf("expected mutation %q to be called", op)
		}
	}
}

func TestValidateAttributeName(t *testing.T) {
	valid := []string{"department", "AttrName-01", "posixAccount", "x1"}
	for _, name := range valid {
		if err := ValidateAttributeName(name); err != nil {
			t.Errorf("ValidateAttributeName(%q) unexpected error: %v", name, err)
		}
	}
	invalid := []string{"", "   ", "first_name", "my attr", "bad#char", "café"}
	for _, name := range invalid {
		if err := ValidateAttributeName(name); err == nil {
			t.Errorf("ValidateAttributeName(%q) expected error, got nil", name)
		}
	}
}

func TestDoGraphQLSerializesConcurrent401Refresh(t *testing.T) {
	const workers = 5
	var refreshCalls atomic.Int32
	var expiredSeen atomic.Int32
	release := make(chan struct{})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/auth/refresh" {
			refreshCalls.Add(1)
			time.Sleep(25 * time.Millisecond)
			_, _ = w.Write([]byte(`{"token":"jwt-fresh","refreshToken":"rt-fresh"}`))
			return
		}
		if r.Header.Get("Authorization") == "Bearer jwt-expired" {
			// Wait until all workers have hit the server with the expired token.
			if expiredSeen.Add(1) == workers {
				close(release)
			}
			<-release
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if r.Header.Get("Authorization") != "Bearer jwt-fresh" {
			http.Error(w, "unexpected token", http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"data":{"apiVersion":"1"}}`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, WithToken("jwt-expired"), WithRefreshToken("rt-old"))
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := client.APIVersion(context.Background())
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("expected concurrent APIVersion call to succeed after single refresh, got %v", err)
		}
	}
	if got := refreshCalls.Load(); got != 1 {
		t.Fatalf("expected exactly 1 /auth/refresh call, got %d", got)
	}
}
