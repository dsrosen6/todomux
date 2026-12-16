# Research: sqlc across SQLite and Postgres

Type: research
Status: resolved

## Question

Can one set of sqlc queries (or a thin per-dialect split) serve both SQLite now and Postgres later? How well do SQLite JSON functions and Postgres jsonb line up for storing and filtering custom column values? Which SQLite driver fits best: pure-Go `modernc.org/sqlite` or cgo `mattn/go-sqlite3` (build/cross-compile cost, performance, sqlc compatibility)? Confirm Go 1.27.5 is current and that these work with it.

## Answer

- **sqlc:** Use one `sqlc.yaml` with a separate `sql` entry per engine (SQLite now, Postgres later). Each entry generates its own package. Sharing one query file isn't idiomatic, and the sqlc maintainer is doubtful about it. Mirror the query names and `@name` params across the two sets, and put a small hand-written `Store` interface on top. sqlc support is Stable for Postgres but still Beta for SQLite (sqlc v1.31.1).
- **JSON:** Both engines have `->`/`->>` and path-based update/iterate functions, but they differ in ways that matter:
  - `->>` returns typed values in SQLite and always `text` in Postgres. Cast in the Postgres queries before sorting numerically.
  - Postgres has containment (`@>`) and GIN indexes, which SQLite lacks.
  - SQLite's JSONB format isn't compatible with Postgres jsonb.
  - Store custom values as TEXT JSON in SQLite.
  - Prototype the filter/sort queries through `sqlc generate` early, because sqlc's SQLite JSON parsing has open issues.
- **Driver: modernc.org/sqlite (recommended).** It's pure Go, so builds and cross-compiles need no cgo. sqlc's own SQLite tutorial uses it. It's ~1.3–2x slower on CPU-heavy queries, which doesn't matter for a single-user TUI. mattn needs cgo and a cross C toolchain. Both are actively maintained.
- **Go:** go1.27.5 (2026-12-08) is the latest release. Nothing in the sources conflicts with it, but `go get` + build once to confirm.

Findings: [../research/sqlc-sqlite-postgres.md](../research/sqlc-sqlite-postgres.md)
