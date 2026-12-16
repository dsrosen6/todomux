# Table column overflow

Type: grilling
Status: resolved

## Question

When a Table widget has more columns than fit, what does the MVP do? Keep the prototype's "hide the rest behind `+N›`" ([Prototype: canvas and widgets](09-prototype-canvas-widgets.md)), or add horizontal scrolling that follows the cell cursor? Also decide: how column widths are chosen (content-based, per-type defaults, user-resizable, and whether widths are saved on the View or the widget), whether Title is pinned while scrolling, and how a view's column order and visibility are set (in View settings or the `m` column menu).

## Answer

Settled by grilling with Danny on 2026-12-15. This replaces the prototype's "hide the rest behind `+N›`" from [Prototype: canvas and widgets](09-prototype-canvas-widgets.md).

### Overflow and pinning

- **Horizontal scrolling that follows the cell cursor.** The viewport moves one whole column at a time so the cursor's cell is always visible. `‹N` and `+N›` markers in the header row show how many columns are off-screen on each side. A column is only ever hidden because the user chose to hide it, never because the widget is narrow.
- **Done (`[ ]`) and Title are pinned on the left**, in that order, and don't scroll. When the widget is too narrow even for those two, Title is truncated with `…` first.

### Widths

- **Automatic only in the MVP.** Each column fits its content, measured over **every task in the view's result** (not just the rows on screen), so widths don't change as you scroll up and down. Per-type ranges:
  - Checkbox: 3
  - Date: 10, or 16 when it has a time
  - Number: right-aligned, up to 12
  - Select: up to 16
  - Text and Multi-select: up to 30, truncated with `…`
  - Title: takes the leftover space, at least 20
- User-resizable widths are out of scope. Seam: a `Width` field on the View's per-column entry (below), so it arrives without a data migration.

### Column order and visibility live on the View

- The View gains an ordered list of column entries, each a **column ID plus a `hidden` flag**. It is shared by every widget showing that View, following "Views are saved and shared". This adds to the View object in [Go package layout and service interface](03-package-layout-service-interface.md).
- An aligned column (one column across several source collections) takes its place from the first of its member column IDs that appears in the list. Because entries are keyed by ID, renaming a column keeps its place.
- Columns missing from the list (for example, newly added ones) appear at the end, visible.
- Hidden columns still work in filters and sorts.
- **Title is fixed**: it can't be hidden or moved. **Done can be hidden** (for a plain reference table) but always stays first when shown. While Done is hidden, `space` on a row does nothing.
- **Collection column**: a Table whose View has more than one source shows a read-only, virtual **Collection** column right after Title. It can be hidden and moved like any other column. A single-source View never shows it.

### Setting order and visibility

- The **`m` column menu** gains **move left**, **move right** and **hide** for the column under the cursor, next to the existing add, rename, delete and sort. Move and hide are greyed out for Title, and move is greyed out for Done.
- The **View settings overlay (`v`)** gains a **Columns** section listing every column, with a show/hide toggle and reordering. It's the only place to unhide a column, because the cursor can't reach a hidden one.

### Column menu in multi-collection views

- **Add** asks which source collection to add the column to, including an "All sources" option that creates a matching column in each. "All sources" skips any source that already has a column with that name and type, and fails if a source has that name with a different type. The error names that collection.
- **Rename** and **delete** on an aligned column apply to every member column, after a confirm that names the collections affected.
- Rename is all-or-nothing: if any member's collection already uses the new name (ignoring case), nothing is renamed and the error names that collection.

## Comments

- Amended by [Collection and view management in the TUI](15-collection-view-management.md): deleting a column (or every member of an aligned column) also removes filter conditions, sorts and column entries that reference it, in the same transaction.
