# Go package layout and service interface

Type: grilling
Status: resolved

## Question

What is the idiomatic package layout for todomux (cmd, internal packages, where sqlc output lives), and what is the shape of the service interface the TUI talks to: its methods for collections, tasks, columns, views, canvases, and how change events are delivered?

## Answer

**Layout** (module `github.com/dsrosen6/todomux`, Go 1.27.5, Bubble Tea v2 via `charm.land/bubbletea/v2`):

```
main.go                  // calls cli.Execute()
internal/todo            // domain types, todo.Service, todo.Event, sentinel errors
internal/local           // todo.Service implementation: validation, view computation, event broker; sits on Store
internal/sqlite          // MVP Store adapter: schema, queries
internal/sqlite/sqlcgen  // sqlc output
internal/cli             // cobra commands; composition root (store -> service -> tui)
internal/tui             // root model, canvas, layout-tree rendering, focus
internal/tui/checklist   // view type
internal/tui/table       // view type
internal/tui/number      // view type
```

TUI packages depend only on `todo`, never on `local` or `sqlite`.

**Seams for post-MVP work**
- Postgres: `internal/postgres`, a second adapter for the hand-written `Store` interface in `local`.
- Server mode: `internal/httpclient`, a second `todo.Service` adapter; the server wraps `local`.

**`todo.Service`**: one interface, safe for concurrent use, `ctx` first on every method, errors wrap sentinels (`ErrNotFound`, `ErrInvalid`, ...).
- Collections: `CreateCollection`, `RenameCollection`, `DeleteCollection`, `ListCollections`
- Columns: `AddColumn`, `UpdateColumn`, `DeleteColumn`
- Tasks: `CreateTask`, `UpdateTask(id, TaskPatch)`, `DeleteTask`
- Views (whole-object): `SaveView`, `GetView`, `ListViews`, `DuplicateView`, `DeleteView`, `QueryView(viewID) (ViewResult, error)`
- Canvases (whole-object): `SaveCanvas`, `GetCanvas`, `ListCanvases`, `DeleteCanvas`
- `Subscribe(ctx) <-chan Event`

**Behaviour behind it**
- `QueryView` does multi-collection column alignment, filtering, sorting, and the Number aggregate; the TUI only renders.
- Events are invalidations: `Event{Kind, CollectionID, TaskIDs, ViewID, CanvasID}`. Every subscriber gets every event; a widget re-runs `QueryView` when an event touches its view or a source collection. Per-subscriber buffered channel; on overflow pending events collapse into one `Resync` event. Channel closes on ctx cancel. TUI bridges with a blocking Cmd that turns events into messages.

**Domain shapes**
- IDs: typed int64 per entity (`TaskID`, `CollectionID`, ...), store-assigned.
- `Task{ID, CollectionID, Title, Done, Values map[ColumnID]Value}`; `Value` is a sealed interface with one type per column type (Text, Number, Checkbox, Date, Select, MultiSelect); a missing key is empty. Relation/Digest add types later.
- `TaskPatch{Title *string, Done *bool, Set map[ColumnID]Value, Clear []ColumnID}`; nil = unchanged; one call = one event.
- `Canvas{ID, Name, Root Node}`; `Node` is `Split{Dir, Ratio, A, B}` or `WidgetNode{ViewID, TitleOverride}`. Persisted via the service.
- Last-used canvas is client-local state in a state file, not in the DB.

**ADRs:** [0001 service computes view results](../../../docs/adr/0001-service-computes-view-results.md), [0002 invalidation events](../../../docs/adr/0002-invalidation-events.md).

## Comments

### Grilling round 1 (settled)

- Module `github.com/dsrosen6/todomux`; `main.go` at repo root, everything else under `internal/`.
- `internal/todo`: domain types, the `todo.Service` interface, event types, sentinel errors.
- The service computes view results (`QueryView`: alignment, filter, sort, Number aggregate); the TUI only renders.
- Events: `Subscribe(ctx) <-chan todo.Event`, closed on ctx cancel; TUI bridges via a blocking Cmd.
- Layers: `internal/local` implements `todo.Service` over a hand-written `Store` interface; `internal/sqlite` is the MVP Store adapter (sqlc output in `internal/sqlite/sqlcgen`). Later: `internal/postgres` (second Store adapter), `internal/httpclient` (second Service adapter).

### Grilling round 2 (settled)

- IDs: typed int64 per entity (`todo.TaskID`, `todo.CollectionID`, …), assigned by the store.
- One `todo.Service` interface, `ctx` first on every method, errors wrap sentinels. Fine-grained for Tasks/Columns/Collections; whole-object saves for Views and Canvases; `QueryView`; `Subscribe`. ~21 methods.
- `Task{ID, CollectionID, Title, Done, Values map[ColumnID]Value}`; `Value` is a sealed interface with one type per column type; missing key = empty.
- Events are invalidations (`Event{Kind, CollectionID, TaskIDs, ViewID, CanvasID}`); widgets re-run `QueryView` when relevant.
- Canvases (layout tree, ratios, widgets, title overrides) persist via the service; last-used canvas is client-local state in a state file.

## Comments (after resolution)

- Amended by [Prototype: canvas and widgets](09-prototype-canvas-widgets.md): `WidgetNode.ViewID` is optional, because empty widgets are saved with the canvas.
- Amended by [Table column overflow](12-table-column-overflow.md): the View gains an ordered list of column entries (column ID + `hidden`, with `Width` reserved for later) that sets a Table's column order and visibility.
- Amended by [Testing strategy](14-testing-strategy.md): `local.New` takes a `WithClock(func() time.Time)` option; new package `internal/todo/todotest` holds the shared `todo.Service` contract suite (`todotest.Run`).
- Amended by [Collection and view management in the TUI](15-collection-view-management.md): `DeleteCollection` deletes the collection's tasks, removes it from multi-source views, deletes its single-source views, and empties widgets showing them; `DeleteView` empties widgets showing it on every canvas; removing a column removes filter, sort and column-entry references to it; a View always has at least one source; View names are unique ignoring case; `ListCollections` includes each collection's task count. All of these happen in one transaction, with events.
