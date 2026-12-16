# View filtering, sorting and aggregation run in Go, not SQL

The Store loads every task in a view's source collections with one fixed query. `internal/local` then lines up columns, filters, sorts and computes the Number aggregate in Go. We chose this over building SQL at runtime from a view's filters and sorts for three reasons. sqlc can't compose a variable-length filter or sort list. Its SQLite JSON support silently drops some params. And every Store adapter (SQLite now, Postgres later) would need its own query builder. Single-user scale is a few thousand tasks, so loading whole collections is cheap. This keeps view logic in one place, testable without a database.

## Consequences

- Store adapters do only plain CRUD plus "load tasks for these collections". Don't add filter or sort parameters to the Store "for speed" without measuring first.
- If a collection ever grows too large, filters can move into the Store behind the same interface, without changing `todo.Service`.
- Custom values are stored as one JSON object per task, keyed by column ID, because the database never needs to query inside them.

Decided in [Storage model for custom columns](../../.scratch/todomux-mvp/issues/04-custom-column-storage.md).
