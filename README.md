# todomux

todomux is a terminal app for keeping lists of things: to-dos, groceries, projects, whatever you
like. Tasks live in **collections**, whose columns you choose. **Views** show a collection as a
checklist, a table or a single number, each with its own filter and sorting. You lay views out side
by side on a **canvas**, as a terminal multiplexer does with panes, and they all update live.

Everything is saved as you go, in one SQLite file on your machine. If you use several machines, one
of them can [serve](#using-it-from-several-machines) its tasks to the rest.

## Install

On Linux and macOS, on amd64 or arm64:

```sh
curl -fsSL https://raw.githubusercontent.com/dsrosen6/todomux/main/install.sh | sh
```

This downloads the latest release, checks it against the release's checksums and puts `todomux` in
`~/.local/bin`, which must be on your `PATH`: it says so if it isn't. It never uses `sudo`. For
another directory, or a release other than the latest, give `sh` a variable:

```sh
curl -fsSL https://raw.githubusercontent.com/dsrosen6/todomux/main/install.sh | TODOMUX_INSTALL_DIR=~/bin sh
curl -fsSL https://raw.githubusercontent.com/dsrosen6/todomux/main/install.sh | TODOMUX_VERSION=v0.3.0 sh
```

The first release it can install is v0.3.0. If you have [Go](https://go.dev/dl/) 1.27.5 or later, you
can build todomux from source instead:

```sh
go install github.com/dsrosen6/todomux@latest
```

This puts `todomux` in `$(go env GOPATH)/bin`, which must be on your `PATH`. From a clone of this
repository, `go install .` does the same.

The app needs your terminal to use a [Nerd Font](https://www.nerdfonts.com), which has the padlock it
draws after the name of what is locked. With another font you may see an empty box there. The
commands, such as `todomux show`, don't need one.

### Updating

```sh
todomux update
```

This downloads the latest release from GitHub, checks it against the release's checksums and puts it
in place of the todomux you ran, wherever that is. It says `already up to date (v0.1.1)` when there
is nothing newer, and `v0.1.0 → v0.1.1` when it installs. If anything goes wrong before the file is
replaced, the old one stays as it was.

It can't replace a file you aren't allowed to write, such as one a package manager installed: update
that with whatever installed it. It replaces a todomux that `go install` built too, with the release's
binary; if you want a build from source, run `go install` again instead of `todomux update`.

On the server, if the [service](#on-the-server) runs the file it just replaced, it restarts the
service on the new version. A service that runs todomux from somewhere else, and a `todomux serve`
you started yourself, it leaves running and says so: restart those yourself.

A development build, such as one from a clone, is replaced only once you say so (`--yes` in a script).

In the app, **Update todomux** in the `:` palette does the same in the background, then says to
quit and reopen todomux to use the new version. If the server refuses this todomux as the app starts,
the window that says so has it too.

On a client, both update only that machine, never the server: run `todomux update` on the server
first. If the latest release can't talk to the todomux your server runs, both say so and ask before
going on (`--yes` in a script), because this machine won't reach the server until that is updated too.
When the server runs a newer version than this machine, you can choose the server's version instead.
Neither asks about a server that can't be reached.

#### Updating by itself

**Updates** in the Settings menu (`,`), or `updates` in the config file, is what the app does about
new releases by itself:

- `manual`, the default: nothing.
- `notify`: when a newer release is out, the bottom line says so. On a client it also says when the
  server runs a newer version than this machine, or an older one than the new release.
- `auto`: the app installs it, and says to quit and reopen todomux. On a client it installs the version
  the server runs, never a later one, so the two always work together. Without a server it installs
  the latest release, even one with breaking changes, and then says so: what they are is in the
  [release notes](https://github.com/dsrosen6/todomux/releases).

It looks for releases in the background when you open the app, once a day at most on each machine, and
at the server's version each time it connects. If an install fails, the bottom line says why, and your
todomux stays as it was. With `notify` it says nothing when it couldn't replace the file it runs from,
such as one that a package manager installed.

A server is never updated by itself: on a machine whose service runs the same file as the app, `auto`
does what `notify` does. So with `auto` on your clients, you only have to run `todomux update` on the
server, and they follow. A development build does none of this, and nor does any command or assistant:
only the open app does.

## Use

```sh
todomux                       # open the app
todomux --canvas Work         # open it on the canvas named Work
todomux add "Buy milk"        # add a task without opening it
todomux add -c Work "Invoice" # the same, when there are several collections
todomux add "Report" --set Due=friday # with a value for a column
cat list.txt | todomux add -  # add a task for each line
todomux show "Due this week"  # print a view without opening it
todomux backup                # make a safe copy of your tasks (see Backing up)
```

`--set` gives the new task a value for a column, by the column's name, and can be given again for others:

```sh
todomux add -c Work "Send the invoice" --set Due=friday --set Status=Doing --set Tags=money,client
```

- A date is `2026-12-20` or words such as `tomorrow` and `"next friday"`, with a time in a column that has
  one: `2026-12-20T14:30`, `"fri 2pm"`. A checkbox takes `true` or `false`, and an option or status goes by
  its name. The task's text is set by its column's name too: `--set "Notes=Ask Ann first"`.
- A Multi-select takes several options with commas between them, or `--set` again for each.
- `--set Due=` leaves the column empty, even if new tasks start with a value there.
- With a mistake in any of them, such as an option that doesn't exist, todomux says what is wrong and adds
  no task.

With `-` as the title, `todomux add` reads standard input and adds a task for each line, in order:

```sh
cat groceries.txt | todomux add -c Groceries -
```

- Values given with `--set` go to every task. With a mistake in one, no task is added.
- Blank lines are skipped, and list marks at the start of a line are taken off: `- `, `* `, `1. ` and `- [ ]`.
  A line that starts with `- [x]` adds its task as done, by the collection's Done when, whatever `--set`
  says; in a collection without one it adds a plain task.
- A line that can't be added doesn't stop the others. If the server is lost partway, todomux stops there.
  Either way it lists the lines that weren't added, with their numbers and why, and exits with an error. One
  that may have been added all the same is named as such, and never sent again.
- In a terminal, without a pipe, it reads what you type until `ctrl+d`.

With no collections yet, `todomux add` makes one called Inbox, just as opening the app for the first
time does.

Your tasks are in a database file, which is made the first time you open the app or add a task. To
keep them in another file, name it with `--db`, or as `db` in the config file. Only opening the app
or running `todomux serve` makes a file you name: `todomux add`, `todomux show` and an assistant say
`no database at` that path when there is none, as it may be mistyped. The path can't have a `?` in it.

In the app, `?` lists every key, `:` finds any command, view or collection by name, and `,` opens
the settings. **About todomux** in the `:` palette shows the version, where the config file is, and
where your tasks are: the database file, or the server with its address and version.

`ctrl+w` and then `=` evens out the sizes of a canvas's widgets: every split gives half its space to each
of its two sides.

Canvases are the tabs at the bottom. `ctrl+w` `[` and `ctrl+w` `]` move the one you are on left and
right, and in the list of canvases `shift+up` and `shift+down` move any of them. The same keys move a
collection in the list of collections (`M`), and a view in its collection's settings (`C`). Every other
list of them follows that order.

To keep a canvas or a view from being changed by accident, lock it: `:` then **Lock canvas** or **Lock
view**, for the canvas you are on or the view in the focused widget. A padlock after its name shows that
it is locked. You can go on editing the tasks, but not the canvas's widgets or the view's settings,
nor rename or delete it, until you choose **Unlock canvas** or **Unlock view**. It is locked for every
machine and assistant that uses the same tasks.

To delete, copy or tick several tasks at once, press `s` on the first, move to the last, and press `d`,
`y` or `space`. `esc` ends the selection. In the vim keymap `V` starts it. In both, you can also drag the
mouse from the first task to the last. Hold it past the top or bottom of the list to scroll on,
faster the further out it is.

`x` (`gx` in the vim keymap) opens the first link in a task in your browser, from a list of tasks or the
task's page. It looks in the cell or field under the cursor, then the title, the text columns (hidden ones
too) and last the notes, for an address that starts with `http://` or `https://`, and opens no other kind.
The browser is the one on the machine the app runs on, wherever the tasks are. Over SSH, or with no
browser there, `x` copies the address to the clipboard instead, as `y` copies text.

To add a whole list, copy it and paste it while you type the title of a new task: each line becomes a
task, and the first joins what you have typed. Blank lines are skipped, and list marks (`- `, `* `, `1. `,
`- [ ]` and `- [x]`) are taken off. A `- [x]` line is added as done, if the view has a **Done when**. More
than 20 tasks are added only once you say yes. One `u` takes them all back. If some can't be added, the
bottom line says how many were, and the first of the rest is back in the field: `enter` adds them all, and
`ctrl+c` drops them.

`u` undoes your last change to a task: a title, a value, a tick, its text, or adding it. Then it undoes
the one before, wherever that task is now. It also undoes deletes, and puts of tasks
([`p` in the vim keymap](#vim-keys)). `ctrl+r` redoes what `u` undid. Both cover what you did in this
window since you opened it. A value that someone else has changed since is left alone. While you type in
a field, `u` is only text.

What you delete goes to the Trash for 30 days. `:` then **Trash** lists everything there, to restore it
or delete it for good.

`todomux config path` prints where the config file and the database are, and `todomux config show`
every setting, its value and where it comes from. The config file is JSON:

```json
{
  "week_start": "sunday",
  "date_format": "us"
}
```

An open todomux follows the file: save a change to it, key bindings included, and the app shows it
within a second or two, or once you have finished what you are typing. Only `db`, `server` and `token`
need a restart. An empty file has no settings. To use another file, name it with `--config`: if it isn't
there, todomux warns you and goes on with the defaults, and makes it when you change a setting in the app.

A setting can also come from an environment variable: `TODOMUX_WEEK_START` for `week_start`, and so
on.

In a text field, `ctrl+w` deletes the word before the cursor, and `ctrl+u` everything from the cursor
back to the start of the line.

To change which keys do what, add `keys` to the config file: [Keys](docs/keys.md) says how, and lists
every action you can give a key.

A mistake in a setting doesn't keep you from your tasks. todomux ignores a value that isn't allowed,
a setting it doesn't know and a single bad key binding or color, and uses what it would without them:

- The app lists them in a window when it starts, with what is allowed and what it uses instead. `d`
  (`dd` in the vim keymap) there removes the lines from the file; `esc` leaves the file alone, and the
  window is back at the next start. An app that is already open says in its bottom line what is wrong
  with a change to the file.
- Commands such as `todomux add` print each as a warning on standard error.
- `todomux config show` marks them as ignored.

The same window and warnings tell you of three things that work but should be put right: a file named
with `--config` that isn't there, a `token` of fewer than 16 characters, and a config file that holds a
token or a connection code and that others on the machine can read. todomux leaves the last as it is
and gives you the command that makes the file yours alone.

Two things do stop todomux from starting: a bad `db`, `server` or `token`, as it could then show the
wrong tasks, and a file that isn't valid JSON. (With a bad `server`, the app asks what to do instead.)
An open app keeps the settings it had.

### Colors

Press `,` to choose them. The app changes at once:

- **Theme**: `auto` follows the background of your terminal, and is dark if the terminal doesn't
  say. `dark` and `light` are always that, and `terminal` uses the terminal's own 16 colors. Its
  highlight is a shade of your terminal's background, if the terminal tells todomux what that is,
  and the terminal's gray if it doesn't.
- **Dark theme** and **Light theme**: the two to use. `enter` opens the list, where moving shows each
  theme on the whole app, in its own background, `enter` saves it and `esc` goes back.
- **Paint background**: off, todomux leaves your terminal's background alone, so a theme looks
  right when your terminal's color scheme matches it, and a see-through terminal stays see-through.
  On, todomux gives the terminal the theme's own background while it runs, and puts yours back when
  it quits. Not every terminal lets an app change its background.

| In the config file | Values |
|---|---|
| `theme` | `auto`, `dark`, `light`, `terminal` |
| `dark_theme` | `todomux`, `catppuccin-frappe`, `catppuccin-macchiato`, `catppuccin-mocha`, `tokyo-night`, `tokyo-night-storm`, `tokyo-night-moon`, `gruvbox-dark`, `nord` |
| `light_theme` | `todomux`, `catppuccin-latte`, `tokyo-night-day`, `gruvbox-light`, `nord-light` |
| `paint_background` | `false`, `true` |

To change single colors, add `colors` to the config file. They go on top of whichever theme is in use,
and what you leave out stays the theme's:

```json
{
  "theme": "dark",
  "dark_theme": "nord",
  "colors": {
    "accent": "#FF9E64",
    "border": "8"
  }
}
```

A color is a hex color or the number of a terminal color, from 0 to 255. The names:

| Name | Colors |
|---|---|
| `background` | the background, with Paint background |
| `accent` | the focused widget's border, the cell under the cursor, search matches |
| `border` | other borders, dividers |
| `text` | plain text |
| `muted` | headers, hints, notes |
| `faint` | done tasks, and what is behind a menu |
| `done` | the check mark of a done task |
| `warning` | errors, questions before something is deleted, and overdue dates |
| `selection` | the background of the row under the cursor, and of selected tasks |
| `stripe` | the background of every second row, with striped tables |
| `gray`, `red`, `orange`, `yellow`, `green`, `blue`, `purple`, `pink` | the options and statuses of that color |

Unless Paint background is on, todomux leaves the background to your terminal, so a light theme
needs a light terminal.

Each option and status has one of eight colors, or none. New ones get a color by themselves. To choose
another, put the cursor on the option or status, in Collection settings (`C`) or a table's column menu
(`m`), and press `c`. Those made before todomux had colors stay plain until you do.

### Overdue dates

A date column can show past dates as overdue, in the `warning` color. It is off until you turn it on:
put the cursor on the column in Collection settings (`C`), press `o` (`go` in the vim keymap) and choose
"Past dates show as overdue until done". A date is overdue from the day after it, also when it has a time
of day, while its task isn't done. What counts as done is the view's Done when, or the collection's where
the view has none; with neither, every past date in the column is overdue.

### Table lines

Where a table's lines cross, todomux uses characters (such as `🭼`) that not every terminal can draw. If
you see boxes or question marks under a table's header, press `,` and set **Table lines** to `plain`,
or put `"table_lines": "plain"` in the config file. Recent versions of Ghostty, kitty, WezTerm, foot,
GNOME Terminal, Konsole and Windows Terminal draw them; in Alacritty and iTerm2 it depends on your
font.

### Vim keys

If you have Vim habits, press `,` and set **Keymap** to `vim`, or put `"keymap": "vim"` in the config
file. It is the standard keymap with the changes below, and your own `keys`
([Keys](docs/keys.md)) still go on top.

On tasks:

| Key | Does |
|---|---|
| `gg`, `G`, `5G` | top, bottom, row 5 |
| `ctrl+d` / `ctrl+u`, `ctrl+f` / `ctrl+b` | half a page, a page, down / up |
| `0` / `$` | first / last column of a table |
| `i` / `a` | edit, typing at the start / end |
| `e` | edit, moving through the text first (normal mode, below) |
| `cc` | clear and edit |
| `o` | add a task |
| `enter` | open the task page |
| `gx` | open the first link in the task |
| `dd`, `yy` | delete the task, copy it |
| `d` or `y`, then `j`, `k`, `G` or `gg` | delete or copy the tasks from this one to there |
| `V` | select tasks: move to the last one, then `d`, `y` or `space` |
| `p` / `P` | put what was last copied or deleted below / above the task |
| `u` / `ctrl+r` | undo / redo, as in the standard keymap |

Counts work: `5j` goes down five, and `3dd` deletes three tasks and `d3j` four, which one `u` brings
back.

After `yy`, `p` makes a copy of the task with all its values. After `dd` it puts the task itself back
there, which moves it. In a view that sorts, the sort decides where it lands. Tasks can only be put in
the collection they came from. `yy` also copies the text under the cursor to the clipboard, and with a
count or `j`, `k`, `G` or `gg` the titles of the tasks.

Lists in menus and dialogs have the same movement keys, `o` to add a row, `dd` to delete one and, where
their order is yours, `J` / `K` to move one down / up. In Collection settings `go` opens the options of
a column, or how a date column's past dates look.

On widgets and canvases:

| Key | Does |
|---|---|
| `ctrl+w` `h`/`j`/`k`/`l`, or `H`/`J`/`K`/`L` | move the focus |
| `ctrl+w` `v` / `s` | split side by side / stacked |
| `ctrl+w` `c` or `q` | close the widget |
| `ctrl+w` `o`, or `z` | zoom |
| `ctrl+w` `<` / `>`, `-` / `+` | narrower / wider, shorter / taller, by more with a count: `5` `ctrl+w` `>` |
| `ctrl+w` `=` | even out the widgets, as in the standard keymap |
| `gt` / `gT`, or `]` / `[` | next / previous canvas; `2gt` opens the second, `2gT` goes two back |
| `ctrl+w` `[` / `]` | move the canvas left / right |
| `ctrl+w` `t` / `T` | canvases / new canvas |

In a title, a cell or another field with a value, and in a text of several lines such as a task's Notes,
you type in insert mode, and the bottom right of the screen names the mode. `e` on a task, and `enter` on
its page, open text that is there in normal mode; everything else opens in insert mode. `esc` goes to
normal mode, and a second `esc` saves and closes the field. `enter` saves a field of one line from either
mode, `ctrl+s` saves a text of several lines, and `ctrl+c` discards what you typed from any mode. In
normal mode:

| Key | Does |
|---|---|
| `h` `l`, `w` `b` `e`, `0` `^` `$`, `gg` `G` | move |
| `j` `k` | move by line; in a field of one line, save it and go to the row below / above |
| `f` `F` `t` `T` and a character, then `;` / `,` | go to that character, then to the next / previous one |
| `i` `a` `I` `A` | insert before or after the cursor, at the start or end of the line |
| `o` `O` | insert on a new line below / above, in a text of several lines |
| `d` `c` `y` and a movement, `dd` `cc` `yy`, `D` `C` | delete, change, copy |
| `iw` `aw`, `i"` `a"`, `i(` `a(` and other quotes and brackets, after `d` `c` `y` | the word, or what is between them |
| `x`, `r`, `~`, `J` | delete or replace a character, switch its case, join lines |
| `p` / `P` | put what was last deleted or copied after / before the cursor, in any field |
| `v` / `V` | select text / lines, for the commands above |
| `u` / `ctrl+r`, `.` | undo / redo, repeat the last change |

They take counts, and `y` also copies to the clipboard. These keys can't be changed with `keys`. To type
without modes, turn off **Vim modes in text fields** in the Settings menu, or put `"vim_modes": false` in
the config file: then the first `esc` saves and closes.

- **Other typing**: search, the command palette, option pickers and the fields that ask for something
  new, such as a column's name, have no modes, and `esc` or `ctrl+c` cancels. `ctrl+u` deletes back to
  the start of the line while you type, and moves half a page only in lists.
- **Quitting**: `q` and `ctrl+c` quit todomux from the canvas only, in both keymaps. In a window or a
  menu they go back, as `esc` does. Changes still being saved are finished first, and if one fails
  todomux stays open and says why. It also stays open to ask a question it was still preparing, such as
  whether to delete a column. A second `q` doesn't wait.
- **Search**: `/` keeps every task on screen, highlights the matches and goes to the first. After
  `enter`, `n` and `N` go to the next and the previous one, and `esc` clears the highlights. Lists
  of anything but tasks, such as canvases, collections, a column's options, the Settings menu and the
  Trash, narrow to what matches, as in the standard keymap.
- **Commands**: after `:`, `q` closes the widget, or quits todomux from a canvas's last one, and `qa`
  always quits. `sp` and `vs` split, a number goes to that row, `noh` clears the search and `h` opens
  help. `w` only says that everything is already saved.

### Printing a view

```sh
todomux show                  # list the views, by collection
todomux show "Due this week"  # print what a view shows now
todomux show -c Work          # print every task of a collection
```

A checklist is printed as `[x] Title` lines, or as titles without boxes when the view has no Done
when, a table as aligned columns, and a number view as its number. Names are matched in full,
ignoring case. In a terminal, long values are cut short and the last columns left out where they
don't fit. Piped or redirected, every column is printed, without color. In a terminal the colors are
those of the app's theme, options and statuses in their own and overdue dates in `warning`, and
`NO_COLOR` turns them off. A title or text of several lines is cut to its first.

Your shell can complete the names of views, collections and canvases, and of columns and their options
after `--set`: `todomux completion --help` says how to set that up in bash, zsh and fish.

### In scripts

`--json` prints any of the three as JSON, with every value in full:

```sh
todomux show "Due this week" --json | jq -r '.tasks[] | select(.done | not) | .title'
```

```json
{
  "view": "Today",
  "type": "checklist",
  "collection": "Work",
  "tasks": [
    {
      "id": 42,
      "title": "Invoice",
      "done": false,
      "columns": {"Done": false, "Status": "Doing", "Due": "2026-12-22", "Hours": 2.5, "Tags": ["money"], "Client": null},
      "body": "",
      "created": "2026-12-18T09:30:00-05:00",
      "updated": "2026-12-19T14:05:00-05:00"
    }
  ]
}
```

- `type` is `checklist`, `table` or `number`. `view` and `type` are left out with `-c`.
- `title`, `body`, `created` and `updated` have these names whatever the collection calls them.
- `done` is left out when the view has no Done when, for a number view, and with `-c`.
- `columns` has all the collection's other columns by name, those the view hides included. A value is
  text, a number, `true` or `false` for a checkbox, the label of an option or status, a list of
  labels for a Multi-select, or `null` when it is empty. A date is `2026-12-22`, or
  `2026-12-22T14:30` with a time of day, which is in no time zone.
- A number view also has `number`, unrounded and without its prefix and suffix, or `null` when there
  is no value. Its `tasks` are those it counted.

`todomux show --json` lists the views:

```json
{
  "collections": [
    {"name": "Work", "views": [{"name": "Today", "type": "checklist"}]}
  ]
}
```

A checklist or table with no tasks prints `No tasks` to standard error and nothing to standard
output, or with `--json` an empty `tasks`; a number view prints its number all the same. The command
then succeeds; it fails for a name that doesn't exist.

From one version to the next the format only gains fields, unless a release is marked as breaking.

## Using it with Claude

An AI assistant such as Claude can work with your tasks: "what's due this week?", "add milk and eggs
to Groceries", "mark the invoice as sent". todomux comes with what it needs, a server for the Model
Context Protocol (MCP) that the assistant starts by itself.

1. Run `todomux mcp setup`. Or in the app, press `:` and choose **Connect an assistant**, where `y`
   copies what to paste.
2. For Claude Desktop, paste the settings it gives into the file it names, and restart Claude
   Desktop. For Claude Code, run the command it gives.
3. Ask Claude what is on your lists.

The setup is for the tasks that todomux uses when you run it: your
[server's](#using-it-from-several-machines), or those on this machine. With `--db` or another option
it is for those instead: `todomux mcp setup --db ~/work.db`. Run it again if you move todomux. If you
connect to a server later, or stop using one, restart the assistant. Other assistants that can start
a local MCP server need the same command: todomux's full path, then `mcp`.

If todomux can't get at your tasks, because of a mistake in its config file or a server that doesn't
answer, the assistant can tell you why and what to do. Once that is done, ask it again: it needs no
restart.

An assistant can:

- see your collections, views and canvases, read a view as you see it, and find tasks by any column
  or by words in them
- add, edit, copy, complete and delete tasks, several at a time, and put them in order, which views
  that don't sort show
- make a collection from a description, such as "a reading list with a status and a rating"
- rename and delete collections and columns, put collections in order, add columns, change their types,
  options and statuses with their colors, choose which date columns show overdue dates, and set what
  new tasks start with
- make a view from a description, such as "unread books sorted by rating", and change any of its
  settings: filter, sort, what counts as done, a table's columns, a number's sum and style
- copy and delete views, and put a collection's views in order
- arrange canvases, such as "put Today on the left, two thirds wide, with Groceries above Errands on
  the right": make, rename and delete them, put them in order, split, resize, swap and close widgets,
  and choose what each shows. It can't switch the canvas you are looking at
- lock and unlock canvases and views. It can't change a locked one until it has unlocked it
- list the Trash and restore from it
- change what is in todomux's Settings menu on the machine it runs on, such as "use US dates": an
  open app follows. It can't change key bindings, or which server todomux uses

What it deletes goes to the Trash, where you can
restore it for 30 days. What can't be restored takes it two steps: deleting something for good,
changing a column's type, deleting an option or status, or turning off a column's time of day. First
it is only told what would go, and how much.

The assistant sees the tasks it reads, so the company behind it does too. Most ask you before they
use a tool that changes something, unless you turn that off.

## Using it from several machines

Run `todomux serve` on a machine that is always on, the server, and point todomux on your other
machines, the clients, at it. They all then show and change the same tasks, views and canvases, and
follow each other's changes live. Settings, such as keys and date formats, stay each machine's own.

The two encrypt everything between them by themselves. The server belongs on private networks, such
as the one at home or a VPN: **never expose it to the internet**, with a forwarded port for example.

### On the server

On Linux with systemd, and on macOS, one command sets the server up and keeps it running:

```sh
todomux serve install
```

It asks where other machines can reach the server, makes a token if there is none, starts the server
as a service, checks that it answers, and prints a **connection code** for your clients. Run it as
yourself, without `sudo`: the service uses your own config file and database, so todomux on the
server machine shows the same tasks as the clients, with no extra settings.

The first choice, every private network, suits most machines: the server can then be reached over
each private network the machine is on, those it joins later included, and refuses connections from
anywhere else.

The service starts again after a crash. On Linux it also starts with the machine, before anyone logs
in; if that needs a permission install can't get, it prints the command to run. On macOS it is a
launchd agent: it starts when you log in and stops when you log out, and it can only be set up or
changed while you are logged in at the Mac's screen, though also over SSH then. If the macOS firewall
is on, allow todomux to accept incoming connections. While the Mac sleeps, nothing reaches the server.

```sh
todomux serve code       # print the connection code again
todomux serve status     # is it running and answering, where, and is it up to date
todomux serve restart    # after editing the config file (todomux update restarts it too)
todomux serve uninstall  # stop and remove it, keeping your tasks and the token
```

In a script, `todomux serve status` exits 0 while the service is running, even if it doesn't answer
or refuses the token, and 1 if it isn't running or none is installed.

To change where it can be reached, run `todomux serve install` again: the token stays the same. In a
script, answer its question with `--listen private:8636` for every private network, or with one
address, such as `--listen 192.168.1.5:8636`.

The server's log is in `journalctl --user -u todomux` on Linux, and in `~/Library/Logs/todomux.log`
on macOS, where `serve install` and `serve restart` start a new file once it is over 10 MB. It says
which addresses sent a wrong token, at most once a minute for each, and which connected without being
a todomux client.

A bare port, as in `--listen :8636`, is refused, and so are `0.0.0.0:8636` and `[::]:8636`: the
server would then listen on every network the machine is on, public ones included.

The server's key is in `server.pem`, beside the default database. Clients know the server by it, so
if you lose that file they all need a new code.

#### By hand

To try the server out, or on a Linux without systemd, start it yourself:

1. Make a token, a long random string (todomux warns about one of fewer than 16 characters):

   ```sh
   openssl rand -hex 32
   ```

2. Put it in the config file (`todomux config path` says where that is), and let only yourself read
   the file, with `chmod 600`:

   ```json
   {
     "token": "the string you made"
   }
   ```

   The `TODOMUX_TOKEN` environment variable works too.

3. Start the server, for every private network the machine is on, or give it one address:

   ```sh
   todomux serve --listen private:8636
   ```

   Without `--listen`, only the server machine itself can reach it, on `127.0.0.1:8636`.

4. Print its connection code, in another terminal, with the same `--listen`:

   ```sh
   todomux serve code --listen private:8636
   ```

It runs until you press `ctrl+c`. You can use todomux on the server machine as usual meanwhile:
changes made there reach the clients too.

### On each client

1. Open `todomux`.
2. Press `:` for the command palette and choose **Connect to a server**.
3. Paste the connection code and press `enter`.

todomux checks the server, saves the code and shows the server's tasks. To change its address,
connect to another server, or go back to the tasks on this machine, choose **Server connection** in
the palette. Disconnecting removes the code; the tasks on this machine are as you left them.

You can also put the code in the config file yourself (`todomux config path` says where that is).
Let only yourself read the file then, with `chmod 600`:

```json
{
  "server": "todomux_…"
}
```

`todomux` and its commands, such as `todomux add`, now use the server. Whoever has the code can read and change all your
tasks, so copy it the way you would a password. `todomux config show` says which server it is for,
without showing it.

The code holds every address the server had when it was printed. todomux tries them all at once and
uses the first where it finds your server, so a laptop goes on working as it moves between networks.
If the server gets other addresses, or another token, run `todomux serve code` on it again.

To use this machine's own database for once, name its file with `--db`. The `TODOMUX_SERVER`
environment variable takes a code too, over the config file's.

Keep todomux at the same version everywhere: run `todomux update` on the server, and then on each
client, or have the clients [follow the server by themselves](#updating-by-itself). When a client
and the server are too far apart to work together, the client says which of the two to update. A
service updated some other way, such as with `install.sh` or `go install`, goes on running the old version until
you run `todomux serve restart`.

#### From before the connection code

Until todomux encrypted its connections, a client had the server's URL as `server`, and its `token`.
To move on:

1. On the server, update todomux, then run `todomux serve restart` and `todomux serve code`.
2. On each client, update todomux and open it: it asks for another code, so paste this one. `token` in
   the config file is then unused, and you can remove it.

The server's address and token stay as they were. To have it reached over every private network, run
`todomux serve install` on it and choose that, before `todomux serve code`.

### When the connection drops

What you were looking at stays on screen, the footer says `disconnected, retrying`, and todomux
reconnects by itself. You can move around and search meanwhile, but not change anything: there is no
offline editing. Text you were typing stays where it is, to save once you are connected again.

If the connection goes just as something is being saved, the footer may say that it *may not have
been saved*. todomux never sends a change again by itself, so look before you add a new task a
second time.

If something other than your server answers at its address, as on another network, nothing is sent to
it. If the server refuses the token, or the versions don't match, todomux stops trying and says why. Fix
that, then choose **Server connection** to connect again, with a new code if it is the token, or
**Update todomux** if this machine is the older one.

If the server can't be used when todomux starts, it says why and asks: try again, change the address,
connect with another code, or use the tasks on this machine, which removes the code. It never shows
this machine's tasks without being told to. `todomux add` and `todomux show` fail with the reason,
and say what to do about it.

### Starting from tasks you already have

The server starts from its own database, so to bring along the tasks on one of your machines, copy
that machine's database to the server before the first `todomux serve install` or `todomux serve`:

1. Close todomux on both machines. If the service is installed already, stop it on the server with
   `systemctl --user stop todomux`, or on macOS
   `launchctl bootout gui/$(id -u)/com.github.dsrosen6.todomux`.
2. Copy the database file (`todomux config path` on each machine says where it is) to the server's
   place for it. For example, from the machine with the tasks:

   ```sh
   ssh server mkdir -p .local/share/todomux
   scp ~/.local/share/todomux/todomux.db server:.local/share/todomux/todomux.db
   ```

   This replaces any database already there. If there is a `todomux.db-wal` file beside either
   database, todomux is still running, or didn't close properly: open and quit it once first.
3. Set the server up, or if the service was installed already, start it with
   `todomux serve restart`.

Only one machine's tasks can be brought along. Databases aren't merged: those on your other machines
stay as they are, unused while `server` is set.

### Who can read the database

Only you can read a database that todomux makes, its backups and any directory made for it. It also
takes other users' access away from one it finds at the default place. A database at a path you chose,
with `--db`, `db` or `TODOMUX_DB`, keeps the permissions it has, so you can share it on purpose.

### Backing up

While todomux or its server is running, don't copy the database file: recent changes may be in
another file beside it, and the copy could be incomplete or damaged. Let todomux make the copy, which
is safe at any time:

```sh
todomux backup                   # a dated file beside the database
todomux backup ~/tasks.db        # a file you name
```

It prints where the copy is, which only you can read. It doesn't replace a file that exists unless you
add `--force`, and even then not one that is open, nor the database itself. **Back up database** in the
app's `:` palette makes the dated copy too. On a client your tasks are on the server, so run
`todomux backup` there.

todomux never deletes these copies. The one it makes by itself before a new version changes the
database's format, `todomux.db.bak-v` and a number, is replaced by the next of its kind.

To restore a backup, close todomux and stop the server (`systemctl --user stop todomux` if it is
installed as a service, or on macOS `launchctl bootout gui/$(id -u)/com.github.dsrosen6.todomux`). Delete any `todomux.db-wal` and `todomux.db-shm` beside the database, and
put the backup in its place. Then start the server again, with `todomux serve restart` for the
service.

## License

todomux is available under the [MIT license](LICENSE).
