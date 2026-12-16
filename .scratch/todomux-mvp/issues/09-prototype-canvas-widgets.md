# Prototype: canvas and widgets

Type: prototype
Status: resolved
Blocked by: 02, 03

## Question

How should the canvas and widgets look and behave: splitting, focus indication, mouse resizing, and the Checklist/Table/Number view types? Build a rough throwaway TUI to react to.

## Comments

- From [Keymap design](06-keymap-design.md): use the standard keymap there: `ctrl+w` prefix for canvas actions (`|`/`-` split, arrows focus, shift+arrows resize, `z` zoom), `tab` cycles focus, `v` view settings. Mouse clicks map to the same named actions.

## Answer

**Prototype:** throwaway branch `prototype/canvas-widgets` (deleted 2026-12-16, last commit 3861372) (local only, never merged). To run it: `git worktree add /tmp/proto prototype/canvas-widgets && go -C /tmp/proto/internal/tui/canvasprototype run .`. It's a Bubble Tea v2 TUI with three chrome variants (A Boxed, B tmux panes, C Header bars), splitting, focus, mouse divider dragging, and Checklist/Table/Number widgets over shared in-memory tasks.

### Verdict

- **Chrome: B (tmux panes) for the MVP.** Widgets share 1-cell divider lines and each has a one-row title bar (view name on the left; view type and task count on the right). The focused widget's title bar is coloured (green in the prototype). Canvas tabs and contextual key hints sit in a tmux-style status bar on the bottom line.
  - The **Boxed style (A) is out of scope** as a later `widget_style: tmux | boxed` setting. Seam: chrome drawing and divider hit-testing sit behind one small per-style renderer, so layout (the split tree → rectangles) doesn't change.
- **Focus indication: colour only by default.** New setting `dim_unfocused` (bool, default `false`) also dims the content of unfocused widgets.
- **Number widget: big block digits by default** (3 rows tall, shown when the widget has room; otherwise plain). New setting `number_style: big | plain`, default `big`.
  - **Terminal-sized text (Kitty text-sizing protocol, OSC 66) is out of scope.** It would add `number_style: scaled` and `auto` (use scaled text when a startup probe succeeds: print scaled text, ask for the cursor position, check it moved by the scaled width). Probed in Rex (libghostty) on 2026-12-15: OSC 66 is dropped, so the cursor doesn't move. Ghostty parses it but doesn't render it yet ([ghostty#10333](https://github.com/ghostty-org/ghostty/issues/10333)); Kitty 0.40+ supports it.
- **Table overflow:** hiding columns that don't fit behind a `+N›` header marker is acceptable for now. The full design is in [Table column overflow](12-table-column-overflow.md).
- **Splitting creates an empty widget.** `ctrl+w |` / `ctrl+w -` immediately places and focuses an **empty widget** whose body lists existing views plus "+ New view…". `enter` assigns one; `esc` leaves it empty. Empty widgets are saved with the canvas (`WidgetNode.ViewID` becomes optional). This replaces "a new split prompts to pick or create a view" from [Keymap design](06-keymap-design.md).
- **No function keys in default bindings**: macOS takes F1–F12 first. This extends the legacy-terminal rule in [Keymap design](06-keymap-design.md). Users may still remap to F keys.
- **Narrow widgets:** the right-hand title label (type · count) disappears first, so the view name keeps its space for as long as possible before it's truncated.

### Confirmed as built (no objections raised)

- Directional focus with `ctrl+w` arrows; `tab` cycles; `shift+arrows` resize the nearest ancestor split by 5%; `z` zoom shows ZOOM in the title bar; closing the last widget leaves an empty canvas with a "ctrl+w | to add a widget" hint.
- Mouse: click focuses; click `[ ]` toggles; click a cell selects; dragging a divider resizes; wheel moves the cursor; clicking a tab switches canvas.
- Checklist: unfocused widgets keep a faint `›` cursor marker; done tasks are faint and struck through; multi-collection checklists show `· Collection` after the title.
- Table: a header row; a reverse-video cell cursor; done rows faint.
- Live sync was visible: toggling a task updated every widget showing it (including two widgets on the same view) and the Number widgets.
