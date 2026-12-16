# 07: Only Title is required: Done becomes an ordinary column

Context: [README](../README.md). Decided by Danny on 2026-12-16: todomux should be general-purpose like Notion, where only the title is required. See "Danny's answers" and "Status design" at the end of `../todomux-mvp-build/questions.md`.

**What to build:**
- **Title** stays the one built-in column every collection has, but can be renamed (per collection). It can't be deleted or retyped.
- **Done** stops being built in. It becomes an ordinary Checkbox column: renamable, deletable, hideable, and nothing special in the domain. New collections (including the first-launch Inbox) get a Checkbox column named `Done` by default. A goose migration turns every existing collection's done flags into values of a new `Done` Checkbox column in that collection, and rewrites view filters, sorts, column entries and the hidden-Done entry that referred to the old built-in Done.
- **Check column per view.** Checklist and Table views get a "Check with" setting in View settings: none, or one of the collection's Checkbox columns. (Ticket 08 adds Status options to this list.) Migrated and new views default to the `Done` column when the collection has one.
  - Checklist: the box beside each title shows and toggles the check column; `space` toggles it. With no check column, the checklist shows titles without boxes and `space` does nothing (say so in a hint).
  - Table: `space` toggles a Checkbox cell under the cursor; on any other cell it toggles the view's check column (even if hidden). With none, it does nothing.
  - The done-styling (faint, struck through, green box) follows the check column.
- **CLI:** anything that reads or writes done (`add` flags, if any) goes through the collection's `Done` column or is removed; check and record.
- Update `GLOSSARY.md` (Done, Title, Check column) and ADRs as needed. Remove `todo.Task.Done`, `TaskPatch.Done`, `DoneColumnID` and similar special cases rather than keeping them alongside.
- Collection settings (`C`): Title renamable there; Done listed as a normal column.

**Blocked by:** 04 (one collection per view; both reshape views and columns across the service and TUI)

**Status:** ready-for-agent

- [ ] Title renamable, not deletable; Done is an ordinary Checkbox column, created by default
- [ ] Existing databases migrate without losing done state, filters or sorts
- [ ] Checklist and Table use the view's "Check with" column; no check column works
- [ ] No `Task.Done`-style special case remains in the domain
- [ ] `go vet ./...`, `go test -race ./...` and `sqlc diff` pass
