package theme

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestBuiltinPresetsComplete(t *testing.T) {
	reg := NewRegistry()
	themes := reg.List()
	if len(themes) < 6 {
		t.Fatalf("expected at least 6 built-in themes, got %d", len(themes))
	}

	for _, th := range themes {
		if th.Name == "" || th.DisplayName == "" {
			t.Fatalf("theme missing name metadata: %+v", th)
		}
		if th.Appearance != AppearanceDark && th.Appearance != AppearanceLight {
			t.Fatalf("theme %q has invalid appearance %q", th.Name, th.Appearance)
		}
		v := reflect.ValueOf(th.Palette)
		typ := v.Type()
		for i := range v.NumField() {
			if v.Field(i).String() == "" {
				t.Fatalf("theme %q missing palette color %s", th.Name, typ.Field(i).Name)
			}
		}
	}
}

func TestResolveAutoAndFallback(t *testing.T) {
	reg := NewRegistry()

	if got := reg.Resolve("auto", true).Name; got != defaultDarkThemeName {
		t.Fatalf("expected dark default %q, got %q", defaultDarkThemeName, got)
	}
	if got := reg.Resolve("auto", false).Name; got != defaultLightThemeName {
		t.Fatalf("expected light default %q, got %q", defaultLightThemeName, got)
	}
	if got := reg.Resolve("unknown-theme", true).Name; got != defaultDarkThemeName {
		t.Fatalf("expected dark fallback %q, got %q", defaultDarkThemeName, got)
	}
	if got := reg.Resolve("NORD", true).Name; got != "nord" {
		t.Fatalf("expected case-insensitive nord lookup, got %q", got)
	}
}

func TestNextWrapsAround(t *testing.T) {
	reg := NewRegistry()
	themes := reg.List()
	last := themes[len(themes)-1]
	first := themes[0]

	if got := reg.Next(last.Name).Name; got != first.Name {
		t.Fatalf("expected wrap-around to %q, got %q", first.Name, got)
	}
	if got := reg.Next("nonexistent").Name; got != first.Name {
		t.Fatalf("expected unknown theme next to return %q, got %q", first.Name, got)
	}
}

func TestLoadDirPartialCustomThemeAndMissingDir(t *testing.T) {
	reg := NewRegistry()

	// Missing directory should be a no-op.
	if err := reg.LoadDir(filepath.Join(t.TempDir(), "missing")); err != nil {
		t.Fatalf("expected nil error for missing dir, got %v", err)
	}

	dir := t.TempDir()
	custom := `{
		"display_name": "Solar Flare",
		"appearance": "dark",
		"palette": {
			"accent": "#ff6600"
		}
	}`
	if err := os.WriteFile(filepath.Join(dir, "solar-flare.json"), []byte(custom), 0o600); err != nil {
		t.Fatalf("write custom theme: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("ignored"), 0o600); err != nil {
		t.Fatalf("write non-json file: %v", err)
	}

	if err := reg.LoadDir(dir); err != nil {
		t.Fatalf("LoadDir failed: %v", err)
	}

	got, ok := reg.Get("solar-flare")
	if !ok {
		t.Fatal("expected custom theme solar-flare to be loaded")
	}
	if got.DisplayName != "Solar Flare" {
		t.Fatalf("unexpected display name: %q", got.DisplayName)
	}
	if got.Palette.Accent != "#ff6600" {
		t.Fatalf("expected overridden accent #ff6600, got %q", got.Palette.Accent)
	}
	if got.Palette.Background == "" {
		t.Fatal("expected unspecified palette tokens to inherit defaults")
	}
}
