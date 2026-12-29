# lldap-tui

A modern, themeable terminal UI for [LLDAP](https://github.com/lldap/lldap) written in Go with [Bubble Tea v2](https://charm.land/bubbletea/v2) and related Charm libraries.

## Tech Stack

- **Go 1.26+**
- **[Bubble Tea v2](https://github.com/charmbracelet/bubbletea)** (`charm.land/bubbletea/v2`) — Elm-architecture TUI runtime with native terminal background detection and declarative `tea.View`
- **[Lip Gloss v2](https://github.com/charmbracelet/lipgloss)** (`charm.land/lipgloss/v2`) — layout, borders, and styling driven by semantic theme palettes
- **[Bubbles v2](https://github.com/charmbracelet/bubbles)** (`charm.land/bubbles/v2`) — reusable key bindings, help view, and upcoming lists/tables/inputs
- **[Huh v2](https://github.com/charmbracelet/huh)** (`charm.land/huh/v2`) — ready for user/group creation and editing forms
- **Pure-stdlib LLDAP GraphQL client** (`internal/lldap`) matching LLDAP's [`schema.graphql`](https://github.com/lldap/lldap/blob/main/schema.graphql)

## Current Status (Starter Scaffold)

- Root TUI shell with responsive split view (list + detail pane on wide terminals, single pane when narrow)
- Tabs for **Users**, **Groups**, and **Schema**
- Built-in **demo mode** when no LLDAP credentials are provided so the UI is immediately explorable
- Pure-stdlib LLDAP HTTP/GraphQL client with unit tests (`Login`, `APIVersion`, `ListUsers`, `GetUser`, `ListGroups`, `GetGroup`, `GetSchema`, `CreateUser`, `DeleteUser`, `CreateGroup`, `DeleteGroup`, `AddUserToGroup`, `RemoveUserFromGroup`)
- JSON config loader with environment variable overrides (`internal/config`)
- Pluggable theming engine with 6 built-in presets, automatic light/dark selection, live theme switcher overlay, and custom JSON theme loading (`internal/theme`)

## Roadmap

- Interactive user & group creation/editing forms via Huh v2
- Live filtering/fuzzy search and group membership toggling
- Password reset & custom attribute management
- JWT refresh token flow and keyring-backed credential storage
- Confirmation modals, toast notifications, and command palette

## Quickstart

```bash
# Resolve dependencies (requires Go 1.26+)
go mod tidy

# Build and run in demo mode
make build
./bin/lldap-tui
```

### Connecting to LLDAP

Pass connection flags, edit `~/.config/lldap-tui/config.json`, or set environment variables:

```bash
LLDAP_TUI_PASSWORD="your-password" ./bin/lldap-tui \
  --url https://ldap.example.com \
  --username admin \
  --theme auto
```

Supported environment variables:

| Variable | Description |
| --- | --- |
| `LLDAP_TUI_URL` | LLDAP base URL (e.g. `http://localhost:17170`) |
| `LLDAP_TUI_USERNAME` | Login username |
| `LLDAP_TUI_PASSWORD` | Login password (never persisted to disk) |
| `LLDAP_TUI_THEME` | Theme name or `auto` |
| `LLDAP_TUI_THEMES_DIR` | Directory containing custom `*.json` themes |
| `BUBBLETEA_LOG` | Optional debug log file path |

## Theming

Built-in themes:

- `catppuccin-mocha` (default dark)
- `catppuccin-latte` (default light)
- `tokyo-night`
- `nord`
- `gruvbox-dark`
- `dracula`

Press `t` to cycle themes or `T` to open the theme picker overlay with live preview (`↑`/`↓` preview, `enter` apply, `esc` revert).

### Custom Themes

Drop any `*.json` file into `~/.config/lldap-tui/themes/`. You only need to specify the color tokens you want to override—missing tokens inherit from the base dark or light preset:

```json
{
  "name": "my-theme",
  "display_name": "My Theme",
  "appearance": "dark",
  "palette": {
    "accent": "#ff7a93",
    "border_focused": "#ff7a93"
  }
}
```

## Keybindings

| Key | Action |
| --- | --- |
| `↑` / `k`, `↓` / `j` | Move selection |
| `tab` / `l` / `→` | Next tab |
| `shift+tab` / `h` / `←` | Previous tab |
| `1`, `2`, `3` | Jump to Users / Groups / Schema |
| `t` | Cycle theme |
| `T` | Open theme picker (live preview) |
| `r` | Refresh data from LLDAP |
| `?` | Toggle full help |
| `q` / `ctrl+c` | Quit |

## Development & Environment Setup

Run the idempotent setup script (also wired into `.agents/environment.json` for cloud dev environments):

```bash
bash scripts/setup-env.sh
```

The script installs Go 1.26.x (if missing), `golangci-lint` v2, and `gopls`, and runs `go mod download` when `go.sum` exists. In restricted-network environments, allow outbound HTTPS access to:

- `go.dev`
- `dl.google.com`
- `proxy.golang.org`
- `sum.golang.org`
- `storage.googleapis.com`

## License

MIT — see [LICENSE](LICENSE).
