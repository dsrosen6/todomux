# 08: Status column type

Context: [README](../README.md). Designed with Danny on 2026-12-16 ("Status design" at the end of `../todomux-mvp-build/questions.md`). Like Notion's Status, but categories are customisable.

**What to build:** a new column type, Status.
- **Shape.** Each Status column owns an ordered list of **categories**; each category owns an ordered list of **statuses**. A task's value is one status (or empty).
- **Defaults for a new Status column:** categories `Not started` (status `To do`), `In progress` (status `Doing`), `Complete` (statuses `Done`, `Cancelled`).
- **Editing** (collection settings page and the Table `m` menu's option editor): add, rename, delete and reorder categories and statuses; move a status to another category. At least one category must exist. Deleting a category that still has statuses asks whether to move them to another category or delete them (deleting a status clears it from every task that had it, after a warning). Names unique within their parent ignoring case.
- **Cells.** Table: a picker grouped by category (category names as faint headings). Checklist: shown after the title like other columns where the checklist shows columns (if it doesn't, skip).
- **Filters:** `is` / `is not` a status (any of several), `is in` / `is not in` a category, `is empty` / `is not empty`. Renames follow; deleted statuses/categories drop out of conditions (a condition left empty is dropped), as Select options do today.
- **Sorts:** by category order, then status order within it; empty last.
- **Number views** can count tasks; nothing numeric about Status.
- **Check with** (from ticket 07): a Checklist or Table can check with a Status column in two ways, chosen in View settings:
  - a particular status (checked when the task has it; ticking sets it; unticking sets the column's first status of its first category), or
  - a category (checked when the task's status is in it; ticking sets the category's first status; unticking sets the first status of the first category that isn't this one).
  Record any refinement; ticket 09 may later make "unticking" use the collection's default value.
- Storage: a migration for the new type; contract tests in `todotest` for every rule above.

**Blocked by:** 07 (Check with, and the column model without built-in Done)

**Status:** ready-for-agent

- [ ] Status columns with categories and statuses, editable as described
- [ ] Table picker grouped by category
- [ ] Filters by status and by category; sort by category then status
- [ ] Checklist/Table can check with a status or a category
- [ ] `go vet ./...`, `go test -race ./...` and `sqlc diff` pass
