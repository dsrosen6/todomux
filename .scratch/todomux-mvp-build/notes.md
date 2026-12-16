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

## TUI (from ticket 04)
- `internal/tui`: root `Model` (`New(ctx, svc, opts...)`; options `WithKeymap`, `WithQueryOptions`). `canvas.go`: load or create Main, convert `todo.Node` ↔ layout, `assign`, `saveCanvas` (serialised). `chrome.go`: the `chrome` interface (`gutter`, `body`, `widget`, `divider`, `dividerAt`, `statusBar`) with one implementation, `tmuxChrome`. `placeholder.go`: stand-in for Table and Number views.
- `internal/tui/layout`: pure geometry. `Leaf{ID}` / `Split{Dir, Ratio, A, B}`; `Tile(root, area, gutter)` → `Tiling` (leaf rects, dividers with `Path` and `Area`); `LeafAt`; `Leaves`. No split or remove operations yet (ticket 06 adds them).
- `internal/tui/widget`: the `Widget` interface (`Init`, `Contexts`, `Action(a, count) (cmd, handled)`, `Text(KeyPressMsg)`, `Update(msg)`, `Title`, `Hints`, `View(w, h, focused)`); `Env{Ctx, Service, Keymap, QueryOptions}` with `Env.Query(id)` (→ `ResultMsg`/`ErrorMsg`) and `Env.KeyFor`; `Stack(w)`; render helpers `Fit`, `Block`, `Center`.
- A new view type implements `widget.Widget` and adds a case to `Model.viewWidget` in `canvas.go`. `Contexts()` excludes Canvas and Global; put `keymap.Editing` first while editing.
- **Action routing:** a resolved action goes to the focused widget's `Action` first. If unhandled, the root's `Model.action` handles it (canvas actions go there). Unbound keys with Editing on top go to `Text`.
- **Message routing:** widget commands are wrapped as `leafMsg{leaf, msg}`. Don't use `tea.Sequence` in widgets. The root handles `widget.AssignViewMsg` and `widget.ErrorMsg` (to the status bar). Unknown messages are broadcast to all widgets (where ticket 06's events land); `checklist` accepts any `ResultMsg` for its view.
- **Overlays:** none yet. Add them as root state that goes in front of the context stack and is drawn as a higher-Z lipgloss layer in `render()`. The Cancel case in `Model.action` closes them.
- **Tests:** `harness_test.go` (package `tui_test`): `test(t, fn)` runs in a synctest bubble; `start(t, svc, w, h)`; `h.press(...)`, `h.typeText`, `h.send`, `h.screen()`, `h.wantScreen`, `h.noScreen`, `h.quit`. Blocking commands must return when their ctx is cancelled, or the bubble deadlocks. Goldens: `tuitest.Golden(t, name, screen)` with `-update`; `golden(t, name, arrange, act)` snapshots both sizes; `tuitest.Key(t, "ctrl+w")`, `tuitest.Text`. Test service: `internal/local/localtest` (`New(t)`, `Open(t, path)`).
- **Service additions:** `SaveView`, `GetView`, `ListViews`, `QueryView(ctx, id, QueryOptions) (ViewResult{View, Tasks})`, `SaveCanvas`, `GetCanvas`, `ListCanvases`. Types `ViewID`, `CanvasID`, `ViewType`, `Dir` (`LeftRight`/`TopBottom`), `Node` (sealed: `Split`, `WidgetNode`). SaveX with ID 0 creates; otherwise it replaces, and a missing ID is ErrNotFound. Pure compute: `local.computeView(v, tasks, now, weekStart)`, currently a pass-through.
- **Storage:** the view `definition` JSON currently holds `{"sources":[...]}`; extend it for filter, sorts, Number settings and column entries. The canvas `layout` is JSON. `ListTasks` ignores `tasks.data` for now (ticket 10 must decode it).
- **Gotchas:** use `encoding/json` v1 (v2 needs GOEXPERIMENT). Rendering style inside an outer lipgloss Render breaks backgrounds, so render segments separately. The first canvas opens; the state file and `--canvas` are ticket 07.

## From ticket 05
- **Confirms:** widgets return `widget.Confirm(prompt, yesCmd)`; root code calls `m.ask(prompt, yes)`. While a confirm is open the stack is `[Confirm, Global]`, and it's shown in the status bar as `prompt + " y/n"`. A typed-name confirm (collection delete) would need a new overlay.
- **Mouse:** `internal/tui/mouse.go`. Left click → `m.tiling()` → `LeafAt` → focus → `Widget.Click(x, y)` with body-relative coordinates. `Click(x, y int) tea.Cmd` is now part of the `Widget` interface. Ticket 06 adds the wheel, divider drag and zoom here (zoom must change `tiling()`).
- **Checklist:** reloads after each change (`savedMsg` → `env.Query`), and the cursor follows its task by ID when a `ResultMsg` arrives. No cross-widget sync yet.
- **Service additions:** `UpdateTask(ctx, id, TaskPatch)` and `DeleteTask`. The Store's `UpdateTask` doesn't write `data` yet (ticket 10).
- **Test helpers:** `h.click(x, y)`; with one widget at 80×24, body row 0 is screen row 1. `checklist_test.go` has `arrangeChecklist` (a title starting with `"x "` makes a done task), `h.wantTasks` and `h.wantCursor`. The harness calls `View()` after every `Update`.

## From ticket 06
- **Events:** `todo.Service.Subscribe(ctx)`; the broker is in `internal/local/events.go` (`s.events.publish(...)`). Every new mutation publishes after it succeeds, while holding `s.mu`; cascades publish one event per affected thing, or a Resync. Kinds are stable strings (`collection.created`, `task.created/updated/deleted`, `view.created/updated`, `canvas.created/updated`, `resync`); add new kinds for new mutations and cover them in `todotest/events.go`.
- `todo.Event.Affects(v View)` decides whether a widget re-queries. Every view-type widget handles `case todo.Event:` in `Update`, like the checklist. The TUI bridge is `internal/tui/events.go` and broadcasts to every widget.
- **Layout operations** (pure, `internal/tui/layout/edit.go`): `SplitLeaf`, `Remove`, `Resize`, `SetRatio`, `Divider.RatioAt`, `Tiling.Neighbor`, `ClampRatio`.
- **Root canvas actions:** `internal/tui/arrange.go` (`canvasAction` runs when the focused widget declines an action). Zoom is applied in `m.tiling()`. `chrome.widget` takes `frame{focused, zoomed}`.
- **Empty widget steps:** `choosing`, `naming`, `choosingType`, `choosingSources`. `saveNew` picks a unique name. Deleting views or collections needs the root to empty widgets whose view is gone (tickets 09, 18).
- **Test helpers** (`canvas_test.go`): `arrangeThreeViews`/`startThree`, `h.wantFocus(title)`, `h.root()`, `screenLine`. Call `h.settle()` after changes made outside the TUI.

## From ticket 10
- **Columns:** `AddColumn`, `UpdateColumn` (whole column), `DeleteColumn` (one transaction, removes values). Events `column.created/updated/deleted` carry CollectionID. Date, Select and Multi-select are rejected in `local.cleanColumn` until ticket 11.
- **Values:** encoding is in `internal/sqlite/values.go` (`encodeValues`/`decodeValue`). `todo.Value` has `Type()`. `todo.TitleColumn`/`DoneColumn` are the reserved names.
- **QueryView** returns `ViewResult.Columns []todo.ViewColumn{Name, Type, Members}` with `Member(collectionID)` and `Value(task)`. Alignment is `local.align` in `compute.go` (ticket 12's ordering and hiding go there).
- **Transactions:** `Store.InTx(ctx, func(local.Store) error)`. Inside it use only the tx Store: the database has one connection, so a call on the outer Store deadlocks. `DeleteColumn` has a `yagni` spot to remove filter, sort and column-entry references (ticket 18).
- **Table widget** (`internal/tui/table`): `table.widths`/`customWidth`, `columnsOf(result)`, `table.parse`/`format`, `column.typed`, `menu.columnTypes`, `itemLabels`, `menu.enabled`. The `m` menu is inline inside the widget, not a root overlay. Multi-source add uses `view.Sources[0]`; rename and delete loop over members without a transaction (ticket 13 fixes this). Test helper `h.wantCell(title, column)`.

## From ticket 08
- `local.WithPollInterval(d)` (default 1s); call `(*local.Service).Close()` before closing the store. `local.Store` gains `DataVersion(ctx)` (hand-written query, because sqlc generates nothing for PRAGMA statements). Inside `InTx` it returns an error.
- Changes that can't be described (e.g. another process deleting a view) arrive only as `Resync`, so "the widget's view is gone" must also be checked after a Resync.
- TUI synctest tests run a 1s poller. To see a write from a second service: `synctest.Sleep(time.Second)`, then `h.settle()`. A leaked poller hangs the test until timeout.

## From ticket 09
- **Overlay host** (`internal/tui/overlay.go`): implement `overlay` (`Init`, `Contexts` without Global, `Action`, `Text`, `Update`, `Title`, `Hints`, `View(width, maxHeight)`) and open it with `m.openOverlay(o, leafID)`. Precedence is confirm > overlay > widget. An unhandled Cancel closes it. It uses the same request messages as widgets (`widget.ErrorMsg`, `ConfirmMsg`, `AssignViewMsg`), plus `widget.CloseMsg`/`widget.Close`. Drawn by `chrome.overlay(title, body, width)`; the body is `width-4` wide, at most 64.
- **Adding a View settings section** (`internal/tui/viewsettings`): a method returning `[]row{label, value, act, hints}`, listed in `sections()`. `act(action)` receives Select, ToggleItem, DeleteItem, MoveItemUp/Down and AddItem. To change the view, copy `m.view`, edit it and return `m.save(v)`. Text input: `m.edit = &editor{field, done}`.
- **Service additions:** `DuplicateView`, `DeleteView` (one transaction; empties widgets and clears their title overrides; publishes `view.deleted`, then `canvas.updated` per canvas). Helpers `todo.Usage(canvases, viewID)` and `todo.EmptyWidgets(node, viewID)`.
- **Canvas follows views** (`internal/tui/views.go`): `followViews` handles `view.deleted`, `view.updated` and `resync`; `m.show(l, v)`, `m.empty(l)`. A view-type change rebuilds its widgets.

## From ticket 07
- `cli.TUIRunner` is `func(ctx, todo.Service, cli.TUIOptions) error`. Add client settings to `TUIOptions{Canvas, RememberCanvas, ...}`; `main.go` maps them to `tui.With...` options. `withService` passes `(svc, Paths)`.
- State file: `readState(path)` and `updateState(path, func(*state))` (atomic) in `internal/cli/state.go`.
- The canvas picker and name prompt are overlays in `internal/tui/canvaspicker.go`; requests are handled by `Model.canvasRequest` in `canvases.go`. `DeleteCanvas` publishes `canvas.deleted`.
- `m.whenSaved(cmd)` waits for pending canvas saves; use it before reading or deleting a canvas. `m.canvas` can be nil briefly while a canvas is replaced. Test helper `h.wantTabs("0:Main* 1:Work")`.

## From ticket 11
- `todo.Date{Time, HasTime}` with `NewDate`, `NewDateTime`, `DateOf`, `ParseDate` (ISO), `String()` (ISO, sorts as text), `IsZero`, `DateOnly`. Compare by day with `DateOnly()`.
- `UpdateColumn` takes the whole option list: ID 0 is new, a known ID is a rename or move, an omitted ID is a delete (cascade inside `InTx`, publishes `task.updated` per changed task). `Column.Option(id)`; option order = `Column.Options` order.
- `internal/tui/datefmt`: `Format{Order, Clock}` with `Show`, `Parse`, `Example`. Widgets get it as `widget.Env.Dates`; the Table copies it on load, so a live Settings change must reload widgets.
- Client settings: `cli.TUIOptions.Config` carries the loaded `Config`; `withService` passes `(svc, cfg, paths)`; `main.go` maps to `tui.With...` options. Config `setting` has `def` and `oneOf(key, values...)`; use them for new settings.
- Table: `table/picker.go` (pickers), `table/options.go` (option editing, time toggle), `menu.items()` per column type. An error in the status bar replaces the hints.

## From ticket 14
- `todo.View.Number` is `NumberSettings{Aggregate, Column, Title, Prefix, Suffix}`; `ViewResult.Number *float64`. A pure `aggregate()` in `local.computeView` runs over `r.Tasks`, so filters applied before it are reflected automatically.
- `NumberSettings.Column` is a member column ID: include it in column-delete cleanup (ticket 18).
- `number_style` → `widget.Env.NumberStyle`, copied at construction; a live Settings change must rebuild widgets (like `Dates`). Widget package `internal/tui/number`.

## From ticket 19
- Help (`internal/tui/help.go`) is its own root field `m.help`: confirm > help > overlay > widget. Overlays get "? help" for free; implement `Hints()`. New contexts need a heading in `contextTitles`.
- Optional `wideOverlay` interface (`BodyWidth(maxW, maxH)`) lets an overlay use the full canvas.
- Config: `keymap` (`oneOf` over `keymap.Presets()`), `keys` (file only, `noEnv`). Viper uses `KeyDelimiter("::")` because action names contain dots. `Config.Bindings` is the resolved keymap → `tui.WithKeymap`.
- Settings menu (ticket 20): hide `keymap` until a second preset exists; `keys` is file-only.
- `Resolver.PendingKeys()` lists next keys for a pending sequence.

## From ticket 17
- `View.Sorts []todo.Sort{Column ColumnID, Desc}`. Reserved IDs `todo.TitleColumnID = -2`, `todo.DoneColumnID = -1`. Shared `todo.FindColumn(columns, id)` resolves a member ID (or built-in) to its aligned column — filters and Number use the same scheme.
- `sortTasks(v.Sorts, r.Columns, r.Tasks)` in `local/sort.go`, before `aggregate`; filters must run before it. `ColumnType.Sortable()`; `todo.SortFirst`.
- Column delete (ticket 18): drop sorts on the deleted member, or repoint to a surviving member of the aligned column.

## From ticket 12
- `View.Columns []todo.ColumnEntry{Column, Hidden, Width}` (Width reserved, must be 0). Done = `DoneColumnID` (-1); Title has no entry. Ticket 13's virtual Collection column needs a new reserved ID (-3) allowed in `local.cleanEntries` (yagni note there), placed in `local.arrange`, `table.columnsOf` (yagni marker) and `viewsettings/columns.go`.
- compute order: `arrange(align(...), v.Columns)` → (filters) → `sortTasks` → `aggregate`. Hidden columns stay in `r.Columns` with `Hidden` set. Helpers `View.Hidden(id)`, `View.WithHidden`, `View.Arrange(cols)`.
- Table code: `table/widths.go` (`widthRange`, `naturalWidths`), `table/scroll.go` (pure `place`), `table/arrange.go` (move/hide). `Model.all` vs `Model.columns` (shown). Use `pinned(m.columns)-1` for Title; don't hard-code indexes.
- View settings section order: Name, Type, Sources, Sort, Columns (Table), Number (Number). Ticket 18: `DeleteColumn` should strip entries.

## From ticket 15
- `View.Filter` = `Filter{Join, Conditions}` (`todo/filter.go`); `Condition{Column, Op, Text|Number|Date DateOperand|Labels, Group *Filter}`. `Operators(type)`, `Op.Label`, `Filter.Check`. `ViewResult.Hidden` = tasks hidden by the filter.
- Compute order: arrange(align) → filter (`local/filter.go`) → sortTasks → aggregate.
- Cascades in `local/filterrefs.go` (`unrefColumn`, `rewriteFilter`): move to another member of the aligned column, else drop. Ticket 18: reuse for sorts, column entries, Number column, and `DeleteCollection`.
- Ticket 16: extend `todo.DateOperand`, add `Range(now, weekStart)`, enable `OpWithin` in `Operators(TypeDate)` and `Condition.check`, JSON fields in `conditionDefinition`, editor's `typeOperand` step.
- View settings: `viewsettings/filter.go`; a `draft` replaces the form while open. Adding a section shifts key-press counts in other tests.

## From ticket 13
- Service: `AddAlignedColumn(ctx, c, collections)`, `UpdateColumns(ctx, cols)`, `DeleteColumns(ctx, ids)` (one `InTx` each); `UpdateColumn`/`DeleteColumn` delegate. Filter relabel/unref run per member.
- Ticket 18: `DeleteColumns` still has the yagni for sorts, column entries and `Number.Column`: repoint to a surviving member or drop when the last goes. Keep the `-3` entry.
- Collection column: `todo.CollectionColumnID = -3`, not in `ViewResult.Columns`; `ViewResult.Layout()` adds it; `ViewResult.Collection *CollectionPlace` (nil when single-source); `ViewResult.Sources []Collection`. `local.arrange(cols, entries, collection) (cols, *CollectionPlace)`.
- Table `m.all = r.Layout()`; kind `collectionColumn`. View settings `m.layout` (Columns section) vs `m.columns` (custom only).

## From ticket 16
- `todo.DateOperand{Day, Relative, Offset}` (`todo/reldate.go`), `Range(now, weekStart)`, `ParseRelative`. `Filter.UsesRelativeDate()`. Event `todo.DayChanged` from the poller; `Affects` true only for relative-date views.
- `week_start` → `Config.Weekday()` → `tui.WithQueryOptions`; copied into `widget.Env.QueryOptions` (and View settings' env). Ticket 20: a live change must update Env and re-query/rebuild widgets, like Dates and NumberStyle.
- Synctest tests sleeping hours: use `local.WithPollInterval(1000*time.Hour)`; fake time starts 2000-01-01 UTC.

## From ticket 18
- Service: `RenameCollection`, `DeleteCollection` (one transaction; events: view.deleted…, view.updated…, collection.deleted, canvas.updated…). `unrefColumn` now cleans filters, sorts, column entries and `Number.Column` (pure `repoint`).
- Manager: `internal/tui/manager`, `ctrl+w m`. An overlay's `AssignViewMsg` is echoed back to its `Update` after it's applied.

## From polish ticket 01 (rounded chrome)

- Palette and styles: `internal/tui/widget/render.go` (`widget.ColorAccent`, `ColorBorder`, `ColorText`, `ColorMuted`, `ColorFaint`, `ColorDone`, `ColorWarning`, `ColorSelection`; styles `Faint`, `Fainter`, `Accent`, `Warning`, `Done`, `Bold`, `CursorCell`). `Cursor` is only the text field caret.
- Row highlight: `widget.Highlight(line, width)`; build the line with normal inner styles.
- Widget titles: `widget.Title{Name, Type, Detail}`; `Type` via `widget.TypeTag(viewType)` (chrome adds ` ▾`). The tag starts at column `r.X + 3 + width(Name) + 3` on row `r.Y`; `mouse.go` only focuses on top-border clicks today.
- Chrome: `roundedChrome` in `internal/tui/chrome.go`: `widget()`, `topEdge()`, `body(r)` = `{X+2, Y+1, W-4, H-2}`, `dividerAt()`, `footer()`, `hintText([]hint)`, `modal(title, body, width)` (a title like `"Inbox · collection settings"` draws the first part bold, rest muted).
- Overlays go through `m.openOverlay` → `overlayBox` (`overlay.go`) → `chrome.modal`. Confirms: `m.confirmLayer()` in `confirm.go`. The canvas dims whenever an overlay, help or confirm is open. `m.hints()` returns `[]hint{key, desc}`.
- Test helpers: `h.wantConfirm(prompt)`, `h.modal(title)`, `h.content()` (screen without a full-width widget's border), `h.rawLine(y)` and `cells(line)` in `chrome_test.go`. In an 80×24 single-widget layout, body row 0 is screen row 1 and body column 0 is screen column 2.

## From polish ticket 02 (Inbox-first, Show as, continuous add)

- First launch: `createFirstCanvas`/`createInbox` in `internal/tui/canvas.go`. Tests needing an empty widget use `arrangeEmptyWidget(t, svc)` (`tui_test.go`); a fresh `localtest.New` service opens on the Inbox checklist.
- Optional `widget.HintLabeler` (`HintLabel(a) string`) rewords hints for the focused widget; shared wording in `widget.AddingHint`. `widget.Nothing(addKey, w, h)` is the centred empty state; `widget.Primary` is the text-colour style.
- `chrome.typeTagAt(r, title, frame, x, y)`, `fitTitle`, `titleWidth` in `chrome.go`.
- View settings sections: Show as, Name, Sources, Filter, Sort, Columns, Number, usage, manage. It opens on Show as (press `down` for Name).
- Empty widget: sources list has `len(collections)+1` rows (`onNewCollection()`); `createView(extra *todo.Collection)`.
- Continuous-add drafts carry `after: true`; `load()` places them below the followed task.

## From polish ticket 03 (collection settings)

- New on `todo.Service`: `ChangeColumnType` and `ListColumns` (any other Service impl needs both). Cascade in `internal/local/filterrefs.go` (`retypeRefs`, `splitEntry`). `local.Store.UpdateColumn` now writes the type; the service guards it.
- Page: `internal/tui/collsettings` (`New(env, collectionID)`, `ForView(env, viewID)`, `Icon(ColumnType)`). Opened by `Model.openCollectionSettings` (`views.go`) or by sending `widget.CollectionSettingsMsg{Collection}` from an overlay.
- Keymap: context `CollectionForm`; actions `collection.settings` (`C`), `column.change-type` (`t`), `column.options` (`o`). A new context needs entries in `keymap/context.go` `contexts` and `help.go` `contextTitles`.

## From polish ticket 05 (canvas sync)

- `internal/tui/canvassync.go`. Any new local layout change must go through `saveCanvas` or bump `canvas.edits`, or a re-read may overwrite it before it saves.
- Shared helpers: `canvasesLeft(env)` (canvases.go), `loadViews(env, root)` (canvas.go).

## From polish ticket 06 (natural dates)

- `todo.ParseDay(s, now, weekStart)` (`internal/todo/dayword.go`) and `datefmt.Format.ParseAt(s, now, weekStart)` are the entry points for any future date entry. Filters still use `Parse` + `ParseRelative`.
- Table: `Model.parseDate`, `Model.cellPatch`, `datePreview()` in `table/view.go`; an editing date column widens after `naturalWidths`.

## From polish ticket 04 (one collection per view)

**Stale above:** anything about multi-source views, `Sources`, aligned columns, members, repointing, `AddAlignedColumn`/`UpdateColumns`/`DeleteColumns`, `choosingSources`/`createView(extra)`, the Collection column (-3), and "C asks which collection". Views now have one `Collection`.

- Domain: `todo.View.Collection`; `ViewResult.Collection`; `ViewColumn{Column (embedded); Hidden}` with `Value(t)`. `View.DropRefs(drop func(ColumnID) bool) (View, int)`, `todo.Strays(cols)`, `Filter.Rewrite(fn)`, `todo.SortFirst(sorts, id, desc)`.
- Service: `SaveView` rejects collection 0 / missing, drops references to other collections' columns. `local.unref(ctx, tx, c, keepEntry)` is the shared ref cleanup. `Store.ListColumns`/`ListTasks` take one CollectionID.
- Migration `00002_single_collection_views.sql` (pure SQL with JSON functions).
- View settings sections: Show as, Name, Collection, Filter, Sort, Columns, Number…; labels 12 wide; generic `picker{title, choices, cursor, chosen}`; `retarget`/`retargeted`.
- Empty widget: `choosingCollection`.


## Migrations before the first release

Danny will squash every migration into a single `00001` when versioning starts. Until then, keep adding small incremental migrations (dev databases rely on them), but don't build elaborate long-term upgrade paths for pre-release data.

## From polish ticket 07 (only Title built in)

**Stale above:** `Task.Done`, `TaskPatch.Done`, `DoneColumnID` (-1, not reused), "TitleColumn/DoneColumn are reserved names", "Done, Title" pinned in the Table, `ToggleDone` (now `task.toggle-check`), `applyPatch` (now `Task.Apply`), collsettings skipping Title/Done, `arrangeChecklist` "x " meaning Task.Done (now the Done column). `cleanEntries` rejects any column ID ≤ 0; only `TitleColumnID = -2` remains.

- `Collection.TitleName`/`Title()`, `Service.RenameTitle`, `Task.Apply(patch)`, `CheckPatch`, `IsEmpty`.
- Check: `todo.Check{Column}` (`internal/todo/check.go`), `DefaultCheck(cols)`, `ViewResult.CheckColumn/Checked/ToggleCheck`; stored as `"check"` in view JSON. Service: `checkCheck` in `local/views.go`; `DropRefs` clears it. TUI picker: `viewsettings/check.go` (`openCheckPicker`). Ticket 08 extends all of these for status/category checks.
- `CreateCollection` makes the `Done` column inside `InTx` (ticket 09's hook point). Test helpers without Done: `mustCreateBare` (todotest), `arrangeWide` (TUI).
- Migration `00003_optional_done.sql`, tested by `TestMigrateOptionalDone`.

## Collection defaults

- `internal/todo/defaults.go`: `Default{Value; Day}`, `Collection.Defaults`, `Collection.ResolveDefaults(now, weekStart)`, `todo.RelativeDay(s)`. `Collection` is no longer comparable with `==`.
- Service `SetDefault(ctx, columnID, Default)`; store `SetDefaults`; `local.WithWeekStart(day)`. `CreateTask` allows nil values (meaning "empty, ignore the default"); `UpdateTask` still rejects nil.
- Column-change cleanup: `migrateValue`, `deletedOptions`, `migrateDefault` in `local/columns.go`.
- Collection settings items: name, title, columns, add, defaults; use `addIndex()` / `defaultsStart()`. Editors in `collsettings/defaults.go` (`editDefault`, `defaultText`). Table new-task row: `newDraft`.
- Migration `00004_collection_defaults.sql`.

## Status columns

- Domain: `internal/todo/status.go`: `TypeStatus`, `Category{ID, Name, Statuses []Option}`, `Column.Categories`, value `Status(OptionID)`, `DefaultCategories()`, `Column.Category/CategoryOf/Statuses`. `Column.Option(id)` also finds statuses: read `c.Options` for Select-only. Operators `OpInCategory`/`OpNotInCategory`.
- Check: `Check{Column, Status, Category}`, `Check.Fits`, `Check.Label`, `ViewResult.CheckLabel`; `ToggleCheck` reads defaults from `ViewResult.Collection` (widgets must pass it in).
- Service: category updates take the whole list (ID 0 new, known ID renames/moves, missing deleted). `local.cleanOptions(noun)`, `cleanColumn(old Column)`.
- TUI: `internal/tui/statusedit.Editor` (hosts route Text/Paste/Update, call `Saved`/`Failed`/`Reload`, treat unhandled Cancel as close); used by collection settings (`o`) and the Table `m` menu.
- The user-facing name of the check is "Done when" (View settings row, picker, no-check hint, GLOSSARY); Go identifiers keep "check" (`todo.Check`, `ToggleCheck`, `task.toggle-check`).

