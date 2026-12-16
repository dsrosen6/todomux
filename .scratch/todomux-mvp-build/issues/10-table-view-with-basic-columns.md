# 10: Table view with basic columns

Spec: [todomux MVP](../../todomux-mvp/spec.md)

**What to build:** Users give a collection custom columns and edit them in a Table (spec: Collections and columns, Table widgets). Service: add, update (rename) and delete column; Text, Number and Checkbox values in `tasks.data` (spec encoding table); column name rules (unique ignoring case, Title/Done reserved, type changes rejected); deleting a column removes its values in the same transaction. TUI: Table view type with a header row and cell cursor (arrows); `enter`/`e` edits a cell; `space` toggles Checkbox and Done cells; `tab` while editing saves and moves right; `a` adds a task; `d` deletes with confirm; the `m` column menu with add, rename, delete. Number cells right-aligned. A view's type can be Table when chosen from "+ New view…".

**Blocked by:** 05

**Status:** ready-for-agent

- [ ] `todotest`: column CRUD, name rules, value round-trip for Text/Number/Checkbox, column delete removes values
- [ ] Model tests for cell navigation, editing, toggling and the `m` menu
- [ ] Golden snapshot of a Table with mixed column types
