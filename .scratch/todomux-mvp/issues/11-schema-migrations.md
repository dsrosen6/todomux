# Schema migrations

Type: grilling
Status: resolved

## Question

How does the SQLite schema evolve across releases? Decide where migration files live and how they're embedded (e.g. `embed.FS` in `internal/sqlite`), how the applied version is tracked (`PRAGMA user_version` or a table), whether migrations run automatically when the DB is opened (no CLI command, per [CLI command surface](08-cli-commands.md)), how sqlc reads the schema from the same files, what happens when a DB is newer than the binary, and whether any migration tool is needed or it's hand-rolled (new deps need Danny's approval). The answer must leave room for a later Postgres migration set.

## Answer

- **Tool: goose v3** (`github.com/pressly/goose/v3`, v3.30.2 at time of writing) via its `Provider` API, library only, no goose CLI at runtime. **Danny approved this dependency.** Checked on 2026-12-15 with `modernc.org/sqlite`: `goose.NewProvider(goose.DialectSQLite3, db, fsys)` applied an embedded migration and reported version 1. The only packages it adds beyond what the SQLite driver already pulls in are `mfridman/interpolate` and `go.uber.org/multierr`.
- **Files**: `internal/sqlite/migrations/NNNNN_name.sql` in goose format, embedded with `embed.FS`. `sqlc.yaml`'s SQLite `schema` points at the same directory: sqlc reads goose files natively and ignores Down sections. **Up only**: we write no Down sections, and restoring the backup is the rollback.
- **Version tracking**: goose's `goose_db_version` table. `PRAGMA user_version` is not used.
- **When migrations run**: `sqlite.Open` runs `Provider.Up` every time it opens the database (TUI and CLI alike). There is no migrate command (see [CLI command surface](08-cli-commands.md)).
  1. Read the database's version and the highest embedded migration version.
  2. If the database is ahead, refuse to open: "database is schema vN; this todomux knows up to vM. Upgrade todomux."
  3. If migrations are pending and the database already has data, first write a backup with `VACUUM INTO '<db>.bak-v<old>'` next to the database file, keeping only the latest backup.
  4. Apply the pending migrations (goose runs each in its own transaction).
- **Two processes at once**: goose checks the SQLite version outside the migration transaction. If two processes start at exactly the same moment on an old database, the slower one fails (e.g. "table already exists") and its transaction rolls back. Running it again works. Accepted for a local app.
- **Rules before and after 0.1.0**: until the first tag there is a single `00001_init.sql` that we edit freely, and developers delete their local database. From 0.1.0 on, migrations are append-only: a shipped migration is never edited, and each change is a new file.
- **What needs a migration**: only todomux's own tables. Adding or removing custom columns changes data, not schema ([Storage model for custom columns](04-custom-column-storage.md)).
- **Postgres later**: its own `internal/postgres/migrations` set, numbered independently, run by goose with `DialectPostgres`. No shared runner abstraction.
- **SQL only for the MVP**. If a step ever needs Go code (e.g. reshaping custom-value JSON), use goose's Go migrations.
