# Architecture

`lldap-tui` is organized around small, cohesive Go packages so business logic, API transport, session storage, theming, and terminal UI stay decoupled and easy to test.

## Package Map

Current layout:

```text
cmd/lldap-tui/            # Thin CLI entrypoint (flags, logging setup, codec registration, program boot)
internal/
  auth/                   # Shared login, cached refresh, refresh-token callback, and error formatting
  avatar/                 # Stdlib-only image normalization, base64 JPEG encoding, and photo summaries
    codecs/               # Optional x/image BMP/TIFF/WebP decoder registration (blank-imported by main)
  config/                 # Persistent JSON config, atomic field-scoped updates, defaults, env overrides
  logging/                # charm.land/log/v2 setup (stderr CLI / file TUI sink)
  session/                # Refresh token store (keyring + opt-in atomic 0600 file / none)
  lldap/                  # HTTP/GraphQL client, built-in attr helpers, URL/HTTP safety (http_util.go)
    opaque/               # Self-contained opaque-ke 0.7 client (ristretto255 + x/crypto/argon2 + stdlib crypto/hkdf)
  theme/                  # Semantic Palette, presets, JSON loader, Lip Gloss v2 Styles
  tui/                    # Bubble Tea v2 UI — see internal/tui/README.md for component catalog
    app.go                # Root Bubble Tea v2 model & coordinator
    backend.go            # DirectoryBackend interface, LiveBackend, and thread-safe DemoBackend
    commands.go           # Unified actionSpec registry (hotkeys, footer, context menu, command palette)
    overlay.go            # Single-active-overlay coordinator & typed completion callbacks
    demo.go               # In-memory demo dataset
    crud_*.go             # Users, Groups/memberships, OPAQUE password & reset handlers
    self_service.go       # Non-admin self-service policy & helpers
    keys.go               # Global & contextual KeyMap implementing bubbles/v2/help.KeyMap
    messages.go           # Typed tea.Msg contracts across views & modals
    layout/               # Rect hit-zone registry for mouse click/hover/drag
    components/           # confirm, contextmenu, filter, form, logdrawer, multiselect, palette, themepicker, toast
    views/                # directory, login (pure Elm), users, groups, schema
```

New to Bubble Tea or The Elm Architecture? Read [docs/bubbletea-and-elm.md](bubbletea-and-elm.md) first. Looking for the per-component API, hit-zone IDs, and modal contract? See [`internal/tui/README.md`](../internal/tui/README.md).

## Auth & Session Lifecycle

LLDAP issues a **1-day JWT** (`token`) and a **30-day refresh token** (`refreshToken`) on login. Rather than requiring passwords in environment variables, Phase 1 moves to an interactive session flow:

```mermaid
flowchart TD
    Start["Start lldap-tui"] --> HasURL{"Server URL set?"}
    HasURL -- No --> LoginView["In-TUI Login View\n(URL + Username + Masked Password\nRemember, Reset, or Demo Mode)"]
    HasURL -- Yes --> Cached{"Saved refresh token?"}
    Cached -- Yes --> Refresh["GET /auth/refresh"]
    Refresh -- "200 OK" --> Connected["Main TUI (Connected)"]
    Refresh -- "401 / Expired" --> EnvPw{"LLDAP_TUI_PASSWORD set?"}
    Cached -- No --> EnvPw
    EnvPw -- Yes --> AuthMethod{"auth_method"}
    EnvPw -- No --> LoginView
    LoginView --> AuthMethod
    AuthMethod -- "opaque (default)" --> OpaqueLogin["POST /auth/opaque/login/{start,finish}"]
    AuthMethod -- "simple (opt-in)" --> SimpleLogin["POST /auth/simple/login"]
    SimpleLogin -- Success --> Store{"token_storage policy"}
    OpaqueLogin -- Success --> Store
    Store -- keyring --> Keyring["OS Keyring (2s timeout)"]
    Store -- file --> CacheFile["0600 session.json\n(explicit opt-in)"]
    Store -- none --> Memory["In-memory only"]
    Keyring --> Connected
    CacheFile --> Connected
    Memory --> Connected
```

### Token Storage Policy (`internal/session`)

Best practices followed by modern Go CLIs (`gh`, `gcx`, XDG Base Directory spec):

1. **Store only the revocable refresh token** — never passwords.
2. **Primary store: OS Keyring (`keyring`, default)** via `zalando/go-keyring` (macOS Keychain, Linux Secret Service, Windows Credential Manager), wrapped in a **2-second timeout** so headless Linux/SSH environments without D-Bus never hang.
3. **No silent plaintext fallback** — if no keyring is available, the app stays usable in-memory for the session and displays a hint to opt into `file` mode if desired.
4. **Explicit `0600` file opt-in (`file`)** — stored separately from `config.json` in `os.UserCacheDir()/lldap-tui/session.json` (`0700` dir, `0600` file) so `config.json` stays safe to commit to dotfiles.
5. **In-memory only (`none`)** — never writes tokens anywhere.
6. **Zero CLI/log leaks** — no `--password` CLI flag, and tokens are never logged even at `debug` level.

### OPAQUE Client (`internal/lldap/opaque`)

Inspecting LLDAP's source reveals two distinct uses of OPAQUE (`opaque-ke = "0.7"`, a 2021 pre-RFC draft using Ristretto255 + TripleDH + SHA-512 + Argon2id with fixed salt `lldap_opaque_salt`):

- **Login (`/auth/opaque/login/{start,finish}`):** Default authentication method for both interactive login and `LLDAP_TUI_PASSWORD` startup login (matching LLDAP's Web UI). Advanced users can explicitly opt into `/auth/simple/login` via `"auth_method": "simple"` (global or per profile), `LLDAP_TUI_AUTH_METHOD=simple`, or `--auth-method simple`; no silent downgrade fallback is performed.
- **Setting/Changing Passwords (`/auth/opaque/register/{start,finish}`):** LLDAP has **no** GraphQL mutation and **no** `/auth/simple/...` endpoint for passwords. The only alternatives are OPAQUE registration over HTTP(S) or LDAP Password Modify (`RFC 3062`) over port `3890`/LDAPS.

The self-contained `internal/lldap/opaque` package uses `github.com/gtank/ristretto255`, `golang.org/x/crypto/argon2`, and stdlib `crypto/hkdf`, keeping the core GraphQL client free of heavy dependencies and verified against a real `lldap/lldap:stable` Docker container.

## First-Class Mouse Support (`micro`-Inspired UX)

Inspired by the effortless feel of the [`micro`](https://micro-editor.github.io/) terminal editor, mouse support is built into the TUI foundation rather than bolted on later:

- **Native Bubble Tea v2 mouse mode**: `View()` sets `v.MouseMode = tea.MouseModeAllMotion` by default (configurable via `"mouse": false` in `config.json`, `LLDAP_TUI_MOUSE=false`, or `--no-mouse`). This delivers SGR-mode click, release, wheel, drag, and hover events across modern terminals.
- **Hit-zone registry (`internal/tui/layout`)**: Instead of scattering fragile `if msg.Y == 3` math across handlers, rendered panes, tabs, list rows, header pills, split dividers, and modal buttons register their `Rect` bounds during layout/render.
- **Consistent interactions across every view**:
  - Single-click tabs, list rows, header pills, and modal/form buttons
  - Double-click list rows (within `400ms`) to open or activate
  - Scroll whichever pane the cursor is over **without clicking to focus first**
  - Drag the split-pane border to resize list vs. detail panes
  - Subtle hover highlights on clickable targets
  - Click outside a modal to dismiss it cleanly (dirty forms warn first to protect unsaved input); click any form input to focus it

### How It Works Under the Hood

1. **Shared `*layout.Registry` lifecycle**: `App` owns a pointer `zones *layout.Registry`, calls `zones.Reset()` at the start of `App.View()`, records rectangles in paint order during render, and queries `zones.Hit(x, y)` on the next `Update()`. Using a pointer lets value-receiver `View()` methods populate hit-zones without breaking Bubble Tea value semantics.
2. **Reverse z-order hit-testing**: `Registry.Hit(x, y)` walks recorded zones in **reverse registration order** so the last-registered zone wins:
   - Top chrome (`header.theme`, `header.auth`, `tab.0`–`tab.2`) registers first.
   - Pane containers (`pane.list`, `pane.detail`, `pane.divider`) **must** register before child rows (`list.row.<idx>`).
   - Modal overlays (`modal.confirm`, `modal.form`, `modal.multiselect`, `modal.themepicker`, then their buttons/fields/items) **must** register last so they intercept events above everything underneath.
3. **Self-contained modal & view input encapsulation**: Interactive modals (`themepicker`, `confirm`, `form`, `multiselect`) and views (`login`, `directory`) wrap **both** keyboard (`tea.KeyPressMsg`) and mouse (`tea.MouseMotionMsg`, `tea.MouseClickMsg`, `tea.MouseWheelMsg`) handling in their own `Update(msg, zones)` and register their own bounds + child controls in `View(..., zones)`. Root `App.Update` routes events through `dispatchActiveModal` in strict priority order (`themepicker` → `confirm` → `form` → `multiselect`); modals implement click-outside-to-dismiss by checking whether the hit falls outside their own zone prefix (`modal.*` / `<component>.*`).
4. **Absolute screen coordinates via `originY`**: Sub-views rendered beneath top chrome (header, tab bar, optional filter bar) accept an `originY` row offset in `View(...)` so every registered `Rect` matches real terminal coordinates.
5. **Divider drag & scroll-under-cursor**: `App` handles dragging the 3-column `pane.divider` grab target (`draggingDivider`, clamping `splitRatio` to `[0.22, 0.65]`, ending on `tea.MouseReleaseMsg`). `directory.Model` routes `tea.MouseWheelMsg` to `pane.detail` vs. `pane.list` based on cursor hit without requiring a click to focus.

For the complete table of components, hit-zone IDs, and emitted messages, see [`internal/tui/README.md`](../internal/tui/README.md).

## Logging (`charm.land/log/v2`)

Because Bubble Tea v2 owns stdout/stderr during alt-screen mode:

- **Pre-TUI CLI errors** (invalid flags, config parse errors): styled Charm `log/v2` output to `os.Stderr`.
- **Inside the TUI**: routed to `--log-file` / `LLDAP_TUI_LOG` (defaulting to `io.Discard` so terminal rendering is never corrupted), controlled by `--log-level` (`debug`, `info`, `warn`, `error`).

## Theming Pipeline

```text
Built-in Presets (presets.go) ─┐
                               ├─► Registry (loader.go) ─► Resolve(name, isDark) ─► BuildStyles(Theme) ─► Lip Gloss v2 + Bubbles v2 Styles
Custom *.json (themes_dir) ────┘
```

- Missing color tokens in custom JSON themes automatically inherit from the base dark or light preset via `Palette.MergeDefaults`.
- Terminal background detection (`tea.RequestBackgroundColor` → `tea.BackgroundColorMsg`) powers `"theme": "auto"` with zero manual configuration.
- See [docs/theming.md](theming.md) for all 16 tokens and custom theme examples.
