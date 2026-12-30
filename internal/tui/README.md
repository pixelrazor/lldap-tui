# `internal/tui` — Components & Interaction Model

`internal/tui` implements the Bubble Tea v2 terminal UI for `lldap-tui`. It stays easy to navigate by keeping the root model thin, isolating reusable widgets and modals in `components/`, and isolating top-level screens in `views/`.

New to Bubble Tea or The Elm Architecture? Start with [docs/bubbletea-and-elm.md](../../docs/bubbletea-and-elm.md).

## Event Routing Flow

Every keyboard and mouse event flows through `App.Update` in strict priority order:

```mermaid
flowchart TD
    Input["Input Event (Key / Mouse)"] --> Root["App.Update"]
    Root --> Modal{"Modal open?\n(contextmenu -> palette -> themepicker -> confirm -> form -> multiselect)"}
    Modal -- Yes --> ActiveModal["Modal Update(msg, zones)\n(owns kb + mouse + click-outside)"]
    Modal -- No --> Chrome{"Left-click / hover\non chrome zone?"}
    Chrome -- Yes --> ChromeAction["header.theme / header.auth /\ntab.0..2 / footer.action.* / pane.divider drag"]
    Chrome -- No --> ActiveView["Active View Update(msg, zones)\n(login or directory)"]
    ActiveModal -. "typed intent msg" .-> Root
    ActiveView -. "typed intent msg" .-> Root
```

- **Priority:** Open modals intercept events before chrome or workspace views (`contextmenu` → `palette` → `themepicker` → `confirm` → `form` → `multiselect`). Floating `contextmenu` popovers are composited directly over the live workspace via Lip Gloss v2 `NewCompositor` / `NewLayer`; right-clicking outside an open context menu closes it and re-targets the new row in one click.
- **One-way data flow:** Components never mutate `App` directly. They emit typed intent messages (such as `confirm.ResultMsg`, `form.SubmitMsg`, `multiselect.SubmitMsg`, `contextmenu.SelectMsg`, or `login.SubmitMsg`) that `App.Update` (and domain handlers in [`crud_users.go`](crud_users.go) / [`crud_groups.go`](crud_groups.go)) coordinate. Async directory reads/mutations execute through [`DirectoryBackend`](backend.go), and active modals route through [`overlay.go`](overlay.go).

## Mouse & Modal Architecture

Mouse support is inspired by the [`micro`](https://micro-editor.github.io/) terminal editor and enabled via `v.MouseMode = tea.MouseModeAllMotion` (disable with `--no-mouse` or `"mouse": false` in `config.json`).

### 1. Shared `*layout.Registry`

`App` holds a pointer to a [`layout.Registry`](layout/layout.go) (`zones`). At the start of every `App.View()` pass, `zones.Reset()` clears previous rectangles; chrome, views, and modals then record their `layout.Rect` bounds as they render. On the next `Update()`, handlers query `zones.Hit(msg.X, msg.Y)`.

Holding a pointer lets Bubble Tea value-receiver `View()` methods record hit-zones without breaking Elm Architecture value semantics.

### 2. Reverse Z-Order Hit-Testing

`Registry.Hit(x, y)` walks recorded zones in **reverse registration order** so the last-registered (topmost) zone wins. Because of that, render/registration order matters:

1. **Chrome first:** `header.theme`, `header.auth`, `tab.0`, `tab.1`, `tab.2`, and `footer.action.<id>`.
2. **Pane containers before children:** `pane.list`, `pane.detail`, and `pane.divider` **must** be registered before `list.row.<idx>`, otherwise the list container would swallow clicks meant for its rows.
3. **Modals last:** `modal.confirm` / `modal.themepicker` / `modal.contextmenu`, followed immediately by their buttons or items (`confirm.cancel`, `confirm.ok`, `themepicker.item.<idx>`, `contextmenu.item.<idx>`), register last so overlays intercept pointer events above everything underneath.

### 3. Unified Keyboard + Mouse Encapsulation

Interactive modals and views wrap **both** keyboard (`tea.KeyPressMsg`) and mouse (`tea.MouseMotionMsg`, `tea.MouseClickMsg`, `tea.MouseWheelMsg`) handling in their own `Update(msg, zones)` and register their own bounds and controls in `View(..., zones)`:

- **Self-contained controls:** You don't have to wire a modal's click math inside `app.go` — the modal itself knows its buttons, hover state, and key bindings.
- **Click-outside-to-dismiss:** Modals handle left-clicks outside their own zone prefix (anything other than `modal.confirm` / `confirm.*` or `modal.themepicker` / `themepicker.*`) by closing and emitting their cancel result.

### 4. Absolute Coordinates via `originY`

Sub-views rendered beneath top chrome (header, tab bar, optional filter bar) receive an `originY` row offset in `View(...)` so every registered `layout.Rect` lines up with actual terminal cell coordinates.

## Component Catalog

### Core (`internal/tui`)

| File / Package | Responsibility | Key Types & Hit-Zones |
| --- | --- | --- |
| [`app.go`](app.go) | Thin root `tea.Model` coordinator: mode switching (`modeLogin` / `modeWorkspace`), async `auth.Login`/`auth.RefreshFromStore` execution (`loginAuthResultMsg`), floating `contextmenu` compositing, `sessionGen` stale-response guard, chrome actions, split-pane divider drag (`splitRatio` clamped to `[0.22, 0.65]`, released on `tea.MouseReleaseMsg`), theme persistence, and data loading | `App`, `Options`, `Tab`; zones `header.theme`, `header.auth`, `tab.0`–`tab.2` |
| [`backend.go`](backend.go) | Uniform async directory abstraction implemented by `LiveBackend` (wrapping `*lldap.Client`) and mutex-guarded `DemoBackend` so CRUD handlers have zero demo branches | `DirectorySnapshot`, `DirectoryBackend`, `LiveBackend`, `DemoBackend` |
| [`commands.go`](commands.go) | Unified `actionSpec` registry generating clickable footer chips, context menu entries, command palette commands, and hotkey matching from a single source of truth | `actionSpec`, `workspaceActionSpecs`, `executeCommand`, `matchWorkspaceAction` |
| [`overlay.go`](overlay.go) | Single-active-overlay coordinator (`overlayKind`) guaranteeing mutually exclusive modals with typed completion callbacks (`onConfirm`, `onFormSubmit`, `onMultiSubmit`) | `overlayKind`, `openConfirm`, `openForm`, `openMulti`, `openThemePicker`, `openCommandPalette`, `openContextMenu`, `closeAllOverlays` |
| [`actions.go`](actions.go) | Role- and tab-aware clickable footer shortcut bar renderer (zero jitter hover highlight) | `footerAction`, `renderFooterActions`; zones `footer.action.<id>` |
| [`crud_users.go`](crud_users.go) | User create/edit/delete forms and changed-field-only `UpdateUser` patches | `formUserCreateID`, `formUserEditID`, `confirmUserDelPrefix` |
| [`crud_groups.go`](crud_groups.go) | Group CRUD (`lldap_*` protected-group guards) and unified bidirectional membership sync | `formGroupCreateID`, `formGroupEditPrefix`, `confirmGroupDelPrefix`, `multiUserPrefix`, `multiGroupPrefix` |
| [`crud_schema.go`](crud_schema.go) | Custom schema attribute & LDAP object class CRUD with hardcoded/readonly guards | `formSchemaAttrCreateID`, `formSchemaClassCreateID`, `confirmSchemaAttrDelPrefix`, `confirmSchemaClassDelPrefix` |
| [`crud_attributes.go`](crud_attributes.go) | Typed custom attribute editor (`STRING`, `INTEGER`, `DATE_TIME`, `JPEG_PHOTO`, list) and avatar upload/removal powered by `internal/avatar` | `formUserAttrsPrefix`, `formGroupAttrsPrefix` |
| [`palette.go`](palette.go) | Palette command dispatch wrapper and multi-server profile switcher | `executePaletteCommand`, `switchProfile` |
| [`crud_password.go`](crud_password.go) | Role-aware password change modal (admin, password manager, self-service) and validators | `formPasswordPrefix` |
| [`crud_reset.go`](crud_reset.go) | `/settings`-gated two-step email password reset flow (with skip-email token option) | `formResetStep1ID`, `formResetStep2ID` |
| [`self_service.go`](self_service.go) | Non-admin self-service policy and permission helpers | `isAdmin`, `isSelfService`, `isSelf`, `canEditUser`, `canManageDirectory` |
| [`demo.go`](demo.go) | Built-in demo directory dataset | `demoData` |
| [`keys.go`](keys.go) | Global and role-/tab-aware keybindings implementing `bubbles/v2/help.KeyMap` | `KeyMap`, `DefaultKeyMap` |
| [`messages.go`](messages.go) | Shared cross-view `tea.Msg` contracts | `DataLoadedMsg`, `sessionRefreshResultMsg`, `logoutDoneMsg`, `mutationDoneMsg` |
| [`layout/`](layout/layout.go) | Rectangular hit-zone registry with reverse z-order lookup | `Rect`, `Zone`, `Registry` (`Reset`, `Register`, `Hit`) |

### Reusable Components (`internal/tui/components`)

| Component | Behavior (Keyboard + Mouse) | Hit-Zones | Emitted Messages |
| --- | --- | --- | --- |
| [`contextmenu/`](components/contextmenu/contextmenu.go) | Floating right-click context menu popover clamped to terminal bounds and composited over the live workspace. **Keys:** `j`/`k`/`↓`/`↑` move (skipping separators, wrapping), `enter` select, direct item shortcut trigger, `esc` cancel. **Mouse:** hover highlight, wheel scroll, left-click item to execute, separator/border stays open, click outside (left or right) to dismiss | `modal.contextmenu`, `contextmenu.item.<idx>` | `contextmenu.SelectMsg{ID}`, `contextmenu.CancelledMsg` |
| [`confirm/`](components/confirm/confirm.go) | Centered yes/no modal with optional custom button labels (`SetLabels`) and OSC 8 hyperlink line (`SetLink`). **Keys:** `y`/`Y` confirm, `n`/`N`/`esc` cancel, `left`/`right`/`h`/`l`/`tab`/`shift+tab` toggle focus, `enter` submit. **Mouse:** button hover highlight, click `Cancel`/`Confirm` (or custom labels), click outside modal to cancel | `modal.confirm`, `confirm.cancel`, `confirm.ok` | `confirm.ResultMsg{ID, Confirmed}` |
| [`form/`](components/form/form.go) | Centered scrollable modal form with editable, masked, read-only, select (`Options`), and boolean (`Checkbox`) fields, field & cross-field validation, secret wipe on `Close()`, and dirty click-outside guard. **Keys:** `tab`/`shift+tab`/`↑`/`↓` focus, `left`/`right` cycle options or switch buttons, `space` toggle checkbox or advance option, `enter` advance/submit, `esc` cancel. **Mouse:** hover, click field to focus/toggle/cycle, click `Cancel`/`Submit` | `modal.form`, `form.field.<key>`, `form.cancel`, `form.submit` | `form.SubmitMsg{ID, Values}`, `form.CancelledMsg{ID}` |
| [`multiselect/`](components/multiselect/multiselect.go) | Scrollable checkbox checklist modal with row truncation, live `+X / -Y` diff count, and hover refresh on wheel scroll. **Keys:** `j`/`k`/`↓`/`↑` move (past the last row moves onto `Cancel`/`Apply`, `↑`/`k` returns to the list), `←`/`→` switch buttons, `space` toggle, `tab`/`shift+tab` cycle focus, `enter` apply, `esc` cancel. **Mouse:** hover, wheel scroll, click row to toggle, click `Cancel`/`Apply`, click outside to cancel | `modal.multiselect`, `multiselect.item.<idx>`, `multiselect.cancel`, `multiselect.apply` | `multiselect.SubmitMsg{ID, Added, Removed, Selected}`, `multiselect.CancelledMsg{ID}` |
| [`themepicker/`](components/themepicker/themepicker.go) | Live-preview theme selector modal. **Keys:** `j`/`k`/`↓`/`↑` preview, `enter` apply, `esc`/`T` cancel & restore. **Mouse:** hover to preview, wheel to scroll/preview, click item to apply, click outside modal to cancel | `modal.themepicker`, `themepicker.item.<idx>` | `themepicker.PreviewMsg`, `themepicker.SelectedMsg`, `themepicker.CancelledMsg` |
| [`palette/`](components/palette/palette.go) | Filterable Command Palette modal (`ctrl+p` / `:`). **Keys:** type to filter, `↑`/`↓`/`ctrl+p`/`ctrl+n` move, `enter` execute, `esc` cancel. **Mouse:** hover, wheel scroll, click item to execute, click outside to cancel | `modal.palette`, `palette.item.<idx>` | `palette.ExecuteMsg{ID}`, `palette.CancelledMsg` |
| [`logdrawer/`](components/logdrawer/logdrawer.go) | Toggleable debug log drawer (`~`) backed by `logging.RingBuffer`. **Mouse:** wheel scroll over `drawer.logs` | `drawer.logs` | *(none — passive viewer)* |
| [`filter/`](components/filter/filter.go) | Inline `/` live filter bar powered by `bubbles/v2/textinput`. Managed by `App` when active; blurs while preserving query on submit or clears on cancel | *(none — keyboard focused)* | *(forwards `textinput` cmds)* |
| [`toast/`](components/toast/toast.go) | Transient auto-dismissing status banner (`KindInfo`, `KindWarn`, `KindError`) using sequence-guarded `tea.Tick` so newer toasts aren't cleared by older timers | *(none — passive banner)* | `toast.DismissMsg` |

### Views (`internal/tui/views`)

| View | Behavior (Keyboard + Mouse) | Hit-Zones | Emitted Messages |
| --- | --- | --- | --- |
| [`login/`](views/login/login.go) | Pure Elm auth form (zero HTTP/logging I/O) using OPAQUE by default (opt into `simple` via config/env/flag) with URL, username, masked password (`EchoPassword`, `•`), Remember session checkbox, Sign In, Demo Mode, Reset Password, and Quit buttons. **Keys:** `tab`/`shift+tab`/`↑`/`↓` focus, `left`/`right` buttons, `space` toggle checkbox, `ctrl+d` demo mode, `ctrl+r` reset password, `esc` quit anytime, `q` quit when not editing text, `enter` submit. **Mouse:** hover highlight, click any field to focus, click checkbox/buttons | `login.url`, `login.user`, `login.pass`, `login.remember`, `login.submit`, `login.demo`, `login.reset`, `login.quit` | `login.SubmitMsg`, `login.DemoMsg`, `login.ResetRequestedMsg`, `login.QuitMsg` |
| [`directory/`](views/directory/directory.go) | Reusable split-pane list + detail view (single-pane below 80 cols). **Keys:** `j`/`k`/`↓`/`↑` navigate, `enter` activate. **Mouse:** row hover, single-click select, double-click within `400ms` to activate, right-click row/detail/list pane to open context menu, scroll wheel over whichever pane is under the cursor (**no click-to-focus needed**), 3-column `pane.divider` grab target (drag handled by `App`) | `pane.list`, `pane.detail`, `pane.divider` *(registered first)*, `list.row.<idx>` *(registered after)* | `directory.ActivateMsg{Item}`, `directory.ContextMenuMsg{Item, HasItem, X, Y}` |
| [`users/`](views/users) | Thin adapter converting `[]lldap.User` + filter query into `[]directory.Item` | *(delegated to `directory`)* | *(delegated to `directory`)* |
| [`groups/`](views/groups) | Thin adapter converting `[]lldap.Group` + filter query into `[]directory.Item` | *(delegated to `directory`)* | *(delegated to `directory`)* |
| [`schema/`](views/schema) | Adapter converting `*lldap.Schema` attributes and LDAP object classes (`attr:<scope>:<name>`, `class:<scope>:<name>`) + filter query into `[]directory.Item` | *(delegated to `directory`)* | *(delegated to `directory`)* |

## Adding a New Component or Modal

Follow this checklist so new components fit naturally with theming, keyboard navigation, and mouse support:

1. **Themeable API:** Expose `New(styles theme.Styles)` and `SetStyles(theme.Styles)` so live theme previews propagate cleanly.
2. **Wrap keyboard + mouse together:** Handle `tea.KeyPressMsg`, `tea.MouseMotionMsg`, `tea.MouseClickMsg`, and (if scrollable) `tea.MouseWheelMsg` inside `Update(msg tea.Msg, zones *layout.Registry)`.
3. **Register zones in paint order:** Call `zones.Register` inside `View(..., zones *layout.Registry)` — containers before child items, `originY` applied when below chrome, and modals rendered/registered last with click-outside-to-dismiss.
4. **Emit intents upward:** Return typed `tea.Msg` values instead of mutating parent state or performing I/O directly inside `Update`.
5. **Test without a PTY:** Render via `View(..., zones)` to populate a `*layout.Registry`, then send synthetic `tea.KeyPressMsg` and `tea.Mouse*Msg` events (including click-outside-to-dismiss for modals). See [`confirm_test.go`](components/confirm/confirm_test.go) and [`directory_test.go`](views/directory/directory_test.go).
