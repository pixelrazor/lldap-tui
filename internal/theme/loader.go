package theme

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Registry manages built-in and user-loaded [Theme]s in deterministic order.
type Registry struct {
	order  []string
	themes map[string]Theme
}

// NewRegistry returns a [Registry] pre-populated with all built-in themes.
func NewRegistry() *Registry {
	r := &Registry{
		themes: make(map[string]Theme, len(builtinPresets)),
	}
	for _, t := range builtinPresets {
		r.register(t)
	}
	return r
}

func (r *Registry) register(t Theme) {
	key := normalizeName(t.Name)
	t.Name = key
	if t.DisplayName == "" {
		t.DisplayName = key
	}
	if _, exists := r.themes[key]; !exists {
		r.order = append(r.order, key)
	}
	r.themes[key] = t
}

func normalizeName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

// LoadDir loads every *.json theme file from dir and registers or overrides
// entries in the registry. A missing directory is treated as a no-op.
func (r *Registry) LoadDir(dir string) error {
	if dir == "" {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("read themes dir %q: %w", dir, err)
	}

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Name() < entries[j].Name()
	})

	for _, entry := range entries {
		if entry.IsDir() || strings.ToLower(filepath.Ext(entry.Name())) != ".json" {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		if err := r.loadFile(path); err != nil {
			return err
		}
	}
	return nil
}

func (r *Registry) loadFile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read theme file %q: %w", path, err)
	}

	var t Theme
	if err := json.Unmarshal(data, &t); err != nil {
		return fmt.Errorf("parse theme file %q: %w", path, err)
	}

	if strings.TrimSpace(t.Name) == "" {
		base := filepath.Base(path)
		t.Name = strings.TrimSuffix(base, filepath.Ext(base))
	}
	if t.Appearance != AppearanceLight && t.Appearance != AppearanceDark {
		t.Appearance = AppearanceDark
	}

	base := r.defaultPalette(t.Appearance == AppearanceDark)
	t.Palette = t.Palette.MergeDefaults(base)
	r.register(t)
	return nil
}

func (r *Registry) defaultPalette(isDark bool) Palette {
	if isDark {
		return r.themes[defaultDarkThemeName].Palette
	}
	return r.themes[defaultLightThemeName].Palette
}

// Get returns the theme with the given name if registered.
func (r *Registry) Get(name string) (Theme, bool) {
	t, ok := r.themes[normalizeName(name)]
	return t, ok
}

// Resolve returns the requested theme, selecting the default dark or light
// theme when name is empty, "auto", or unknown.
func (r *Registry) Resolve(name string, isDark bool) Theme {
	key := normalizeName(name)
	if key != "" && key != "auto" {
		if t, ok := r.themes[key]; ok {
			return t
		}
	}
	if isDark {
		return r.themes[defaultDarkThemeName]
	}
	return r.themes[defaultLightThemeName]
}

// List returns all registered themes in deterministic order.
func (r *Registry) List() []Theme {
	out := make([]Theme, 0, len(r.order))
	for _, key := range r.order {
		out = append(out, r.themes[key])
	}
	return out
}

// Next returns the theme following currentName, wrapping around to the first theme.
func (r *Registry) Next(currentName string) Theme {
	if len(r.order) == 0 {
		return Theme{}
	}
	key := normalizeName(currentName)
	for i, name := range r.order {
		if name == key {
			return r.themes[r.order[(i+1)%len(r.order)]]
		}
	}
	return r.themes[r.order[0]]
}
