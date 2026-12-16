# Research: sqlc across SQLite and Postgres

Researched 2026-12-15 for ticket [01](../issues/01-research-sqlc-sqlite-postgres.md). Each claim links to its primary source.

## 1. Versions (as of 2026-12-15)

| Component | Current | Source |
|---|---|---|
| Go | **go1.27.5** (2026-12-08), the latest point release of Go 1.27 (1.27.0 came out 2026-08-19). go1.26.12 is still supported. | [go.dev release history](https://go.dev/doc/devel/release) |
| sqlc | **v1.31.1** (2026-04-22). sqlc itself is built with Go 1.26.2. | [sqlc releases](https://github.com/sqlc-dev/sqlc/releases) |
| modernc.org/sqlite | **v1.64.0** (2026-12-01). Bundles SQLite 3.54.1. Releases come every few weeks. | [pkg.go.dev versions](https://pkg.go.dev/modernc.org/sqlite?tab=versions), [package page](https://pkg.go.dev/modernc.org/sqlite) |
| mattn/go-sqlite3 | **v1.14.55** (2026-12-13). Releases are frequent. | [pkg.go.dev versions](https://pkg.go.dev/github.com/mattn/go-sqlite3?tab=versions) |
| PostgreSQL | **19** is "current" (released 2026-11-19). | [Postgres docs](https://www.postgresql.org/docs/current/functions-json.html) |

**Go 1.27.5 is current.** Neither source says these libraries are incompatible with it:

- sqlc is a standalone code generator. Its generated code uses plain `database/sql` (or pgx), so the project's Go version doesn't constrain it.
- Both drivers keep releasing actively.
- I did not read the `go` directive in either driver's go.mod. Running `go get` + `go build` once on 1.27.5 is the real check.

## 2. sqlc: one query set or a per-dialect split?

What the sources say:

- **One config can hold several engines.** In config v2, `sql` is a list, and each entry has its own `engine` (`postgresql` | `mysql` | `sqlite`), `schema`, `queries` and `gen.go` (`out`, `package`, `sql_package`) ([config reference](https://docs.sqlc.dev/en/latest/reference/config.html)).
- **Each entry generates its own package.** Each one gets its own `Queries` type and `DBTX` interface. sqlc does **not** produce a shared interface across engines.
- **Maturity differs by engine.** The Go generator is **Stable for PostgreSQL and Beta for SQLite** ([language support](https://docs.sqlc.dev/en/latest/reference/language-support.html)). Recent releases are still fixing SQLite behaviour: v1.30/v1.31 added a SQLite analyzer (built on ncruces/go-sqlite3) and coercion of JSONB to JSON ([releases](https://github.com/sqlc-dev/sqlc/releases)).
- **The maintainer doubts a shared SQL subset.** On using one query set across dialects, he called a strict common subset "a laudable goal" but doubted it would help much in practice, "especially if SQLite is included". The alternative he floated was interface-level matching, which is not implemented. He also noted that generated structs differ between engines because column types differ ([discussion #465](https://github.com/sqlc-dev/sqlc/discussions/465)).
- **The SQL itself diverges anyway:**
  - Placeholder style differs: Postgres uses `$1`, SQLite uses `?`/`?NNN`.
  - SQLite has dynamic typing, so its generated Go types are different.
  - JSON syntax differs (see section 3).
- **Named parameters help.** `sqlc.arg()`/`@name` and `sqlc.narg()` give stable Go field names ([named parameters](https://docs.sqlc.dev/en/latest/howto/named_parameters.html)). The examples on that page are Postgres-only, and `@` is unsupported on MySQL.

**What the idiomatic setup looks like (my inference from the facts above):**

- Use two `sql` entries, e.g. `db/sqlite/{schema,queries}` → `internal/store/sqlitedb` and later `db/postgres/...` → `internal/store/pgdb`.
- Give queries the **same names** and named params (`@name`) in both, so the two sets mirror each other.
- Put a small hand-written `Store` interface in the app, with one adapter per engine that converts the generated structs into domain types.
- In the MVP, build only the SQLite side. Don't try to make one `.sql` file serve both.

## 3. JSON for custom column values: SQLite vs Postgres

| Concern | SQLite ([json1](https://sqlite.org/json1.html)) | Postgres ([functions](https://www.postgresql.org/docs/current/functions-json.html), [jsonb type](https://www.postgresql.org/docs/current/datatype-json.html)) |
|---|---|---|
| Storage | JSON is plain TEXT. JSONB (since 3.45.0) is a BLOB, smaller and faster, "not binary compatible with PostgreSQL's JSONB". | `jsonb` is a decomposed binary form. It drops key order and whitespace, and keeps only the last of any duplicate keys. |
| Extract as JSON | `->` returns JSON **text** | `->` returns `jsonb` |
| Extract as scalar | `->>` returns SQL TEXT/INTEGER/REAL/NULL, so it keeps the native type | `->>` **always returns `text`**. Cast it (e.g. `::numeric`) for numeric sort. |
| Path syntax | `'$.a.b[0]'` strings, also accepted by `->`/`->>` | `->'key'` chains, `#>'{a,b}'`, or jsonpath `'$.a'` via `@?`/`@@`/`jsonb_path_query` |
| Update | `json_set` / `json_insert` / `json_replace` / `json_patch` (+ `jsonb_*`) | `jsonb_set(target, '{path}', value)`, `||` |
| Iterate | `json_each` / `json_tree` (`jsonb_each` since 3.51.0) | `jsonb_each`, `jsonb_array_elements`, `jsonb_path_query` |
| Containment / key exists | No operator. Use `json_extract`/`->>` comparisons or `json_each`. | `@>`, `?`, `?|`, `?&`, GIN-indexable |
| Indexing | Expression indexes need deterministic functions, and the planner uses one only when the query has the *same expression* ([expridx](https://sqlite.org/expridx.html)). The json1 page doesn't say outright whether `->>` / `json_extract` qualify. Confirm with `EXPLAIN QUERY PLAN`. | GIN (`jsonb_ops`, or the smaller `jsonb_path_ops`) for `@>`/`?`/jsonpath. B-tree expression index on `((col->>'k'))` (or a cast) for equality and sort. |

Points that matter for filtering and sorting on custom columns:

- **`->>` behaves differently.** Filtering with `data->>'field' = ?` works in both engines. But sorting a numeric custom field with `ORDER BY data->>'n'` sorts *numerically* in SQLite and *lexically* in Postgres unless you cast.
  - Plan per-type casts in the Postgres queries, or store sort keys in typed columns.
- **Dynamic keys work in both.** Parameterized keys/paths are possible: `data ->> ?` in SQLite, and `data ->> $1` or `jsonb_extract_path_text(data, $1)` in Postgres. The path syntax differs (`'$.k'` vs `'k'`).
- **Store JSON as TEXT in SQLite for the MVP.** JSONB-in-SQLite is SQLite-only binary, and sqlc already converts it back to JSON. TEXT JSON maps cleanly to a Postgres `jsonb` column on migration.
- **sqlc's SQLite JSON support is an untested risk.** There are open reports of sqlc's SQLite engine failing to parse some JSON queries (e.g. `json_extract` with `json_each`, [issue #1830](https://github.com/sqlc-dev/sqlc/issues/1830)). I could not confirm whether `->>` parses cleanly in v1.31.1. **Prototype the exact filter/sort queries through `sqlc generate` early.** If one fails, run that query by hand with `database/sql`.

## 4. SQLite driver: modernc.org/sqlite vs mattn/go-sqlite3

| | modernc.org/sqlite | mattn/go-sqlite3 |
|---|---|---|
| cgo | **None**: "CGo-free port of the C SQLite3 library" ([pkg.go.dev](https://pkg.go.dev/modernc.org/sqlite)) | **Required**: `CGO_ENABLED=1` and gcc on PATH. Cross-compiling needs a cross C toolchain (`CC=...`, xgo, musl) ([README](https://github.com/mattn/go-sqlite3)). |
| Cross-compile | Plain `GOOS/GOARCH`. Supports darwin amd64/arm64, linux (8 arches), windows amd64/arm64, the BSDs and illumos. | Needs a C toolchain for each target. This makes GoReleaser-style matrix builds harder. |
| Performance | Slower on CPU-bound work. The project's own linux/amd64 benchmarks show ~2.0x for an unindexed ORDER BY+LIMIT, ~1.9x for GROUP BY, and ~1.3x for a correlated subquery, compared with native SQLite. | Native C speed |
| JSON | Built in (it bundles the 3.54.1 amalgamation) | Needs the `sqlite_json` build tag on some versions. The README also uses `json1` in an example, so check. |
| Driver name | `sql.Open("sqlite", ...)` | `sql.Open("sqlite3", ...)` |
| sqlc | sqlc's own SQLite tutorial uses **modernc** ([tutorial](https://docs.sqlc.dev/en/latest/tutorials/getting-started-sqlite.html)). The generated code is plain `database/sql`, so either driver works. | Works with the same generated code |
| Maintenance | Active: v1.61 → v1.64 between Oct and Dec 2026 | Active: v1.14.5x, latest 2026-12-13 |

**Recommendation: modernc.org/sqlite.**

- A single-user TUI task list is nowhere near CPU-bound in SQLite, so a ~1.3–2x slowdown on heavy queries won't be noticed.
- Pure Go keeps `go install` and cross-platform release builds simple. It adds no C toolchain dependency, which fits the "minimal dependencies" goal.
- It is the driver sqlc's own docs use.
- Reconsider only if profiling shows SQLite is the bottleneck. Switching to mattn means changing one import and the driver name.
