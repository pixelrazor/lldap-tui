package tui

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pixelrazor/lldap-tui/internal/avatar"
	"github.com/pixelrazor/lldap-tui/internal/lldap"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/form"
	"github.com/pixelrazor/lldap-tui/internal/tui/views/groups"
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

func writeTempPNG(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "avatar.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create temp png: %v", err)
	}
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	// (0,0) left fully transparent to verify white background compositing.
	img.Set(0, 0, color.NRGBA{R: 0, G: 0, B: 0, A: 0})
	img.Set(4, 4, color.NRGBA{R: 220, G: 40, B: 40, A: 255})
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatalf("encode png: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close temp png: %v", err)
	}
	return path
}

func writeTempGIF(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "avatar.gif")
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create temp gif: %v", err)
	}
	pal := color.Palette{color.White, color.RGBA{R: 30, G: 150, B: 90, A: 255}}
	img := image.NewPaletted(image.Rect(0, 0, 8, 8), pal)
	img.SetColorIndex(2, 2, 1)
	if err := gif.Encode(f, img, nil); err != nil {
		_ = f.Close()
		t.Fatalf("encode gif: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close temp gif: %v", err)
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

	// Non-image files are rejected.
	badFile := filepath.Join(t.TempDir(), "not-image.txt")
	if err := os.WriteFile(badFile, []byte("hello world"), 0o600); err != nil {
		t.Fatalf("write bad file: %v", err)
	}
	if _, err := avatar.LoadJPEGBase64(badFile); err == nil {
		t.Fatal("expected avatar.LoadJPEGBase64 to reject non-image file")
	}
}

func TestAvatarAutoConvertFromPNGAndGIF(t *testing.T) {
	// PNG with transparency converts to valid JPEG composited onto white.
	pngPath := writeTempPNG(t)
	b64, err := avatar.LoadJPEGBase64(pngPath)
	if err != nil {
		t.Fatalf("expected PNG auto-conversion to succeed: %v", err)
	}
	jpgBytes, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		t.Fatalf("decode base64: %v", err)
	}
	decoded, err := jpeg.Decode(bytes.NewReader(jpgBytes))
	if err != nil {
		t.Fatalf("expected converted PNG to decode as JPEG: %v", err)
	}
	r, g, b, _ := decoded.At(0, 0).RGBA()
	if r>>8 < 240 || g>>8 < 240 || b>>8 < 240 {
		t.Fatalf("expected transparent PNG pixel composited onto white, got RGB(%d,%d,%d)", r>>8, g>>8, b>>8)
	}

	// GIF converts to valid JPEG.
	gifPath := writeTempGIF(t)
	b64, err = avatar.LoadJPEGBase64(gifPath)
	if err != nil {
		t.Fatalf("expected GIF auto-conversion to succeed: %v", err)
	}
	jpgBytes, err = base64.StdEncoding.DecodeString(b64)
	if err != nil {
		t.Fatalf("decode gif base64: %v", err)
	}
	if _, err := jpeg.DecodeConfig(bytes.NewReader(jpgBytes)); err != nil {
		t.Fatalf("expected converted GIF to decode as JPEG: %v", err)
	}

	// Existing JPEG passes through byte-for-byte unchanged.
	jpgPath := writeTempJPEG(t)
	orig, err := os.ReadFile(jpgPath)
	if err != nil {
		t.Fatalf("read original jpeg: %v", err)
	}
	b64, err = avatar.LoadJPEGBase64(jpgPath)
	if err != nil {
		t.Fatalf("expected JPEG passthrough to succeed: %v", err)
	}
	got, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		t.Fatalf("decode jpeg base64: %v", err)
	}
	if !bytes.Equal(orig, got) {
		t.Fatal("expected existing JPEG bytes to pass through without re-encoding")
	}
}

func TestUserAttributesAndAvatarUploadAndClear(t *testing.T) {
	app := newDemoApp()
	jpgPath := writeTempJPEG(t)

	// Add a custom list integer schema attribute via DemoBackend so refreshes keep it.
	if err := app.backend.AddAttribute(context.Background(), "user", lldap.AddAttributeInput{
		Name:          "ports",
		AttributeType: lldap.AttributeTypeInteger,
		IsList:        true,
		IsVisible:     true,
		IsEditable:    true,
	}); err != nil {
		t.Fatalf("AddAttribute(ports) failed: %v", err)
	}
	app = execCmds(t, app, app.fetchDataCmd())

	// Update alice's department, ports list, and upload a real JPEG avatar.
	m, cmd := app.Update(form.SubmitMsg{
		ID: formUserAttrsPrefix + "alice",
		Values: map[string]string{
			"attr.department": "Platform",
			"attr.ports":      "8080, 8443",
			"avatar_path":     jpgPath,
		},
	})
	app = execCmds(t, m.(App), cmd)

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
	for _, it := range users.BuildItems(app.rawUsers, &app.rawSchema.UserSchema, "") {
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
	m, cmd = app.Update(form.SubmitMsg{
		ID: formUserAttrsPrefix + "alice",
		Values: map[string]string{
			"attr.department": "",
			"attr.ports":      "8080, 8443",
			"clear_avatar":    "true",
		},
	})
	app = execCmds(t, m.(App), cmd)
	alice, _ = app.findUser("alice")
	if alice.Avatar != "" {
		t.Fatal("expected alice avatar to be cleared")
	}
	if _, exists := attrValuesMap(alice.Attributes)["department"]; exists {
		t.Fatal("expected department attribute to be removed")
	}
}

func TestCustomJPEGPhotoSummaryAndClearCheckbox(t *testing.T) {
	app := newDemoApp()
	jpgPath := writeTempJPEG(t)

	if err := app.backend.AddAttribute(context.Background(), "user", lldap.AddAttributeInput{
		Name:          "badge_photo",
		AttributeType: lldap.AttributeTypeJPEGPhoto,
		IsVisible:     true,
		IsEditable:    true,
	}); err != nil {
		t.Fatalf("AddAttribute(badge_photo) failed: %v", err)
	}
	if err := app.backend.AddAttribute(context.Background(), "group", lldap.AddAttributeInput{
		Name:          "logo",
		AttributeType: lldap.AttributeTypeJPEGPhoto,
		IsVisible:     true,
		IsEditable:    false,
	}); err != nil {
		t.Fatalf("AddAttribute(logo) failed: %v", err)
	}
	app = execCmds(t, app, app.fetchDataCmd())

	// Upload custom JPEG_PHOTO for user alice and group developers (ID 2).
	m, cmd := app.Update(form.SubmitMsg{
		ID:     formUserAttrsPrefix + "alice",
		Values: map[string]string{"attr.badge_photo": jpgPath},
	})
	app = execCmds(t, m.(App), cmd)
	m, cmd = app.Update(form.SubmitMsg{
		ID:     formGroupAttrsPrefix + "2",
		Values: map[string]string{"attr.logo": jpgPath},
	})
	app = execCmds(t, m.(App), cmd)

	// Detail views summarize custom JPEG_PHOTO attributes and never dump raw base64.
	alice, _ := app.findUser("alice")
	rawUserPhoto := attrValuesMap(alice.Attributes)["badge_photo"][0]
	var sawUserSummary bool
	for _, it := range users.BuildItems(app.rawUsers, &app.rawSchema.UserSchema, "") {
		if it.ID != "alice" {
			continue
		}
		for _, f := range it.Fields {
			if f.Key == "badge_photo" {
				sawUserSummary = true
				if !strings.HasPrefix(f.Value, "Set (") || strings.Contains(f.Value, rawUserPhoto) {
					t.Fatalf("expected summarized badge_photo, got %q", f.Value)
				}
			}
		}
	}
	if !sawUserSummary {
		t.Fatal("expected badge_photo field in alice detail view")
	}

	devs, _ := app.findGroup(2)
	rawGroupPhoto := attrValuesMap(devs.Attributes)["logo"][0]
	var sawGroupSummary bool
	for _, it := range groups.BuildItems(app.rawGroups, &app.rawSchema.GroupSchema, "") {
		if it.ID != "2" {
			continue
		}
		for _, f := range it.Fields {
			if f.Key == "logo" {
				sawGroupSummary = true
				if !strings.HasPrefix(f.Value, "Set (") || strings.Contains(f.Value, rawGroupPhoto) {
					t.Fatalf("expected summarized logo, got %q", f.Value)
				}
			}
		}
	}
	if !sawGroupSummary {
		t.Fatal("expected logo field in developers group detail view")
	}

	// Open user attributes form -> shows "Remove current badge_photo" checkbox.
	_ = app.openUserAttributesForm("alice")
	userFormView := app.form.View(100, 30, nil)
	if !strings.Contains(userFormView, "Remove current badge_photo") {
		t.Fatalf("expected user attributes form to show Remove current badge_photo checkbox, got:\n%s", userFormView)
	}
	app.form.Close()

	// Open group attributes form -> shows "Remove current logo" checkbox.
	_ = app.openGroupAttributesForm(2)
	groupFormView := app.form.View(100, 30, nil)
	if !strings.Contains(groupFormView, "Remove current logo") {
		t.Fatalf("expected group attributes form to show Remove current logo checkbox, got:\n%s", groupFormView)
	}
	app.form.Close()

	// Clear both custom JPEG_PHOTO attributes cleanly.
	m, cmd = app.Update(form.SubmitMsg{
		ID:     formUserAttrsPrefix + "alice",
		Values: map[string]string{"attr.badge_photo": "", "clear.badge_photo": "true"},
	})
	app = execCmds(t, m.(App), cmd)
	m, cmd = app.Update(form.SubmitMsg{
		ID:     formGroupAttrsPrefix + "2",
		Values: map[string]string{"attr.logo": "", "clear.logo": "true"},
	})
	app = execCmds(t, m.(App), cmd)

	alice, _ = app.findUser("alice")
	if _, exists := attrValuesMap(alice.Attributes)["badge_photo"]; exists {
		t.Fatal("expected badge_photo attribute to be cleared")
	}
	devs, _ = app.findGroup(2)
	if _, exists := attrValuesMap(devs.Attributes)["logo"]; exists {
		t.Fatal("expected logo attribute to be cleared")
	}
}
