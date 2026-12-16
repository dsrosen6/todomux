# Testing strategy

Type: grilling
Status: resolved

## Question

How is the MVP tested? Decide: the test layers (`local` against a real SQLite file or `:memory:`, `sqlite` Store adapter tests, a shared `todo.Service` contract test suite that the later `httpclient` adapter can run too); how view computation (alignment, filters, relative dates, sorts, aggregates) gets table-driven tests with an injectable clock; how the TUI is tested (model-level Update tests, golden-file `View()` snapshots, or a teatest-style harness, and whether that needs a new dependency); how keymap resolution is tested; and how CLI commands are tested in-process via `NewRootCmd`.

## Answer

**Layers**
- `internal/sqlite` Store tests run against a real SQLite file in `t.TempDir()`, never `:memory:` (migrations, the `VACUUM INTO` backup, refusing a newer database, and `data_version` only work on files; modernc's `:memory:` gives each connection its own database).
- `internal/local` tests run over the real `sqlite` Store in a temp dir. No fake Store.
- Shared contract suite `internal/todo/todotest`, written in the style of `fstest.TestFS`: `todotest.Run(t, func(t *testing.T) todo.Service)`. It goes only through the interface and covers CRUD, sentinel errors, `QueryView` results and events (including `Resync` on overflow). `local` runs it now; `httpclient` runs it later.

**View computation and time**
- View computation (alignment, filters, relative dates, sorts, aggregates) is a pure function in `local` that takes the view, collections, tasks, `now` and `weekStart` and returns a `ViewResult`. Its table-driven tests need no database.
- `local.New` takes a `WithClock(func() time.Time)` option so service-level tests fix "today".
- The midnight day-changed event and the once-a-second `data_version` poller are tested with stdlib `testing/synctest`. No clock-interface library.

**Assertions**: stdlib only (`reflect.DeepEqual` plus small helpers inside the repo). No testify, no go-cmp.

**TUI**
- Model-level `Update` tests: send messages to the model, then check its state and the commands it returns.
- Golden `View()` snapshots: plain text with colour off, at fixed sizes (80×24, 120×40), through a small golden helper in the repo with a `-update` flag. They cover the canvas chrome, each view type, empty states and the `?` help overlay.
- No teatest: `github.com/charmbracelet/x/exp/teatest/v2` is experimental, untagged, built against bubbletea `v2.0.0-rc.1`, and pulls in non-Charm indirect deps.
- The TUI runs against the real `local` service over temp SQLite, not a fake Service.

**Keymap**
- Table-driven resolver tests: context stack + key sequence (with counts) → action.
- Static checks over the default keymap: every binding names a real action, no two bindings in one context conflict, no function keys.
- Remap cases: a `keys` override wins; an unknown action name fails validation.

**CLI**
- Tests run in-process through `NewRootCmd`, with stdout, stderr, args and env injected, and `--db`/`--config` in a temp dir. `add` is checked through the Service; `config path`/`config show` are checked against precedence (flags > env > file > defaults) and strict validation.
- The root command receives a TUI-runner function as a dependency, so bare `todomux [--canvas]` is tested without starting a terminal.

**CI**: a GitHub Actions workflow on push/PR runs `go test -race ./...`, `go vet`, and `sqlc diff` (fails if generated code is out of date). No coverage target. No staticcheck for now (the `tool` directive would add its deps to `go.mod`).

## Comments

### Grilling round 1 (settled)

Danny accepted every recommendation (Q1 to Q7): temp-file SQLite, no fake Store, `todotest` contract suite; a pure compute function with `now`, a `WithClock` option, `synctest` for timers; stdlib assertions; Update tests + plain-text goldens, no teatest, real `local` underneath; resolver, static and remap keymap tests; in-process `NewRootCmd` with an injected TUI runner; GitHub Actions with `-race`, `vet`, `sqlc diff`.
