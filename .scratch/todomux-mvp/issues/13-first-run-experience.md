# First-run experience

Type: grilling
Status: resolved

## Question

What does someone see the first time they run `todomux` with no database? Decide: whether a sample collection, view and canvas are created (and how they're removed), or the user starts from an empty canvas; how the first collection gets created from the TUI (the "+ New view…" path in an empty widget, per [Prototype: canvas and widgets](09-prototype-canvas-widgets.md), may need to create a collection too); what the empty canvas, empty widget and empty-collection states say; and how `todomux add` behaves before any collection exists ([CLI command surface](08-cli-commands.md)).

## Answer

- **Start empty.** No sample collection, view or tasks. On-screen hints do the teaching.
- **First launch makes one canvas.** When no canvas exists, the TUI creates a canvas named `Main` holding one **empty widget**, so the first screen is the empty widget's view list. There is always at least one canvas: deleting the last one leaves a fresh empty `Main`.
- **First collection from the empty widget.** With zero collections, the empty widget lists **"+ New collection…"** above "+ New view…". It asks only for a name, then creates the collection (Title and Done only), a Checklist view with the same name, and assigns that view to the widget. Custom columns come later from a Table view. Once a collection exists, "+ New view…" picks source collections, and that picker also offers "+ New collection…".
- **Empty states** (key names always come from the active keymap):
  - Empty canvas: "ctrl+w | to add a widget" (unchanged from the prototype).
  - Empty widget with no views: "No views yet", with the create options above.
  - Checklist/Table over a collection with no tasks: "No tasks yet · a to add".
  - Tasks exist but the filter hides them all: "No tasks match this view's filter".
  - Number: `0` for count/sum; `–` for avg/min/max with no values.
  - Status bar always shows `? help`. No welcome screen.
- **`todomux add` with zero collections** still errors, reworded: `no collections yet: run todomux to create one`. No implicit `Inbox`. Amends [CLI command surface](08-cli-commands.md).
- **Database creation.** When the database file is missing, `sqlite.Open` creates parent directories and the file silently. The pre-migration `VACUUM INTO` backup is skipped for a new database or one at schema version 0. Amends [Schema migrations](11-schema-migrations.md).

Surfaced: renaming and deleting collections and views from the TUI is not covered by any ticket, so it became [Collection and view management in the TUI](15-collection-view-management.md).
