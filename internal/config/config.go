// Package config manages persistent configuration and environment overrides
// for lldap-tui.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const (
	// DefaultTheme selects the light or dark preset based on terminal background.
	DefaultTheme = "auto"

	// DefaultTimeoutSeconds is the default HTTP timeout for LLDAP requests.
	DefaultTimeoutSeconds = 15

	// DefaultTokenStorage selects the OS keyring for refresh token persistence.
	DefaultTokenStorage = "keyring"

	appDirName     = "lldap-tui"
	configFileName = "config.json"
	themesDirName  = "themes"
)

// Config holds user-configurable settings for lldap-tui.
// Passwords are never persisted in the config file.
type Config struct {
	URL            string `json:"url"`
	Username       string `json:"username"`
	Theme          string `json:"theme"`
	ThemesDir      string `json:"themes_dir"`
	TimeoutSeconds int    `json:"timeout_seconds"`
	TokenStorage   string `json:"token_storage"`
	Mouse          *bool  `json:"mouse,omitempty"`
}

// MouseEnabled reports whether mouse tracking is enabled. It defaults to true
// when [Config.Mouse] is nil.
func (c Config) MouseEnabled() bool {
	if c.Mouse == nil {
		return true
	}
	return *c.Mouse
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

// Save writes cfg as indented JSON to path, creating parent directories with 0700
// permissions and the config file with 0600 permissions.
func Save(path string, cfg Config) error {
	if path == "" {
		return errors.New("config path must not be empty")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create config dir %q: %w", dir, err)
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("write config %q: %w", path, err)
	}
	return nil
}

// SaveConnection persists url and username to path via [Save].
// If path already exists and loads cleanly, its existing fields are preserved
// so transient CLI flag overrides (such as --theme or --no-mouse) are not
// written to disk. Otherwise fallback is used as the initial [Config].
func SaveConnection(path string, fallback Config, url, username string) error {
	if path == "" {
		return errors.New("config path must not be empty")
	}
	toSave := fallback
	if _, err := os.Stat(path); err == nil {
		if onDisk, loadErr := Load(path); loadErr == nil {
			toSave = onDisk
		}
	}
	toSave.URL = url
	toSave.Username = username
	return Save(path, toSave)
}
