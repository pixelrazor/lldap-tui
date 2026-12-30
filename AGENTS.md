# AGENTS.md

Conventions, architecture guidelines, and developer workflows for `lldap-tui`.

## Go Conventions

- **Godoc symbol links**: Link referenced types, functions, constants, and methods using Go doc link syntax (`[Client]`, `[Client.Login]`, `[Palette.MergeDefaults]`, `[tea.View]`).
- **Mutex discipline**: Always call `defer mu.Unlock()` or `defer mu.RUnlock()` on the line immediately after locking. When a critical section is shorter than the enclosing function, extract a small helper method (see `[Client.SetTokens]` in `internal/lldap/client.go`).
- **Context & errors**: Pass `context.Context` as the first parameter on I/O methods. Wrap returned errors with `%w` and clear context. Never swallow errors silently—if ignoring is intentional (e.g., `resp.Body.Close()`), assign to `_`.
- **Small, cohesive packages**: Keep files focused and easy to skim. Prefer small PRs scoped to one cohesive unit of work.

## Bubble Tea v2 Conventions

- Return declarative `tea.View` values from `View()` (`v := tea.NewView(content)`, `v.AltScreen = true`, `v.WindowTitle = "lldap-tui"`).
- Match key events against `tea.KeyPressMsg` (not v1 `tea.KeyMsg`).
- Detect light/dark terminal background via `tea.RequestBackgroundColor` in `Init()` and handle `tea.BackgroundColorMsg` with `msg.IsDark()`.
- Configure `bubbles/v2/help.Model` width via `SetWidth(...)`, never direct field assignment.
- Keep `internal/tui/app.go` as a thin coordinator; place reusable widgets in `internal/tui/components/` and top-level screens in `internal/tui/views/` communicating via typed `tea.Msg` values.
- Every interactive modal and view wraps **both** keyboard (`tea.KeyPressMsg`) and mouse (`tea.MouseMotionMsg`, `tea.MouseClickMsg`, `tea.MouseWheelMsg`) handling in its own `Update(msg tea.Msg, zones *layout.Registry)` and registers hit-zones in `View(..., zones *layout.Registry)`.
- `layout.Registry.Hit` matches in **reverse registration order**: always register containers (`pane.*`, `modal.*`) before child items (`list.row.*`, `confirm.ok`, `themepicker.item.*`), and render/register modals last so they intercept underlying events and implement click-outside-to-dismiss.
- Pass `originY` to sub-views rendered beneath top chrome so registered `layout.Rect` coordinates match real terminal cells.
- Root `App.Update` short-circuits keyboard and mouse events to open modals first; sub-models emit typed intent `tea.Msg` values upward.
- Unit-test both keyboard and mouse interactions (including click-outside-to-dismiss for modals) by rendering via `View(..., zones)` and sending synthetic `tea.Mouse*Msg` values.

## Security Hygiene

- **Never persist passwords** to disk or config files.
- **Never expose a `--password` CLI flag** (leaks via `ps` and shell history).
- **Never log credentials, JWTs, or refresh tokens**, even at `debug` level.
- **Token storage**: default to the OS keyring (with a short timeout so headless Linux/SSH sessions never hang). Plaintext `0600` file persistence must be an explicit user opt-in and kept separate from `config.json` so configs stay dotfile-safe.

## Commands

```bash
bash scripts/setup-env.sh   # Install/verify Go, golangci-lint v2, gopls, and modules
make test-race              # go test -race ./...
make vet                    # go vet ./...
make lint                   # golangci-lint run ./...
make build                  # Build bin/lldap-tui
make fmt                    # gofmt -w .
make clean                  # Remove build artifacts
```

## Documentation

Keep documentation in sync with code changes:
- `README.md` — concise, attractive user-facing landing page
- `internal/tui/README.md` — TUI component catalog, event routing, hit-zone IDs, and modal kb+mouse contract
- `docs/bubbletea-and-elm.md` — beginner-friendly Elm Architecture & Bubble Tea v2 guide
- `docs/architecture.md` — package map, auth/session lifecycle, logging, and theming pipeline
- `docs/roadmap.md` — living LLDAP Web UI parity tracker & small-PR breakdown
- `docs/theming.md` — palette token reference, presets, and custom JSON theme guide
