# Roadmap & LLDAP Web UI Parity

The long-term goal of `lldap-tui` is **100% parity with the LLDAP Web UI** — plus fast keyboard-driven workflows and effortless theming.

Changes are shipped in small, focused PRs so every step is easy to review and follow along.

## Phase 1 — Foundations, Auth UX & Docs

- [x] **PR #1 — Initial scaffold, docs suite, SVG logo & conventions**
  - Go 1.26 module with Bubble Tea v2, Lip Gloss v2, Bubbles v2
  - Pure-stdlib LLDAP GraphQL client (`internal/lldap`) with `httptest` tests
  - Config loader/saver with `LLDAP_TUI_*` env overrides (`internal/config`)
  - Theme engine with 6 presets, `auto` light/dark detection, live theme picker (`internal/theme`)
  - Demo-mode Users / Groups / Schema shell (`internal/tui`)
  - Documentation suite (`README.md`, `AGENTS.md`, `docs/*`), SVG logo, CI workflow
- [x] **PR #2 — Charm `log/v2` integration**
  - `internal/logging` wrapper around `charm.land/log/v2`
  - Styled CLI error output on `os.Stderr`, `--log-file` / `--log-level` file sink for TUI mode
- [x] **PR #3 — Auth lifecycle & secure session storage**
  - `Client.Refresh` (`GET /auth/refresh`), `Client.Logout` (`GET /auth/logout`), `Client.GetSettings` (`GET /settings`)
  - Transparent single-retry refresh on `401`
  - Client-side JWT claims decode (`user`, `lldap_admin`, `lldap_password_manager`)
  - `internal/session` store: `keyring` default (2s timeout), explicit `file` (`0600`) opt-in, `none` in-memory
- [x] **PR #4 — Sub-package refactor, mouse foundation & interactive Login view**
  - Split `internal/tui` into `layout/`, `components/` (`confirm`, `filter`, `themepicker`, `toast`), and `views/` (`login`, `users`, `groups`, `schema`)
  - First-class `micro`-inspired mouse support (`tea.MouseModeAllMotion`, `Rect` hit-testing, clickable tabs/rows/header theme pill/modal items, scroll-under-cursor, hover highlights, click-outside-to-dismiss, draggable split divider, plus `"mouse"` config toggle / `--no-mouse`)
  - Interactive Login view with masked password input (`EchoPassword`), Remember session toggle, and Demo Mode shortcut
  - Logout / Switch Server action and persisting selected theme to `config.json`

## Phase 2 — Daily Admin Flows (Users & Groups CRUD + Search)

- [x] Live `/` filtering across Users, Groups, and Schema *(sorting pending)*
- [x] **Users CRUD:** create user form, edit user details (`updateUser`), delete user with confirmation modal (`deleteUser`)
- [x] **Groups CRUD:** create group (`createGroup`; `Client.CreateGroupWithDetails` ready for Phase 4), rename/edit group (`updateGroup`), delete group (`deleteGroup`, guarding built-in `lldap_*` groups)
- [x] **Membership management:** add/remove user ↔ group memberships from both User and Group views
- [x] All new forms, pickers, and modals inherit click-to-focus, scroll-under-cursor, and click-outside-to-dismiss support automatically

## Phase 3 — Passwords, Self-Service & OPAQUE

- [x] Pure-Go `opaque-ke 0.7` client (`internal/lldap/opaque`) verified against a real LLDAP container
  - [x] **Set User Password** (admin / `lldap_password_manager`) via `/auth/opaque/register/{start,finish}`
  - [x] **Change Own Password** (self-service with old password verification)
  - [x] Default client-side **OPAQUE Login** (`/auth/opaque/login/{start,finish}`) with explicit `simple` fallback via config/env/`--auth-method`
- [x] **Email Password Reset** (`/auth/reset/step1/{user}`, `/auth/reset/step2/{token}`), gated on `/settings`
- [x] **Non-admin self-service mode** (edit own profile, view own groups, change own password)

## Phase 4 — Full Schema Parity, Avatars & Power-User UX

- [x] **Schema CRUD:** create & delete custom user/group attributes (`STRING`, `INTEGER`, `DATE_TIME`, `JPEG_PHOTO`, list/visible/editable flags)
- [x] **LDAP Object Classes:** add & remove extra user/group object classes
- [x] **Rich attribute editors:** multi-value list editor, RFC 3339 date input, integer validation, JPEG avatar upload from local path
- [x] **Power-user extras:** multi-server profiles in `config.json`, command palette (`ctrl+p` / `:`), in-app debug log drawer (`~`)
- [x] **Showcase:** [VHS](https://github.com/charmbracelet/vhs) script at [`docs/demo.tape`](demo.tape) with automated rendering via [`.github/workflows/demo-gif.yml`](../.github/workflows/demo-gif.yml) *(or render locally with `vhs docs/demo.tape`)*
