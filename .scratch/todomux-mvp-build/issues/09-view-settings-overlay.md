# 09: View settings overlay

Spec: [todomux MVP](../../todomux-mvp/spec.md)

**What to build:** `v` in every view type opens View settings (spec: Views): rename (view names unique ignoring case), view type, sources (multi-select of collections; at least one is required), a shared-usage line ("shown in N widgets on M canvases"), "Duplicate view" (named `<name> copy`, then `copy N`), and "Delete view…" with the confirm `Delete view "X"? N widgets on M canvases will be emptied. y/n`. `DeleteView` empties widgets on every canvas in the same transaction, with canvas events. Leaves clear placeholders where later tickets add Filter, Sort, Number and Columns sections.

**Blocked by:** 06

**Status:** ready-for-agent

- [ ] `todotest`: view name uniqueness, at least one source, duplicate naming, `DeleteView` empties widgets on all canvases and emits events
- [ ] Model tests for rename, duplicate and delete through the overlay; golden snapshot of the overlay
