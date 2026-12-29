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

	case dataLoadedMsg:
		if msg.err != nil {
			m.errMsg = msg.err.Error()
			return m, nil
		}
		m.users, m.groups, m.schema = msg.users, msg.groups, msg.schema
		return m, nil

	case tea.KeyPressMsg:
		if m.showThemePicker {
			return m.updateThemePicker(msg)
		}
		return m.updateNormal(msg)
	}
	return m, nil
}
```

Notice how clean `dataLoadedMsg` is: `fetchDataCmd()` executes HTTP requests in a background goroutine and returns a `dataLoadedMsg`. **Never block inside `Update`** (no HTTP calls, no `time.Sleep`, no disk writes)—wrap I/O in a `tea.Cmd` instead.

### 3. `View() tea.View`

`View` should be a **pure function of your model**: given the same `App` struct, it returns the same rendered terminal screen. No network calls, no state mutations.

```go
func (m App) View() tea.View {
	// Compose header, tabBar, body, and footer with Lip Gloss v2...
	v := tea.NewView(screen)
	v.AltScreen = true
	v.WindowTitle = "lldap-tui"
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
2. Handle `tea.MouseClickMsg`, `tea.MouseReleaseMsg`, `tea.MouseWheelMsg`, and `tea.MouseMotionMsg` right inside `Update(msg)`:
   ```go
   case tea.MouseClickMsg:
   	if msg.Button == tea.MouseLeft {
   		// Look up the clicked region in our Rect hit-zone registry.
   	}
   case tea.MouseWheelMsg:
   	// Scroll whichever pane sits under (msg.X, msg.Y), even without clicking first.
   ```

## Composing Sub-Models as the App Grows

As we add Login, Users CRUD, Groups CRUD, Schema management, and reusable modals, `internal/tui/app.go` stays thin by composing **sub-models**:

- **Messages flow down:** `App.Update` delegates key presses and resize messages to the active view or open modal.
- **Intents flow up:** A child view (for example, `views/login`) performs its own form validation and returns a typed intent message like `loginSucceededMsg` or `openConfirmMsg`. `App.Update` coordinates cross-view transitions, toasts, and session updates.
- **Styles flow down:** Whenever the active theme changes, `App` pushes the new `theme.Styles` down so every view updates live.

## Testing Without a Terminal

One of the biggest perks of TEA is how easy testing is—no PTY, no screen scraping, just plain Go unit tests calling `Update` and `View`:

```go
func TestTabSwitching(t *testing.T) {
	app := NewApp(Options{Config: config.DefaultConfig(), Registry: theme.NewRegistry()})

	m, _ := app.Update(tea.KeyPressMsg{Code: '2', Text: "2"})
	got := m.(App)
	if got.activeTab != TabGroups {
		t.Fatalf("expected TabGroups, got %v", got.activeTab)
	}
}
```

See [`internal/tui/app_test.go`](../internal/tui/app_test.go) for full examples covering tab switching, theme cycling, live-preview cancel/confirm, and `tea.View` output assertions.
