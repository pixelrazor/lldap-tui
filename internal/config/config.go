// Package config manages persistent configuration and environment overrides
// for lldap-tui.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	// DefaultTheme selects the light or dark preset based on terminal background.
	DefaultTheme = "auto"

	// DefaultTimeoutSeconds is the default HTTP timeout for LLDAP requests.
	DefaultTimeoutSeconds = 15

	// DefaultTokenStorage selects the OS keyring for refresh token persistence.
	DefaultTokenStorage = "keyring"

	// AuthMethodOpaque authenticates via LLDAP's zero-knowledge OPAQUE handshake.
	AuthMethodOpaque = "opaque"

	// AuthMethodSimple authenticates via POST /auth/simple/login.
	AuthMethodSimple = "simple"

	// DefaultAuthMethod selects OPAQUE authentication by default.
	DefaultAuthMethod = AuthMethodOpaque

	appDirName     = "lldap-tui"
	configFileName = "config.json"
	themesDirName  = "themes"
)

// ParseAuthMethod validates and normalizes an authentication method string.
// An empty string defaults to [AuthMethodOpaque].
func ParseAuthMethod(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", AuthMethodOpaque:
		return AuthMethodOpaque, nil
	case AuthMethodSimple:
		return AuthMethodSimple, nil
	default:
		return "", fmt.Errorf("invalid auth method %q (expected %q or %q)", raw, AuthMethodOpaque, AuthMethodSimple)
	}
}

// Profile holds saved server connection details for a named environment.
// Passwords are never stored in profiles.
type Profile struct {
	URL        string `json:"url"`
	Username   string `json:"username"`
	AuthMethod string `json:"auth_method,omitempty"`
}

// Config holds user-configurable settings for lldap-tui.
// Passwords are never persisted in the config file.
type Config struct {
	URL             string             `json:"url"`
	Username        string             `json:"username"`
	ActiveProfile   string             `json:"active_profile,omitempty"`
	Profiles        map[string]Profile `json:"profiles,omitempty"`
	AuthMethod      string             `json:"auth_method,omitempty"`
	Theme           string             `json:"theme"`
	ThemesDir       string             `json:"themes_dir"`
	TimeoutSeconds  int                `json:"timeout_seconds"`
	TokenStorage    string             `json:"token_storage"`
	KeyringPrompted bool               `json:"keyring_prompted,omitempty"`
	Mouse           *bool              `json:"mouse,omitempty"`

	authMethodOverridden bool
}

// SetAuthMethodOverride sets an explicit runtime auth method override (from
// environment variables or CLI flags) that takes precedence over per-profile
// and top-level config values.
func (c *Config) SetAuthMethodOverride(method string) {
	c.AuthMethod = method
	c.authMethodOverridden = true
}

// EffectiveAuthMethod returns the active auth method honoring runtime
// overrides, then the active profile's auth_method, then top-level auth_method,
// and finally [DefaultAuthMethod].
func (c Config) EffectiveAuthMethod() string {
	if c.authMethodOverridden {
		if c.AuthMethod == "" {
			return DefaultAuthMethod
		}
		return c.AuthMethod
	}
	if c.ActiveProfile != "" {
		if prof, ok := c.Profiles[c.ActiveProfile]; ok && prof.AuthMethod != "" {
			return prof.AuthMethod
		}
	}
	if c.AuthMethod != "" {
		return c.AuthMethod
	}
	return DefaultAuthMethod
}

// MouseEnabled reports whether mouse tracking is enabled. It defaults to true
// when [Config.Mouse] is nil.
func (c Config) MouseEnabled() bool {
	if c.Mouse == nil {
		return true
	}
	return *c.Mouse
}

// ProfileNames returns the sorted list of configured profile names.
func (c Config) ProfileNames() []string {
	if len(c.Profiles) == 0 {
		return nil
	}
	return slices.Sorted(maps.Keys(c.Profiles))
}

// SelectProfile activates the named [Profile] and copies its URL and username
// onto the top-level [Config] fields.
func (c *Config) SelectProfile(name string) error {
	prof, ok := c.Profiles[name]
	if !ok {
		return fmt.Errorf("profile %q not found in config", name)
	}
	c.ActiveProfile = name
	c.URL = prof.URL
	c.Username = prof.Username
	return nil
}

// DefaultConfig returns a [Config] populated with [DefaultTheme],
// [DefaultThemesDir], [DefaultTimeoutSeconds], and [DefaultTokenStorage].
func DefaultConfig() Config {
	themesDir, err := DefaultThemesDir()
	if err != nil {
		themesDir = ""
	}
	return Config{
		Theme:          DefaultTheme,
		ThemesDir:      themesDir,
		TimeoutSeconds: DefaultTimeoutSeconds,
		TokenStorage:   DefaultTokenStorage,
	}
}

// DefaultConfigPath returns the platform-appropriate path to config.json
// under [os.UserConfigDir].
func DefaultConfigPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config dir: %w", err)
	}
	return filepath.Join(dir, appDirName, configFileName), nil
}

// DefaultThemesDir returns the platform-appropriate directory for custom theme
// JSON files under [os.UserConfigDir].
func DefaultThemesDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config dir: %w", err)
	}
	return filepath.Join(dir, appDirName, themesDirName), nil
}

// Load reads a [Config] from path. If the file does not exist, [DefaultConfig] is returned.
// Zero-valued fields are populated with defaults.
func Load(path string) (Config, error) {
	cfg := DefaultConfig()
	if path == "" {
		return cfg, nil
	}

	// #nosec G304 -- config path comes from os.UserConfigDir or explicit --config flag.
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return Config{}, fmt.Errorf("read config %q: %w", path, err)
	}

	var parsed Config
	if err := json.Unmarshal(data, &parsed); err != nil {
		return Config{}, fmt.Errorf("parse config %q: %w", path, err)
	}

	cfg.URL = parsed.URL
	cfg.Username = parsed.Username
	cfg.ActiveProfile = parsed.ActiveProfile
	cfg.AuthMethod = parsed.AuthMethod
	if len(parsed.Profiles) > 0 {
		cfg.Profiles = maps.Clone(parsed.Profiles)
		if cfg.ActiveProfile != "" && cfg.URL == "" && cfg.Username == "" {
			if prof, ok := cfg.Profiles[cfg.ActiveProfile]; ok {
				cfg.URL = prof.URL
				cfg.Username = prof.Username
			}
		}
	}
	if parsed.Theme != "" {
		cfg.Theme = parsed.Theme
	}
	if parsed.ThemesDir != "" {
		cfg.ThemesDir = parsed.ThemesDir
	}
	if parsed.TimeoutSeconds > 0 {
		cfg.TimeoutSeconds = parsed.TimeoutSeconds
	}
	if parsed.TokenStorage != "" {
		cfg.TokenStorage = parsed.TokenStorage
	}
	cfg.KeyringPrompted = parsed.KeyringPrompted
	if parsed.Mouse != nil {
		v := *parsed.Mouse
		cfg.Mouse = &v
	}
	return cfg, nil
}

// ApplyEnv overrides [Config] fields from environment variables when set.
func ApplyEnv(cfg *Config) {
	if v := os.Getenv("LLDAP_TUI_URL"); v != "" {
		cfg.URL = v
	}
	if v := os.Getenv("LLDAP_TUI_USERNAME"); v != "" {
		cfg.Username = v
	}
	if v := os.Getenv("LLDAP_TUI_AUTH_METHOD"); v != "" {
		cfg.SetAuthMethodOverride(v)
	}
	if v := os.Getenv("LLDAP_TUI_THEME"); v != "" {
		cfg.Theme = v
	}
	if v := os.Getenv("LLDAP_TUI_THEMES_DIR"); v != "" {
		cfg.ThemesDir = v
	}
	if v := os.Getenv("LLDAP_TUI_TOKEN_STORAGE"); v != "" {
		cfg.TokenStorage = v
	}
	switch os.Getenv("LLDAP_TUI_MOUSE") {
	case "false", "0":
		f := false
		cfg.Mouse = &f
	case "true", "1":
		t := true
		cfg.Mouse = &t
	}
}

// PasswordFromEnv returns the LLDAP password from LLDAP_TUI_PASSWORD.
// It is intentionally kept out of [Config] so credentials are not written to disk.
func PasswordFromEnv() string {
	return os.Getenv("LLDAP_TUI_PASSWORD")
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create config dir %q: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, ".lldap-tui-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp config file in %q: %w", dir, err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp config %q: %w", tmpPath, err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp config %q: %w", tmpPath, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp config %q: %w", tmpPath, err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("replace config %q: %w", path, err)
	}
	cleanup = false
	return nil
}

// Save writes cfg atomically as indented JSON to path, creating parent
// directories with 0700 permissions and the config file with 0600 permissions.
func Save(path string, cfg Config) error {
	if path == "" {
		return errors.New("config path must not be empty")
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	data = append(data, '\n')
	return writeFileAtomic(path, data, 0o600)
}

// Update reloads path (when it already exists and parses cleanly) so transient
// CLI/env overrides in fallback are never written to disk, applies mutate, and
// atomically writes the resulting [Config] back to path.
func Update(path string, fallback Config, mutate func(*Config) error) error {
	if path == "" {
		return errors.New("config path must not be empty")
	}
	toSave := fallback
	if _, err := os.Stat(path); err == nil {
		if onDisk, loadErr := Load(path); loadErr == nil {
			toSave = onDisk
		}
	}
	if err := mutate(&toSave); err != nil {
		return err
	}
	return Save(path, toSave)
}

// SaveConnection persists url and username to path via [Update].
// When an active profile is selected, that profile entry is kept in sync.
func SaveConnection(path string, fallback Config, url, username string) error {
	return Update(path, fallback, func(cfg *Config) error {
		cfg.URL = url
		cfg.Username = username
		if cfg.ActiveProfile != "" && cfg.Profiles != nil {
			if existing, ok := cfg.Profiles[cfg.ActiveProfile]; ok {
				existing.URL = url
				existing.Username = username
				cfg.Profiles[cfg.ActiveProfile] = existing
			}
		}
		return nil
	})
}

// SaveActiveProfile persists name as the active [Profile] in path via [Update].
func SaveActiveProfile(path string, fallback Config, name string) error {
	return Update(path, fallback, func(cfg *Config) error {
		return cfg.SelectProfile(name)
	})
}

// SaveTheme persists themeName to path via [Update], preserving existing
// on-disk preferences so transient CLI flags are not saved.
func SaveTheme(path string, fallback Config, themeName string) error {
	return Update(path, fallback, func(cfg *Config) error {
		cfg.Theme = themeName
		return nil
	})
}

// SaveTokenStorage persists tokenStorage and keyringPrompted to path via [Update],
// preserving existing on-disk preferences so transient CLI flags are not saved.
func SaveTokenStorage(path string, fallback Config, tokenStorage string, keyringPrompted bool) error {
	return Update(path, fallback, func(cfg *Config) error {
		cfg.TokenStorage = tokenStorage
		cfg.KeyringPrompted = keyringPrompted
		return nil
	})
}
