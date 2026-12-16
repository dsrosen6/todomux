# Config surface

Type: grilling
Status: resolved

## Question

Which settings exist in the MVP, what is the precedence order (flags > env > JSON file > defaults), where does the config file live, what is the env var prefix, and how does the in-TUI config menu apply changes live and persist them back to the file?

## Comments

- From [Filter and sort operators per column type](05-filter-sort-operators.md): add a `week_start` setting, default Monday, used by the relative date ranges (this week, last week, next week).
- From [Keymap design](06-keymap-design.md): add `keymap` (preset name, default `standard`) and a `keys` section mapping action name → list of keys that override the preset. No in-TUI binding editor. A configurable sequence timeout comes later, with the vim keymap.

## Answer

### File, locations, precedence

- **Format**: JSON (`config.json`). It has no comments for write-back to lose, and Go 1.27's strict decoding rejects duplicate keys and invalid UTF-8 with clear errors.
- **XDG paths on macOS and Linux** (not `~/Library/Application Support`). Windows falls back to `os.UserConfigDir()` and equivalents: it compiles, but isn't a tested target.
  - Config: `$XDG_CONFIG_HOME/todomux/config.json`, default `~/.config/todomux/config.json`
  - Database: `$XDG_DATA_HOME/todomux/todomux.db`, default `~/.local/share/todomux/todomux.db`
  - State (last-used canvas): `$XDG_STATE_HOME/todomux/state.json`, default `~/.local/state/todomux/state.json`
  - Missing directories are created on first use. A missing config file is fine: defaults apply.
- **Precedence**: flags > env > file > defaults.
- **Env**: prefix `TODOMUX_`, snake_case keys (`week_start` → `TODOMUX_WEEK_START`). Env vars only cover single values, not the `keys` table. Every key gets a registered default, so env-only values aren't lost on `Unmarshal`.
- **Flags**: only two persistent flags, `--config <path>` and `--db <path>`.
- **Strict validation**: at startup, an unknown key or bad value stops todomux with an error naming the file path, key and allowed values (`UnmarshalExact`).
- **No file watching**: the file is read at startup only. Live changes come only from the in-TUI Settings menu.

### MVP settings

| Key | Type | Default | Owner | In Settings menu |
|---|---|---|---|---|
| `db` | path | XDG data path | service | no (needs restart; file/flag/env) |
| `week_start` | `monday` \| `sunday` | `monday` | client | yes |
| `keymap` | preset name | `standard` | client | hidden until a second preset exists |
| `keys` | action → list of keys | empty | client | no (file only) |
| `mouse` | bool | `true` | client | yes |
| `date_format` | `iso` (2026-12-15) \| `us` (12/15/2026) \| `eu` (15/12/2026) | `iso` | client | yes |
| `time_format` | `24h` \| `12h` | `24h` | client | yes |

No theme or logging settings in the MVP.

### Service settings vs client settings

- `db` is the only **service setting**: it's passed to `local.New(...)` and later becomes server config.
- Everything else is a **client setting** owned by the TUI.
- **`week_start` travels with each query**: `QueryView` takes query options (`WeekStart` now; the client's timezone joins it with server mode). Per-user week start in server mode then needs no settings API on `todo.Service`. This refines the `QueryView` signature from [Go package layout and service interface](03-package-layout-service-interface.md). The midnight day-changed event from [Filter and sort operators per column type](05-filter-sort-operators.md) is unchanged in the MVP.

### In-TUI Settings menu

- Opens with `ctrl+w ,` as an overlay listing each setting with its value. `enter`/`space` cycles through the allowed values; `esc` closes.
- Each change is **written immediately** (no Save button) and applies only once the write succeeds. If the write fails, the old value stays and the status line shows the error.
- A setting set by an env var or flag shows its effective value, labelled with its source (e.g. "set by TODOMUX_WEEK_START"), and is read-only.
- **Write-back is our own code, never Viper's `WriteConfig`**, because `WriteConfig` writes out the merged state and would bake defaults, env vars and flags into the file. Our code re-reads the file's JSON, sets the one key, and writes atomically (temp file + rename). If no file exists, it creates one holding only that key.

## Comments (after resolution)

- Amended by [Prototype: canvas and widgets](09-prototype-canvas-widgets.md): two more client settings, both shown in the Settings menu: `dim_unfocused` (bool, default `false`) and `number_style` (`big` | `plain`, default `big`).
