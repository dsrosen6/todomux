# todomux MVP

Status: ready-for-agent

Source: the [todomux MVP spec map](map.md) and its 15 resolved tickets. Each decision below is gisted from the ticket that holds its detail; when this spec and a ticket disagree, the ticket's latest amendment wins.

## Problem Statement

I keep tasks in several places, and each place shows them only one way. A shopping list wants to be a checklist, a project wants a table with dates and priorities, and on a busy morning I want to see "what's due today", "what's open at work" and "how many hours are left" side by side. The tools that offer flexible collections and saved views are GUI or web apps. The terminal tools are single lists with a fixed shape. I live in the terminal (inside tmux and Rex), and I want a fast, local, keyboard-first place where my tasks live in collections I design, and where several live views of them sit next to each other and stay in sync while I work.

## Solution

todomux is a local-first terminal app (Go, Bubble Tea v2, SQLite).

- **Collections** are user-created sets of **tasks**. Each has built-in Title and Done columns plus custom typed **columns** (Text, Number, Checkbox, Date, Select, Multi-select).
- A **View** is a named, saved, shared way of looking at tasks: a **view type** (Checklist, Table or Number), one or more source collections, a **filter**, sorts and (for Tables) column order and visibility.
- A **canvas** is a named, tmux-style tiled arrangement of **widgets**. Each widget shows one View, or is an **empty widget** waiting to be given one. Users split, resize, zoom and switch canvases from the keyboard or mouse.
- Every edit appears immediately in every widget it affects, across canvases and even across processes.
- A small CLI lets users add a task from the shell (`todomux add`) and inspect configuration.

Everything is stored in one SQLite file. A service interface separates the TUI from storage, so a later server mode and Postgres backend plug in without rewriting the app.

## User Stories

### Getting started

1. As a new user, I want `todomux` to start with no setup, so that I can try it immediately.
2. As a new user, I want the database and its folders created silently on first run, so that I'm not asked questions before I've seen anything.
3. As a new user, I want the first screen to be a canvas named `Main` with one empty widget, so that the next step is obvious.
4. As a new user with no collections, I want the empty widget to offer "+ New collection…", so that I can create my first collection without leaving the screen.
5. As a new user, I want creating a collection to ask only for a name, so that I'm tracking tasks within seconds.
6. As a new user, I want my first collection to come with a same-named Checklist view already placed in the widget, so that I can start adding tasks right away.
7. As a new user, I want no sample data, so that I never have to clean up someone else's example tasks.
8. As a user, I want the status bar to always show `? help`, so that I can find every binding without a manual.
9. As a user, I want empty states that tell me what to do ("ctrl+w | to add a widget", "No views yet", "No tasks yet · a to add"), so that a blank screen is never a dead end.
10. As a user, I want "No tasks match this view's filter" shown when a filter hides every task, so that I can tell an empty collection from an over-strict filter.

### Collections and columns

11. As a user, I want to create several collections, so that unrelated areas of my life stay separate.
12. As a user, I want every task to have a Title and a Done state, so that every collection works as a checklist.
13. As a user, I want to add custom columns of type Text, Number, Checkbox, Date, Select and Multi-select, so that each collection fits what I'm tracking.
14. As a user, I want Date columns to optionally include a time (off by default), so that appointments and plain due dates both fit.
15. As a user, I want to define Select and Multi-select options with labels, so that values stay consistent.
16. As a user, I want to rename a column without touching my data, so that I can fix names freely.
17. As a user, I want to edit a column's options and its has-time flag, so that the schema can evolve.
18. As a user, I want deleting a column to also remove its values and any filter, sort or column entry that used it, so that nothing silently breaks.
19. As a user, I want deleting an option to remove it from every task, so that no task holds a dead value.
20. As a user, I want column names to be unique within a collection (ignoring case), so that columns are never ambiguous.
21. As a user, I want "Title" and "Done" reserved as column names, so that built-ins can't be shadowed.
22. As a user, I want a clear message that changing a column's type isn't supported (delete and re-add instead), so that I know what to do.
23. As a user, I want to rename a collection from the manager, so that names can change as my life does.
24. As a user, I want renaming a collection not to rename views created with it, so that my view names stay as I chose them.
25. As a user, I want deleting a collection to tell me exactly what goes with it (task count, views deleted, views it's removed from, widgets emptied), so that I don't lose things by surprise.
26. As a user, I want to type a collection's name to confirm deleting it when it has tasks, so that one stray keypress can't destroy my data.
27. As a user, I want deleting a collection to remove it from multi-collection views and delete views that used only it, so that no view is left with no source.

### Tasks

28. As a user, I want to add a task below the cursor with `a` and start typing its title straight away, so that capturing is fast.
29. As a user, I want `space` to toggle Done, so that finishing a task is one key.
30. As a user, I want `enter` or `e` to edit a task's title in place, so that I can fix typos quickly.
31. As a user, I want `enter` to save and `esc` to cancel while editing, so that editing is predictable.
32. As a user, I want a new task with an empty title to disappear when I save or cancel, so that I don't collect blank tasks.
33. As a user, I want to delete a task with `d` or `delete` after a y/n confirm, so that I can remove mistakes safely.
34. As a user, I want done tasks shown faint and struck through, so that open work stands out.
35. As a user, I want tasks in a view with no sorts to keep creation order, so that the list is stable.

### Views

36. As a user, I want views to be named, saved objects, so that I can reuse a way of looking at tasks.
37. As a user, I want to pick a view type (Checklist, Table or Number), so that each view shows tasks the way that suits it.
38. As a user, I want a view to draw from several collections, so that I can see "everything due today" across my whole life.
39. As a user, I want columns with the same name and type across collections to line up as one aligned column, so that multi-collection views read naturally.
40. As a user, I want a column missing from one source to show blank and never match a filter, so that mixed collections behave predictably.
41. As a user, I want multi-collection checklists to show which collection each task is from, so that I keep context.
42. As a user, I want the same view shown in several widgets to stay identical, and editing its settings to change it everywhere, so that a view means one thing.
43. As a user, I want "Duplicate view" to make an independent copy named "<name> copy" (then "copy 2", …), so that I can branch a view without affecting the original.
44. As a user, I want view names to be unique (ignoring case), so that I can find views by name.
45. As a user, I want `v` to open the focused widget's View settings in every view type, so that changing a view is always one key away.
46. As a user, I want View settings to show how many widgets and canvases share the view, so that I know what an edit affects.
47. As a user, I want to rename the current view in View settings, so that renaming happens where I'm already looking.
48. As a user, I want "Delete view…" in View settings, with a confirm that says how many widgets on how many canvases will be emptied, so that deleting is deliberate.
49. As a user, I want a view to always keep at least one source, with deleting the view as the way out, so that no view is ever broken.
50. As a user, I want a manager overlay (`ctrl+w m`) listing all views and collections, with rename, delete and "assign to focused widget", so that I can find and tidy views no widget shows.
51. As a user, I want each view row in the manager to show its type, sources and how many widgets use it ("unused" when none), so that I can spot orphans.

### Filters and sorts

52. As a user, I want a filter to be a list of conditions joined by one AND/OR choice, so that common filters are easy to build.
53. As a user, I want Text operators (is, is not, contains, does not contain, is empty, is not empty) that ignore case, so that matching is forgiving.
54. As a user, I want Number operators (=, ≠, <, ≤, >, ≥, is empty, is not empty), so that I can filter by estimates and amounts.
55. As a user, I want Checkbox operators (is checked, is unchecked), so that I can show open or finished tasks.
56. As a user, I want Date operators (is, is before, is after, is on or before, is on or after, is within, is empty, is not empty) that compare by day, so that "due today" includes timed tasks today.
57. As a user, I want relative dates (today, tomorrow, yesterday, N days ago or from now; this/last/next week or month; past/next N days), so that "due this week" stays correct over time.
58. As a user, I want relative-date views to refresh at midnight on their own, so that "today" never goes stale while todomux is open.
59. As a user, I want weeks to start on my chosen day (Monday by default), so that "this week" matches how I think.
60. As a user, I want Select (is any of, is none of) and Multi-select (has any of, has all of, has none of) operators matched by option label, so that one filter works across collections.
61. As a user, I want negative operators to match tasks with no value, so that "is not High" includes unprioritised tasks.
62. As a user, I want to sort by several keys, each breaking ties for the one before, so that ordering is precise.
63. As a user, I want empty values last in both sort directions, so that real data always comes first.
64. As a user, I want Select columns to sort by option order, so that Low < Med < High as I defined them.

### Checklist widgets

65. As a user, I want to move the cursor with arrows, `j`/`k`, `home`/`end` and `pgup`/`pgdn`, so that navigation is comfortable.
66. As a user, I want a faint `›` marker on the cursor row of unfocused checklists, so that I see where I was.
67. As a user, I want to click `[ ]` to toggle a task and click a row to select it, so that the mouse works too.

### Table widgets

68. As a user, I want a cell cursor that I move with the arrows, so that I can work through a table like a spreadsheet.
69. As a user, I want `enter` or `e` to edit the cell under the cursor (option pickers for Select and Multi-select, text entry for Date), so that I can change any value inline.
70. As a user, I want `space` to toggle Checkbox cells, Done included, so that checkboxes behave the same everywhere.
71. As a user, I want `tab` while editing to save and move right, so that I can fill in a row quickly.
72. As a user, I want wide tables to scroll horizontally with the cursor, with `‹N` and `+N›` markers showing hidden columns, so that no column is lost on a narrow screen.
73. As a user, I want Done and Title pinned on the left while scrolling, so that I always know which task a row is.
74. As a user, I want column widths set automatically from content across the whole result, so that widths don't jump as I scroll.
75. As a user, I want an `m` column menu (add, rename, delete, sort, move left, move right, hide), so that I can shape a table without leaving it.
76. As a user, I want a Columns section in View settings to reorder and show/hide columns, so that I can bring back hidden ones.
77. As a user, I want hidden columns to still work in filters and sorts, so that hiding is about display only.
78. As a user, I want a read-only Collection column in multi-collection tables, so that I know where each row comes from.
79. As a user, I want adding a column in a multi-collection table to ask which source (or "All sources"), so that I control where the schema changes.
80. As a user, I want renaming or deleting an aligned column to apply to every member, all-or-nothing, after a confirm naming the collections, so that aligned columns stay aligned.

### Number widgets

81. As a user, I want a Number view to show a count of matching tasks, or the sum, average, min or max of a Number column, so that I can see totals at a glance.
82. As a user, I want an optional title and prefix/suffix on the number, so that "14 h" or "$120" reads naturally.
83. As a user, I want the number drawn in big block digits by default, with a plain bold option, so that it stands out but stays my choice.
84. As a user, I want `0` for empty counts and sums and `–` for empty averages, minimums and maximums, so that "nothing" is shown honestly.

### Canvas and widgets

85. As a user, I want several named canvases and to switch between them with `ctrl+w n`/`p`, a picker (`ctrl+w s`) or by clicking tabs, so that different contexts get different layouts.
86. As a user, I want todomux to reopen the canvas I used last, so that I pick up where I left off.
87. As a user, I want `todomux --canvas <name>` to open a specific canvas, so that I can launch straight into a context.
88. As a user, I want `ctrl+w |` and `ctrl+w -` to split the focused widget, so that building layouts is quick.
89. As a user, I want a split to create an empty widget that lists my views (plus "+ New view…"), so that I place first and choose second.
90. As a user, I want empty widgets saved with the canvas, so that a half-built layout survives a restart.
91. As a user, I want `ctrl+w` arrows to move focus in that direction and `tab`/`shift+tab` to cycle, so that I can reach any widget.
92. As a user, I want `ctrl+w shift+arrows` and dragging dividers with the mouse to resize, so that I can tune the layout.
93. As a user, I want `ctrl+w z` to zoom the focused widget to the whole canvas and back, so that I can focus on one view in a small terminal.
94. As a user, I want `ctrl+w x` to close a widget after a confirm, keeping its view, so that closing never deletes data.
95. As a user, I want `ctrl+w c` to create a canvas, `ctrl+w r` to rename it, and `d` in the canvas picker to delete it (views are kept), so that I can manage canvases.
96. As a user, I want at least one canvas to always exist (deleting the last leaves a fresh empty `Main`), so that the app never has nothing to show.
97. As a user, I want tmux-style chrome (shared dividers, a title bar per widget, a coloured title bar on the focused widget, a status bar at the bottom), so that todomux feels at home in my terminal.
98. As a user, I want the title bar to show the view name, type and task count, dropping the type and count first when narrow, so that the name stays readable.
99. As a user, I want an option to dim unfocused widgets (off by default), so that I can choose a stronger focus cue.
100. As a user, I want clicking a widget to focus it and the mouse wheel to scroll it, so that the mouse is a full alternative.

### Live sync

101. As a user, I want an edit in one widget to appear immediately in every widget showing affected tasks, so that my canvas never lies.
102. As a user, I want tasks added with `todomux add` in another shell, or edits from a second todomux window, to appear within about a second, so that every window stays live.
103. As a user, I want deleting a view or collection to turn affected widgets into empty widgets everywhere, including other processes, so that nothing points at something gone.

### Keys and help

104. As a user, I want a tmux-style `ctrl+w` prefix for canvas actions, so that plain keys stay free for views.
105. As a user, I want a pending-keys indicator after `ctrl+w`, so that I know todomux is waiting for the next key.
106. As a user, I want `?` to open help generated from the active keymap and filtered to what I'm focused on, so that help is always accurate.
107. As a user, I want a one-line footer of contextual hints, so that the most useful keys are always visible.
108. As a user, I want `esc` to cancel an edit, close an overlay or clear pending keys and never quit, so that `esc` is always safe.
109. As a user, I want `q` and `ctrl+c` to quit immediately with no confirm, because everything is already saved, so that leaving is instant.
110. As a user, I want `ctrl+w` in a text field to delete a word, so that text editing works as I expect.
111. As a user, I want every default binding to work in plain terminals and inside tmux, with no function keys, so that todomux works everywhere (including macOS, where F-keys are taken).
112. As a user, I want to override bindings in my config file by action name, so that I can fit todomux to my habits.
113. As a future vim user, I want the keymap engine to already support modes, key sequences and counts, so that a vim keymap arrives as a preset, not a hack.

### Settings and configuration

114. As a user, I want a JSON config file at `~/.config/todomux/config.json` (respecting `XDG_CONFIG_HOME`, also on macOS), so that config lives where terminal users expect.
115. As a user, I want my data at `~/.local/share/todomux/todomux.db` and app state at `~/.local/state/todomux/state.json` (respecting the XDG variables), so that data, config and state are separate.
116. As a user, I want flags to override env vars (`TODOMUX_` prefix), env vars to override the file, and the file to override defaults, so that precedence is predictable.
117. As a user, I want `--config` and `--db` flags, so that I can point todomux at another setup.
118. As a user, I want a typo or bad value in my config to stop startup with the file, key and allowed values named, so that mistakes never pass silently.
119. As a user, I want a missing config file to be fine, so that defaults just work.
120. As a user, I want a Settings menu (`ctrl+w ,`) for week start, mouse, date format, time format, dimming unfocused widgets and number style, so that I can change common options without editing JSON.
121. As a user, I want each Settings change saved to the file immediately and applied only once saved, so that what I see survives a restart.
122. As a user, I want a setting forced by an env var or flag shown read-only with its source, so that I understand why I can't change it.
123. As a user, I want Settings saves to touch only the key I changed, so that my file isn't filled with defaults.
124. As a user, I want date formats `iso`, `us` or `eu` and time formats `24h` or `12h`, so that dates read naturally to me.
125. As a user, I want to turn mouse support off, so that my terminal's own selection works when I prefer it.

### CLI

126. As a user, I want `todomux add "<title>" -c <collection>` to capture a task from the shell without opening the TUI, so that capturing is frictionless.
127. As a user with exactly one collection, I want `-c` to be optional, so that the common case is shortest.
128. As a user, I want collection names on the CLI matched ignoring case, so that I don't have to remember capitalisation.
129. As a user with no collections, I want `todomux add` to say "no collections yet: run todomux to create one", so that I know the next step.
130. As a user, I want `todomux config path` to print the config, database and state paths, so that I can find and back up my files.
131. As a user, I want `todomux config show` to print each setting's value and where it came from, so that I can debug "why is my week starting on Sunday?".
132. As a user, I want shell completion and `--version`, so that the CLI behaves like a well-made tool.
133. As a user, I want errors printed once to stderr with exit code 1, so that scripts can rely on todomux.

### Data safety and upgrades

134. As a user, I want schema upgrades applied automatically when todomux opens the database, so that upgrading is just installing.
135. As a user, I want a backup of my database taken before any upgrade migration, so that a bad upgrade can be undone by restoring a file.
136. As a user, I want an older todomux to refuse a database written by a newer one, with a message to upgrade, so that it never corrupts data it doesn't understand.
137. As a user, I want to back up by copying one SQLite file, so that backups need no special tool.

### Future-proofing (developer stories)

138. As the developer, I want the TUI to depend only on the `todo.Service` interface, so that server mode can swap in an HTTP client without TUI changes.
139. As the developer, I want storage behind a hand-written `Store` interface, so that a Postgres adapter can be added later.
140. As the developer, I want view computation in the service, so that every future client gets identical results.
141. As the developer, I want column types defined in a way that new types (Relation, Digest) can be added later, so that the data model grows without rewrites.
142. As the developer, I want saved filters stored in a shape that can hold nested groups later, so that richer filters need no migration of saved views.

## Implementation Decisions

### Stack and dependencies

- Go 1.27.5, module `github.com/dsrosen6/todomux`. Bubble Tea v2.3 (`charm.land/bubbletea/v2`), Lip Gloss v2.1, Bubbles v2.2, cobra, viper, sqlc (SQLite engine, Beta), goose v3 (library only), `modernc.org/sqlite` (pure Go, no cgo).
- No other dependency without Danny's approval. Explicitly rejected: bubblezone, bubble-table, teatest, testify, go-cmp, a clock library, staticcheck via the `tool` directive.
- Code and layout must be idiomatic Go. No version tags until Danny says so; the first will be 0.1.0.

### Modules

- **`todo`**: domain types, the `todo.Service` interface, event types and sentinel errors (`ErrNotFound`, `ErrInvalid`, …). Imports nothing from the other packages.
- **`todotest`** (under `todo`): the shared `todo.Service` contract suite.
- **`local`**: implements `todo.Service` with validation, view computation, the event broker, the midnight day-changed timer and the cross-process `data_version` poller. Sits on a hand-written `Store` interface.
- **`sqlite`**: the MVP `Store` adapter. Migrations, sqlc queries (generated code in a sub-package), opening, backup.
- **`cli`**: cobra commands built by factories (`NewRootCmd`). The composition root: config → store → service → TUI.
- **`tui`**: root model, canvas, split tree, focus, chrome, overlays, keymap engine. Sub-packages per view type: `checklist`, `table`, `number`.
- **Dependency rule**: `tui` depends only on `todo`, never on `local` or `sqlite`. Business logic never imports cobra or viper.
- **Later seams**: Postgres = a second `Store` adapter; server mode = an `httpclient` package implementing `todo.Service`, with the server wrapping `local`.

### `todo.Service`

- One interface, safe for concurrent use, `ctx` first on every method, errors wrap sentinels. About 21 methods:
  - Collections: create, rename, delete, list (list includes each collection's task count).
  - Columns: add, update (rename, option edits, has-time flag), delete.
  - Tasks: create, update (patch), delete.
  - Views, as whole objects: save, get, list, duplicate, delete, plus `QueryView(viewID, opts)`.
  - Canvases, as whole objects: save, get, list, delete.
  - `Subscribe(ctx)`, returning a channel of events.
- **`QueryView` takes query options**: `WeekStart` now; the client's timezone joins it with server mode. It returns a `ViewResult` containing aligned columns, filtered and sorted tasks, or the Number aggregate. The TUI only renders ([ADR 0001](../../docs/adr/0001-service-computes-view-results.md)).
- **`local.New`** takes the store plus options, including `WithClock(func() time.Time)`. `db` is the only setting the service owns.
- **Domain shapes** (from [Go package layout and service interface](issues/03-package-layout-service-interface.md)):
  - Typed int64 IDs per entity, assigned by the store.
  - `Task{ID, CollectionID, Title, Done, Values map[ColumnID]Value}`. `Value` is a sealed interface with one type per column type; a missing key means empty.
  - `TaskPatch{Title *string, Done *bool, Set map[ColumnID]Value, Clear []ColumnID}`. nil means unchanged; one call emits one event.
  - `Canvas{ID, Name, Root Node}`. `Node` is either `Split{Dir, Ratio, A, B}` or `WidgetNode{ViewID (optional), TitleOverride}`. A nil ViewID is an empty widget.
  - A View holds its name, view type, sources (at least one), filter, sorts, Number settings (aggregate, column, title, prefix/suffix) and an ordered list of column entries. Each entry is a column ID plus `hidden`, with `Width` reserved for later.
- **Rules the service enforces:**
  - Collection names, view names, and column names within a collection are unique, ignoring case and trimmed spaces.
  - "Title" and "Done" are reserved column names.
  - Option labels are unique within a column and non-empty.
  - Column type changes are rejected.
  - A View keeps at least one source.
  - Duplicates are named `<name> copy`, then `<name> copy N`.
- **Cascades, each one transaction with events:**
  - **Deleting a column** removes its values from tasks, plus the filter conditions, sorts and column entries that reference it. For an aligned column, references go only when its last member is gone.
  - **Deleting an option** removes it from task values.
  - **`DeleteCollection`** deletes the collection's tasks and columns, removes it from multi-source views, deletes views whose only source it was, and empties widgets showing them on every canvas.
  - **`DeleteView`** empties widgets showing it on every canvas.
  - **Deleting a canvas** keeps its views. At least one canvas always exists; the TUI recreates `Main` when the last is deleted.
- **Turning has-time off** cuts times from existing dates. Turning it on leaves existing dates date-only.

### Events and live sync

- Events are invalidations, never data: `Event{Kind, CollectionID, TaskIDs, ViewID, CanvasID}` ([ADR 0002](../../docs/adr/0002-invalidation-events.md)).
- Every subscriber gets every event. A widget re-runs `QueryView` when an event touches its view or one of its source collections.
- Each subscriber has a buffered channel. On overflow, its pending events collapse into one `Resync`. The channel closes when its ctx is cancelled. The TUI bridges events with a blocking Cmd that turns them into messages.
- Kinds include a **day-changed** event emitted at local midnight. Widgets whose view uses a relative date re-query.
- **Cross-process sync**: `local` polls SQLite's `PRAGMA data_version` about once a second and emits `Resync` when another process has written.

### Storage

- View logic runs in Go, not SQL ([ADR 0003](../../docs/adr/0003-view-logic-in-go-not-sql.md)). The Store does plain CRUD plus "load all tasks for these collections" with one fixed query. No runtime SQL builder.
- **Tables** (from [Storage model for custom columns](issues/04-custom-column-storage.md)):
  - `collections`
  - `columns(id, collection_id, name, type, position, config JSON)`. `config` holds has-time and the options list `[{id, label}]`.
  - `tasks(id, collection_id, title, done, data JSON, created_at, updated_at)`
  - views and canvases, whose shapes the implementer chooses; nested structures may be stored as JSON.
- **Custom values** are one JSON object per task in `tasks.data`, keyed by column ID as a string. An empty value means the key is absent.

| Type | Encoding |
|---|---|
| Text | JSON string |
| Number | JSON number (float64) |
| Checkbox | `true`; unchecked removes the key |
| Date | ISO string, `"2026-12-15"` or `"2026-12-15T14:30"`; floating wall-clock time, no zone |
| Select | the option ID |
| Multi-select | JSON array of option IDs |

- **sqlc**: one config with one `sql` entry per engine. Queries are written to avoid known sqlc SQLite pitfalls: no `json_each` aliases, no params in ORDER BY or on the left of IN, and CAST on numeric params ([Task: verify sqlc generate on SQLite JSON queries](issues/10-verify-sqlc-sqlite-json.md)).
- **Migrations** (from [Schema migrations](issues/11-schema-migrations.md)):
  - Goose v3 `Provider` with `DialectSQLite3` over an embedded FS of Up-only goose SQL files. The same files are sqlc's schema. The version is tracked in `goose_db_version`.
  - On every open, `sqlite.Open`:
    1. creates missing directories and the file;
    2. compares the database version with the highest embedded migration, and refuses to open a database that's ahead ("database is schema vN; this todomux knows up to vM. Upgrade todomux.");
    3. if migrations are pending and the database has data (version > 0), writes a backup with `VACUUM INTO '<db>.bak-v<old>'`, keeping only the latest;
    4. applies pending migrations.
  - If two processes start at once on an old database, the slower one may fail and works when run again. This is accepted.
  - A single editable `00001_init.sql` until 0.1.0; append-only after. SQL migrations only; goose Go migrations are available if ever needed.

### View computation

- One pure function in `local`: (view, collections, tasks, now, weekStart) → `ViewResult`.
- **Alignment**: columns from different sources line up when their names match (ignoring case) and their types match. Title and Done always line up. The same name with a different type gives distinct columns. A task whose collection lacks a column shows blank and matches no condition on it, not even *is empty*.
- **Filters**: a flat list of conditions with one AND/OR. The stored format must allow nested groups later without migrating saved views. Operators per type are listed in [Filter and sort operators per column type](issues/05-filter-sort-operators.md).
  - Text and label matching uses Unicode case folding and doesn't trim.
  - Negative operators match empty values.
  - Select and Multi-select operands are option labels.
  - Dates compare by day.
  - Relative dates are stored as relative (e.g. `{"relative":"today","offset":0}`) and resolved at query time from local time and `weekStart`.
- **Sorts**: multiple keys, ascending or descending; empty values and missing columns go last in both directions; final tie-break is creation order (ID). Per type:
  - Text: ignoring case.
  - Number: numeric.
  - Checkbox: unchecked first.
  - Date: as text.
  - Select: by option position, falling back to label across collections.
  - Multi-select: not sortable.
- **Number aggregates**: count, or sum/avg/min/max over one Number column. Empty results give `0` for count and sum, and "no value" for avg, min and max.

### TUI: canvas, chrome and widgets

From [Prototype: canvas and widgets](issues/09-prototype-canvas-widgets.md); the prototype is kept on the local `prototype/canvas-widgets` (deleted 2026-12-16, last commit 3861372) branch.

- **Split tree**: our own tree of splits (direction, ratio) and widget leaves. It computes rectangles used for both rendering (Lip Gloss layers) and mouse hit-testing.
- **Chrome is tmux style:**
  - 1-cell shared divider lines between widgets.
  - A one-row title bar per widget: view name on the left; view type and task count on the right, dropped first when narrow. The focused widget's title bar is coloured; zoom shows in it.
  - A bottom status bar with canvas tabs (clickable), contextual hints, confirms and toasts.
- **A per-style chrome renderer** owns chrome drawing and divider hit-testing, so a boxed style can be added later without touching layout.
- **Focus**: colour only by default; `dim_unfocused` also dims unfocused content.
- **Resizing**: `ctrl+w shift+arrows` changes the nearest ancestor split of that axis by 5%. Mouse drag moves dividers. Ratios are clamped.
- **Directional focus** picks the nearest widget in that direction that overlaps on the other axis.
- **Empty widget**:
  - With no collections, it lists "+ New collection…".
  - Otherwise it lists existing views, then "+ New view…" (which picks sources, and also offers "+ New collection…"). `enter` assigns; `esc` leaves it empty.
  - "+ New collection…" asks only for a name, then creates the collection and a same-named Checklist view, and assigns the view to the widget.
- **First launch**: if no canvas exists, create `Main` holding one empty widget. The last-used canvas is stored in the state file.
- **Checklist**: cursor rows; done rows faint and struck through; `· Collection` suffix in multi-collection views; a faint `›` cursor marker when unfocused; click `[ ]` to toggle.
- **Table** (from [Table column overflow](issues/12-table-column-overflow.md)):
  - A cell cursor and a header row.
  - Horizontal scrolling one column at a time, following the cursor, with `‹N`/`+N›` header markers.
  - Done then Title pinned on the left. Title can't be hidden or moved. Done can be hidden (then `space` does nothing) but always stays first when shown.
  - Automatic widths measured over the whole result. Checkbox 3; Date 10 or 16 with time; Number up to 12, right-aligned; Select up to 16; Text and Multi-select up to 30, truncated with `…`; Title takes the rest, at least 20. Not user-resizable in the MVP.
  - Order and visibility come from the View's column entries. An aligned column takes the position of its first listed member. Unlisted columns go at the end, visible.
  - A virtual, read-only Collection column follows Title in multi-source views; it can be hidden and moved.
  - The `m` menu offers add, rename, delete, sort, move left/right and hide (move and hide greyed out where not allowed). Multi-source add asks for a source or "All sources". Rename and delete of an aligned column apply to all members, all-or-nothing, with a confirm naming the collections.
  - View settings has a Columns section, which is the only place to unhide.
- **Number**: big 3-row block digits when the widget has room, otherwise plain; `number_style: big | plain`. Optional title and prefix/suffix.
- **Overlays**: `?` help; `v` View settings (name, sources, filter, sorts, Number settings, Columns, Duplicate view, Delete view…); `ctrl+w m` manager (Views and Collections, with `r` rename, `d` delete and `enter` assign); `ctrl+w s` canvas picker (`d` delete); `ctrl+w ,` Settings.
- **Confirms state their consequences with counts**:
  - Widget close: `Close widget "<name>"? (the view is kept) y/n`
  - Task delete: y/n
  - View delete: `Delete view "Today"? 2 widgets on 2 canvases will be emptied. y/n`
  - Canvas delete: `Delete canvas "Main"? Views are kept. y/n`
  - Collection delete: task count, views deleted, views it's removed from, widgets emptied. A collection with tasks needs its name typed to confirm.
  - The TUI works out these consequences from list calls, with no extra service methods.

### Keymap

From [Keymap design](issues/06-keymap-design.md), amended by the prototype.

- **Model**:
  - Every operation is a named **action**. **Bindings** are data mapping a key or key sequence to an action in a context. A **keymap** is a named set of bindings; the MVP ships `standard`.
  - Lookup walks a context stack, most specific first: text-editing → view type → widget → canvas → global.
  - The engine supports key sequences with a pending buffer (shown in the status line) and count prefixes. The prefix waits indefinitely; other sequences time out after 1s.
  - Mouse clicks and help resolve to the same actions.
- **Default rules**: every binding works without the Kitty keyboard protocol and inside tmux (no shift+enter, no ctrl+i vs tab, no ctrl+m vs enter) and uses no function keys.
- **Standard keymap**:
  - Canvas (`ctrl+w` then): `|` split right, `-` split below, arrows focus, shift+arrows resize, `x` close, `z` zoom, `c` new canvas, `n`/`p` next/previous canvas, `s` canvas picker, `r` rename canvas, `m` manager, `,` Settings.
  - Global: `tab`/`shift+tab` cycle focus, `?` help, `q`/`ctrl+c` quit, `esc` cancel.
  - Rows: arrows, `j`/`k`, `home`/`end`, `pgup`/`pgdn`.
  - Checklist: `space` toggle Done, `enter`/`e` edit Title, `a` add below, `d`/`delete` delete.
  - Table: arrows move the cell cursor, `enter`/`e` edit, `space` toggle Checkbox, `a` add, `d`/`delete` delete, `m` column menu.
  - Every view type: `v` View settings.
  - While editing: `enter` save, `tab` save and move right (Table), `esc` cancel, `ctrl+w` delete word.
- **Remapping**: the config's `keymap` setting selects the preset, and `keys` maps action → list of keys. Unknown action names fail validation.

### Configuration

From [Config surface](issues/07-config-surface.md), amended by the prototype.

- **Files**:
  - Config: JSON at `$XDG_CONFIG_HOME/todomux/config.json` (default `~/.config/...`, also on macOS).
  - Database: `$XDG_DATA_HOME/todomux/todomux.db`.
  - State: `$XDG_STATE_HOME/todomux/state.json`.
  - Windows falls back to `os.UserConfigDir()`; it compiles but isn't tested.
- **Precedence**: flags > env > file > defaults.
  - Env prefix `TODOMUX_`, snake_case keys. Env vars cover single values only, not `keys`.
  - Every key has a registered default, so env-only values aren't lost.
  - Persistent flags: `--config`, `--db`.
- **Settings**:

| Key | Values | Default | Owner | Settings menu |
|---|---|---|---|---|
| `db` | path | XDG data path | service | no |
| `week_start` | `monday` \| `sunday` | `monday` | client (sent with each `QueryView`) | yes |
| `keymap` | preset name | `standard` | client | hidden until a second preset exists |
| `keys` | action → keys | empty | client | no |
| `mouse` | bool | `true` | client | yes |
| `date_format` | `iso` \| `us` \| `eu` | `iso` | client | yes |
| `time_format` | `24h` \| `12h` | `24h` | client | yes |
| `dim_unfocused` | bool | `false` | client | yes |
| `number_style` | `big` \| `plain` | `big` | client | yes |

- **Strict validation** at startup (`UnmarshalExact`): an unknown key or bad value is an error naming the file, key and allowed values. A missing file is fine. The file is read only at startup, with no watching.
- **Settings menu**: `enter`/`space` cycles values.
  - Each change is written immediately and applied only if the write succeeds; on failure the old value stays and the error shows.
  - An env- or flag-set value is read-only and labelled with its source.
  - Write-back is our own code, never viper's `WriteConfig`: re-read the file's JSON, set one key, write atomically (temp file + rename), creating the file with only that key if missing.

### CLI

From [CLI command surface](issues/08-cli-commands.md), amended by [First-run experience](issues/13-first-run-experience.md).

- `todomux [--canvas <name>]` launches the TUI; an unknown name is an error listing the canvases.
- `todomux add <title> [-c/--collection <name>]` creates a task through the Service and prints nothing on success.
  - `-c` is optional only with exactly one collection.
  - With zero collections: `no collections yet: run todomux to create one`.
  - No custom values from the CLI.
- `todomux config path` prints the config, database and state paths.
- `todomux config show` prints each effective value and its source (default / file / env / flag).
- Cobra's built-in `completion` command and `--version` flag (ldflags; `dev` until 0.1.0).
- Commands are built by factories and print via the command's writers. `SilenceUsage` and `SilenceErrors` are set; `main` prints the error once to stderr and exits 1.
- The root command receives the TUI runner as a dependency.
- **Reserved names** (never used in the MVP): `serve`, `--server`/`server`, `show`.

## Testing Decisions

From [Testing strategy](issues/14-testing-strategy.md).

### What makes a good test

- Test external behaviour through the highest seam that can observe it. Assert on what a caller sees: return values, errors (via sentinels), events, rendered output, files written. Never assert on private fields, call counts or internal structure.
- Use real collaborators: real SQLite files in `t.TempDir()` (never `:memory:`), the real `local` service under the TUI and CLI, no fake Store and no fake Service.
- Fix time instead of reading it: `WithClock` for service tests, and `testing/synctest` for the midnight timer and the `data_version` poller.
- Stdlib only: `reflect.DeepEqual` plus small helpers in the repo, table-driven cases, and a small golden-file helper with an `-update` flag.

### Seams, highest first

1. **`todo.Service` contract suite** (`todotest.Run(t, func(t *testing.T) todo.Service)`, in the style of `fstest.TestFS`). This is the main seam. It covers every Service method, the name and uniqueness rules, every cascade, sentinel errors, `QueryView` results, and events including `Resync` on overflow. `local` runs it now over temp SQLite; `httpclient` runs it later.
2. **TUI root model**: `Update` tests that send key, mouse and window-size messages and check the model's state and returned commands. Plus plain-text golden `View()` snapshots with colour off at 80×24 and 120×40, covering chrome, each view type, empty states, overlays, confirms and help. Runs over real `local`.
3. **CLI root command**: in-process via `NewRootCmd`, with args, env, stdout and stderr injected, `--db`/`--config` in a temp dir and a fake TUI runner. Covers `add`, `config path`, `config show` (precedence), strict validation, `--canvas` handling and exit behaviour.
4. **Pure view-compute function**: table-driven tests with no database, covering alignment, every filter operator per type, relative dates and `week_start`, sorts (empty-last, multi-key, option order) and aggregates.
5. **Keymap resolver**: table-driven context stack + key sequence (with counts) → action. Static checks on the default keymap: every binding names a real action, no conflicts within a context, no function keys. Remap cases: an override wins, and an unknown action name fails.
6. **`sqlite` Store**, against temp files, only for what the Service can't see: migrations apply, the pre-migration backup is taken (and skipped for new databases), a newer database is refused, and `data_version` changes are detected.

### Prior art

None in the repo yet: this is a greenfield codebase. Follow the stdlib patterns `fstest.TestFS` (contract suite) and `testing/synctest` (timers), and the in-memory Cobra testing pattern (fresh `NewRootCmd` per case, `SetArgs`/`SetOut`/`SetErr`).

### CI

A GitHub Actions workflow on push and PR runs `go test -race ./...`, `go vet` and `sqlc diff` (fails when generated code is stale). No coverage target and no staticcheck for now.

## Out of Scope

Each item names where it plugs in later.

- **Server mode** (background daemon, remote connection, REST API): an `httpclient` `todo.Service` adapter; the server wraps `local`. Names reserved: `serve`, `--server`/`server`.
- **Postgres backend**: a second `Store` adapter with its own goose migration set (`DialectPostgres`).
- **Vim keybindings**: a second keymap preset using contexts as modes, sequences and counts, plus a configurable sequence timeout.
- **Floating widgets**: a layer above the split tree.
- **Theming and bundled terminal themes**: MVP colouring stays basic.
- **Relation and Digest column types**: new `Value` types in the sealed interface.
- **Version tags and releases.**
- **Undo**: confirms protect destructive actions instead; undo plugs in via named actions and service events.
- **Command palette**: a fuzzy search over named actions.
- **CLI scripting**: `show <view>`, `--json`, task edit or delete from the shell, and import/export. `show` would plug in via `QueryView`.
- **Boxed widget style** (`widget_style: tmux | boxed`): behind the per-style chrome renderer.
- **Terminal-sized text for Number widgets** (`number_style: scaled | auto`, Kitty text-sizing protocol OSC 66): Rex/Ghostty don't render it yet. `auto` would probe at startup.
- **User-resizable table column widths**: the reserved `Width` field on View column entries.
- **Manual task reordering, column type changes, comparing dates by time, nested filter groups, and sorting by Multi-select.**
- **A `config set` command and an in-TUI binding editor.**
- **Watching the config file for external edits.**

## Further Notes

- Domain language lives in `GLOSSARY.md` (Collection, Task, Column, Aligned column, View, View type, Filter, Relative date, Widget, Empty widget, Canvas, Action, Binding, Keymap). Use those terms and avoid the listed synonyms.
- ADRs to respect: 0001 the service computes view results; 0002 events are invalidations with `Resync`; 0003 view logic runs in Go, not SQL.
- Scale assumption: single user, a few thousand tasks. Loading whole collections per query is intended. Don't optimise into the Store without measuring.
- Facts checked during planning (2026-12-15): Bubble Tea v2.3.0 / Lip Gloss v2.1.1 / Bubbles v2.2.2 need Go ≥ 1.26; Bubbles `table` is read-only; goose v3.30.2 works with `modernc.org/sqlite` and adds only `mfridman/interpolate` and `go.uber.org/multierr`; Rex (libghostty) drops OSC 66.
- The canvas prototype lives on the local `prototype/canvas-widgets` (deleted 2026-12-16, last commit 3861372) branch. Look at it for feel, but rewrite rather than promote it.
