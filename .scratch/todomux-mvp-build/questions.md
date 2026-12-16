# Open questions and judgment calls

Recorded during the autonomous MVP build. Each entry gives the ticket, the question, what was chosen, and why. Danny reviews at the end; anything here can be overruled.

## 01 Walking skeleton

- **Duplicate-name sentinel?** → Added `todo.ErrConflict` beside `ErrNotFound`/`ErrInvalid`. → Maps cleanly to HTTP 409 for server mode.
- **Blank task titles?** → The service trims titles and rejects blank ones with `ErrInvalid`. → Protects the CLI. The TUI discards blank drafts without calling `CreateTask`.
- **`CreateTask` signature?** → `CreateTask(ctx, todo.Task) (todo.Task, error)`. → Custom values can be added later without changing the signature.
- **Default collection order?** → Creation order (by ID). → Matches task order; the spec is silent.
- **Env injection and precedence?** → Viper's `AutomaticEnv` is not used. Config reads `TODOMUX_*` through an injected lookup, keeping flag > env > file > default. → Tests stay hermetic, and `config show` can report each value's source.
- **SQLite connection settings?** → WAL, `busy_timeout=5000`, foreign keys on, one open connection. → A CLI `add` can run beside an open TUI, and `data_version` polling sees one stable connection.
- **`add` arguments?** → Exactly one title argument, so a title with spaces must be quoted. → Follows the spec's `add <title>`.

## 02 Database safety on open

- **New database or existing one?** → No `goose_db_version` table means version 0, so no backup is taken. → goose's own version lookup errors when the table is missing.
- **A backup with that name already exists?** → Delete it, then write the new one. → It can only come from an earlier failed upgrade of the same, still-intact database.
- **Refusal message?** → Printed exactly as the spec words it, without a "migrating database" prefix.

## 03 Keymap engine

- **Keys the editing context doesn't bind?** → They go to the text field, and lookup stops there. Overrides can't put printable keys into the editing context. → Otherwise typing `q` or `Q` in a title could quit the app.
- **Sequences where one is a prefix of another (`g` and `gg`)?** → Rejected within a context. → Avoids resolving actions on a timeout. The vim preset will need to revisit this.
- **Canvas-prefix sequences wait indefinitely; others time out after 1s** → also true when the user rebinds the prefix.
- **Table `h`/`l` aliases?** → Not bound. → The spec lists only `j`/`k`.
- **Overlay keys the spec didn't give:**
  - View settings: `space` toggle, `a` add, `d` delete, `shift+up`/`shift+down` reorder.
  - Option picker: `space` toggle.
  - Settings: `enter`/`space` cycle a value.
  - Confirm: `y`/`n`.
  - Manager: `r`, `d`. Canvas picker: `d`.

## 04 First run

- **Empty widget marker?** → `WidgetNode.ViewID == 0` means empty. → Store-assigned IDs are never 0.
- **How views and canvases are stored?** → Views: `id`, `name` (UNIQUE NOCASE), `type`, plus a `definition` JSON column. Canvases: the layout tree as JSON. → Filters, sorts and column entries can be added later without a migration.
- **First collection plus view?** → Two Service calls (CreateCollection, then SaveView), not atomic. If the view name is taken, the view becomes `<name> 2`, `<name> 3` and so on.
  - **Changed 2026-12-16 (polish round 1):** first launch now creates an `Inbox` collection, an `Inbox` Checklist view and a canvas holding it, without asking. Nothing to answer.
- **Text input?** → A small in-repo `textfield` package instead of bubbles `textinput`. → A deterministic field with no blinking cursor keeps golden snapshots stable, and it avoids another dependency.
- **`? help` hint while typing?** → Hidden while a text field is open, because `?` is typed text there.

## 05 Checklist editing

- **"a adds below the cursor" when tasks have no manual order?** → The draft row appears below the cursor while typing. After saving, the task moves to its creation-order spot (the end) and the cursor follows it. → Typing happens where the spec says, without faking a manual order.
- **Which collection gets a new task in a multi-source view?** → The collection of the task above; otherwise the first source. Ticket 13 may refine this.
- **Keys during a y/n confirm?** → Only yes, no, cancel and quit act; other keys are ignored. → Safer than the prototype, where any key cancelled.
- **Saving an existing task with a blank title?** → The field stays open, and `esc` cancels.

## 06 Splits, focus, live sync

- **Zoom?** → Not saved. Tab, directional focus, split and close all end a zoom (as tmux does). Resize does nothing while zoomed.
- **Name of a view made with "+ New view…"?** → The source names joined with " & ", plus " Table" or " Number" for those types (e.g. "Home & Work Table"). A taken name gets ` 2`, ` 3` and so on. Renamed in View settings (ticket 09).
- **New-view flow?** → Pick a type, then multi-select source collections. "+ New collection…" stays in the main empty-widget menu rather than also appearing inside the source picker.
  - **Changed 2026-12-16 (polish round 1):** reversed. The empty widget offers existing views and "+ New view…" only; "+ New collection…" moves into the source picker. Nothing to answer.
- **Does the TUI react to canvas events?** → No, not even from other processes. → Reloading on our own saves would fight the user. Cross-process canvas sync could be added later if wanted.
- **Mouse wheel?** → Scrolls the widget under the pointer without focusing it.
- **Event buffer size?** → 64 per subscriber. On overflow, the buffer is drained and replaced by one `Resync`.

## 10 Table view with basic columns

- **`space` on a non-checkbox cell?** → Toggles Done. → Ticket 12's "while Done is hidden, space does nothing" implies it works on any cell otherwise.
  - **Changed 2026-12-16:** Danny: `space` always toggles Done (wherever Done sits, even hidden), except on a custom Checkbox cell. Done.
- **`tab` while editing?** → Saves and moves to the next cell that takes typing, skipping checkboxes.
- **Adding a task in a Table?** → A draft row collects values across cells, and the task is created with all of them in one call when editing ends.
- **`m` column menu: overlay or inline?** → Inline inside the widget, since everything in it is about this table. Rename and delete are skipped (and drawn faint) on Done and Title.
  - **Changed 2026-12-16 (polish round 1):** the `m` menu stays as the quick path from a table; the new collection settings page (`C`) is the full editor for a collection's columns.
- **Interim widths:** a simple fit with Title taking the rest; ticket 12 replaces it.
- **Layering:** `sqlite` imports `local` for the `Store`/`InTx` interface type. → Simplest way to type `InTx`. It inverts the usual direction (adapter depends on the core's port), which is common in Go "ports" layouts, but it could move to `todo` if you prefer.

## 08 Cross-process sync

- **When does the poller run?** → Only while the service has at least one subscriber; `Close()` stops it. → One-shot commands like `todomux add` never start a goroutine.
- **Failed polls?** → Ignored and retried on the next tick.

## 09 View settings overlay

- **When are View settings changes saved?** → Immediately on each change, so every widget follows live. No Save button.
- **"Duplicate view" in the UI?** → The widget you opened it from switches to the copy, and the form edits the copy. Other widgets keep the original.
- **Mouse while an overlay is open?** → Ignored.
- **Delete confirm for a view no widget shows?** → Plain `Delete view "X"? y/n`.

## 07 Multiple canvases

- **What does the state file store?** → The last canvas's name (`{"last_canvas": "<name>"}`), not its ID. → Readable, and an ID could point at the wrong canvas after `--db` changes. A rename rewrites it.
- **A broken or stale state file?** → Ignored; the first canvas opens.
- **`ctrl+w c`?** → Asks for a name first. The new canvas holds one empty widget.
- **Switching canvases?** → The canvas reloads from the service, focus goes to the first widget, and cursor positions are not kept.
- **Deleting the open canvas?** → Opens the canvas that takes its place in the list, or the one before it if it was last.

## 11 Date, Select and Multi-select columns

- **Option IDs?** → Assigned by the service, unique within the column (highest + 1). Matching across collections is by label.
- **A time typed into a date-only column?** → Rejected (ErrInvalid), not silently cut.
- **Multi-select order?** → Stored without duplicates, in the column's option order.
- **Date entry?** → ISO or the configured order, with 24h or 12h times (`2pm` works). Words like "today" aren't supported yet.
- **Turning "Time of day" off when tasks have times?** → Asks first, then cuts the times.
- **Option editor keys?** → Reuses the View settings form keys (`enter` rename, `a` add, `d` delete, `shift+up/down` reorder).

## 14 Number view

- **Number format?** → At most 2 decimals, trailing zeros trimmed, no thousands separators.
- **Prefix and suffix spacing?** → Kept exactly as typed (`" h"` gives "14 h", `"$"` gives "$120").
- **Aggregate column?** → Stored as one member column's ID, so it survives renames. A stale ID isn't an error; the number just has no values.
- **Switching to sum/avg/min/max?** → Picks the first Number column automatically.

## 19 Help, hints and key remapping

- **Help over View settings or the canvas picker?** → Works; help sits above the open overlay and closing it returns there.
- **`keys` from an environment variable?** → Ignored (`TODOMUX_KEYS`); env vars cover single values only, per the spec.
- **Action-name case in `keys`?** → `"Task.Add"` is accepted as `task.add`, because viper lowercases nested keys. Strict case checking would need re-reading the raw JSON.
- **Pending `ctrl+w` hint order?** → Split, close, zoom, manager, picker, new canvas and settings first; the rest truncate.

## 17 Sorts

- **Sorting from the Table `m` menu?** → The column becomes the first sort key; earlier keys stay after it as tie-breakers.
- **A sort on a column the view no longer has?** → Kept and ignored; View settings shows it faintly as "missing column".
- **Select order across collections?** → The option's position in each task's own column, then label ignoring case.
- **Checkbox sort?** → Unchecked first; only a collection without the column counts as empty (last).

## 12 Table overflow and column layout

- **Date width with a 12-hour clock?** → 19 cells (the spec says 10/16 for the default 24h format), so 12h times aren't cut.
- **Hiding Done?** → A reserved column entry (ID -1), not a separate field.
- **Column entries for columns that no longer exist?** → Kept, so removing and re-adding a source keeps column positions.
- **Unhiding a column?** → Only from View settings → Columns (the `m` menu hides).
- **`m` menu order?** → Add, Rename, type items, Delete, Sort asc/desc, Move left/right, Hide.

## 15 Filters

- **A condition whose column left the view?** → Kept; matches nothing; shown as "(column not in this view)".
- **A column missing from a task's collection?** → Matches nothing, not even "is empty".
- **Negative operators on empty values?** → Match (e.g. "is not X" includes empty).
- **Nested groups?** → Supported in storage and compute; the UI builds flat AND/OR filters only.
- **Filtered empty state?** → "No tasks match this view's filter", without the add hint.
- **Option deleted?** → Removed from conditions; a condition left with no labels is dropped. Renames follow.

## 13 Multi-collection views and aligned columns

- **Which collection gets a new task in a multi-source view?** → The collection of the task above, else the first source. The Collection column is read-only (no moving tasks between collections in the MVP).
- **Adding a column in a multi-source view?** → Asks "All sources" or one source.
- **Rename/delete of an aligned column?** → Applies to every member, all or nothing, after a confirm naming the collections.
- **Option edits on aligned columns?** → Spread by label; other members are reordered to match the edited one.
- **Same name, different type?** → Two separate columns with the same header, no marker.
- **Checklist in a multi-source view?** → A faint " · Collection" after each title, dropped when narrow.

## 16 Relative dates and midnight refresh

- **"Past 7 days" / "next 7 days"?** → Include today: today plus the 6 days before (or after).
- **Relative ranges on before/after?** → Not allowed; ranges ("this week") only with "is within". Single relative days ("today", "3 days ago") work with every date operator.
- **Where "now" comes from?** → The service's local wall clock (server mode could add a client time zone later).
- **Midnight refresh?** → The service emits a `day.changed` event at local midnight (also caught after sleep); only views with relative-date filters re-query.
- **Entering relative dates?** → Typed as words ("today", "3 days ago", "this week") with examples shown, not picked from a list.
- **Date cells showing "today"?** → Not done; the spec doesn't ask for it.

## 18 Manager overlay and collection lifecycle

- **Creating things in the manager?** → Only "+ New collection…". New views stay in the empty widget's flow (type + sources).
  - **Changed 2026-12-16 (polish round 1):** `enter` on a collection now opens its collection settings page (name and columns). Creating stays as is.
- **`enter` on a view?** → Assigns it to the widget the manager was opened from and closes the manager.
- **Deleting a collection with tasks?** → Type its name to confirm (case and surrounding spaces ignored); an empty collection gets a plain y/n.
- **Number view whose column is deleted?** → Its column is cleared; it shows no value until you pick another.
- **References to a deleted column from a collection the view doesn't use?** → Dropped.

## 20 Settings menu and config show

- **Labels in the Settings menu?** → Config key names (`week_start`), values `true`/`false`, matching the file and `config show`.
- **Display setting change?** → Rebuilds every widget on the open canvas (cursor and scroll positions reset).
- **Writing the file?** → Only the changed key; other keys keep values and order, but the file is re-indented (hand formatting is lost).
- **Other running todomux processes?** → Don't pick up Settings changes until restarted (no file watching, per spec).
- **`dim_unfocused`?** → Unfocused bodies drawn faint; their own styling (strikethrough on done) is lost while dimmed.
- **New settings added:** `mouse` (default true), `dim_unfocused` (default false).

## Polish round 1 (2026-12-16)

Decided with Danny in conversation (the five calls below approved by Danny on 2026-12-16): rounded-border chrome, Inbox-first launch, "Show as" in view settings, continuous add, and a collection settings page. Tickets in `.scratch/todomux-polish/issues/`. Judgment calls made while writing them:

- **Header title?** → The view's name (as before), then ` · <view type> ▾`. An auto-made view is named after its collection, so a fresh Inbox reads `Inbox · checklist ▾`.
- **`C` on a view with several sources?** → Asks which collection first.
- **Reordering columns on the collection settings page?** → Not offered. Column order belongs to each view, not the collection, so the page lists columns in creation order and reordering stays in view settings. (The prototype showed `J`/`K`; it was dropped for this reason.)
- **Changing a column's type?** → A new service operation that keeps the column's ID and place in views, clears its values in every task, and drops filters and sorts that refer to it. The UI warns first. Converting values (for example text "3" to number 3) is not attempted.
- **Colours?** → One fixed palette (from the prototype), not the terminal theme. A theme option can come with customisation.

### Polish 01 Rounded-border chrome

- **Footer canvas name?** → Every canvas stays a clickable tab (` ◆ Main  Work`, open one marked ◆). With one canvas it reads `◆ Main`. → Tab clicks came from ticket 07.
- **Confirms?** → Now a small `Confirm` modal instead of footer text; the footer shows `y yes · n no`.
- **What the top edge shows?** → Name, ` · type ▾`, and on the right a detail (task count, or what a Number view counts, such as `Sum of Est`). Narrow widgets drop detail, then zoom flag, then type tag, then cut the name.
- **Grabbing dividers with two borders?** → A left-right divider can be grabbed on either border. A top-bottom divider only by the upper widget's bottom edge, since the lower widget's top edge holds its title (a click there focuses it).
- **16-colour terminals?** → The selection colour turns black there, so the highlight uses reverse video instead. This made `github.com/charmbracelet/colorprofile` (Charm, already indirect) a direct dependency.
- **Two dimming levels?** → `dim_unfocused` uses the muted colour; the canvas behind a modal uses the fainter one.
- **Table popups?** → The table's column menu and option picker stay small popups inside the table, now with rounded borders.
- **Done tasks?** → The `[x]` of a done task is green.

### Polish 02 Inbox-first launch, Show as, continuous add

- **Switching back to Number?** → Keeps earlier Number settings (a Sum stays a Sum); a view that never had any starts on the count. → Cycling through types shouldn't lose settings.
- **How "Show as" works?** → A row showing all three types with the current one marked; `space`/`enter` cycles to the next. Clicking the `▾` tag opens View settings on that row.
- **After naming a new collection in the sources list?** → The view is created right away over it plus any ticked collections.
- **`tab` while adding?** → Also continues (in a Table it moves cells first). `enter` on an empty draft stops adding.
- **Empty Table?** → Keeps its one-line message under the header; only the Checklist gets "Nothing here yet".
- **Collections exist but no canvas?** → Main opens with an empty widget (no Inbox is made). Deleting the last canvas with no collections left re-creates the Inbox.

### Polish 03 Collection settings page

- **Listing a collection's columns?** → Added `Service.ListColumns`, since a collection may have no views to query.
- **Retyping an aligned column in a multi-source view?** → Filters, sorts and the Number column repoint to a surviving column of the same name in another source, as deletes do; dropped if none.
- **Cursor on Title and Done?** → Skipped; they are drawn as `built-in`.
- **Date → Date?** → Toggles time of day instead (turning it off asks first).
- **Select options?** → Not in the ticket, but added: `o` edits them on the page; adding or retyping to Select opens the list at once. Options change per collection here (the Table menu spreads them across same-named columns).
- **`C` in footer hints?** → Shown on Number views; on Checklist and Table only in `?` help (their hints don't list `v` either).
- **`esc` on a page opened from the manager?** → Closes it; doesn't return to the manager.
- **Warnings:** `Delete column "X"? Its values go from every task in <collection>.` and `Change "X" from A to B? Its values go from every task, and filters and sorts on it are removed.`

## Danny's answers (2026-12-16)

- **Multi-collection views** (ticket 13): dropped. One collection per view, like Notion; grouping is done with a column (Select, later Status). → Polish ticket 04.
- **Settings change resets cursors / no cross-process Settings sync** (20): fine for now.
- **Natural-language dates in cells** (11, 16): open; Danny asked how hard it is. Discussed in conversation.
- **Cross-process canvas sync** (06): wanted. Two terminals on the same canvas should stay in step. → Polish ticket 05.
- **Config re-indent** (20): fine.
- **"Past 7 days" includes today** (16): fine, expected.
- **Negative operators match empty** (15): fine.
- **`add` takes one quoted title** (01): fine.
- **`sqlite` imports `local`** (10): Danny: whatever is most idiomatic. → Kept. In Go the interface belongs to its consumer (`local` defines `Store`); `sqlite` imports it only because `InTx`'s signature names it. Moving it to its own package would add a package for one interface.
- **No `g`/`gg` prefix overlap** (03): ok.
- **Parked for the Done redesign** (Danny wants only Title required, Done optional and renamable, both Title and Done renamable, and a Status type): hiding Done (12), checkbox sort (17), Checklist behaviour without Done.

### Polish 05 Canvas sync

- **Telling own saves apart?** → Compare the saved canvas with what's on screen instead of tagging saves; costs one extra canvas read after each save or Resync.
- **A change from elsewhere during a divider drag?** → Ignored; the drag's save on release wins and the other window follows. Otherwise last save wins.
- **Focus when the focused widget is gone?** → The widget now in its position, else the first.
- **Open canvas deleted elsewhere?** → Moves to the next canvas; footer says `canvas "X" was deleted elsewhere` until the next key.
- **Known gaps (pre-existing):** events between reading the canvas at launch and opening it are missed; two processes starting on a fresh database can both try to create Main, and the second fails.

### Polish 06 Natural-language dates

- **Bare weekday (`fri`)?** → The next Friday, today included. `next fri` is always 7 days after `fri`.
- **`next week` / `next month` in a cell?** → The first day of that period (uses `week_start`). Ranges like `past 7 days` are rejected.
- **`dec 20` with no year?** → Next occurrence, today included. Years must be 4 digits.
- **Times?** → `fri 2pm`, `fri at 2pm`, `tomorrow 14:30`; a time alone is rejected. `last fri` isn't supported.
- **Clock?** → The TUI's own clock (same process as the service today).
- **Preview?** → Shown faintly while typing, only when the text parses to something different from what's typed.
- English only.

## Status design (Danny, 2026-12-16)

- Each Status column owns its categories and statuses.
- Default categories `Not started`, `In progress`, `Complete`; default statuses `To do`, `Doing`, `Done`, plus `Cancelled` in Complete.
- Categories and statuses: add, rename, delete, reorder; statuses can move between categories; at least one category; deleting a non-empty category asks to move or delete its statuses.
- No per-column defaults. Instead each collection gets default values for new tasks, like Notion's default page template. → Ticket 09.
- Filters: is / is not a status, in / not in a category, empty / not empty. Sort by category, then status.
- Checklists (and Tables' `space`) check with a chosen Checkbox column, a particular status, or a status category. → Tickets 07 and 08.
- Only Title is required; Done becomes an ordinary Checkbox column made by default; Title and Done renamable. → Ticket 07.
- Repo hygiene: a `post-merge` git hook (`.githooks/`) removes merged branches and their worktrees.

### Polish 04 One collection per view

- **Existing multi-source views?** → A SQL migration keeps each view's first source and drops filters, sorts, column entries and Number columns pointing at the others.
- **Switching a view's collection?** → Allowed from View settings; if filters, sorts or column settings would be lost it asks first (`Switch this view to "Work"? …`), otherwise it just switches.
- **Deleting a collection?** → Also deletes its views; widgets showing them become empty.
- **New view names?** → The collection's name, plus " Table"/" Number" unless it's a Checklist.
- **Decision recorded** as ADR 0004 (one collection per view); glossary updated.

### Polish 07 Only Title is built in

- **Default "Check with" for a new view?** → Set by the service: the Checkbox column named Done (any case), else the first Checkbox column, else none.
- **Keymap action renamed** `task.toggle-done` → `task.toggle-check`; footer reads "space toggle <column name>". Old `keys` entries for it break (fine before 0.1.0).
- **Table order?** → Title pinned first, then Done as an ordinary column (it used to be "Done Title"), so Done can be moved and hidden.
- **Migration?** → Done goes first among custom columns; every view (Number included) gets Done as its check. The Down step is partial.
- **Switching a view's collection?** → Takes that collection's default check, no warning.
- **No check column?** → Checklist shows titles without boxes; `space` shows "nothing to check: choose "Check with" in View settings (v)".
- **"Title"/"Done" reserved?** → No longer; a custom column just can't reuse the collection's Title name.
- Recorded as ADR 0005 (only Title is built in).

### Collection defaults

- **Storage?** → A JSON `defaults` column on collections, same encoding as task values.
- **Relative date defaults?** → Words `ParseDay` reads ("today", "fri", "in 3 days", "next week") stay relative and resolve when each task is created; "dec 20" is a fixed date. A relative word with a time ("fri 2pm") is refused; relative defaults are date-only.
- **Turning a default off while adding?** → Clearing a pre-filled value in the Table's new-task row keeps it empty (sent as an explicit empty value).
- **Who applies defaults?** → The service, for every client (checklist, table, `todomux add`). The Table pre-fills its new-task row so you see them.
- **Week start for "next week" defaults?** → From the `week_start` setting.
- **Column changes?** → Delete or retype drops the default; rename keeps it; deleting a Select option that is the default clears it; turning off a Date's time cuts the time from its default.

### Status column type

- **Migration?** → None needed; categories live in the column's JSON config and the check in the view's JSON.
- **Status names unique within a category or the whole column?** → The whole column (ignoring case), since a task shows only its status and filters match by name.
- **Filters and checks name statuses how?** → Filters by label (renames followed per kind); checks by ID, so renaming or moving keeps them.
- **Unticking?** → Sets the collection's default status unless this check counts it as checked (or it no longer exists). Otherwise: a status check clears the value if the check is the very first status, else sets the first status; a category check sets the first status of the first other category with statuses, or clears.
- **Ticking an empty category?** → Does nothing.
- **"+ New option" in the status picker?** → Left out; statuses are added in the editor (they need a category).
- **Checklist rows show the status?** → No; the checklist shows no columns.
- **Deleting the last category?** → Refused. Deleting a status, or a category with its statuses, asks first; moving statuses doesn't.

