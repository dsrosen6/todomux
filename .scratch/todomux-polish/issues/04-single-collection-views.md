# 04: One collection per view

Context: [README](../README.md). Decided by Danny on 2026-12-16: drop multi-collection views, as in Notion. Grouping across areas is done with a column in one collection (a Select today, a Status type later). See "Danny's answers" at the end of `../todomux-mvp-build/questions.md`.

**What to build:** A view has exactly one source collection, and everything that existed only to support several sources goes.
- **Domain:** a view names one collection. Update `GLOSSARY.md` (View; remove or rewrite aligned-column terms) and any ADR that describes multi-source views. Replace the sources list with a single collection field.
- **Existing data:** views with several sources keep their first one. Do it with a goose migration or on read, whichever fits how view definitions are stored (JSON `definition` column). Filters, sorts and column entries that pointed at columns of the dropped sources go.
- **Service:** remove aligned-column operations and logic (`AddAlignedColumn`, `UpdateColumns`, the aligned parts of `DeleteColumns`, `ChangeColumnType` re-pointing to other members, `ViewColumn` membership) where nothing single-source needs them. Keep the `todotest` contract suite honest: delete multi-source cases, keep single-collection behaviour covered.
- **TUI:**
  - New view: pick type, then one collection (with `+ New collection…` in that list).
  - View settings: a `Collection` row instead of a multi-select Sources section. Changing it is allowed and drops filters, sorts and column entries that don't belong to the new collection (warn first if any would go).
  - Table: no Collection column; adding a column goes straight into the view's collection (no "All sources / one source" prompt); renames and deletes no longer list several collections.
  - Checklist: no ` · Collection` suffix.
  - Collection settings `C`: no "which collection?" step.
  - New tasks always go to the view's collection.
- Remove tests, goldens and notes that only covered multi-source behaviour.

**Blocked by:** None (can start immediately)

**Status:** in-progress

- [ ] A view has exactly one collection, in the domain, storage, service and UI
- [ ] Existing multi-source views open on their first source with stray references dropped
- [ ] No aligned-column code paths remain unless something single-source needs them
- [ ] Glossary and ADRs match
- [ ] `go vet ./...`, `go test -race ./...` and `sqlc diff` pass
