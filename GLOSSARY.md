# todomux

A terminal app for keeping tasks in user-defined collections and laying out several live views of them side by side on a canvas.

## Data

**Collection**:
A user-created set of tasks sharing one schema of columns.
_Avoid_: Database, list, board, table

**Task**:
One row in a collection. Every task has a Title and a Done state, plus a value for each of its collection's custom columns.
_Avoid_: Item, row, record, entry

**Column**:
A typed field defined on a collection. Title and Done are built-in columns present on every collection; all others are custom.
_Avoid_: Property, field, attribute

**Relation**:
A column whose values point at tasks in another collection.
_Avoid_: Link, reference

## Presentation

**View**:
A named, saved way of looking at tasks: a view type, one or more source collections, and its filters and sorts.
_Avoid_: Query, perspective, saved search

**Filter**:
A View's list of conditions, each testing one column with an operator, joined by a single AND/OR choice.
_Avoid_: Query, criteria, rule

**Relative date**:
A date in a filter given relative to today (e.g. "today", "next week") rather than as a fixed day.
_Avoid_: Dynamic date, smart date

**Aligned column**:
In a View with several source collections, the columns from different collections that share a name (ignoring case) and type, shown and edited as one column.
_Avoid_: Merged column, shared column, union column

**View type**:
How a view renders its tasks: Checklist, Table, or Number.
_Avoid_: Layout, mode, display

**Widget**:
A region on a canvas that shows one view.
_Avoid_: Pane, module, tile, window

**Empty widget**:
A widget that has no view yet. It offers the existing views, or a new one, to fill it.
_Avoid_: Placeholder, blank pane

**Canvas**:
A named arrangement of widgets that the user switches between.
_Avoid_: Workspace, dashboard, screen, layout

## Input

**Action**:
A named operation the user can trigger, such as splitting a widget or toggling a task's Done state. Keys, mouse clicks and help all refer to actions by name.
_Avoid_: Command, shortcut, handler

**Binding**:
A key, or sequence of keys, assigned to an action in a given context.
_Avoid_: Shortcut, hotkey, mapping

**Keymap**:
A complete, named set of bindings the user selects as a whole, such as the standard keymap or a future vim keymap.
_Avoid_: Key scheme, key profile, layout
