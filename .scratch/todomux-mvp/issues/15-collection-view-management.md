# Collection and view management in the TUI

Type: grilling
Status: resolved

## Question

How does a user rename and delete collections and views from the TUI? [First-run experience](13-first-run-experience.md) covers creating them (the empty widget's "+ New collection…" / "+ New view…") and [Keymap design](06-keymap-design.md) gives `v` View settings, but nothing covers the rest. Decide: where rename/delete live (inside View settings, a collection picker, a dedicated manager overlay, or a canvas-level action); what deleting a collection does to views that use it as a source (drop it from multi-collection views, delete single-source views, or block until they're changed) and to widgets showing a deleted view (they become empty widgets?); what the confirms say; and whether a view no widget shows can be found and deleted.

## Answer

Settled by grilling with Danny on 2026-12-15.

### Where rename and delete live

- **Manager overlay on `ctrl+w m`**, with two sections: **Views** and **Collections**. Row actions: `r` rename, `d` delete (confirm), and `enter` on a view assigns it to the focused widget. Each view row shows its view type, its sources, and how many widgets use it (`unused` when none).
- **View settings (`v`)** stays the main place to rename the current view (its name field). It also gains a **"Delete view…"** entry.
- Collections are renamed and deleted only in the manager.
- **Canvas deletion** lives in the `ctrl+w s` canvas picker as `d`. Canvases are not in the manager. Deleting a canvas removes only its layout: its views are kept. Deleting the last canvas leaves a fresh empty `Main`, as in [First-run experience](13-first-run-experience.md).

### Deleting a collection

One service transaction (`DeleteCollection`) does all of this:
- deletes the collection's tasks and columns;
- removes the collection as a source from multi-source views;
- deletes views whose only source it was;
- turns widgets showing a deleted view into **empty widgets**, on every canvas.

**A view always has at least one source.** View settings won't remove the last one: delete the view instead. Nothing ever blocks until the user changes something first.

### Dangling column references

When a column disappears, whether through a collection delete or a column delete from the `m` menu, the service removes the filter conditions, sorts and per-column entries that reference it, in the same transaction. For an aligned column, references go only when its last member column is gone. Without this, a filter on a removed column would silently match nothing.

### Deleting a view

`DeleteView` clears the view from every widget on every canvas, in the same transaction, and emits canvas events so other processes update live. Those widgets become empty widgets.

### Confirms

Each confirm states its consequences with counts. Key names come from the active keymap.
- View: `Delete view "Today"? 2 widgets on 2 canvases will be emptied. y/n`
- Collection: `Delete collection "Work"? 42 tasks deleted · views deleted: Work, Work table · removed from: Everything · 3 widgets emptied.`
  - **A collection that has tasks needs its name typed to confirm.** An empty collection gets a plain y/n.
- Canvas: `Delete canvas "Main"? Views are kept. y/n`

The TUI works out these consequences from `ListViews` and `ListCanvases`. `ListCollections` returns each collection's task count, so no extra service method is needed.

### Names

- **View names are unique, ignoring case**, as collection names already are.
- Duplicating a view names the copy `<name> copy`, then `<name> copy 2`, and so on.
- Renaming a collection does not rename the view created with it.
