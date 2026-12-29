package lldap

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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
