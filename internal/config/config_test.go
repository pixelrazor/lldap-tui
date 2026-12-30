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
	if got.URL != want.URL || got.Username != want.Username || got.Theme != want.Theme || got.ThemesDir != want.ThemesDir || got.TimeoutSeconds != want.TimeoutSeconds || got.TokenStorage != want.TokenStorage {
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

func TestSaveConnectionCreatesNewConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "config.json")
	fallback := DefaultConfig()
	fallback.TokenStorage = "file"

	if err := SaveConnection(path, fallback, "https://ldap.example.com", "alice"); err != nil {
		t.Fatalf("SaveConnection failed: %v", err)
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
	if got.URL != "https://ldap.example.com" || got.Username != "alice" {
		t.Fatalf("unexpected saved connection: %+v", got)
	}
	if got.TokenStorage != "file" {
		t.Fatalf("expected fallback token storage %q to be kept, got %q", "file", got.TokenStorage)
	}
}

func TestSaveConnectionPreservesExistingPreferences(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	mouseTrue := true
	existing := Config{
		URL:            "https://old.example.com",
		Username:       "olduser",
		Theme:          "nord",
		ThemesDir:      "/opt/themes",
		TimeoutSeconds: 30,
		TokenStorage:   "file",
		Mouse:          &mouseTrue,
	}
	if err := Save(path, existing); err != nil {
		t.Fatalf("Save existing failed: %v", err)
	}

	mouseFalse := false
	fallback := Config{
		Theme:          "dracula",
		ThemesDir:      "/other/themes",
		TimeoutSeconds: 5,
		TokenStorage:   "none",
		Mouse:          &mouseFalse,
	}
	if err := SaveConnection(path, fallback, "https://new.example.com", "admin"); err != nil {
		t.Fatalf("SaveConnection failed: %v", err)
	}

	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if got.URL != "https://new.example.com" || got.Username != "admin" {
		t.Fatalf("unexpected updated connection: %+v", got)
	}
	if got.Theme != "nord" || got.ThemesDir != "/opt/themes" || got.TimeoutSeconds != 30 || got.TokenStorage != "file" || !got.MouseEnabled() {
		t.Fatalf("expected existing preferences to be preserved, got: %+v", got)
	}
}

func TestProfilesLoadSelectAndSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	raw := `{
  "active_profile": "homelab",
  "profiles": {
    "work": {"url": "https://ldap.work.example", "username": "alice"},
    "homelab": {"url": "http://localhost:17170", "username": "admin"}
  },
  "theme": "nord"
}`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.URL != "http://localhost:17170" || cfg.Username != "admin" {
		t.Fatalf("expected active profile homelab applied, got url=%q user=%q", cfg.URL, cfg.Username)
	}
	names := cfg.ProfileNames()
	if len(names) != 2 || names[0] != "homelab" || names[1] != "work" {
		t.Fatalf("expected sorted profile names [homelab work], got %v", names)
	}
	if err := cfg.SelectProfile("missing"); err == nil {
		t.Fatal("expected error for unknown profile")
	}

	if err := SaveActiveProfile(path, cfg, "work"); err != nil {
		t.Fatalf("SaveActiveProfile failed: %v", err)
	}
	reloaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load reloaded failed: %v", err)
	}
	if reloaded.ActiveProfile != "work" || reloaded.URL != "https://ldap.work.example" || reloaded.Username != "alice" || reloaded.Theme != "nord" {
		t.Fatalf("unexpected reloaded profile config: %+v", reloaded)
	}

	// SaveConnection updates active profile entry as well.
	if err := SaveConnection(path, reloaded, "https://ldap2.work.example", "bob"); err != nil {
		t.Fatalf("SaveConnection failed: %v", err)
	}
	reloaded, err = Load(path)
	if err != nil {
		t.Fatalf("Load after SaveConnection failed: %v", err)
	}
	if p := reloaded.Profiles["work"]; p.URL != "https://ldap2.work.example" || p.Username != "bob" {
		t.Fatalf("expected active profile synced, got %+v", p)
	}
}

func TestParseAuthMethod(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{in: "", want: AuthMethodOpaque},
		{in: "opaque", want: AuthMethodOpaque},
		{in: "OPAQUE", want: AuthMethodOpaque},
		{in: "simple", want: AuthMethodSimple},
		{in: " simple ", want: AuthMethodSimple},
		{in: "basic", wantErr: true},
	}
	for _, tc := range cases {
		got, err := ParseAuthMethod(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("ParseAuthMethod(%q): expected error, got %q", tc.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseAuthMethod(%q): unexpected error: %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("ParseAuthMethod(%q): got %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestAuthMethodPrecedenceAndProfileSwitching(t *testing.T) {
	// Default config resolves to opaque.
	def := DefaultConfig()
	if got := def.EffectiveAuthMethod(); got != AuthMethodOpaque {
		t.Fatalf("expected default effective auth method %q, got %q", AuthMethodOpaque, got)
	}

	path := filepath.Join(t.TempDir(), "config.json")
	raw := `{
  "active_profile": "legacy",
  "auth_method": "opaque",
  "profiles": {
    "legacy": {"url": "http://127.0.0.1:17170", "username": "admin", "auth_method": "simple"},
    "modern": {"url": "https://ldap.example.com", "username": "alice"}
  }
}`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if got := cfg.EffectiveAuthMethod(); got != AuthMethodSimple {
		t.Fatalf("expected active legacy profile override %q, got %q", AuthMethodSimple, got)
	}

	// Switching to a profile without auth_method reverts to top-level auth_method.
	if err := cfg.SelectProfile("modern"); err != nil {
		t.Fatalf("SelectProfile(modern) failed: %v", err)
	}
	if got := cfg.EffectiveAuthMethod(); got != AuthMethodOpaque {
		t.Fatalf("expected modern profile to fall back to %q, got %q", AuthMethodOpaque, got)
	}

	// Switching back to legacy restores simple.
	if err := cfg.SelectProfile("legacy"); err != nil {
		t.Fatalf("SelectProfile(legacy) failed: %v", err)
	}
	if got := cfg.EffectiveAuthMethod(); got != AuthMethodSimple {
		t.Fatalf("expected legacy profile %q, got %q", AuthMethodSimple, got)
	}

	// SaveConnection preserves Profile.AuthMethod.
	if err := SaveConnection(path, cfg, "http://127.0.0.1:17171", "root"); err != nil {
		t.Fatalf("SaveConnection failed: %v", err)
	}
	reloaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load after SaveConnection failed: %v", err)
	}
	if got := reloaded.Profiles["legacy"]; got.URL != "http://127.0.0.1:17171" || got.Username != "root" || got.AuthMethod != AuthMethodSimple {
		t.Fatalf("expected SaveConnection to preserve Profile.AuthMethod, got %+v", got)
	}

	// Top-level auth_method applies when profile omits it.
	reloaded.AuthMethod = AuthMethodSimple
	if err := reloaded.SelectProfile("modern"); err != nil {
		t.Fatalf("SelectProfile(modern) failed: %v", err)
	}
	if got := reloaded.EffectiveAuthMethod(); got != AuthMethodSimple {
		t.Fatalf("expected top-level auth_method %q, got %q", AuthMethodSimple, got)
	}

	// Runtime override (env / CLI) takes precedence over per-profile auth_method.
	t.Setenv("LLDAP_TUI_AUTH_METHOD", "opaque")
	if err := reloaded.SelectProfile("legacy"); err != nil {
		t.Fatalf("SelectProfile(legacy) failed: %v", err)
	}
	ApplyEnv(&reloaded)
	if got := reloaded.EffectiveAuthMethod(); got != AuthMethodOpaque {
		t.Fatalf("expected env override %q to beat profile override, got %q", AuthMethodOpaque, got)
	}
}

func TestSaveTokenStorageAndKeyringPrompted(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	existing := Config{
		URL:          "https://ldap.example.com",
		Username:     "alice",
		Theme:        "nord",
		TokenStorage: DefaultTokenStorage,
	}
	if err := Save(path, existing); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	fallback := DefaultConfig()
	fallback.Theme = "dracula"
	if err := SaveTokenStorage(path, fallback, "file", true); err != nil {
		t.Fatalf("SaveTokenStorage failed: %v", err)
	}

	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if got.TokenStorage != "file" || !got.KeyringPrompted {
		t.Fatalf("expected token_storage=file and keyring_prompted=true, got %+v", got)
	}
	if got.URL != "https://ldap.example.com" || got.Username != "alice" || got.Theme != "nord" {
		t.Fatalf("expected existing preferences preserved, got %+v", got)
	}

	// SaveConnection preserves KeyringPrompted and TokenStorage.
	if err := SaveConnection(path, fallback, "https://ldap2.example.com", "bob"); err != nil {
		t.Fatalf("SaveConnection failed: %v", err)
	}
	afterConn, err := Load(path)
	if err != nil {
		t.Fatalf("Load after SaveConnection failed: %v", err)
	}
	if afterConn.TokenStorage != "file" || !afterConn.KeyringPrompted {
		t.Fatalf("expected SaveConnection to preserve token storage and keyring_prompted, got %+v", afterConn)
	}
}

func TestSaveThemePreservesOnDiskOverridesAndIsAtomic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	mouseOn := true
	existing := Config{
		URL:          "https://ldap.example.com",
		Username:     "alice",
		AuthMethod:   AuthMethodOpaque,
		Theme:        "nord",
		TokenStorage: "keyring",
		Mouse:        &mouseOn,
	}
	if err := Save(path, existing); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	// Simulate transient CLI overrides in memory.
	mouseOff := false
	fallback := existing
	fallback.URL = "http://override.invalid"
	fallback.AuthMethod = AuthMethodSimple
	fallback.Mouse = &mouseOff

	if err := SaveTheme(path, fallback, "dracula"); err != nil {
		t.Fatalf("SaveTheme failed: %v", err)
	}

	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if got.Theme != "dracula" {
		t.Fatalf("expected theme=dracula, got %q", got.Theme)
	}
	if got.URL != "https://ldap.example.com" || got.AuthMethod != AuthMethodOpaque || !got.MouseEnabled() {
		t.Fatalf("expected on-disk fields preserved without transient overrides, got %+v", got)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir failed: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "config.json" {
		t.Fatalf("expected no leftover temp files, got %v", entries)
	}
}
