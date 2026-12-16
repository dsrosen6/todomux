# 01: Walking skeleton: todomux add end to end

Spec: [todomux MVP](../../todomux-mvp/spec.md)

**What to build:** The thinnest complete path through every layer. Someone with a database that has one collection runs `todomux add "Buy milk"` and the task is stored in SQLite through `todo.Service`.

Covers:
- the Go module (`github.com/dsrosen6/todomux`, Go 1.27.5) and approved dependencies only (spec: Stack and dependencies)
- the package layout `todo`, `todotest`, `local`, `sqlite` (with sqlc output), `cli`, and the dependency rule (spec: Modules)
- minimal config: XDG paths, `--db`, `--config`, `TODOMUX_` env prefix, strict validation of the keys that exist so far (spec: Configuration)
- `sqlite.Open`: creates directories and the file, runs goose (`Provider`, `DialectSQLite3`, embedded Up-only `00001_init.sql`) with at least `collections`, `columns`, `tasks` (spec: Storage). sqlc reads the same migration directory.
- `local.New(store, opts...)` with `WithClock`, implementing create/list collection (with task count) and create task, with name rules and sentinel errors
- the `todotest.Run` contract suite skeleton, covering what exists
- CLI: `NewRootCmd` factory with an injected TUI runner (a stub for now), `add` (case-insensitive `-c`, defaulting to the only collection, the error `no collections yet: run todomux to create one`), `config path`, `--version` (ldflags, `dev`), `completion`
- a GitHub Actions workflow file running `go test -race ./...`, `go vet` and `sqlc diff` (it won't run until a remote exists)

**Blocked by:** None (can start immediately)

**Status:** ready-for-agent

- [ ] `go build ./...`, `go vet ./...`, `go test -race ./...` pass; `sqlc diff` is clean
- [ ] `todomux add` with one collection stores the task; with several it requires `-c` (matched ignoring case); with none it prints `no collections yet: run todomux to create one` to stderr and exits 1
- [ ] `todomux config path` prints the config, database and state paths, honouring XDG variables and `--config`/`--db`
- [ ] `todo` imports nothing from the other packages; `cli` is the only place cobra/viper are imported
- [ ] `local` passes `todotest.Run` over a temp-file SQLite database (never `:memory:`)
- [ ] CLI tests run in-process through `NewRootCmd` with injected args, env, stdout and stderr
- [ ] Unknown config keys or bad values stop startup with an error naming the file, key and allowed values
