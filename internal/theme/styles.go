package theme

import (
	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/textinput"
	"charm.land/lipgloss/v2"
)

// Styles contains all [lipgloss.Style] values, [help.Styles], and
// [textinput.Styles] derived from a [Theme]'s semantic [Palette].
type Styles struct {
	Header                    lipgloss.Style
	Title                     lipgloss.Style
	Badge                     lipgloss.Style
	BadgeHover                lipgloss.Style
	BadgeOK                   lipgloss.Style
	BadgeWarn                 lipgloss.Style
	BadgeErr                  lipgloss.Style
	TabBar                    lipgloss.Style
	TabActive                 lipgloss.Style
	TabInactive               lipgloss.Style
	TabHover                  lipgloss.Style
	Panel                     lipgloss.Style
	PanelFocused              lipgloss.Style
	Divider                   lipgloss.Style
	DividerHover              lipgloss.Style
	SectionTitle              lipgloss.Style
	ListItem                  lipgloss.Style
	ModalListItem             lipgloss.Style
	ListHover                 lipgloss.Style
	ListSelected              lipgloss.Style
	DetailKey                 lipgloss.Style
	DetailValue               lipgloss.Style
	Muted                     lipgloss.Style
	Link                      lipgloss.Style
	Button                    lipgloss.Style
	ButtonActive              lipgloss.Style
	ButtonHover               lipgloss.Style
	Checkbox                  lipgloss.Style
	ToastOK                   lipgloss.Style
	ToastWarn                 lipgloss.Style
	ToastErr                  lipgloss.Style
	Modal                     lipgloss.Style
	ModalTitle                lipgloss.Style
	StatusBar                 lipgloss.Style
	FooterKey                 lipgloss.Style
	FooterDesc                lipgloss.Style
	FooterSep                 lipgloss.Style
	FooterHover               lipgloss.Style
	FooterDangerHover         lipgloss.Style
	ContextMenu               lipgloss.Style
	ContextMenuText           lipgloss.Style
	ContextMenuKey            lipgloss.Style
	ContextMenuDanger         lipgloss.Style
	ContextMenuDangerSelected lipgloss.Style
	ContextMenuSep            lipgloss.Style
	Help                      help.Styles
	TextInput                 textinput.Styles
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
			Background(bg).
			Foreground(text).
			Padding(0, 1),
		ModalListItem: lipgloss.NewStyle().
			Background(surface).
			Foreground(text).
			Padding(0, 1),
		ListSelected: lipgloss.NewStyle().
			Background(selectionBg).
			Foreground(selectionFg).
			Bold(true).
			Padding(0, 1),
		DetailKey: lipgloss.NewStyle().
			Foreground(textMuted),
		DetailValue: lipgloss.NewStyle().
			Foreground(text),
		Muted: lipgloss.NewStyle().
			Foreground(textMuted),
		Link: lipgloss.NewStyle().
			Foreground(info).
			Underline(true),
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
		FooterKey: lipgloss.NewStyle().
			Background(surface).
			Foreground(accentSecondary).
			Bold(true),
		FooterDesc: lipgloss.NewStyle().
			Background(surface).
			Foreground(textMuted),
		FooterSep: lipgloss.NewStyle().
			Background(surface).
			Foreground(border),
		FooterHover: lipgloss.NewStyle().
			Background(selectionBg).
			Foreground(selectionFg).
			Bold(true),
		FooterDangerHover: lipgloss.NewStyle().
			Background(errColor).
			Foreground(textInverse).
			Bold(true),
		ContextMenu: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(borderFocused).
			Background(surface).
			Foreground(text).
			Padding(0, 1),
		ContextMenuText: lipgloss.NewStyle().
			Background(surface).
			Foreground(text),
		ContextMenuKey: lipgloss.NewStyle().
			Background(surface).
			Foreground(textMuted),
		ContextMenuDanger: lipgloss.NewStyle().
			Background(surface).
			Foreground(errColor),
		ContextMenuDangerSelected: lipgloss.NewStyle().
			Background(errColor).
			Foreground(textInverse).
			Bold(true).
			Padding(0, 1),
		ContextMenuSep: lipgloss.NewStyle().
			Background(surface).
			Foreground(border),
		Help: help.Styles{
			Ellipsis:       helpSep,
			ShortKey:       helpKey,
			ShortDesc:      helpDesc,
			ShortSeparator: helpSep,
			FullKey:        helpKey,
			FullDesc:       helpDesc,
			FullSeparator:  helpSep,
		},
		BadgeHover: lipgloss.NewStyle().
			Background(selectionBg).
			Foreground(accent).
			Bold(true).
			Padding(0, 1),
		TabHover: lipgloss.NewStyle().
			Background(surfaceAlt).
			Foreground(text).
			Padding(0, 2),
		Divider: lipgloss.NewStyle().
			Foreground(border),
		DividerHover: lipgloss.NewStyle().
			Foreground(accent).
			Bold(true),
		ListHover: lipgloss.NewStyle().
			Background(surfaceAlt).
			Foreground(text).
			Padding(0, 1),
		Button: lipgloss.NewStyle().
			Background(surfaceAlt).
			Foreground(text).
			Padding(0, 2),
		ButtonHover: lipgloss.NewStyle().
			Background(selectionBg).
			Foreground(accent).
			Bold(true).
			Padding(0, 2),
		ButtonActive: lipgloss.NewStyle().
			Background(accent).
			Foreground(textInverse).
			Bold(true).
			Padding(0, 2),
		Checkbox: lipgloss.NewStyle().
			Foreground(text).
			Padding(0, 1),
		ToastOK: lipgloss.NewStyle().
			Background(success).
			Foreground(textInverse).
			Bold(true).
			Padding(0, 2),
		ToastWarn: lipgloss.NewStyle().
			Background(warning).
			Foreground(textInverse).
			Bold(true).
			Padding(0, 2),
		ToastErr: lipgloss.NewStyle().
			Background(errColor).
			Foreground(textInverse).
			Bold(true).
			Padding(0, 2),
		TextInput: textinput.Styles{
			Focused: textinput.StyleState{
				Placeholder: lipgloss.NewStyle().Foreground(textMuted),
				Suggestion:  lipgloss.NewStyle().Foreground(textMuted),
				Prompt:      lipgloss.NewStyle().Foreground(accent).Bold(true),
				Text:        lipgloss.NewStyle().Foreground(text),
			},
			Blurred: textinput.StyleState{
				Placeholder: lipgloss.NewStyle().Foreground(textMuted),
				Suggestion:  lipgloss.NewStyle().Foreground(textMuted),
				Prompt:      lipgloss.NewStyle().Foreground(textMuted),
				Text:        lipgloss.NewStyle().Foreground(textMuted),
			},
			Cursor: textinput.CursorStyle{
				Color: accent,
				Blink: true,
			},
		},
	}
}
