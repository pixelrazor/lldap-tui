package tui

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/pixelrazor/lldap-tui/internal/lldap"
)

func execCmds(t *testing.T, app App, cmd tea.Cmd) App {
	t.Helper()
	var drain func(tea.Cmd, int)
	drain = func(c tea.Cmd, depth int) {
		if depth <= 0 || c == nil {
			return
		}
		for _, msg := range collectMsgs(c) {
			m, nextCmd := app.Update(msg)
			app = m.(App)
			drain(nextCmd, depth-1)
		}
	}
	drain(cmd, 4)
	return app
}

func TestDemoBackendCRUDLifecycle(t *testing.T) {
	ctx := context.Background()
	b := NewDemoBackend()
	if !b.IsDemo() {
		t.Fatal("expected DemoBackend.IsDemo() to be true")
	}

	if err := b.CreateUser(ctx, lldap.CreateUserInput{ID: "carol", Email: "carol@example.com", DisplayName: "Carol"}); err != nil {
		t.Fatalf("CreateUser failed: %v", err)
	}
	if err := b.CreateUser(ctx, lldap.CreateUserInput{ID: "carol"}); err == nil {
		t.Fatal("expected duplicate CreateUser to fail")
	}
	newEmail := "c@example.com"
	av := "b64avatar"
	if err := b.UpdateUser(ctx, lldap.UpdateUserInput{ID: "carol", Email: &newEmail, Avatar: &av}); err != nil {
		t.Fatalf("UpdateUser failed: %v", err)
	}
	if err := b.UpdateUser(ctx, lldap.UpdateUserInput{ID: "carol", RemoveAttributes: []string{"avatar"}}); err != nil {
		t.Fatalf("UpdateUser clear avatar failed: %v", err)
	}
	if err := b.CreateGroup(ctx, "qa"); err != nil {
		t.Fatalf("CreateGroup failed: %v", err)
	}
	snap, err := b.Fetch(ctx, false, "")
	if err != nil {
		t.Fatalf("Fetch failed: %v", err)
	}
	var qaID int
	for _, g := range snap.Groups {
		if g.DisplayName == "qa" {
			qaID = g.ID
		}
	}
	if qaID == 0 {
		t.Fatal("expected created group qa in snapshot")
	}
	if err := b.AddUserToGroup(ctx, "carol", qaID); err != nil {
		t.Fatalf("AddUserToGroup failed: %v", err)
	}
	renamed := "quality"
	if err := b.UpdateGroup(ctx, lldap.UpdateGroupInput{ID: qaID, DisplayName: &renamed}); err != nil {
		t.Fatalf("UpdateGroup failed: %v", err)
	}
	if err := b.RemoveUserFromGroup(ctx, "carol", qaID); err != nil {
		t.Fatalf("RemoveUserFromGroup failed: %v", err)
	}
	if err := b.DeleteGroup(ctx, qaID); err != nil {
		t.Fatalf("DeleteGroup failed: %v", err)
	}
	if err := b.DeleteUser(ctx, "carol"); err != nil {
		t.Fatalf("DeleteUser failed: %v", err)
	}

	if err := b.AddAttribute(ctx, "user", lldap.AddAttributeInput{Name: "badge", AttributeType: lldap.AttributeTypeString, IsVisible: true}); err != nil {
		t.Fatalf("AddAttribute failed: %v", err)
	}
	if err := b.AddAttribute(ctx, "user", lldap.AddAttributeInput{Name: "badge", AttributeType: lldap.AttributeTypeString}); err == nil {
		t.Fatal("expected duplicate AddAttribute to fail")
	}
	if err := b.DeleteAttribute(ctx, "user", "badge"); err != nil {
		t.Fatalf("DeleteAttribute failed: %v", err)
	}
	if err := b.AddObjectClass(ctx, "group", "customClass"); err != nil {
		t.Fatalf("AddObjectClass failed: %v", err)
	}
	if err := b.AddObjectClass(ctx, "group", "customClass"); err == nil {
		t.Fatal("expected duplicate AddObjectClass to fail")
	}
	if err := b.DeleteObjectClass(ctx, "group", "customClass"); err != nil {
		t.Fatalf("DeleteObjectClass failed: %v", err)
	}
}
