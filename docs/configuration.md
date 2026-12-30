# Configuration & Advanced Usage

`lldap-tui` works out of the box with no manual setup or flags. On your first successful sign-in (or when picking a theme), it automatically creates its config directory (`0700`) and writes `config.json` (`0600`).

## Default Config Paths

| OS | Path |
| --- | --- |
| **Linux** | `~/.config/lldap-tui/config.json` (or `$XDG_CONFIG_HOME/lldap-tui/config.json`) |
| **macOS** | `~/Library/Application Support/lldap-tui/config.json` |
| **Windows** | `%AppData%\lldap-tui\config.json` |

**Security note:** Passwords are **never** written to `config.json` or any session store. Only your server URL, username, UI preferences, and (when **Remember session** is enabled) a revocable refresh token are stored.

## Headless Servers (No Desktop Keyring)

By default, `token_storage` is `"keyring"` (OS credential store with a 2-second timeout so headless environments never hang).

If you run `lldap-tui` on a Linux server without a desktop keyring (D-Bus / Secret Service), run once with:

```bash
LLDAP_TUI_TOKEN_STORAGE=file lldap-tui
```

This creates `config.json` with `"token_storage": "file"` and stores the revocable refresh token in a private `0600` file (`~/.cache/lldap-tui/session.json`). After that, plain `lldap-tui` logs you straight back in.

> To keep sessions strictly in memory for the current run only, use `"token_storage": "none"`.

## Multi-Server Profiles

If you manage more than one LLDAP instance, define named `profiles` in `config.json`:

```json
{
  "active_profile": "homelab",
  "profiles": {
    "homelab": {
      "url": "http://localhost:17170",
      "username": "admin"
    },
    "work": {
      "url": "https://ldap.work.example",
      "username": "alice"
    }
  },
  "theme": "auto",
  "token_storage": "keyring"
}
```

- Launch directly into a profile: `lldap-tui --profile work`
- Switch profiles inside the TUI (even from the login screen): press `ctrl+p` and choose **Switch Profile: …**

Switching profiles automatically persists `active_profile` and restores that profile's cached session if available.

## CLI Flags

| Flag | Description |
| --- | --- |
| `--profile <name>` | Select a named profile from `config.json` |
| `--url <url>` | Override LLDAP server URL |
| `--username <user>` | Override login username |
| `--theme <name>` | Theme preset name or `auto` |
| `--config <path>` | Use an alternate `config.json` path |
| `--demo` | Start directly in demo mode (no server needed) |
| `--no-mouse` | Disable mouse tracking for this run |
| `--log-file <path>` | Write structured Charm logs to a file (`0600`) |
| `--log-level <level>` | `debug`, `info`, `warn`, or `error` |
| `--version` | Print version and exit |

*(There is intentionally no `--password` flag so passwords never leak via shell history or process listings.)*

## Environment Variables

| Variable | Purpose |
| --- | --- |
| `LLDAP_TUI_URL` | Default LLDAP base URL |
| `LLDAP_TUI_USERNAME` | Default login username |
| `LLDAP_TUI_PASSWORD` | Password for non-interactive/scripted login (never persisted) |
| `LLDAP_TUI_THEME` | Theme name or `auto` |
| `LLDAP_TUI_THEMES_DIR` | Custom theme JSON directory |
| `LLDAP_TUI_TOKEN_STORAGE` | `keyring` (default), `file`, or `none` |
| `LLDAP_TUI_MOUSE` | `true`/`1` or `false`/`0` |
| `LLDAP_TUI_LOG` | Log file path |
| `LLDAP_TUI_LOG_LEVEL` | `debug`, `info`, `warn`, or `error` |
| `BUBBLETEA_LOG` | Optional Bubble Tea event log path |
