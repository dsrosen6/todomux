# Task: verify sqlc generate on SQLite JSON queries

Type: task
Status: resolved

## Question

Does `sqlc generate` (v1.31.x, SQLite engine, `modernc.org/sqlite`) accept representative filter and sort queries over custom column values stored as TEXT JSON: `->>` / `json_extract` comparisons, `json_each` for Multi-select membership, and ORDER BY on an extracted value? Build a throwaway sqlc project outside the repo's real code, run `sqlc generate` plus a `go build` on Go 1.27.5, and record what works, what fails, and any workaround. Context: [Research: sqlc across SQLite and Postgres](01-research-sqlc-sqlite-postgres.md) found an open sqlc issue with `json_extract` + `json_each` and couldn't confirm `->>` support.

## Answer

**It works, but only with specific query shapes.** I built a throwaway project with sqlc v1.31.1 (SQLite engine), modernc.org/sqlite v1.64.0 and Go 1.27.5. A final set of 14 queries generates, builds and returns the correct rows on real data. That set covers each filter, sort, aggregate and write form. Both the working queries and the failing forms are in [sqlc-sqlite-json-probe.sql](../research/sqlc-sqlite-json-probe.sql).

**What works as written**
- `data ->> @path = @value`, plus `>=`/`<` on ISO date strings. Dates with and without a time compare correctly as text.
- `json_extract(data, @path) IS NULL` for empty values.
- `json_set(data, @path, json(@value))` and `json_remove` for writes.
- `sum(data ->> @path)`, `count(*)`.
- `sqlc.slice` on a plain column, such as `collection_id IN (sqlc.slice('cids'))`.
- Generated param types: the path is `string` when used with `->>` and `interface{}` inside `json_*()`.

**What fails, and the workaround for each**
1. **Any alias on `json_each` fails generation** (sqlc #1830 is still open). The errors are `table alias "je" does not exist`, and `column "value" does not exist` when the column is referenced bare. *Workaround:* use set operators. Pass the wanted values as one JSON array param:
   - Multi-select any of: `EXISTS (SELECT value FROM json_each(t.data, @path) INTERSECT SELECT value FROM json_each(@want))`
   - Multi-select all of: `NOT EXISTS (SELECT value FROM json_each(@want) EXCEPT SELECT value FROM json_each(t.data, @path))`
   - "has X" is any of `["X"]`.
2. **Some params are silently dropped. This is the dangerous failure.** Generation succeeds, but `@name` stays in the SQL text. SQLite accepts `@name` as a param, so it binds NULL and the query returns wrong rows with no error. It happens:
   - in `ORDER BY` (with `@x`, `sqlc.arg(x)` or `?`)
   - when a param is on the left of `IN`
   - with `->> @path IN (...)`

   *Workarounds:*
   - Sort: select `data ->> @path AS sort_key`, then `ORDER BY sort_key IS NULL, sort_key, id`. This sorts numbers numerically and puts empty values last.
   - Select-in: `EXISTS (SELECT value FROM json_each(@opts) INTERSECT SELECT t.data ->> @path)`
3. **Numeric compares are typed as string.** In `data ->> @path > @min`, sqlc makes `@min` a string. SQLite ranks every number below every string, so the query returns nothing. *Workaround:* `CAST(@min AS REAL)` makes it a `float64`.

**Indexing:** an expression index on `json_extract(data, '$.k')` is used when the query has a literal path. `->>` does not match that index. A param path can never use an index. That doesn't matter at single-user scale.

**Impact on the design**
- sqlc can express each filter or sort operator as a fixed query.
- A View's filter list has variable length with an AND/OR toggle, and its sort list has variable length too. sqlc's static queries can't compose those.
- So the View query will most likely be built at runtime with `database/sql`, reusing the SQL shapes above. sqlc stays for fixed CRUD.
- Any sqlc query must be checked for a leftover `@` in the generated SQL. A `grep '@' db/*.sql.go` in CI catches it.
