# CLI command surface

Type: grilling
Status: resolved

## Question

Beyond bare `todomux` launching the TUI, which cobra commands and subcommands exist in the MVP (e.g. config inspection, db path, quick add)? Which are planned later for server mode, so names don't collide?

## Comments

- From [Config surface](07-config-surface.md): persistent flags `--config <path>` and `--db <path>` exist on the root command. Decide whether a `config` subcommand (e.g. `path`, `get`, `set`) belongs in the MVP. If it does, it must reuse the same single-key atomic write-back as the TUI Settings menu, not Viper's `WriteConfig`.

## Answer

### MVP commands

| Command | Behaviour |
|---|---|
| `todomux [--canvas <name>]` | Launches the TUI on the last-used canvas, or on the named one (name matched ignoring case). An unknown name is an error that lists the existing canvases. |
| `todomux add <title> [-c/--collection <name>]` | Creates a task through `todo.Service`, prints nothing, exits 0. Collection name matched ignoring case. `-c` is optional only when exactly one collection exists. With zero collections it errors ("create a collection in the TUI first"). No custom-column values from the CLI in the MVP. |
| `todomux config path` | Prints the config, database and state file paths. |
| `todomux config show` | Prints each setting's effective value and its source (default / file / env / flag). |
| `todomux completion <shell>` | Cobra built-in. |
| `todomux --version` | Cobra built-in `Version` field, set via ldflags. Reports `dev` until 0.1.0. No `version` subcommand. |

Persistent flags on the root (from [Config surface](07-config-surface.md)): `--config <path>`, `--db <path>`.

No `config set`: the TUI Settings menu and editing the file cover it, so there is no second write path.

### Conventions

Errors go to stderr once (`SilenceUsage`/`SilenceErrors` on the root, printed in `main.go`) and exit 1. Commands print via `cmd.OutOrStdout()`. Commands are built by factories in `internal/cli` and call `todo.Service` only, with no Store access.

### Names reserved for server mode (do not use in the MVP)

- `serve`: runs the server.
- `--server <url>` flag and `server` config key: point the TUI and CLI at a remote server (switches them to the `internal/httpclient` Service adapter).
- `show`: prints a view's results from the shell (see Out of scope).

### Syncing across processes

Live sync covers one process. To catch writes from other processes (`todomux add` in another shell, a second TUI), `local` checks SQLite's `PRAGMA data_version` about once a second and emits a `Resync` event when it changes. No new dependency; subscribers already handle `Resync` (see [Go package layout and service interface](03-package-layout-service-interface.md)).

### Out of the MVP

- `show <view>` / `--json` and task edit or delete commands: plugs in later via `QueryView`.
- Import/export: backup means copying the SQLite file (`config path` shows where it is).
- No db or migrate command here: migrations belong to the "schema migration strategy" item in Not yet specified.

## Comments (after resolution)

- Amended by [Testing strategy](14-testing-strategy.md): `NewRootCmd` takes stdout, stderr, args, env and a TUI-runner function as dependencies, so commands (bare launch included) are tested in-process.
