//go:build integration

package opaque_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/pixelrazor/lldap-tui/internal/lldap"
)

func TestOPAQUEAgainstLiveLLDAP(t *testing.T) {
	url := os.Getenv("LLDAP_TEST_URL")
	if url == "" {
		url = "http://127.0.0.1:17170"
	}
	adminPass := os.Getenv("LLDAP_TEST_PASSWORD")
	if adminPass == "" {
		t.Skip("LLDAP_TEST_PASSWORD not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	admin := lldap.NewClient(url)
	if _, err := admin.LoginOPAQUE(ctx, "admin", adminPass); err != nil {
		t.Fatalf("admin LoginOPAQUE failed: %v", err)
	}

	userID := "opaque_test_user"
	_, _ = admin.CreateUser(ctx, lldap.CreateUserInput{
		ID:          userID,
		Email:       userID + "@example.com",
		DisplayName: "OPAQUE Test",
	})
	defer func() { _ = admin.DeleteUser(context.Background(), userID) }()

	if err := admin.SetPassword(ctx, userID, "first-secret-pw"); err != nil {
		t.Fatalf("admin SetPassword failed: %v", err)
	}

	user := lldap.NewClient(url)
	if _, err := user.LoginOPAQUE(ctx, userID, "first-secret-pw"); err != nil {
		t.Fatalf("user LoginOPAQUE with first password failed: %v", err)
	}
	if _, err := user.Login(ctx, userID, "first-secret-pw"); err != nil {
		t.Fatalf("user simple Login with first password failed: %v", err)
	}

	if err := user.ChangeOwnPassword(ctx, userID, "wrong-old-pw", "second-secret-pw"); err == nil {
		t.Fatal("expected ChangeOwnPassword with wrong old password to fail")
	}
	if err := user.ChangeOwnPassword(ctx, userID, "first-secret-pw", "second-secret-pw"); err != nil {
		t.Fatalf("user ChangeOwnPassword failed: %v", err)
	}

	if _, err := user.LoginOPAQUE(ctx, userID, "first-secret-pw"); err == nil {
		t.Fatal("expected old password to fail after change")
	}
	if _, err := user.LoginOPAQUE(ctx, userID, "second-secret-pw"); err != nil {
		t.Fatalf("expected new password to succeed via OPAQUE login: %v", err)
	}
}
