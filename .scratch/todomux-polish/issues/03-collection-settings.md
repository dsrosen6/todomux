# 03: Collection settings page

Context: [README](../README.md). Reference behaviour: the prototype's `C` page (`go run ./prototype/chrome 2`, then `tab`, `C`), function `settingsPage`.

**What to build:** A collection has one home for its name and columns.
- **Opening it.** `C` on a focused widget opens the settings of its view's source collection. A view with several sources first asks which collection. In the manager (`ctrl+w m`), `enter` on a collection opens the same page. Add `C` to the help and hints; it must be rebindable like every other action (new context/action in the keymap).
- **Layout** (a rounded modal titled `<collection> · collection settings`):
  - `Name` row: `enter` renames the collection.
  - `COLUMNS`: every column with a type icon (`Aa` text, `#` number, `◷` date, `☑` checkbox, `▾` select, `≡` multi-select) and its type. Title and Done are listed as `built-in` and can't be changed.
  - `+ Add column`: name, then type from a list. Select and Multi-select then ask for their options, and Date asks whether it has a time, reusing the editors the Table column menu already has.
  - On a custom column: `enter` renames, `t` changes type, `d` deletes after a warning that names the column and says its values go from every task.
  - `SHOWN IN`: every view that uses this collection, with the canvases it is on (or `not on a canvas`).
  - Key hints at the bottom of the modal; `esc` closes.
- **Changing a type.** The service refuses a type change today. Add a service operation that changes a column's type in one transaction: it clears the column's values from every task and removes view filter conditions and sorts that refer to it, and clears a Number view's column that refers to it (as deleting a column does), keeping the column's ID and its place in each view. Cover it in the `todotest` contract suite. The UI warns before doing it.
- **Column order.** Columns are ordered per view, not per collection, so this page lists them in creation order with no reordering. Reordering stays in view settings.
- The Table column menu (`m`) stays as the quick way to add or edit a column from a table.

**Blocked by:** 01 (modal style)

**Status:** ready-for-agent

- [ ] `C` on a widget and `enter` on a collection in the manager both open the page
- [ ] Rename collection; add, rename, retype and delete custom columns; built-ins are read-only
- [ ] The type change is a service operation covered by `todotest`, and the UI confirms first
- [ ] Shown-in lists every view using the collection and its canvases
- [ ] Tests cover the page's flows; `go vet ./...`, `go test -race ./...` and `sqlc diff` pass
