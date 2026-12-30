# The Elm Architecture & Bubble Tea v2

New to Bubble Tea or The Elm Architecture (TEA)? This guide walks through the core concepts using real code from `lldap-tui` so you can hop into `internal/tui` and feel right at home.

## The Mental Model

In traditional imperative UIs, you grab a widget reference and mutate it whenever something happens. In **The Elm Architecture**, your UI is a pure state machine driven by a single loop:

1. **Model** — a Go struct holding all application state (active tab, cursor index, loaded users, active theme, open modal).
2. **Msg** — an event describing *something that happened* (a key press, terminal resize, HTTP response arriving, timer tick).
3. **Update(msg)** — receives a `Msg`, updates the `Model`, and optionally returns a `Cmd` (an asynchronous job).
4. **View()** — renders the current `Model` into a screen description (`tea.View`).

```mermaid
flowchart LR
    Init["Init()\n(initial Cmd)"] --> Runtime["Bubble Tea Runtime"]
    Runtime -- "tea.Msg\n(key, resize, HTTP result)" --> Update["Update(msg)\n(returns new Model + Cmd)"]
    Update -- "Model" --> View["View()\n(returns tea.View)"]
    View --> Term["Terminal Screen"]
    Term -- "user input" --> Runtime
    Update -- "tea.Cmd\n(runs async in goroutine)" --> Runtime
```

## The Three Methods on `tea.Model`

Every Bubble Tea model implements `tea.Model`, which has just three methods:

### 1. `Init() tea.Cmd`

Runs once when the program starts. Return `nil` if nothing needs to happen upfront, or return one or more `tea.Cmd` functions to kick off background work.

In [`internal/tui/app.go`](../internal/tui/app.go):

```go
func (m App) Init() tea.Cmd {
	cmds := []tea.Cmd{tea.RequestBackgroundColor}
	if m.connected {
		cmds = append(cmds, m.fetchDataCmd())
	} else if m.pendingAuth {
		cmds = append(cmds, m.tryCachedRefreshCmd())
	}
	return tea.Batch(cmds...)
}
```

- `tea.RequestBackgroundColor` asks the terminal whether it uses a dark or light background so `"theme": "auto"` picks the right preset automatically.
- `tea.Batch(...)` runs multiple commands concurrently.

### 2. `Update(msg tea.Msg) (tea.Model, tea.Cmd)`

This is where **all** state changes happen. `Update` switches on the concrete type of `msg`:

```go
func (m App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if msg.Width > 2 {
			m.help.SetWidth(msg.Width - 2)
		}
		return m, nil

	case tea.BackgroundColorMsg:
		m.isDark = msg.IsDark()
		if m.opts.Config.Theme == "" || strings.EqualFold(m.opts.Config.Theme, "auto") {
			m.applyTheme(m.opts.Registry.Resolve("auto", m.isDark))
		}
		return m, nil

	case DataLoadedMsg:
		if msg.Err != nil {
			m.errMsg = msg.Err.Error()
			return m, nil
		}
		m.rawUsers, m.rawGroups, m.rawSchema = msg.Users, msg.Groups, msg.Schema
		m.refreshViewItems()
		return m, nil

	case tea.KeyPressMsg:
		if m.picker.IsOpen() {
			var cmd tea.Cmd
			m.picker, cmd = m.picker.Update(msg, m.zones)
			return m, cmd
		}
		// ... route to confirm modal, filter bar, global keys, or active view
	}
	return m, nil
}
```

Notice how clean `DataLoadedMsg` is: `fetchDataCmd()` executes HTTP requests in a background goroutine and returns a `DataLoadedMsg`. **Never block inside `Update`** (no HTTP calls, no `time.Sleep`, no disk writes)—wrap I/O in a `tea.Cmd` instead.

### 3. `View() tea.View`

`View` renders the current model into a declarative `tea.View` (no network calls, no state mutations other than resetting and populating the `*layout.Registry` hit-zones for the next input turn):

```go
func (m App) View() tea.View {
	if m.zones != nil {
		m.zones.Reset()
	}
	// Compose header, tabBar, body, footer (and any open modal last)...
	v := tea.NewView(screen)
	v.AltScreen = true
	v.WindowTitle = "lldap-tui"
	if m.mouseEnabled {
		v.MouseMode = tea.MouseModeAllMotion
	} else {
		v.MouseMode = tea.MouseModeNone
	}
	return v
}
```

## Why This Eliminates Most Mutexes

Because Bubble Tea calls `Update` and `View` sequentially on a single event loop:
- UI models **almost never need mutexes**.
- Background goroutines launched via `tea.Cmd` communicate back strictly by returning a `tea.Msg` value instead of mutating model fields directly.
- Shared clients used from multiple `tea.Cmd` goroutines (like `internal/lldap.Client`) *do* guard their own internal fields (e.g., JWT token) with a `sync.RWMutex` and immediate `defer` unlocks.

## What's New in Bubble Tea v2

If you read older Bubble Tea v1 tutorials online, watch for these key v2 differences:

| Concept | Bubble Tea v1 | Bubble Tea v2 (what we use) |
| --- | --- | --- |
| Import path | `github.com/charmbracelet/bubbletea` | `charm.land/bubbletea/v2` |
| `View()` return type | `string` | `tea.View` struct (`AltScreen`, `WindowTitle`, `Cursor`, etc.) |
| Alt-screen setup | `tea.WithAltScreen()` program option | `v.AltScreen = true` inside `View()` |
| Key press message | `tea.KeyMsg` | `tea.KeyPressMsg` |
| Dark/light detection | `lipgloss.HasDarkBackground()` / `AdaptiveColor` | `tea.RequestBackgroundColor` + `tea.BackgroundColorMsg` |
| Bubbles help width | `m.help.Width = w` | `m.help.SetWidth(w)` |

## Mouse Support in Bubble Tea v2

Bubble Tea v2 treats mouse input as typed messages alongside keyboard events—no separate ncurses callback model required:

1. Opt into tracking directly on `tea.View`:
   ```go
   v := tea.NewView(screen)
   v.AltScreen = true
   v.MouseMode = tea.MouseModeAllMotion // clicks, releases, wheel, drag, and hover
   ```
2. Record rendered bounds in a shared `*layout.Registry` (`App.zones`):
   - `App.View()` calls `m.zones.Reset()` at the start of each frame and passes `m.zones` down to chrome, views, and modals.
   - Because `zones` is a pointer, value-receiver `View()` methods can register `layout.Rect` entries without breaking TEA value semantics.
3. Watch the **reverse z-order** rule: `zones.Hit(x, y)` walks zones **backwards** so the last-registered zone wins. Register containers (`pane.list`, `pane.detail`, `pane.divider`) *before* child items (`list.row.<idx>`), and render/register modals *last* so they intercept pointer events above everything underneath.
4. Handle `tea.MouseClickMsg`, `tea.MouseReleaseMsg`, `tea.MouseWheelMsg`, and `tea.MouseMotionMsg` right inside `Update(msg, zones)`.

## Composing Sub-Models (and Wrapping Keyboard + Mouse Together)

`internal/tui/app.go` stays thin by composing **sub-models** in `internal/tui/components/` and `internal/tui/views/`:

- **Messages flow down:** `App.Update` routes both keyboard and mouse events through `dispatchActiveModal` in strict priority order (`themepicker` → `confirm` → `form` → `multiselect`) before chrome or the active view.
- **Modals own both keyboard and mouse:** Take [`confirm.Model`](../internal/tui/components/confirm/confirm.go), [`form.Model`](../internal/tui/components/form/form.go), [`multiselect.Model`](../internal/tui/components/multiselect/multiselect.go), and [`themepicker.Model`](../internal/tui/components/themepicker/themepicker.go) — each handles its own `tea.KeyPressMsg`, `tea.MouseMotionMsg`, `tea.MouseClickMsg` (including click-outside-to-dismiss when a hit lands outside its own zone prefix), and `tea.MouseWheelMsg`, and registers its own button/field/item zones inside `View(width, height, zones)`.
- **Intents flow up:** Child views and modals never mutate `App`. Instead, they return a typed intent message such as `confirm.ResultMsg`, `form.SubmitMsg`, `multiselect.SubmitMsg`, `themepicker.SelectedMsg`, `directory.ActivateMsg`, or `login.SuccessMsg`, and `App.Update` coordinates transitions, persistence, and toasts.
- **Styles flow down:** Whenever the active theme changes, `App` pushes the new `theme.Styles` down so every view updates live.

For the complete catalog of components, hit-zone IDs, and emitted messages, see [`internal/tui/README.md`](../internal/tui/README.md).

## Testing Without a Terminal

One of the biggest perks of TEA is how easy testing is—no PTY, no screen scraping, just plain Go unit tests calling `Update` and `View`:

```go
func TestTabSwitching(t *testing.T) {
	app := NewApp(Options{Config: config.DefaultConfig(), Registry: theme.NewRegistry(), DemoMode: true})

	m, _ := app.Update(tea.KeyPressMsg{Code: '2', Text: "2"})
	got := m.(App)
	if got.activeTab != TabGroups {
		t.Fatalf("expected TabGroups, got %v", got.activeTab)
	}
}
```

You can test **mouse interactions** the exact same way by rendering into a `*layout.Registry` first and then sending synthetic `tea.MouseClickMsg` or `tea.MouseWheelMsg` events (from [`internal/tui/components/confirm/confirm_test.go`](../internal/tui/components/confirm/confirm_test.go)):

```go
zones := layout.NewRegistry()
_ = m.View(80, 24, zones)

// Clicking outside cancels the modal.
got, cmd := m.Update(tea.MouseClickMsg{X: 0, Y: 0, Button: tea.MouseLeft}, zones)
res := cmd().(ResultMsg)
```

See [`internal/tui/app_test.go`](../internal/tui/app_test.go), [`internal/tui/components/confirm/confirm_test.go`](../internal/tui/components/confirm/confirm_test.go), and [`internal/tui/views/directory/directory_test.go`](../internal/tui/views/directory/directory_test.go) for full examples covering tabs, themes, modals, click/double-click, and scroll-under-cursor.
