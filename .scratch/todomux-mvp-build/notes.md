# Conventions for ticket agents

Kept up to date by the coordinator after each merge. Read this before coding.

## Layout
- `main.go` at the root. Packages: `internal/todo` (domain, `Service`, sentinels `ErrNotFound`/`ErrInvalid`/`ErrConflict`), `internal/todo/todotest` (contract suite `todotest.Run`), `internal/local` (`Service` impl over `local.Store`, `local.New(store, opts...)` with `WithClock`), `internal/sqlite` (`sqlite.Open(ctx, path)` → `*Store`; migrations in `internal/sqlite/migrations/00001_init.sql`, edited freely before 0.1.0; queries in `internal/sqlite/queries/*.sql`; generated code in `internal/sqlite/sqlcgen`; run `sqlc generate` from the repo root), `internal/cli`.
- `deps_test.go` at the root enforces import rules (`todo` imports nothing internal; only `cli` imports cobra/viper; `tui` imports only `todo`).

## Service and store
- `local.Store` has no transaction support yet. Cascades need one (e.g. `Store.InTx(ctx, func(Store) error)`, using `sqlcgen.Queries.WithTx`). Whoever needs it first adds it.
- Name uniqueness: `strings.EqualFold` under a mutex in `local`, plus `UNIQUE COLLATE NOCASE` in the schema as a backstop, mapped to `ErrConflict`.
- Timestamps come from the `local` clock and are stored as RFC 3339 UTC text.
- `todo.Date` is a placeholder (`{Time, HasTime}`); the Date-column ticket may change it.

## CLI
- `cli.Environment{Args, LookupEnv, Stdout, Stderr}`, `cli.TUIRunner func(ctx, todo.Service) error` (change its signature when the TUI needs more: canvas name, client settings), `cli.NewRootCmd(env, runTUI)`, `cli.Execute(ctx, env, runTUI) int`.
- Config: adding a setting means an entry in the `settings` table in `internal/cli/config.go`, a `Config` field and a default. Each setting has a `valid(any) bool` check. Unknown keys are rejected.
- Test harness: `newHarness(t)` in `internal/cli/cli_test.go` (`h.run`, `h.service`, `h.writeConfig`, `wantSuccess`/`wantFailure`).
- Don't import `pflag` directly (it would become a direct dependency); pass `*cobra.Command`.
- `sqlite.OpenWithMigrations(ctx, path, fsys)` is test-only (in `export_test.go`): use it when a test needs another schema version. Close a `Store` before reopening the same file.

## Keymap (`internal/tui/keymap`, stdlib only)
- `Standard()`, `Preset(name)`, `NewResolver(k)`. `r.Feed(msg.Key().String(), stack, now) Result{Outcome, Action, Count}` where Outcome is `Resolved`, `Pending`, `Unbound` or `Discarded`.
- Stacks, most specific first: Checklist `[Checklist, List, Widget, Canvas, Global]`; Table `[Table, List, Widget, Canvas, Global]`; Number `[Number, Widget, Canvas, Global]`; empty widget `[List, Canvas, Global]`; Manager `[ManagerList, List, Global]`; canvas picker `[CanvasList, List, Global]`; Settings `[SettingsMenu, List, Global]`; confirm `[Confirm, Global]`; also `ViewForm` and `Picker` contexts. Put `Editing` in front of the stack for any text field.
- `Unbound` with `Editing` on top: pass the key to the text input. `Pending`: show `r.Pending()` in the status bar. If `Deadline()` returns ok, schedule a tick and call `Expire(now)`.
- `tab` while editing a Checklist title resolves to `edit.save-next`: treat it as a plain save.
- Hint and empty-state key names must come from `k.KeysFor(action, stack)`; help comes from `k.Effective(stack)`. Never hard-code key names.
- Config (ticket 19): validate `keymap` with `Preset(name)`; pass `keys` to `WithOverrides`.
