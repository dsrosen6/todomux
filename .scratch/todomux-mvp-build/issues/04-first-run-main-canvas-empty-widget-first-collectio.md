# 04: First run: Main canvas, empty widget, first collection

Spec: [todomux MVP](../../todomux-mvp/spec.md)

**What to build:** Bare `todomux` opens the TUI (Bubble Tea v2, alt screen, mouse cell motion). With no canvas, it creates `Main` holding one empty widget. With zero collections, the empty widget offers "+ New collection…": enter a name, and the service creates the collection (Title and Done only) plus a same-named Checklist view, which is assigned to the widget. The Checklist lists tasks read-only for now (no editing yet).

Covers:
- Service: views and canvases saved as whole objects (save/get/list), basic `QueryView` with no filter or sort (creation order), and `WidgetNode` with an optional ViewID
- TUI: the root model, the split-tree data structure with a single leaf, tmux-style chrome for one widget (title bar with name, type and count), the bottom status bar with tabs and hints, empty states ("No views yet", "No tasks yet · a to add", empty canvas), `q`/`ctrl+c` quit, `esc`
- the TUI resolves keys through the keymap engine from ticket 3
- the plain-text golden-snapshot helper (`-update` flag; colour off; 80×24 and 120×40)

**Blocked by:** 01, 03

**Status:** ready-for-agent

- [ ] `todomux` on a fresh database shows `Main` with an empty widget offering "+ New collection…"; creating `Groceries` shows a Checklist titled `Groceries`
- [ ] Restarting shows the same canvas and view (saved through the Service)
- [ ] Golden snapshots cover: empty canvas, empty widget with no views, empty Checklist
- [ ] Model-level `Update` tests drive the first-run flow over a real `local` service on temp SQLite
- [ ] The `todotest` suite covers view and canvas save/get/list and basic `QueryView`
- [ ] `tui` imports only `todo` (no `local`/`sqlite`)
