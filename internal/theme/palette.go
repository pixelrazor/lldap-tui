// Package theme defines semantic color palettes, built-in presets, JSON custom
// theme loading, and Lip Gloss v2 style construction for lldap-tui.
package theme

// Appearance indicates whether a [Theme] is designed for dark or light terminals.
type Appearance string

const (
	// AppearanceDark denotes a dark-background [Theme].
	AppearanceDark Appearance = "dark"

	// AppearanceLight denotes a light-background [Theme].
	AppearanceLight Appearance = "light"
)

// Palette defines the semantic color tokens used across all TUI components.
// Colors should be CSS hex strings (e.g. "#1e1e2e").
type Palette struct {
	Background      string `json:"background"`
	Surface         string `json:"surface"`
	SurfaceAlt      string `json:"surface_alt"`
	Border          string `json:"border"`
	BorderFocused   string `json:"border_focused"`
	Text            string `json:"text"`
	TextMuted       string `json:"text_muted"`
	TextInverse     string `json:"text_inverse"`
	Accent          string `json:"accent"`
	AccentSecondary string `json:"accent_secondary"`
	Success         string `json:"success"`
	Warning         string `json:"warning"`
	Error           string `json:"error"`
	Info            string `json:"info"`
	SelectionBg     string `json:"selection_bg"`
	SelectionFg     string `json:"selection_fg"`
}

// MergeDefaults returns a copy of p with any empty color token filled from base.
// This allows custom JSON theme files loaded by [Registry.LoadDir] to override
// only the tokens they care about.
func (p Palette) MergeDefaults(base Palette) Palette {
	fill := func(v, fallback string) string {
		if v == "" {
			return fallback
		}
		return v
	}
	return Palette{
		Background:      fill(p.Background, base.Background),
		Surface:         fill(p.Surface, base.Surface),
		SurfaceAlt:      fill(p.SurfaceAlt, base.SurfaceAlt),
		Border:          fill(p.Border, base.Border),
		BorderFocused:   fill(p.BorderFocused, base.BorderFocused),
		Text:            fill(p.Text, base.Text),
		TextMuted:       fill(p.TextMuted, base.TextMuted),
		TextInverse:     fill(p.TextInverse, base.TextInverse),
		Accent:          fill(p.Accent, base.Accent),
		AccentSecondary: fill(p.AccentSecondary, base.AccentSecondary),
		Success:         fill(p.Success, base.Success),
		Warning:         fill(p.Warning, base.Warning),
		Error:           fill(p.Error, base.Error),
		Info:            fill(p.Info, base.Info),
		SelectionBg:     fill(p.SelectionBg, base.SelectionBg),
		SelectionFg:     fill(p.SelectionFg, base.SelectionFg),
	}
}

// Theme represents a named, self-contained UI theme combining [Appearance]
// metadata with a semantic [Palette].
type Theme struct {
	Name        string     `json:"name"`
	DisplayName string     `json:"display_name"`
	Appearance  Appearance `json:"appearance"`
	Palette     Palette    `json:"palette"`
}
