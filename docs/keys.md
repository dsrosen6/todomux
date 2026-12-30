# Keys

`?` in the app lists the keys that work where you are. To change them, add `keys` to the config file,
which `todomux config path` finds for you:

```json
{
  "keys": {
    "task.delete": ["delete", "X"],
    "canvas.split-right": ["ctrl+w v"],
    "cursor.top": ["home", "g g"],
    "trash.open": ["T"],
    "widget.zoom": []
  }
}
```

Each entry is the name of an action, from [the list below](#actions), with a list of keys. Here
`delete` and `X` both delete a task, `ctrl+w` and then `v` splits a widget, `home` and `gg` both go to
the top, `T` opens the Trash, which has no key otherwise, and zooming has no key any more.

- **An entry replaces all of the action's keys.** Name those you want to keep, as `delete` and
  `home` are above. An empty list leaves the action without a key.
- **It goes on top of the keymap you chose**, `standard` or `vim`. What you leave out keeps its keys
  from there.
- **It counts everywhere the keymap has the action.** An action with several rows in the list, such as
  `cursor.up`, gets the new keys in every one of those places.

An open todomux takes a change to the file within a second or two. `keys` can't be set in the Settings
menu or by an environment variable.

## Writing a key

- A character is itself: `a`, `A`, `/`, `|`. A capital is `A`, and case counts. Don't write
  `shift+a`: todomux accepts it without a word, but terminals send `A`, so it never works.
- Other keys have names, in lower case: `enter`, `esc`, `tab`, `space`, `backspace`, `insert`, `delete`,
  `up`, `down`, `left`, `right`, `home`, `end`, `pgup`, `pgdown`, and `f1` to `f63`.
- `ctrl`, `alt`, `shift`, `meta`, `hyper` and `super` go in front with a `+`: `ctrl+n`, `shift+left`,
  `ctrl+shift+up`.
- Keys pressed one after the other have a space between them: `ctrl+w v`, `g g`. The app shows letters
  pressed that way together, as `gg`. The next key has to follow within a second. It can
  take as long as you like after a key that starts only Canvas actions, such as `ctrl+w`, and after one
  that starts deleting or copying tasks up to another (`task.delete-down`, `task.copy-to-top` and the
  like), such as `d` and `y` in the vim keymap.

Not every terminal passes on every key, and tmux and other multiplexers keep some for themselves. If a
key does nothing, try another.

## What can't be bound

- **A key that another action has in the same place.** To use it, give the other action different keys
  as well. Two actions can swap keys that way.
- **A key that starts a longer one in the same place**, or the other way around: with `g g` bound, `g`
  can't be.
- **A key that isn't written as above**, such as `ctlr+n` or `Enter`.

todomux ignores an entry with such a key, all of it, and tells you so, as it does with
[any mistake in a setting](../README.md#use). The action then keeps the keys it had, less any that
another entry has taken. When two entries want the same key, the one whose action comes first in the
alphabet gets it. A name that isn't in the list is ignored and reported too.

Two things are not mistakes, so todomux says nothing about them:

- **The same key in different places.** The closer place counts: on a Checklist, its own keys come before
  those of Rows, then Every view, Canvas, Main screen and Everywhere. So a key for `cursor.down`
  that a Checklist has for something else does nothing new there.
- **A character, or `space`, where you type.** There it stays text, also as the first of several keys.
  An action that is only for typing, such as `edit.save`, needs a key such as `ctrl+s`.

## Quitting and going back

`q` and `ctrl+c` have two actions: `app.quit` on the main screen, and `app.cancel` everywhere else, where
they go back as `esc` does. So the keys you give `app.quit` quit from the main screen only, and do
nothing in a window, a menu or a field. With `"app.quit": ["Q"]`, `Q` quits, and `q` and `ctrl+c` still go
back, but never quit.

To use `q` for another action that applies everywhere, such as `help.open`, take it from both: give
`app.quit` other keys, and set `"app.cancel": ["esc", "ctrl+c"]`.

## Actions

Where an action applies is in the words that `?` uses for it. Rows are those of a Checklist, a Table and
every list in a menu or dialog. Canvas is everywhere but in a window over the canvas and where
you type: in a Table's column menu, for one, its keys still work. Main screen is the canvas with no window,
menu or field open, and the Server connection window when todomux starts and can't use its server. An
action has a row for each place where its keys differ. Those with no key wait for you to give them one: the vim keymap has keys for
some, and `:` finds others, such as the Trash, by name.

<!-- Written by go test ./internal/tui -run TestKeysPage -update -->

Places where you type: Command palette, Filtering options, Server connection, Search, Editing, Editing lines of text.

| Action | Does | Where | Standard keys |
|---|---|---|---|
| `app.quit` | quit | Main screen | `q`, `ctrl+c` |
| `app.cancel` | cancel | Command palette, Filtering options, Server connection | `esc`, `ctrl+c` |
| `app.cancel` | cancel | Everywhere | `esc`, `q`, `ctrl+c` |
| `help.open` | help | Everywhere | `?` |
| `widget.focus-next` | focus next widget | Everywhere | `tab` |
| `widget.focus-prev` | focus previous widget | Everywhere | `shift+tab` |
| `app.undo` | undo | Everywhere | `u` |
| `app.redo` | redo | Everywhere | `ctrl+r` |
| `canvas.split-right` | split right | Canvas | `ctrl+w \|` |
| `canvas.split-below` | split below | Canvas | `ctrl+w -` |
| `widget.focus-left` | focus left | Canvas | `shift+left`, `H` |
| `widget.focus-right` | focus right | Canvas | `shift+right`, `L` |
| `widget.focus-up` | focus up | Canvas | `shift+up`, `K` |
| `widget.focus-down` | focus down | Canvas | `shift+down`, `J` |
| `widget.resize-left` | resize left | Canvas | `ctrl+w shift+left` |
| `widget.resize-right` | resize right | Canvas | `ctrl+w shift+right` |
| `widget.resize-up` | resize up | Canvas | `ctrl+w shift+up` |
| `widget.resize-down` | resize down | Canvas | `ctrl+w shift+down` |
| `widget.narrower` | narrower | Canvas | no key |
| `widget.wider` | wider | Canvas | no key |
| `widget.shorter` | shorter | Canvas | no key |
| `widget.taller` | taller | Canvas | no key |
| `canvas.even-out` | even out widgets | Canvas | `ctrl+w =` |
| `widget.close` | close widget | Canvas | `ctrl+w x` |
| `widget.zoom` | zoom widget | Canvas | `z` |
| `canvas.new` | new canvas | Canvas | `ctrl+w c` |
| `canvas.next` | next canvas | Canvas | `]` |
| `canvas.prev` | previous canvas | Canvas | `[` |
| `canvas.picker` | canvases | Canvas | `ctrl+w s` |
| `canvas.rename` | rename canvas | Canvas | `ctrl+w r` |
| `canvas.move-left` | move canvas left | Canvas | `ctrl+w [` |
| `canvas.move-right` | move canvas right | Canvas | `ctrl+w ]` |
| `canvas.lock` | lock or unlock canvas | Canvas | no key |
| `manager.open` | collections | Canvas | `M` |
| `settings.open` | settings | Canvas | `,` |
| `server.open` | server connection | Canvas | `ctrl+w S` |
| `assistant.open` | connect an assistant | Canvas | no key |
| `app.update` | update todomux | Canvas | no key |
| `app.backup` | back up database | Canvas | no key |
| `app.about` | about todomux | Canvas | no key |
| `palette.open` | command palette | Canvas | `:` |
| `trash.open` | trash | Canvas | no key |
| `view.settings` | view settings | Every view | `v` |
| `collection.settings` | collection settings | Every view | `C` |
| `view.lock` | lock or unlock view | Every view | no key |
| `cursor.up` | up | Command palette | `up`, `ctrl+p` |
| `cursor.up` | up | Search, Filtering options | `up` |
| `cursor.up` | up | Server connection | `up`, `shift+tab` |
| `cursor.up` | up | Rows | `up`, `k` |
| `cursor.down` | down | Command palette | `down`, `ctrl+n` |
| `cursor.down` | down | Search, Filtering options | `down` |
| `cursor.down` | down | Server connection | `down`, `tab` |
| `cursor.down` | down | Rows | `down`, `j` |
| `cursor.top` | top | Filtering options, Rows | `home` |
| `cursor.bottom` | bottom | Filtering options, Rows | `end` |
| `cursor.page-up` | page up | Command palette, Filtering options, Rows | `pgup` |
| `cursor.page-down` | page down | Command palette, Filtering options, Rows | `pgdown` |
| `cursor.half-page-up` | half a page up | Rows | no key |
| `cursor.half-page-down` | half a page down | Rows | no key |
| `cursor.row` | go to row | Rows | no key |
| `list.select` | select | Command palette, Filtering options, Server connection, Rows | `enter` |
| `list.select` | select | Themes, Options and statuses, Choosing | `enter`, `space` |
| `task.add` | add task | Checklist, Table | `a` |
| `task.delete` | delete task | Task page, Selected tasks, Checklist, Table | `d`, `delete` |
| `task.delete-down` | delete down | Checklist, Table | no key |
| `task.delete-up` | delete up | Checklist, Table | no key |
| `task.delete-to-top` | delete to the top | Checklist, Table | no key |
| `task.delete-to-bottom` | delete to the bottom | Checklist, Table | no key |
| `task.toggle-check` | toggle done | Checklist | `space` |
| `task.edit` | edit title | Checklist | `enter`, `e` |
| `edit.start` | edit at the start | Checklist, Table, Task page | no key |
| `edit.end` | edit at the end | Checklist, Table, Task page | no key |
| `edit.clear` | clear and edit | Checklist, Table, Task page | no key |
| `task.open` | open task | Checklist, Table | `o` |
| `task.open-link` | open link | Task page, Checklist, Table | `x` |
| `clipboard.copy` | copy to clipboard | Connecting an assistant | `y`, `enter` |
| `clipboard.copy` | copy to clipboard | Task page, Selected tasks, Checklist, Table | `y` |
| `task.copy-down` | copy tasks down | Checklist, Table | no key |
| `task.copy-up` | copy tasks up | Checklist, Table | no key |
| `task.copy-to-top` | copy tasks to the top | Checklist, Table | no key |
| `task.copy-to-bottom` | copy tasks to the bottom | Checklist, Table | no key |
| `task.put` | put tasks below | Checklist, Table | no key |
| `task.put-above` | put tasks above | Checklist, Table | no key |
| `task.select` | select tasks | Checklist, Table | `s` |
| `selection.end` | end selection | Selected tasks | `esc`, `s` |
| `field.edit` | edit field | Task page | `enter`, `e` |
| `overlay.size` | change size | Task page, Collection browser | `z` |
| `cell.left` | left | Table | `left`, `h` |
| `cell.left` | left | Resizing columns | `shift+tab` |
| `cell.right` | right | Table | `right`, `l` |
| `cell.right` | right | Resizing columns | `tab` |
| `cell.first` | first column | Table | no key |
| `cell.last` | last column | Table | no key |
| `cell.edit` | edit cell | Table | `enter`, `e` |
| `cell.toggle` | toggle checkbox | Task page, Table | `space` |
| `column.menu` | column menu | Table | `m` |
| `column.narrow` | narrow column | Table | `<` |
| `column.narrow` | narrow column | Resizing columns | `left`, `h` |
| `column.widen` | widen column | Table | `>` |
| `column.widen` | widen column | Resizing columns | `right`, `l` |
| `column.auto-width` | automatic width | Table, Resizing columns | `=` |
| `column.resize` | resize columns | Table | no key |
| `column.narrow-more` | narrow by 5 | Resizing columns | `shift+left` |
| `column.widen-more` | widen by 5 | Resizing columns | `shift+right` |
| `column.resize-done` | done resizing | Resizing columns | `enter`, `esc` |
| `column.pin` | pin or unpin | View settings | `p` |
| `column.wrap` | wrap | View settings | `w` |
| `column.change-type` | change type | Collection settings | `t` |
| `column.options` | options, or past dates as overdue | Collection settings | `o` |
| `item.rename` | rename | Collections, Canvases, Options and statuses, Collection settings | `r` |
| `item.delete` | delete | Collections, Canvases, Trash, View settings, Options and statuses, Collection settings | `d`, `delete` |
| `item.restore` | restore | Trash | `enter` |
| `trash.empty` | empty trash | Trash | `E` |
| `item.add` | add | Collections, Canvases, View settings, Options and statuses, Collection settings | `a` |
| `item.toggle` | toggle | View settings, Options | `space` |
| `item.filter` | search | Settings, Collections, Help, Canvases, Trash, Options and statuses, Lists to choose from, Collection settings, Checklist, Table | `/` |
| `search.next` | next match | Checklist, Table | no key |
| `search.previous` | previous match | Checklist, Table | no key |
| `item.move-up` | move up | Collections, Canvases, View settings, Options and statuses, Collection settings | `shift+up` |
| `item.move-down` | move down | Collections, Canvases, View settings, Options and statuses, Collection settings | `shift+down` |
| `option.color` | color | Options and statuses | `c` |
| `setting.cycle` | change value | Settings | `enter`, `space` |
| `choice.prev` | previous choice | Settings, View settings | `left`, `h` |
| `choice.next` | next choice | Settings, View settings | `right`, `l` |
| `config.remove-lines` | remove bad lines | Config problems | `d`, `delete` |
| `confirm.yes` | yes | Confirm | `y` |
| `confirm.no` | no | Confirm | `n` |
| `edit.save` | save | Editing, Search | `enter` |
| `edit.save` | save | Editing lines of text | `ctrl+s`, `esc` |
| `edit.save-next` | save and next | Editing | `tab` |
| `edit.leave` | save and stop | Editing | no key |
| `edit.cancel` | cancel edit | Editing, Search | `esc`, `ctrl+c` |
| `edit.cancel` | cancel edit | Editing lines of text | `ctrl+c` |
| `edit.delete-word` | delete word | Editing, Editing lines of text, Command palette, Search, Filtering options, Server connection | `ctrl+w` |
| `edit.delete-to-start` | delete to line start | Editing, Editing lines of text, Command palette, Search, Filtering options, Server connection | `ctrl+u` |

<!-- End of what the test writes -->
