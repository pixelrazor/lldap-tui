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

- **Keyboard & mouse fluent** — fast Vim/Tab shortcuts plus `micro`-inspired mouse support built in (click, hover, scroll-under-cursor, click-outside-to-dismiss modals, and draggable split panes; disable with `--no-mouse` or `"mouse": false`).
- **Effortless theming** — 6 curated presets out of the box, live-preview theme picker (`T`), and partial custom JSON overrides.
- **Instant demo mode** — explore the interface right away without pointing it at a live server.
- **Pure-Go LLDAP client** — lightweight HTTP/GraphQL client matching LLDAP's [`schema.graphql`](https://github.com/lldap/lldap/blob/main/schema.graphql).
- **Zero-stress architecture** — clean, testable Go packages working toward full parity with the LLDAP Web UI.

## Quickstart

Requires **Go 1.26+**.

```bash
git clone https://github.com/pixelrazor/lldap-tui.git
cd lldap-tui

# Build and launch (opens interactive masked Login, or resumes a cached keyring session)
make build
./bin/lldap-tui

# Jump straight into demo mode without a server
./bin/lldap-tui --demo
```

### Connect to an LLDAP Server

By default, `./bin/lldap-tui` shows an interactive masked login screen (`EchoPassword`). After a successful sign-in, your server URL and username are saved in `~/.config/lldap-tui/config.json` (`0600`, never passwords). When **Remember session** is enabled, the revocable refresh token is stored in your OS keyring (with a 2-second timeout) so running `./bin/lldap-tui` with no flags automatically logs you back in. On headless Linux servers without a desktop keyring, set `"token_storage": "file"` in `config.json` to opt into `0600` file storage.

For headless or scripted runs, you can also pass credentials via environment variable:

```bash
LLDAP_TUI_PASSWORD="your-password" ./bin/lldap-tui \
  --url https://ldap.example.com \
  --username admin \
  --theme auto
```

Useful flags: `--url`, `--username`, `--theme`, `--config`, `--demo`, `--no-mouse`, `--log-file`, `--log-level`, `--version`.

Supported environment variables: `LLDAP_TUI_URL`, `LLDAP_TUI_USERNAME`, `LLDAP_TUI_PASSWORD` (never persisted), `LLDAP_TUI_THEME`, `LLDAP_TUI_THEMES_DIR`, `LLDAP_TUI_TOKEN_STORAGE` (`keyring` | `file` | `none`), `LLDAP_TUI_MOUSE`, `LLDAP_TUI_LOG`, `LLDAP_TUI_LOG_LEVEL`, and `BUBBLETEA_LOG`.

## Keybindings

| Key | Action |
| --- | --- |
| `↑` / `k`, `↓` / `j` | Move selection |
| `tab` / `l` / `→` | Next tab |
| `shift+tab` / `h` / `←` | Previous tab |
| `1`, `2`, `3` | Jump to Users / Groups / Schema |
| `/` | Filter current list |
| `n` / `e` / `d` | Create / edit / delete selected user or group |
| `m` | Manage user ↔ group memberships |
| `p` | Set / change user password (OPAQUE) |
| `t` | Cycle theme |
| `T` | Open theme picker (live preview) |
| `r` | Refresh data from LLDAP |
| `L` | Sign out / switch server |
| `?` | Toggle full help |
| `q` / `ctrl+c` | Quit |

Mouse works everywhere out of the box: click tabs, rows, badges, and modal buttons; double-click rows to activate; scroll whichever pane your cursor hovers over without clicking first; drag the split-pane border to resize; and click outside any modal to dismiss it.

## Theming

Includes `catppuccin-mocha` (default dark), `catppuccin-latte` (default light), `tokyo-night`, `nord`, `gruvbox-dark`, and `dracula`. Drop any partial `*.json` file into `~/.config/lldap-tui/themes/` to create your own — see [docs/theming.md](docs/theming.md).

## Documentation

| Doc | What's inside |
| --- | --- |
| [TUI Components (`internal/tui/README.md`)](internal/tui/README.md) | Component catalog, event routing, hit-zone IDs, and modal keyboard + mouse contract |
| [Bubble Tea v2 & Elm Guide](docs/bubbletea-and-elm.md) | Friendly primer on The Elm Architecture using real code from this repo |
| [Architecture](docs/architecture.md) | Package map, auth/session lifecycle, token storage policy, logging & theming |
| [Theming](docs/theming.md) | All 16 palette tokens, presets, and custom JSON theme examples |
| [Roadmap](docs/roadmap.md) | Full LLDAP Web UI parity tracker across Phases 1–4 |
| [AGENTS.md](AGENTS.md) | Go conventions, Bubble Tea v2 idioms, security rules, and dev commands |

## Roadmap Snapshot

- [x] Starter scaffold, GraphQL client, theming engine, demo mode, CI, docs & SVG logo
- [x] **Phase 1:** Charm `log/v2`, keyring-first session storage, auto token refresh, `micro`-style mouse foundation, interactive masked Login view
- [x] **Phase 2:** Users & Groups CRUD modals, bidirectional membership management
- [x] **Phase 3:** Pure-Go `opaque-ke 0.7` password changes, email password reset, non-admin self-service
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
