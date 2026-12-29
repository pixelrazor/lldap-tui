package theme

import (
	"charm.land/bubbles/v2/help"
	"charm.land/lipgloss/v2"
)

// Styles contains all [lipgloss.Style] values and [help.Styles] derived from a
// [Theme]'s semantic [Palette].
type Styles struct {
	Header       lipgloss.Style
	Title        lipgloss.Style
	Badge        lipgloss.Style
	BadgeOK      lipgloss.Style
	BadgeWarn    lipgloss.Style
	BadgeErr     lipgloss.Style
	TabBar       lipgloss.Style
	TabActive    lipgloss.Style
	TabInactive  lipgloss.Style
	Panel        lipgloss.Style
	PanelFocused lipgloss.Style
	SectionTitle lipgloss.Style
	ListItem     lipgloss.Style
	ListSelected lipgloss.Style
	DetailKey    lipgloss.Style
	DetailValue  lipgloss.Style
	Muted        lipgloss.Style
	Modal        lipgloss.Style
	ModalTitle   lipgloss.Style
	StatusBar    lipgloss.Style
	Help         help.Styles
}

// BuildStyles constructs a complete [Styles] set from t.
func BuildStyles(t Theme) Styles {
	p := t.Palette

	bg := lipgloss.Color(p.Background)
	surface := lipgloss.Color(p.Surface)
	surfaceAlt := lipgloss.Color(p.SurfaceAlt)
	border := lipgloss.Color(p.Border)
	borderFocused := lipgloss.Color(p.BorderFocused)
	text := lipgloss.Color(p.Text)
	textMuted := lipgloss.Color(p.TextMuted)
	textInverse := lipgloss.Color(p.TextInverse)
	accent := lipgloss.Color(p.Accent)
	accentSecondary := lipgloss.Color(p.AccentSecondary)
	success := lipgloss.Color(p.Success)
	warning := lipgloss.Color(p.Warning)
	errColor := lipgloss.Color(p.Error)
	info := lipgloss.Color(p.Info)
	selectionBg := lipgloss.Color(p.SelectionBg)
	selectionFg := lipgloss.Color(p.SelectionFg)

	helpKey := lipgloss.NewStyle().Foreground(accentSecondary).Bold(true)
	helpDesc := lipgloss.NewStyle().Foreground(textMuted)
	helpSep := lipgloss.NewStyle().Foreground(border)

	return Styles{
		Header: lipgloss.NewStyle().
			Background(surface).
			Foreground(text).
			Padding(0, 1),
		Title: lipgloss.NewStyle().
			Foreground(accent).
			Bold(true),
		Badge: lipgloss.NewStyle().
			Background(surfaceAlt).
			Foreground(info).
			Padding(0, 1),
		BadgeOK: lipgloss.NewStyle().
			Background(success).
			Foreground(textInverse).
			Bold(true).
			Padding(0, 1),
		BadgeWarn: lipgloss.NewStyle().
			Background(warning).
			Foreground(textInverse).
			Bold(true).
			Padding(0, 1),
		BadgeErr: lipgloss.NewStyle().
			Background(errColor).
			Foreground(textInverse).
			Bold(true).
			Padding(0, 1),
		TabBar: lipgloss.NewStyle().
			BorderStyle(lipgloss.NormalBorder()).
			BorderBottom(true).
			BorderForeground(border).
			Padding(0, 1),
		TabActive: lipgloss.NewStyle().
			Background(accent).
			Foreground(textInverse).
			Bold(true).
			Padding(0, 2),
		TabInactive: lipgloss.NewStyle().
			Foreground(textMuted).
			Padding(0, 2),
		Panel: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(border).
			Background(bg).
			Foreground(text).
			Padding(0, 1),
		PanelFocused: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(borderFocused).
			Background(bg).
			Foreground(text).
			Padding(0, 1),
		SectionTitle: lipgloss.NewStyle().
			Foreground(accentSecondary).
			Bold(true),
		ListItem: lipgloss.NewStyle().
			Foreground(text).
			Padding(0, 1),
		ListSelected: lipgloss.NewStyle().
			Background(selectionBg).
			Foreground(selectionFg).
			Bold(true).
			Padding(0, 1),
		DetailKey: lipgloss.NewStyle().
			Foreground(textMuted).
			Width(14),
		DetailValue: lipgloss.NewStyle().
			Foreground(text),
		Muted: lipgloss.NewStyle().
			Foreground(textMuted),
		Modal: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(borderFocused).
			Background(surface).
			Foreground(text).
			Padding(1, 2),
		ModalTitle: lipgloss.NewStyle().
			Foreground(accent).
			Bold(true).
			MarginBottom(1),
		StatusBar: lipgloss.NewStyle().
			Background(surface).
			Foreground(textMuted).
			Padding(0, 1),
		Help: help.Styles{
			Ellipsis:       helpSep,
			ShortKey:       helpKey,
			ShortDesc:      helpDesc,
			ShortSeparator: helpSep,
			FullKey:        helpKey,
			FullDesc:       helpDesc,
			FullSeparator:  helpSep,
		},
	}
}
