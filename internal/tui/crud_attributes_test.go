package tui

import (
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pixelrazor/lldap-tui/internal/lldap"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/form"
	"github.com/pixelrazor/lldap-tui/internal/tui/views/users"
)

func writeTempJPEG(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "avatar.jpg")
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create temp jpeg: %v", err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	img.Set(0, 0, color.RGBA{R: 120, G: 180, B: 240, A: 255})
	if err := jpeg.Encode(f, img, nil); err != nil {
		_ = f.Close()
		t.Fatalf("encode jpeg: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close temp jpeg: %v", err)
	}
	return path
}

func TestParseAttributeInputValidation(t *testing.T) {
	// Integer validation.
	intAttr := lldap.AttributeSchema{Name: "badge", AttributeType: lldap.AttributeTypeInteger}
	vals, err := parseAttributeInput(intAttr, "42")
	if err != nil || len(vals) != 1 || vals[0] != "42" {
		t.Fatalf("expected [42], got %v err=%v", vals, err)
	}
	if _, err := parseAttributeInput(intAttr, "not-an-int"); err == nil {
		t.Fatal("expected error for invalid integer")
	}

	// DateTime normalization (YYYY-MM-DD and RFC3339).
	dateAttr := lldap.AttributeSchema{Name: "joined", AttributeType: lldap.AttributeTypeDateTime}
	vals, err = parseAttributeInput(dateAttr, "2026-05-01")
	if err != nil || len(vals) != 1 || vals[0] != "2026-05-01T00:00:00Z" {
		t.Fatalf("expected normalized RFC3339, got %v err=%v", vals, err)
	}
	if _, err := parseAttributeInput(dateAttr, "05/01/2026"); err == nil {
		t.Fatal("expected error for invalid date format")
	}

	// Multi-value string list.
	listAttr := lldap.AttributeSchema{Name: "tags", AttributeType: lldap.AttributeTypeString, IsList: true}
	vals, err = parseAttributeInput(listAttr, "ops, platform , , infra")
	if err != nil || len(vals) != 3 || vals[0] != "ops" || vals[1] != "platform" || vals[2] != "infra" {
		t.Fatalf("expected trimmed list values, got %v err=%v", vals, err)
	}

	// JPEG validation rejects non-JPEG files.
	badFile := filepath.Join(t.TempDir(), "not-jpeg.txt")
	if err := os.WriteFile(badFile, []byte("hello world"), 0o600); err != nil {
		t.Fatalf("write bad file: %v", err)
	}
	if _, err := loadJPEGAsBase64(badFile); err == nil {
		t.Fatal("expected loadJPEGAsBase64 to reject non-JPEG file")
	}
}

func TestUserAttributesAndAvatarUploadAndClear(t *testing.T) {
	app := newDemoApp()
	jpgPath := writeTempJPEG(t)

	// Add a custom list integer schema attribute so we can test editing it.
	app.rawSchema.UserSchema.Attributes = append(app.rawSchema.UserSchema.Attributes, lldap.AttributeSchema{
		Name:          "ports",
		AttributeType: lldap.AttributeTypeInteger,
		IsList:        true,
		IsVisible:     true,
		IsEditable:    true,
	})

	// Update alice's department, ports list, and upload a real JPEG avatar.
	m, _ := app.Update(form.SubmitMsg{
		ID: formUserAttrsPrefix + "alice",
		Values: map[string]string{
			"attr.department": "Platform",
			"attr.ports":      "8080, 8443",
			"avatar_path":     jpgPath,
		},
	})
	app = m.(App)

	alice, ok := app.findUser("alice")
	if !ok {
		t.Fatal("expected alice in demo users")
	}
	if alice.Avatar == "" {
		t.Fatal("expected alice avatar to be populated")
	}
	vals := attrValuesMap(alice.Attributes)
	if strings.Join(vals["department"], ",") != "Platform" {
		t.Fatalf("expected department=Platform, got %v", vals["department"])
	}
	if strings.Join(vals["ports"], ",") != "8080,8443" {
		t.Fatalf("expected ports=[8080,8443], got %v", vals["ports"])
	}

	// Users detail pane shows human-readable Avatar size, never raw base64.
	var foundAlice bool
	for _, it := range users.BuildItems(app.rawUsers, "") {
		if it.ID != "alice" {
			continue
		}
		foundAlice = true
		var sawAvatar, sawDept bool
		for _, f := range it.Fields {
			if f.Key == "Avatar" {
				sawAvatar = true
				if !strings.HasPrefix(f.Value, "Set (") || strings.Contains(f.Value, alice.Avatar) {
					t.Fatalf("expected summarized avatar size, got %q", f.Value)
				}
			}
			if f.Key == "department" && f.Value == "Platform" {
				sawDept = true
			}
		}
		if !sawAvatar || !sawDept {
			t.Fatalf("expected Avatar and department in alice detail fields: %+v", it.Fields)
		}
	}
	if !foundAlice {
		t.Fatal("alice not found in usersView items")
	}

	// Clear avatar and remove department attribute.
	m, _ = app.Update(form.SubmitMsg{
		ID: formUserAttrsPrefix + "alice",
		Values: map[string]string{
			"attr.department": "",
			"attr.ports":      "8080, 8443",
			"clear_avatar":    "true",
		},
	})
	app = m.(App)
	alice, _ = app.findUser("alice")
	if alice.Avatar != "" {
		t.Fatal("expected alice avatar to be cleared")
	}
	if _, exists := attrValuesMap(alice.Attributes)["department"]; exists {
		t.Fatal("expected department attribute to be removed")
	}
}
