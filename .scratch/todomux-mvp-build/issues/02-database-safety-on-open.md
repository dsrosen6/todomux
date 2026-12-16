# 02: Database safety on open

Spec: [todomux MVP](../../todomux-mvp/spec.md)

**What to build:** Upgrading todomux never puts data at risk. Before applying pending migrations to a database that already has data, `sqlite.Open` writes a `VACUUM INTO '<db>.bak-v<old>'` backup (keeping only the latest). A new database, or one at version 0, gets no backup. A database newer than the binary is refused (spec: Storage → Migrations).

**Blocked by:** 01

**Status:** ready-for-agent

- [ ] Opening a version-0 or new database creates no backup
- [ ] Opening a database with data and pending migrations writes `<db>.bak-v<old>` first and removes older `.bak-v*` files
- [ ] A database whose goose version is above the highest embedded migration is refused with `database is schema vN; this todomux knows up to vM. Upgrade todomux.`
- [ ] Tests use temp files and a second test-only migration set to simulate an upgrade
