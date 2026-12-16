# Storage model for custom columns

Type: grilling
Status: resolved
Blocked by: 01, 03, 10

## Question

How are custom column definitions and task values stored: entity-attribute-value tables, a JSON column per task, or per-collection tables? It must support filtering and sorting by any column type, multi-collection views, and a later Postgres backend.

## Answer

**View logic runs in Go, not SQL.** The Store loads every task in a view's source collections with one fixed sqlc query. `internal/local` then lines up columns, filters, sorts and computes the Number aggregate in Go. The Store does only plain CRUD plus "load tasks for these collections", so there is no runtime SQL builder and the sqlc JSON problems no longer apply. See [ADR 0003](../../../docs/adr/0003-view-logic-in-go-not-sql.md).

**Tables**
- `collections(id, name, ...)`
- `columns(id, collection_id, name, type, position, config TEXT JSON)`. `config` holds type-specific settings: the Date `has_time` flag, and Select/Multi-select options as an ordered `[{id, label}]` list.
- `tasks(id, collection_id, title TEXT NOT NULL, done INTEGER, data TEXT JSON, created_at, updated_at)`. Title and Done are real columns, not rows in `columns`. Users don't see `created_at`/`updated_at` in the MVP.

**Values in `tasks.data`:** a JSON object keyed by column ID as a string (`{"12": ...}`), so renaming a column touches no tasks.

| Type | Encoding |
|---|---|
| Text | JSON string |
| Number | JSON number (always float64) |
| Checkbox | `true`; unchecked removes the key (false = empty) |
| Date | ISO string, `"2026-12-15"` or `"2026-12-15T14:30"`; floating wall-clock time, no zone |
| Select | the option ID |
| Multi-select | JSON array of option IDs |

An empty value means the key is absent. An empty string or empty array is never stored.

**Rules**
- Column names are unique within a collection, ignoring case and trimmed spaces. "Title" and "Done" are reserved.
- Lining up columns across collections matches names ignoring case, plus type.
- Option labels are unique within a column (ignoring case, trimmed) and can't be empty. Filters that span collections match options by label, because option IDs differ per collection.
- When a view has no sorts, tasks come back in creation order (by ID). There is no manual reordering in the MVP.

**Schema changes**
- Delete a column: remove its key from every task in the collection, in the same transaction.
- Delete an option: remove its ID from every task's value.
- Changing a column's type isn't allowed in the MVP (delete it and add it again). `UpdateColumn` covers rename, option edits and the `has_time` flag.
- Turn `has_time` off: cut the time from existing dates. Turn it on: existing dates stay date-only, and their time shows as blank. Mixed values sort correctly as text.

## Comments

- From [Task: verify sqlc generate on SQLite JSON queries](10-verify-sqlc-sqlite-json.md): JSON-in-TEXT works through sqlc only with specific query shapes, and sqlc can't compose a View's variable-length filter and sort lists. Weigh this when choosing between JSON, EAV and per-collection tables, and when deciding where the runtime query builder lives.
