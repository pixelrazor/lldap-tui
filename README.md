<div align="center">
  <img src="docs/assets/logo.svg" alt="lldap-tui — A smooth, themeable terminal UI for LLDAP" width="840" />
  <br /><br />
  <a href="https://github.com/pixelrazor/lldap-tui/actions/workflows/ci.yml"><img src="https://github.com/pixelrazor/lldap-tui/actions/workflows/ci.yml/badge.svg" alt="CI" /></a>
  <a href="https://github.com/pixelrazor/lldap-tui/releases/latest"><img src="https://img.shields.io/github/v/release/pixelrazor/lldap-tui?color=cba6f7" alt="Latest Release" /></a>
  <img src="https://img.shields.io/badge/License-MIT-89b4fa" alt="MIT License" />
  <br /><br />
  <strong>Fast, friendly terminal management for <a href="https://github.com/lldap/lldap">LLDAP</a> — built with Bubble Tea v2 and Lip Gloss v2.</strong>
  <br /><br />
  <img src="docs/assets/demo.gif" alt="lldap-tui interactive demo" width="840" />
</div>

---

## Install

Download the latest binary or package from **[GitHub Releases](https://github.com/pixelrazor/lldap-tui/releases/latest)** — no Go toolchain needed.

- **Prebuilt archives:** Linux, macOS, and Windows (`amd64` & `arm64`, `.tar.gz` / `.zip`)
- **Linux packages:** `.deb` (Debian/Ubuntu), `.rpm` (Fedora/RHEL/openSUSE), `.apk` (Alpine)
- **Checksums:** Every release includes a SHA-256 `checksums.txt`

<details>
<summary>Or build from source (requires Go 1.26+)</summary>

```bash
git clone https://github.com/pixelrazor/lldap-tui.git
cd lldap-tui
make build
./bin/lldap-tui
```

</details>

## Quick Start

1. Run `lldap-tui`.
2. Enter your LLDAP server URL, username, and password.
3. That's it!

Your server URL and username are remembered automatically, and with **Remember session** checked, `lldap-tui` stores only a revocable refresh token (never your password) — so next time you can just run:

```bash
lldap-tui
```

Want to try it without connecting to a server first? Run `lldap-tui --demo`.

> **Running on a headless Linux server (no desktop keyring)?**
> See the 1-line setup in [docs/configuration.md](docs/configuration.md#headless-servers-no-desktop-keyring) to persist your session in a private `0600` file.

## Highlights

- **Full LLDAP Web UI parity:** manage users, groups, memberships, custom attributes, LDAP object classes, JPEG avatars, OPAQUE passwords, email resets, and non-admin self-service.
- **Keyboard & mouse fluent:** Vim/Tab shortcuts plus `micro`-style mouse support — click tabs, rows, buttons, scroll any pane under your cursor, drag the split divider, and click outside modals to dismiss.
- **Effortless theming:** 6 built-in themes with automatic light/dark detection and a live-preview theme picker (`T`).
- **Power-user tools when you want them:** Command Palette (`ctrl+p` / `:`), multi-server profiles, and a scrollable debug log drawer (`~`).

## Everyday Shortcuts

| Key | Action |
| --- | --- |
| `ctrl+p` / `:` | Open Command Palette (search any action or switch profiles) |
| `?` | Toggle full contextual help |
| `↑` / `k`, `↓` / `j` | Move selection |
| `tab` / `1` `2` `3` | Switch tabs (Users, Groups, Schema) |
| `/` | Filter current list |
| `n` / `e` / `d` | New / edit / delete |
| `a` | Edit custom attributes & JPEG avatar |
| `g` / `m` | Manage user groups / group members |
| `p` | Set or change password (OPAQUE) |
| `T` / `t` | Open theme picker / cycle theme |
| `~` | Toggle debug log drawer |
| `L` | Sign out / switch server |
| `q` | Quit |

## Configuration & Advanced Usage

Everything works out of the box with zero setup — `lldap-tui` creates its config file automatically on first sign-in.

When you want to customize settings, check out **[docs/configuration.md](docs/configuration.md)** for:
- Default config paths (`~/.config/lldap-tui/config.json`)
- Session persistence on headless servers (`"token_storage": "file"`)
- Multi-server profiles (`--profile` and switching via `ctrl+p`)
- CLI flags and `LLDAP_TUI_*` environment variables for scripts/CI

## Documentation

| Doc | What's inside |
| --- | --- |
| [Configuration & Profiles](docs/configuration.md) | Config defaults, headless session storage, multi-server profiles, flags & env vars |
| [Theming](docs/theming.md) | Built-in presets, 16 palette tokens, and custom JSON themes |
| [TUI Components](internal/tui/README.md) | Component catalog, event routing, hit-zones, and mouse contract |
| [Bubble Tea v2 & Elm Guide](docs/bubbletea-and-elm.md) | Friendly primer on The Elm Architecture using this codebase |
| [Architecture](docs/architecture.md) | Package map, auth/session lifecycle, logging & theming internals |
| [Roadmap](docs/roadmap.md) | Full LLDAP Web UI parity tracker across Phases 1–4 |
| [AGENTS.md](AGENTS.md) | Contributor conventions, security rules, and dev commands |

## Roadmap Snapshot

- [x] Starter scaffold, GraphQL client, theming engine, demo mode, CI, docs & SVG logo
- [x] **Phase 1:** Charm `log/v2`, keyring-first session storage, auto token refresh, `micro`-style mouse support, masked Login view
- [x] **Phase 2:** Users & Groups CRUD modals, bidirectional membership management
- [x] **Phase 3:** Pure-Go `opaque-ke 0.7` password changes, email password reset, non-admin self-service
- [x] **Phase 4:** Schema & LDAP object-class CRUD, typed attribute editors & JPEG avatars, Command Palette, debug log drawer, multi-server profiles & VHS demo tape

## Development

```bash
bash scripts/setup-env.sh   # Installs Go, golangci-lint v2, gopls & downloads modules
make test-race              # Run race-enabled tests
make lint                   # Run golangci-lint v2
make vet                    # Run go vet
```

## License

MIT — see [LICENSE](LICENSE).
