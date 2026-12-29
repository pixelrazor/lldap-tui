# Theming Guide

Every color in `lldap-tui` flows through a single semantic `Palette` struct mapped into Lip Gloss v2 and Bubbles v2 styles. Switching themes updates borders, tabs, badges, lists, modals, and help hints instantaneously—including live preview in the theme picker.

## Built-in Presets

| Name | Display Name | Appearance | Notes |
| --- | --- | --- | --- |
| `catppuccin-mocha` | Catppuccin Mocha | `dark` | Default dark theme |
| `catppuccin-latte` | Catppuccin Latte | `light` | Default light theme |
| `tokyo-night` | Tokyo Night | `dark` | Cool indigo & blue accents |
| `nord` | Nord | `dark` | Calm arctic slate palette |
| `gruvbox-dark` | Gruvbox Dark | `dark` | Warm retro amber & forest tones |
| `dracula` | Dracula | `dark` | Crisp violet & magenta contrast |

Set `"theme": "auto"` (the default) to automatically pick `catppuccin-mocha` on dark terminals and `catppuccin-latte` on light terminals using Bubble Tea v2's `tea.RequestBackgroundColor` / `tea.BackgroundColorMsg`.

## Switching Themes Live

- Press `t` to cycle forward through all registered themes (built-in + custom).
- Press `T` to open the **Theme Picker** overlay:
  - `↑` / `k` and `↓` / `j` preview each theme live behind the modal.
  - `enter` applies the highlighted theme.
  - `esc` (or `T`) cancels and restores the previous theme.

## Creating a Custom Theme

Drop any `*.json` file into `~/.config/lldap-tui/themes/` (or your custom `themes_dir` / `LLDAP_TUI_THEMES_DIR`).

If `name` is omitted, the filename (without `.json`) is used. Any omitted color token inherits from the base dark or light preset via `Palette.MergeDefaults`, so you only need to override the colors you want to tweak:

```json
{
  "name": "solar-flare",
  "display_name": "Solar Flare",
  "appearance": "dark",
  "palette": {
    "accent": "#ff7a45",
    "border_focused": "#ff7a45",
    "accent_secondary": "#ffc069"
  }
}
```

## Palette Token Reference

All values are CSS hex strings (e.g., `"#1e1e2e"`).

| Token | JSON Key | Used For |
| --- | --- | --- |
| `Background` | `background` | Primary panel background |
| `Surface` | `surface` | Header bar, status bar, modal background |
| `SurfaceAlt` | `surface_alt` | Subtle pills and secondary badges |
| `Border` | `border` | Inactive panel borders, dividers, help separators |
| `BorderFocused` | `border_focused` | Focused panel and modal borders |
| `Text` | `text` | Primary body text and detail values |
| `TextMuted` | `text_muted` | Secondary text, inactive tabs, detail keys, help descriptions |
| `TextInverse` | `text_inverse` | Text rendered on solid accent/status badges and active tabs |
| `Accent` | `accent` | Title, active tab fill, modal titles |
| `AccentSecondary` | `accent_secondary` | Section titles and keybinding hints |
| `Success` | `success` | `CONNECTED` badge and success feedback |
| `Warning` | `warning` | `DEMO MODE` badge and warnings |
| `Error` | `error` | `ERROR` badge and validation errors |
| `Info` | `info` | Informational badges (e.g., active theme pill) |
| `SelectionBg` | `selection_bg` | Highlighted list row background |
| `SelectionFg` | `selection_fg` | Highlighted list row text |
