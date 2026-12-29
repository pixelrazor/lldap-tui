package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.Theme != DefaultTheme {
		t.Fatalf("expected theme %q, got %q", DefaultTheme, cfg.Theme)
	}
	if cfg.TimeoutSeconds != DefaultTimeoutSeconds {
		t.Fatalf("expected timeout %d, got %d", DefaultTimeoutSeconds, cfg.TimeoutSeconds)
	}
	if cfg.TokenStorage != DefaultTokenStorage {
		t.Fatalf("expected token storage %q, got %q", DefaultTokenStorage, cfg.TokenStorage)
	}
}

func TestLoadMissingFileReturnsDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "does-not-exist.json")
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("unexpected error loading missing file: %v", err)
	}
	if cfg.Theme != DefaultTheme {
		t.Fatalf("expected default theme %q, got %q", DefaultTheme, cfg.Theme)
	}
	if cfg.TimeoutSeconds != DefaultTimeoutSeconds {
		t.Fatalf("expected default timeout %d, got %d", DefaultTimeoutSeconds, cfg.TimeoutSeconds)
	}
	if cfg.TokenStorage != DefaultTokenStorage {
		t.Fatalf("expected default token storage %q, got %q", DefaultTokenStorage, cfg.TokenStorage)
	}
}

func TestSaveAndLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "config.json")
	want := Config{
		URL:            "https://ldap.example.com",
		Username:       "admin",
		Theme:          "nord",
		ThemesDir:      "/tmp/custom-themes",
		TimeoutSeconds: 30,
		TokenStorage:   "file",
	}

	if err := Save(path, want); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat failed: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("expected file mode 0600, got %o", perm)
	}

	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if got != want {
		t.Fatalf("round-trip mismatch:\ngot:  %+v\nwant: %+v", got, want)
	}
}

func TestLoadFillsZeroValueDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "partial.json")
	if err := os.WriteFile(path, []byte(`{"url":"http://localhost:17170"}`), 0o600); err != nil {
		t.Fatalf("write partial config: %v", err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.URL != "http://localhost:17170" {
		t.Fatalf("unexpected url: %q", cfg.URL)
	}
	if cfg.Theme != DefaultTheme {
		t.Fatalf("expected default theme %q, got %q", DefaultTheme, cfg.Theme)
	}
	if cfg.TimeoutSeconds != DefaultTimeoutSeconds {
		t.Fatalf("expected default timeout %d, got %d", DefaultTimeoutSeconds, cfg.TimeoutSeconds)
	}
	if cfg.TokenStorage != DefaultTokenStorage {
		t.Fatalf("expected default token storage %q, got %q", DefaultTokenStorage, cfg.TokenStorage)
	}
}

func TestLoadInvalidJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(path, []byte(`{invalid`), 0o600); err != nil {
		t.Fatalf("write bad config: %v", err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("expected error for invalid JSON, got nil")
	}
}

func TestApplyEnvAndPassword(t *testing.T) {
	t.Setenv("LLDAP_TUI_URL", "https://env.example.com")
	t.Setenv("LLDAP_TUI_USERNAME", "alice")
	t.Setenv("LLDAP_TUI_THEME", "dracula")
	t.Setenv("LLDAP_TUI_THEMES_DIR", "/opt/themes")
	t.Setenv("LLDAP_TUI_TOKEN_STORAGE", "none")
	t.Setenv("LLDAP_TUI_PASSWORD", "s3cr3t")

	cfg := DefaultConfig()
	ApplyEnv(&cfg)

	if cfg.URL != "https://env.example.com" {
		t.Fatalf("unexpected URL: %q", cfg.URL)
	}
	if cfg.Username != "alice" {
		t.Fatalf("unexpected Username: %q", cfg.Username)
	}
	if cfg.Theme != "dracula" {
		t.Fatalf("unexpected Theme: %q", cfg.Theme)
	}
	if cfg.ThemesDir != "/opt/themes" {
		t.Fatalf("unexpected ThemesDir: %q", cfg.ThemesDir)
	}
	if cfg.TokenStorage != "none" {
		t.Fatalf("unexpected TokenStorage: %q", cfg.TokenStorage)
	}
	if pw := PasswordFromEnv(); pw != "s3cr3t" {
		t.Fatalf("unexpected PasswordFromEnv: %q", pw)
	}
}

func TestMouseConfigDefaultAndEnv(t *testing.T) {
	cfg := DefaultConfig()
	if !cfg.MouseEnabled() {
		t.Fatal("expected MouseEnabled to default to true")
	}

	t.Setenv("LLDAP_TUI_MOUSE", "false")
	ApplyEnv(&cfg)
	if cfg.MouseEnabled() {
		t.Fatal("expected LLDAP_TUI_MOUSE=false to disable mouse")
	}

	t.Setenv("LLDAP_TUI_MOUSE", "1")
	ApplyEnv(&cfg)
	if !cfg.MouseEnabled() {
		t.Fatal("expected LLDAP_TUI_MOUSE=1 to enable mouse")
	}
}
