# todomux

A terminal app for keeping tasks in user-defined collections and laying out several live views of them side by side on a canvas.

## Data

**Collection**:
A user-created set of tasks sharing one schema of columns. Collections have an order, the user's own, which every list of them follows: a new one goes last, and one restored from the Trash back to its place.
_Avoid_: Database, list, board, table

**Task**:
One row in a collection. Every task has a Title, a body and the times it was created and last updated, plus a value for each of its collection's custom columns. Whether it is done is whatever its view's Done when says; assistants, when they name no view, go by its collection's. A collection's tasks have an order, the user's own, the same in every view that doesn't sort: a new one goes last, and one restored from the Trash back to its place.
_Avoid_: Item, row, record, entry

**Column**:
A typed field defined on a collection. Title, Created, Updated and the body are the built-in columns, present on every collection; a collection can rename them but not delete or retype them. All others are custom.
_Avoid_: Property, field, attribute

**Task page**:
A task read and edited in full, in a modal over the canvas: its title, then every custom column of its collection in creation order (hidden ones included), each value wrapped in full, then, dimmed under an "Info" heading, what can't be edited: Created, Updated and which Checklist and Table views include the task now ("Shown in", marking a view on no canvas), and below them all its body in a large text area. Like a Notion page it has sizes: centered, side panel (docked right) and full screen. The task can be deleted there too, which closes the page. Opened from a Checklist or Table row, or from the collection browser, over which it then draws.
_Avoid_: Detail view, peek, task view, card

**Created**, **Updated**:
The built-in columns showing when a task was created and when its title or values last changed (checking it off included). They read as dates with a time of day in filters and sorts, can't be edited or given defaults, and a Table hides them until View settings shows them. Changes to columns, even ones that clear values, don't count as updates.
_Avoid_: Created time, last edited, modified, timestamp

**Body**:
A task's free text of any length, like a Notion page's content: a built-in Text column named Notes by default (Body in a collection that already had a Notes column), which can be renamed but not deleted or retyped. The task page shows it in a large area at the bottom; a Table hides it until View settings shows it, and Checklists never do. A faint ≡ after a title says a task has one. It filters like Text but can't be sorted by, and a collection can give it a default: a template new tasks start with.
_Avoid_: Description, content, page, notes (for the concept; Notes is only the default name)

**Text**:
A column type whose value is free text, which may run to several lines. A Table cell shows its first line, or every line when its column wraps; the task page shows and edits every line.
_Avoid_: String, note, description

**Done**:
The Checkbox column every new collection starts with. It is an ordinary custom column: it can be renamed, hidden or deleted. What makes it special is only that a new collection's Done when names it, not what it is called. (Also the default name of a status in a Status column's Complete category.)
_Avoid_: Completed

**Status**:
A column type whose value is one of the column's own statuses, such as "Doing". Each status belongs to one category. A new Status column starts with Not started (To do), In progress (Doing) and Complete (Done, Cancelled); its categories and statuses can be added, renamed, reordered and deleted, and a status can move to another category. Status labels are unique across the whole column. Each has a Color.
_Avoid_: State, stage, option (for a status)

**Option picker**:
The list of a Select, Multi-select or Status column's options that opens to choose a value, in a Table cell or on the task page. Typing in it filters the options by the rule a Search finds tasks by; nothing of that is saved, unlike a view's Filter. For a Select or Multi-select it can also add an option. It shows the options' Colors but doesn't change them.
_Avoid_: Dropdown, menu, combo box

**Color** (of an option or status):
What an option of a Select or Multi-select column, or a status, has its label drawn in wherever a task's value or the list of options shows: gray, red, orange, yellow, green, blue, purple, pink or none. It is part of the column, so everyone who opens it sees the same one, in the shade their own Theme has for it. A new option gets one by itself; one made before there were colors has none until it is given one. Categories have none.
_Avoid_: Colour, tag color, label color

**Overdue**:
Said of a date before today in a Date column set to show past dates so, on a task that isn't done: it is drawn in the Theme's warning color wherever a task's values show. The setting belongs to the column, in Collection settings, and is off until it is turned on, as a date such as "Bought on" is always past. It goes by the day, in a column with a time of day too, so a date from earlier today isn't overdue. Whether the task is done is what the view's Done when says, or its collection's where the view has none or there is no view; with neither, every past date in the column is overdue.
_Avoid_: Late, expired, past due

**Category**:
One of a Status column's ordered groups of statuses, such as "Complete". Filters can test whether a task's status is in a category, sorts go by category then status, and a Done when can be a category. A Status column has at least one.
_Avoid_: Status group, status type

**Default**:
What one custom column starts as in each new task of its collection: a fixed value, or for a Date column a relative date resolved when the task is created. Together a collection's defaults are its default task, like Notion's default page template. They belong to the collection, not to each column; Title has none. Values given while adding a task override them, as do those a view's Filter gives a task added in that view.
_Avoid_: Template, preset, initial value

**Trash**:
Where deleted tasks, collections, views, canvases and custom columns are for 30 days, after which they are removed for good. Meanwhile each can be restored, with everything it had and to where it was, or deleted for good sooner; nothing in it can be opened or edited, and nothing outside it shows it. A collection is there as one thing with its tasks, columns and views. The overlay of the same name lists it all, newest first; it opens from the command palette and the manager.
_Avoid_: Bin, archive, deleted items

**Link**:
A web address, `http` or `https`, somewhere in a task's text, which a key opens in the browser: the first one in the cell or field under the cursor, the title, the Text columns or the body, in that order.
_Avoid_: URL, hyperlink

**Undo**:
Taking back the last change made to tasks in this app window, then the one before, with `u`: an edit of one value (a title, a body or a column's value, ticking included), adding a task, a delete or a Put. Deletes of views, canvases, collections and columns are taken back too. Tasks deleted, put, ticked or pasted together are taken back together, and an added task goes to the Trash. It leaves a value that has been changed since as it is, and never takes back what another window, machine or assistant did: what that deleted is restored from the Trash.
_Avoid_: Revert, rollback

**Redo**:
Doing again what Undo last took back, then the one before that. Any other change made in this app window empties what can be redone.

**Put**:
Placing the tasks last copied or deleted in this app window below or above the task under the cursor, as Vim's `p` and `P` do: copies of those copied, with all their values, or the deleted ones themselves, out of the Trash, which moves them. They go only into the collection they came from.
_Avoid_: Paste (which puts the clipboard's text in a field)

**Selection**:
The neighboring tasks picked in a Checklist, a Table or the collection browser to delete, copy or toggle at once: from the one it was started on, with `s` (`V` in the vim Keymap) or by dragging the mouse from it, to the one under the cursor. It is not the Theme's selection color, which the row under the cursor always has, and every selected row with it.
_Avoid_: Visual mode, marked tasks, multi-select

**Relation**:
A column whose values point at tasks in another collection.
_Avoid_: Link, reference

## Presentation

**View**:
A named, saved way of looking at tasks: a view type, one collection, and its filters and sorts. A view never mixes collections. A collection's views have an order, the user's own, which every list of them follows: a new one goes last, a copy right after its original, one moved to another collection last there, and one restored from the Trash back to its place.
_Avoid_: Query, perspective, saved search

**Filter**:
A View's list of conditions, each testing one column with an operator, joined by a single AND/OR choice. A task added in a view starts with the values its filter plainly asks for ("Status is Doing", "Due is within this week": today), so that the view shows it.
_Avoid_: Query, criteria, rule

**Search**:
A quick look through a Checklist's, a Table's or the collection browser's tasks, typed after `/`: only the tasks in which every typed word matches some shown column's text (checkboxes have none) stay, in the view's order, until `esc` clears it. In the vim Keymap every task stays instead, the matches are highlighted, and the cursor goes from one to the next. Each widget has its own, never saved, unlike a Filter, which decides what a view always shows. Lists of what the user made, such as the manager's or a column's options, the Trash and the Settings menu are searched likewise, by name, and narrow in either Keymap.
_Avoid_: Filter (for this), find, quick filter

**Relative date**:
A date given relative to today (e.g. "today", "next week", "fri") rather than as a fixed day: in a filter, worked out at each query; as a Default, worked out when each task is created. Today is the day in the time zone of the machine todomux is used on.
_Avoid_: Dynamic date, smart date

**View type**:
How a view renders its tasks: Checklist, Table, or Number.
_Avoid_: Layout, mode, display

**Done when**:
What marks tasks done: a Checkbox column, a particular status of a Status column, a category of a Status column, or none. Each Checklist or Table view has its own, chosen in View settings. Each collection has one too, chosen in Collection settings: its new views start with it, assistants go by it when they name no view, and so do Overdue dates where the view has none and the `- [x]` lines given to `todomux add -`. Changing the collection's leaves the views it has as they are. A new collection's is its Done column; one with none takes the Complete category of a Status column added with the standard categories, and nothing else ever sets it but the user or an assistant.

In a view, its boxes show in a Checklist, space toggles it, and a task it counts as done is styled as done. A task whose toggle drops it from the view lingers, ticked, for `done_linger` seconds or until the cursor leaves it. Ticking a status sets it; ticking a category sets its first status; unticking sets the collection's default status when that status doesn't count as done, else the first status of the first (other) category.
_Avoid_: Check column, Check with, Done column (Done is only the default)

**Divider**:
The line between two of a Table's columns, which the mouse drags to resize the column on its left. The `table_dividers` setting chooses how a Table divides its cells: full-height dividers, dividers in the header only, a full grid, or dividers with underlined or striped rows. The `table_lines` setting chooses what they are drawn with.
_Avoid_: Border, separator, gridline

**Pinned columns**:
A leading run of a Table view's columns, Title first, kept at its left edge while the rest scroll sideways, behind a heavier divider. Pinning a column pins every column to its left too; unpinning clears the run. They take at most half the pane: beyond that the widest is cut short first, down to about 12 cells, and then those that still don't fit, from the right, scroll with the rest.
_Avoid_: Frozen, locked, sticky, fixed columns

**Wrap**:
How a Table view's Title, Text or Multi-select column shows values too long for it, or how a Checklist view shows long titles: Off (cut short with …), Full (onto as many lines as they take), or Up to N lines. A row is as tall as its tallest wrapped cell.
_Avoid_: Word wrap, overflow, multi-line mode

**Resize mode**:
A Table mode, entered on a column with an optional binding, in which the arrow keys move the column's right border and tab moves to the next column.
_Avoid_: Resizing state, width mode

**Widget**:
A region on a canvas that shows one view. Its title is the view's name, unless an assistant gave the widget one of its own; showing another view in it drops that.
_Avoid_: Pane, module, tile, window

**Empty widget**:
A widget that has no view, or whose view is in the Trash: it shows that view again if it is restored before the user fills the widget. It asks for a collection first (or a new one), then one of that collection's views (or a new one, of a type chosen), to fill it.
_Avoid_: Placeholder, blank pane, view picker

**Manager**:
The overlay listing every collection, with its task and view counts, titled "Collections" on screen, in help and in the command palette. Collections are renamed, reordered, deleted and created there, and each opens its Collection settings, which list its views. Its last row opens the Trash. Finding a view by name across collections is the command palette's job.
_Avoid_: Library, view list, collection browser (that is the next entry)

**Collection browser**:
Every task of one collection in a large (or full-screen) overlay, as a Table with a fixed layout: no filter, the collection's own order of tasks, every custom column (even ones every view hides), then Created and Updated. A task no view shows is never lost: the browser finds it. Tasks and the collection's columns are edited there as in a Table, but its layout can't change. Opened from "Browse tasks" in Collection settings or from the command palette.
_Avoid_: All tasks view, raw table, collection view, database view

**Canvas picker**:
The overlay listing every canvas, titled "Canvases" on screen, in help and in the command palette. Canvases are opened, renamed, reordered, deleted and created there, and `◆` marks the open one.
_Avoid_: Canvas list, canvas manager, tab switcher

**Unused**:
Said of a view no widget on any canvas shows. Collection settings marks it; it can still be put in a widget from there or from an empty widget.
_Avoid_: Orphaned, hidden, inactive

**Canvas**:
A named arrangement of widgets that the user switches between. Canvases have an order, the user's own, which every list of them follows: a new one goes last, and one restored from the Trash back to its place.
_Avoid_: Workspace, dashboard, screen, layout

**Lock**:
What keeps a canvas or a view from being changed by accident, by anyone, until it is unlocked: a locked canvas keeps its name and its widgets, and a locked view its name and settings, and neither can be deleted. A padlock marks it after the name. The two are separate: locking a canvas doesn't lock the views on it. The tasks a locked view shows can still be edited, and what follows from a change to a collection still happens.
_Avoid_: Read-only, frozen, protected, pinned

## Server mode

**Server**:
A todomux started with `todomux serve`, answering todomux on one person's other machines from its database over a private network. The collections, views and canvases are the server's; settings are each machine's own. A machine uses either a server or its own local database at a time, never both.
_Avoid_: Backend, host, daemon, API (for the program)

**Client**:
Whatever uses the collections: the app or a command such as `todomux add`, on the same machine or over the network. Its time zone and week start decide what "today" and "this week" mean.
_Avoid_: Frontend, user, remote

**Token**:
The one secret string a server and its clients share. Every request carries it, and whoever has it can read and change everything. It is set on the server; clients get it inside the connection code. todomux never shows it by itself.
_Avoid_: Password, API key, credentials

**Connection code**:
The one piece of text, starting with `todomux_`, that connects a client to a server: the server's host name, its addresses, its fingerprint and its token. It is a secret, since it holds the token. The server prints it (`todomux serve code`), and a client keeps it as its `server` setting.
_Avoid_: Invite, link, URL, pairing code, key

**Server connection**:
A client's use of one server, kept as its connection code and set up, changed or ended in the dialog of the same name. Connecting shows the server's collections in place of this machine's, and disconnecting the other way round; neither changes or copies any.
_Avoid_: Login, account, sync, pairing

**Fingerprint**:
What a client knows a server by: the SHA-256 of the server's public key. A server with another one is a different server, whatever its address.
_Avoid_: Certificate (which holds the key), host key, identity

**Private network**:
A network whose addresses aren't on the internet, such as a home network or a VPN. "Every private network" is all of those the server's machine is on at the time.
_Avoid_: LAN (which a VPN isn't), intranet, tailnet

**Service**:
A server that the operating system keeps running, set up with `todomux serve install`, under its user's own account. It starts again after a crash, and by itself: with the machine on Linux, and when its user logs in on macOS, where it stops when they log out.
_Avoid_: Daemon, unit, agent, background process

**Update**:
Putting the latest release of todomux in place of the one that is running, on one machine, with `todomux update` or Update todomux in the app, and restarting the service if it runs the file replaced. The release's binary is downloaded, however the one before was installed. On a client it is that machine alone, never the server, and it asks first when the release speaks another API version than the server, offering the server's version too when that is newer than this one. An assistant never updates todomux. With the Updates Setting at `notify`, the app says when there is a newer release, for which it looks once a day at most, or when its server runs a newer version. At `auto` it installs by itself: on a client the server's version and no other, and with no server configured the latest release; but never over the file that the machine's own Service runs, where it does what `notify` does.
_Avoid_: Upgrade, self-update, install (for the whole)

**Backup**:
A copy of the database that the user makes with `todomux backup` or Back up database in the app, on the machine the database is on. todomux never deletes one, unlike the copy it makes by itself before upgrading a database's format, of which it keeps only the latest. An assistant never makes one.
_Avoid_: Export, snapshot, dump

## Assistants

**Assistant**:
An AI program, such as Claude, that reads and changes the collections for the user through todomux's tools. It is a client like the app, and starts `todomux mcp` itself to reach them.
_Avoid_: Agent, bot, AI, LLM, Claude (for any of them)

**Tool**:
One thing an assistant can do with todomux, such as finding or adding tasks. It speaks in the names the user sees: collections, views, columns, options and canvases go by name, and only tasks by ID.
_Avoid_: Command, function, endpoint, action (which is the app's)

**Confirmation code**:
What a tool gives an assistant in place of doing something that can't be undone, along with what would be lost. Only the same call with the code does it: once, and not if anything it described has changed.
_Avoid_: Token, connection code, confirm (which is the app's question)

## Input

**Action**:
A named operation the user can trigger, such as splitting a widget or toggling a task's check. Keys, mouse clicks and help all refer to actions by name.
_Avoid_: Command, shortcut, handler

**Binding**:
A key, or sequence of keys, assigned to an action in a given context.
_Avoid_: Shortcut, hotkey, mapping

**Prefix**:
The key that starts a sequence for a rarer layout change, `ctrl+w` in both keymaps: split, resize, even out, close a widget, make, rename or move a canvas, the canvas picker. It waits for its next key indefinitely. What is done all the time (moving the focus, zoom, switching canvases, the manager, Settings, the command palette) takes a single key instead.
_Avoid_: Leader, chord

**Command palette**:
A search over everything that can be reached by name, opened with `:` from any widget: the focused widget's actions (each with its key, if it has one), each canvas to switch to, each collection's settings and collection browser, and each view to show in the focused widget in place of its view. Typing narrows the list, matching every word typed in any order, ignoring case, each word's letters in order but not necessarily together ("wrk" finds "Work"), best matches first. In the vim Keymap a few of Vim's own commands, such as `:q`, work there too when typed in full.
_Avoid_: Command bar, launcher, quick open, command mode

**Setting**:
A choice about how todomux works on one machine, such as how dates are shown, kept in that machine's config file. The Settings menu shows those that are picked from a few values, and assistants change the same ones; the rest, such as key bindings and the user's own colors, are only in the file. An open app follows the file. A value that isn't allowed, or a setting todomux doesn't know, is ignored, which makes it a config problem.
_Avoid_: Option (which a Select column has), preference

**Theme**:
A complete, named set of the colors todomux is drawn in, one for each role, such as text, borders and the selection, and a shade of each Color an option can have: only colors, never shapes. Its background is given to the terminal only with a Setting that asks for it, or while a list of themes shows each. A dark and a light one are chosen with a Setting each, and another says which of them is used: always the same, the one that suits the terminal's background, or neither, for the terminal's own colors. The user's own colors go on top of any.
_Avoid_: Color scheme, palette (which is the command palette), skin, appearance

**Config problem**:
A line of the config file, or an environment variable, that todomux can't use and goes on without. The app lists them in a window of that name each time it starts, which can also remove the lines from the file; commands print them as warnings. A bad database, server or token isn't one: it stops todomux. The window and the commands also warn of what is in use but should be put right, such as a short token, which leaves no line to remove.
_Avoid_: Config error, invalid line, warning (for the problem)

**Keymap**:
A complete, named set of bindings the user selects as a whole, with a Setting: **standard**, the default, or **vim**, which is the standard one with Vim's normal-mode keys, and Vim's ways of searching and of editing text: fields that hold a value have insert, normal and visual **modes**, unless a Setting turns those off. The user's own bindings go on top of either.
_Avoid_: Key scheme, key profile, layout
