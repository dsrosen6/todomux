# 09: Default values per collection (like Notion templates)

Context: [README](../README.md). Decided by Danny on 2026-12-16: defaults belong to the collection, not to each column. Notion does this with a default page template; here the user fills in what a new task's fields start as.

**What to build:**
- Each collection has a **default task**: a value (or empty) for each custom column. Title has no default.
- Edited from collection settings (`C`), in a `NEW TASKS START WITH` section listing each custom column and its default, edited with the same editors as Table cells (dates accept words like `today`; a relative word is stored as relative and resolved when the task is created, so `today` means the creation day — record how this is stored).
- Every way of creating a task (Checklist add, Table add, `todomux add`) applies the collection's defaults first; values typed while adding (Table draft) override them.
- Deleting or retyping a column drops its default; renaming keeps it; deleting a Select option or Status that is a default clears that default.
- Ticket 08's "unticking" in a Status check column uses the collection's default status when it is in another category; record the rule.
- Contract tests in `todotest`.

**Blocked by:** 07 (column model). Can run beside 08; if 08 is merged first, include Status defaults; otherwise 08 adds them.

**Status:** ready-for-agent

- [ ] Collection settings edits defaults; new tasks from every path start with them
- [ ] Relative date defaults resolve at creation
- [ ] Column/option changes keep defaults consistent
- [ ] `go vet ./...`, `go test -race ./...` and `sqlc diff` pass
