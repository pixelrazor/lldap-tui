<div align="center">
  <img src="docs/assets/logo.svg" alt="lldap-tui — A smooth, themeable terminal UI for LLDAP" width="840" />
  <br /><br />
  <a href="https://github.com/pixelrazor/lldap-tui/actions/workflows/ci.yml"><img src="https://github.com/pixelrazor/lldap-tui/actions/workflows/ci.yml/badge.svg" alt="CI" /></a>
  <img src="https://img.shields.io/badge/Go-1.26%2B-00ADD8?logo=go&logoColor=white" alt="Go 1.26+" />
  <img src="https://img.shields.io/badge/License-MIT-cba6f7" alt="MIT License" />
  <br /><br />
  <strong>Fast, keyboard-first directory management for <a href="https://github.com/lldap/lldap">LLDAP</a> — built with Bubble Tea v2 and Lip Gloss v2.</strong>
</div>

---

## Why `lldap-tui`?

- **Keyboard & mouse fluent** — fast Vim/Tab shortcuts plus `micro`-inspired mouse support (click, hover, scroll-under-cursor, and draggable split panes) planned right in Phase 1.
- **Effortless theming** — 6 curated presets out of the box, live-preview theme picker (`T`), and partial custom JSON overrides.
- **Instant demo mode** — explore the interface right away without pointing it at a live server.
- **Pure-Go LLDAP client** — lightweight HTTP/GraphQL client matching LLDAP's [`schema.graphql`](https://github.com/lldap/lldap/blob/main/schema.graphql).
- **Zero-stress architecture** — clean, testable Go packages working toward full parity with the LLDAP Web UI.

## Quickstart

Requires **Go 1.26+**.

```bash
git clone https://github.com/pixelrazor/lldap-tui.git
cd lldap-tui

# Build and launch in demo mode
make build
./bin/lldap-tui
```

### Connect to an LLDAP Server

*(Interactive masked login + OS keyring session persistence is coming next in Phase 1 PR #3 & #4.)*

```bash
LLDAP_TUI_PASSWORD="your-password" ./bin/lldap-tui \
  --url https://ldap.example.com \
  --username admin \
  --theme auto
```

Supported environment variables: `LLDAP_TUI_URL`, `LLDAP_TUI_USERNAME`, `LLDAP_TUI_PASSWORD` (never persisted), `LLDAP_TUI_THEME`, `LLDAP_TUI_THEMES_DIR`, and `BUBBLETEA_LOG`.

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

## Theming

Includes `catppuccin-mocha` (default dark), `catppuccin-latte` (default light), `tokyo-night`, `nord`, `gruvbox-dark`, and `dracula`. Drop any partial `*.json` file into `~/.config/lldap-tui/themes/` to create your own — see [docs/theming.md](docs/theming.md).

## Documentation

| Doc | What's inside |
| --- | --- |
| [Bubble Tea v2 & Elm Guide](docs/bubbletea-and-elm.md) | Friendly primer on The Elm Architecture using real code from this repo |
| [Architecture](docs/architecture.md) | Package map, auth/session lifecycle, token storage policy, logging & theming |
| [Theming](docs/theming.md) | All 16 palette tokens, presets, and custom JSON theme examples |
| [Roadmap](docs/roadmap.md) | Full LLDAP Web UI parity tracker across Phases 1–4 |
| [AGENTS.md](AGENTS.md) | Go conventions, Bubble Tea v2 idioms, security rules, and dev commands |

## Roadmap Snapshot

- [x] Starter scaffold, GraphQL client, theming engine, demo mode, CI, docs & SVG logo
- [ ] **Phase 1:** Charm `log/v2`, keyring-first session storage, auto token refresh, `micro`-style mouse foundation, interactive masked Login view
- [ ] **Phase 2:** Live `/` filtering, Users & Groups CRUD (`huh/v2` forms), membership management
- [ ] **Phase 3:** Pure-Go `opaque-ke 0.7` password changes, email password reset, non-admin self-service
- [ ] **Phase 4:** Custom schema/attribute CRUD, avatars, multi-server profiles, command palette

See [docs/roadmap.md](docs/roadmap.md) for the full checklist.

## Development

```bash
bash scripts/setup-env.sh   # Installs Go, golangci-lint v2, gopls & downloads modules
make test-race              # Run race-enabled tests
make lint                   # Run golangci-lint v2
make vet                    # Run go vet
```

## License

MIT — see [LICENSE](LICENSE).
