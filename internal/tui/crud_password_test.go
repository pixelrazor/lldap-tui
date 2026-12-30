package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/pixelrazor/lldap-tui/internal/config"
	"github.com/pixelrazor/lldap-tui/internal/lldap"
	"github.com/pixelrazor/lldap-tui/internal/theme"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/form"
)

func TestPasswordChangePolicy(t *testing.T) {
	adminUser := lldap.User{ID: "admin", Groups: []lldap.Group{{ID: 1, DisplayName: lldap.GroupAdmin}}}
	bob := lldap.User{ID: "bob"}

	app := NewApp(Options{Config: config.DefaultConfig(), Registry: theme.NewRegistry(), DemoMode: true})
	app.connected = true

	// Admin can change anyone's password without old password.
	app.claims = lldap.JWTClaims{User: "admin", Groups: []string{lldap.GroupAdmin}}
	if reqOld, ok, _ := app.passwordChangePolicy(bob); !ok || reqOld {
		t.Fatalf("expected admin allowed without old pw, got reqOld=%v ok=%v", reqOld, ok)
	}

	// Password manager can change bob, not admin.
	app.claims = lldap.JWTClaims{User: "pwmgr", Groups: []string{lldap.GroupPasswordManager}}
	if reqOld, ok, _ := app.passwordChangePolicy(bob); !ok || reqOld {
		t.Fatalf("expected pwmgr allowed for bob without old pw, got reqOld=%v ok=%v", reqOld, ok)
	}
	if _, ok, _ := app.passwordChangePolicy(adminUser); ok {
		t.Fatal("expected pwmgr blocked from changing admin password")
	}

	// Regular user can only change self and must provide old password.
	app.claims = lldap.JWTClaims{User: "bob"}
	if reqOld, ok, _ := app.passwordChangePolicy(bob); !ok || !reqOld {
		t.Fatalf("expected bob allowed for self WITH old pw, got reqOld=%v ok=%v", reqOld, ok)
	}
	if _, ok, _ := app.passwordChangePolicy(adminUser); ok {
		t.Fatal("expected bob blocked from changing admin password")
	}
}

func TestPasswordModalOpenAndDemoSubmit(t *testing.T) {
	app := NewApp(Options{Config: config.DefaultConfig(), Registry: theme.NewRegistry(), DemoMode: true})

	m, _ := app.Update(tea.KeyPressMsg{Code: 'p', Text: "p"})
	app = m.(App)
	if !app.form.IsOpen() {
		t.Fatal("expected password modal to open on 'p'")
	}

	m, cmd := app.Update(form.SubmitMsg{
		ID:     formPasswordPrefix + "admin",
		Values: map[string]string{"new_password": "new-secret-password", "confirm_password": "new-secret-password"},
	})
	app = execCmds(t, m.(App), cmd)
	if app.statusMsg != "Password updated for admin" {
		t.Fatalf("unexpected statusMsg: %q", app.statusMsg)
	}
}
