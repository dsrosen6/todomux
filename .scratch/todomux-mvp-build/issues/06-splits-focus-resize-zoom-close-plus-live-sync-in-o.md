# 06: Splits, focus, resize, zoom, close, plus live sync in one process

Spec: [todomux MVP](../../todomux-mvp/spec.md)

**What to build:** Users build layouts, and widgets stay in sync (spec: TUI canvas, Events and live sync).
- `ctrl+w |` and `ctrl+w -` split the focused widget, creating an empty widget that lists existing views (plus "+ New view…", which picks sources; "+ New collection…" still available). `enter` assigns; `esc` leaves it empty; empty widgets are saved.
- Directional focus with `ctrl+w` arrows; `tab`/`shift+tab` cycle; `ctrl+w shift+arrows` resize by 5% on the nearest matching ancestor split; mouse click focuses; dragging a divider resizes; the wheel scrolls; `ctrl+w z` zoom; `ctrl+w x` close with confirm (the view is kept); the pending-prefix indicator.
- Chrome: shared 1-cell dividers; focused title bar coloured; the title bar drops type and count first when narrow; chrome drawing and divider hit-testing behind a per-style renderer.
- `Subscribe(ctx)` with invalidation events, a per-subscriber buffer, `Resync` on overflow, close on ctx cancel; the TUI bridges events into messages, and a widget re-queries when an event touches its view or sources.

**Blocked by:** 05

**Status:** ready-for-agent

- [ ] Two widgets showing the same view: toggling a task in one updates the other (model test over real `local`)
- [ ] `todotest` covers events for each mutation, `Resync` on overflow, and channel close on cancel
- [ ] Model tests: split, directional focus, resize keys, mouse drag on a divider, zoom, close and empty-widget assign
- [ ] Golden snapshots: a 3-widget layout (focused and unfocused) and zoom
