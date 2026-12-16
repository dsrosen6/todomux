# todomux MVP spec

Type: map

## Destination

A complete **MVP spec** for todomux, ready to break into implementation tickets with `/to-tickets`. The spec names the seam where each post-MVP feature (see Out of scope) will plug in later.

**Spec written:** [todomux MVP](spec.md) (ready-for-agent). Next: `/mattpocock-skills:to-tickets`.

## Notes

- Domain language lives in `GLOSSARY.md` (Collection, Task, Column, View, View type, Widget, Canvas, Relation, Digest). Use it; don't drift to synonyms.
- Skills to consult: `grilling` + `domain-modeling` for grilling tickets; `codebase-design` for package/interface tickets; `go`, `cobra-viper`, `modern-go-guidelines:use-modern-go` for anything touching Go shape.
- Stack: Go 1.27.5, Bubble Tea v2 (`charm.land/bubbletea/v2`), cobra/viper, sqlc, SQLite. Keep `go.mod` light: any dependency beyond Charm, cobra, viper, sqlc, goose, and DB drivers needs Danny's approval.
- Code and layout must be idiomatic Go.
- No versioning until Danny says so; first tag will be 0.1.0. "v1" means a far-future stable release.
- **End every session with a handoff**: list the current frontier tickets (open, unblocked, unclaimed) by name, say which can run in parallel, and give the exact command for the next one, e.g. `/mattpocock-skills:wayfinder .scratch/todomux-mvp/map.md <NN>`. If the frontier is empty and nothing is claimed, say the map is done and the next step is `/to-spec` or `/to-tickets`.

### Settled while charting

- **Destination** is the local-only MVP spec, not the full vision.
- **Vocabulary**: Collection (not "database"), Widget (not "pane"/"module").
- **Views are saved and shared**: a View (name, view type, source collections, filters, sorts) is a named object; a Widget points at one. Editing a widget's view settings edits the shared View everywhere; a "duplicate view" action gives an independent copy. Truly widget-local settings (e.g. title override) live on the widget.
- **Multiple named canvases**, switchable; the last-used one opens at launch.
- **Tasks** always have built-in Title (text) and Done (bool) columns, plus custom columns.
- **Multi-collection views are in the MVP.** Columns align across sources by name + type; Title/Done always align. A missing column renders blank and never matches a filter. Same name, different type = distinct columns.
- **MVP column types**: Text, Number, Checkbox, Date (optional time, off by default), Select, Multi-select. Column types must be extensible (Relation and Digest come later).
- **Number view**: count of matching tasks, or sum/avg/min/max over one Number column; optional title and prefix/suffix.
- **Filters**: flat list of conditions with one AND/OR toggle; stored format must accommodate nested groups later without migrating saved views.
- **Canvas tiling**: tmux-style user-directed splits with adjustable ratios. Floating is a later layer on top.
- **Editing in widgets**: Checklist adds tasks, toggles Done, edits Title. Table edits any cell inline and adds/removes columns. Number is read-only for tasks. All widgets can edit their view's settings.
- **Live sync**: an edit in one widget appears immediately in every other widget showing affected tasks, via change events emitted by the service layer.
- **Service seam**: the TUI talks only to a Go service interface; MVP implementation is in-process over SQLite, and server mode will add an HTTP-client implementation.

## Decisions so far

<!-- one line per resolved ticket: [title](issues/NN-slug.md): gist -->

- [Research: sqlc across SQLite and Postgres](issues/01-research-sqlc-sqlite-postgres.md): one sqlc.yaml with a per-engine query set behind a hand-written Store interface (not one shared query set); store custom values as TEXT JSON in SQLite (Postgres casts `->>` for numeric sorts); driver `modernc.org/sqlite` (pure Go, no cgo); Go 1.27.5 is the latest release. sqlc SQLite JSON support unverified, so see [Task: verify sqlc generate on SQLite JSON queries](issues/10-verify-sqlc-sqlite-json.md).
- [Research: current Bubble Tea ecosystem](issues/02-research-bubbletea-state.md): Charm v2 (Bubble Tea v2.3, Lip Gloss v2.1, Bubbles v2.2, Go 1.26+); built-in mouse hit-testing via Lip Gloss, so no bubblezone; no ready-made split layout or editable table, so build our own split tree and a lipgloss/table grid with textinput editing. No new deps.
- [Task: verify sqlc generate on SQLite JSON queries](issues/10-verify-sqlc-sqlite-json.md): works with workarounds: no `json_each` aliases (use INTERSECT/EXCEPT over a JSON-array param), params in ORDER BY / left of IN are silently dropped (sort by a selected alias instead), CAST numeric params. Variable-length View filters/sorts likely need a runtime query builder; sqlc for fixed CRUD.
- [Go package layout and service interface](issues/03-package-layout-service-interface.md): `main.go` + `internal/{todo,local,sqlite,cli,tui}`; one concurrent-safe `todo.Service` (~21 methods) whose `QueryView` computes view results; invalidation events via `Subscribe(ctx) <-chan Event` with `Resync` on overflow; Postgres = second `Store` adapter, server mode = `internal/httpclient` Service adapter.
- [Storage model for custom columns](issues/04-custom-column-storage.md): custom values as a JSON object per task keyed by column ID; column definitions and select options in `columns` (`config` JSON); the Store loads tasks per collection and `local` filters, sorts and aggregates in Go (no runtime SQL builder); column names unique per collection ignoring case; no type changes in the MVP.
- [Filter and sort operators per column type](issues/05-filter-sort-operators.md): operator set per type, matching ignores case, negative operators match empty values; Date compares by day, with relative dates (today ± N, this/last/next week or month, past/next N days) worked out at query time and a service day-changed event at midnight; sorts put empty values last in both directions, then fall back to creation order; Multi-select can't be sorted; `week_start` setting goes to config.
- [Keymap design](issues/06-keymap-design.md): named actions with bindings as data, looked up through a context stack (text-editing → view type → widget → canvas → global), with sequences and counts in the engine so vim becomes a preset later; standard keymap uses a `ctrl+w` prefix for canvas actions, `?` help overlay plus footer hints, remapping via config; task deletion (with confirm) added to the MVP.
- [Config surface](issues/07-config-surface.md): JSON file at XDG paths (also on macOS), precedence flags > env (`TODOMUX_`) > file > defaults, only `--config`/`--db` flags; seven settings (`db`, `week_start`, `keymap`, `keys`, `mouse`, `date_format`, `time_format`), validated strictly at startup; `db` is the only service setting, and `week_start` is passed with each `QueryView` call; `ctrl+w ,` Settings menu writes each change immediately via our own single-key atomic write (never Viper's `WriteConfig`); env/flag-overridden settings are read-only there.
- [CLI command surface](issues/08-cli-commands.md): bare `todomux [--canvas]` launches the TUI; MVP commands are `add <title> [-c collection]`, `config path`, `config show`, plus Cobra's `completion` and `--version`; `serve`, `--server`/`server` and `show` reserved for later; `local` checks SQLite's `data_version` about once a second and emits `Resync`, so writes from other processes appear live.
- [Prototype: canvas and widgets](issues/09-prototype-canvas-widgets.md): tmux-style chrome (shared dividers, one title bar per widget, focused title bar coloured, status bar at the bottom); splitting creates an empty widget that lists views to fill it; Number shows big block digits by default; new settings `dim_unfocused` (off by default) and `number_style`; no function keys in default bindings; table columns that don't fit hide behind `+N›` for now.
- [Schema migrations](issues/11-schema-migrations.md): goose v3 (approved) as a library; Up-only goose SQL files embedded from `internal/sqlite/migrations` (also sqlc's schema); run automatically by `sqlite.Open`, which takes a `VACUUM INTO` backup first and refuses a database newer than the binary; one editable `00001_init.sql` until 0.1.0, then append-only; Postgres gets its own set later.
- [Table column overflow](issues/12-table-column-overflow.md): horizontal scrolling that follows the cell cursor, with `‹N`/`+N›` markers; Done and Title pinned on the left; widths automatic from content within per-type ranges (no resizing yet); column order and hidden columns saved on the View by column ID, set from the `m` menu (move, hide) and a Columns section in View settings (the only place to unhide); multi-collection Tables get a virtual Collection column, and adding, renaming or deleting an aligned column acts on every source, all-or-nothing.
- [First-run experience](issues/13-first-run-experience.md): start empty (no sample data); first launch creates canvas `Main` with one empty widget, and at least one canvas always exists; with no collections the empty widget offers "+ New collection…" (name only → collection + same-named Checklist view); distinct empty-state messages incl. "No tasks match this view's filter"; `todomux add` with zero collections still errors; new database created silently, with no pre-migration backup.
- [Testing strategy](issues/14-testing-strategy.md): `sqlite` and `local` tests on temp-file SQLite (no fakes); shared `todotest.Run` contract suite for every `todo.Service` adapter; view computation as a pure function with `now` passed in, `local.WithClock`, `testing/synctest` for timers; stdlib assertions only; TUI by `Update` tests + plain-text golden `View()` snapshots, no teatest; keymap resolver/static/remap tests; CLI in-process via `NewRootCmd` with an injected TUI runner; GitHub Actions runs `go test -race`, `go vet`, `sqlc diff`.
- [Collection and view management in the TUI](issues/15-collection-view-management.md): `ctrl+w m` manager overlay (views + collections: rename, delete, assign) plus "Delete view…" in View settings and `d` in the canvas picker; deleting a collection deletes its tasks and single-source views, drops it from multi-source views, and empties widgets; deleted columns are removed from filters, sorts and column entries; confirms state their consequences with counts, and deleting a collection that has tasks requires typing its name; view names are unique ignoring case.

## Not yet specified

- Nothing right now: every remaining question is a ticket.

## Out of scope

- Server mode (background daemon, remote connection, REST API).
- Postgres backend.
- Vim keybindings (keymap design must make them first-class later).
- Floating widgets.
- Theming and bundled terminal themes (MVP coloring stays basic).
- Relation and Digest column types.
- Version tags and releases.
- Undo: destructive actions use confirms instead; plugs in later via named actions and service change events ([Keymap design](issues/06-keymap-design.md)).
- CLI query and scripting commands (`show <view>`, `--json`, task edit or delete from the shell) and import/export ([CLI command surface](issues/08-cli-commands.md)).
- Boxed widget style as a `widget_style: tmux | boxed` setting: plugs in behind the per-style chrome renderer ([Prototype: canvas and widgets](issues/09-prototype-canvas-widgets.md)).
- Terminal-sized text for Number widgets (`number_style: scaled` / `auto`, Kitty text-sizing protocol OSC 66): Rex/Ghostty don't render it yet ([Prototype: canvas and widgets](issues/09-prototype-canvas-widgets.md)).
- Command palette: plugs in later as a fuzzy search over named actions ([Keymap design](issues/06-keymap-design.md)).
