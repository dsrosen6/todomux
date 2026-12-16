# 02: Inbox-first launch, "Show as" and continuous add

Context: [README](../README.md). Reference behaviour: the prototype's scene 1 (`go run ./prototype/chrome`) and the `v` picker.

**What to build:**
- **First launch.** When the database has no collections and no canvases, todomux creates a collection called `Inbox`, a Checklist view called `Inbox` showing it, and a canvas holding that one widget, then opens it. The user can press `a` and type straight away. The empty checklist says `Nothing here yet` and `press a to add your first task`, centred.
- **Empty widgets** (after a split, or a closed view) ask about the look first: the list offers the existing views, then `+ New view…`. Creating a view asks for the view type (Checklist, Table, Number) and then its source collections, where `+ New collection…` is one of the choices. The direct `+ New collection…` shortcut that turned the pane into a checklist goes.
- **Show as.** View settings (`v`) gets a `Show as` row at the top that switches the view between Checklist, Table and Number in place, keeping its sources, filters and sorts. Switching to Number starts on the count of tasks. The `▾` tag in the header is the visual cue for this; clicking it opens view settings on that row.
- **Continuous add.** In Checklist and Table, `enter` on a new task saves it and opens the next new-task row straight away. `esc` stops adding (an empty draft is discarded). Hints while adding: `enter save & next · esc stop adding`.
- `todomux add` is unchanged: before the TUI has ever run there are no collections, and it keeps its existing error message.

**Blocked by:** 01 (header tag and footer hints come from the new chrome)

**Status:** ready-for-agent

- [ ] A fresh database opens to an empty Inbox checklist on a canvas, ready for `a`
- [ ] An empty widget offers existing views and `+ New view…` (type, then sources, including `+ New collection…`)
- [ ] View settings can switch view type in place; the header tag follows
- [ ] `enter` while adding saves and opens the next draft; `esc` ends adding
- [ ] Tests cover first launch, the new-view flow, type switching and continuous add; `go vet ./...` and `go test -race ./...` pass
