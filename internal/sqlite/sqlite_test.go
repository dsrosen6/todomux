package sqlite_test

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/dsrosen6/todomux/internal/sqlite"
	"github.com/dsrosen6/todomux/internal/todo"
)

func TestOpenCreatesFileAndReopens(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "dirs", "todomux.db")

	s, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatalf("first Open: %v", err)
	}
	if _, err := s.CreateCollection(t.Context(), "Groceries"); err != nil {
		t.Fatalf("CreateCollection: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("database file not created: %v", err)
	}

	// Reopening finds the schema already migrated and the data intact.
	s, err = sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatalf("second Open: %v", err)
	}
	defer s.Close()
	cs, err := s.ListCollections(t.Context())
	if err != nil {
		t.Fatalf("ListCollections: %v", err)
	}
	if len(cs) != 1 || cs[0].Name != "Groceries" {
		t.Errorf("after reopen, collections = %+v, want one named Groceries", cs)
	}
}

// TestOpenExisting shows that it makes nothing where there is no database,
// and otherwise opens what [sqlite.Open] made.
func TestOpenExisting(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "todomux.db")
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{path, filepath.Join(dir, "todomux.db"), filepath.Join(file, "todomux.db")} {
		s, err := sqlite.OpenExisting(t.Context(), p)
		if err == nil {
			s.Close()
		}
		if !errors.Is(err, sqlite.ErrNoDatabase) || err.Error() != "no database at "+p {
			t.Errorf("OpenExisting(%s) = %v, want that there is no database", p, err)
		}
	}
	if left, err := os.ReadDir(dir); err != nil || len(left) != 1 {
		t.Errorf("the directory holds %v, %v; want only the file from before", left, err)
	}

	s, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	if s, err = sqlite.OpenExisting(t.Context(), path); err != nil {
		t.Fatalf("OpenExisting of a database: %v", err)
	}
	s.Close()
}

// migrationSet returns the embedded migrations, versions 1 through
// latest, followed by n extra test-only migrations, versions latest+1
// through latest+n, to simulate upgrades.
func migrationSet(t *testing.T, n int) fstest.MapFS {
	t.Helper()
	fsys := realMigrations(t, latest(t))
	for v := latest(t) + 1; v <= latest(t)+n; v++ {
		fsys[fmt.Sprintf("%05d_extra.sql", v)] = &fstest.MapFile{
			Data: fmt.Appendf(nil, "-- +goose Up\nCREATE TABLE extra%d (id INTEGER PRIMARY KEY);\n", v),
		}
	}
	return fsys
}

// latest is the newest embedded migration's version.
func latest(t *testing.T) int {
	t.Helper()
	entries, err := os.ReadDir("migrations")
	if err != nil {
		t.Fatal(err)
	}
	return len(entries)
}

// realMigrations returns the embedded migrations up to version n.
func realMigrations(t *testing.T, n int) fstest.MapFS {
	t.Helper()
	names, err := filepath.Glob(filepath.Join("migrations", "*.sql"))
	if err != nil {
		t.Fatal(err)
	}
	fsys := fstest.MapFS{}
	for _, name := range names {
		var v int
		if _, err := fmt.Sscanf(filepath.Base(name), "%05d_", &v); err != nil {
			t.Fatalf("migration %s: %v", name, err)
		}
		if v > n {
			continue
		}
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		fsys[filepath.Base(name)] = &fstest.MapFile{Data: data}
	}
	return fsys
}

// backups returns the names of the backup files in dir.
func backups(t *testing.T, dir string) []string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(dir, "*.bak-v*"))
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(matches))
	for i, m := range matches {
		names[i] = filepath.Base(m)
	}
	return names
}

func openWith(t *testing.T, path string, fsys fs.FS) *sqlite.Store {
	t.Helper()
	s, err := sqlite.OpenWithMigrations(t.Context(), path, fsys)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestOpenNewDatabaseTakesNoBackup(t *testing.T) {
	dir := t.TempDir()
	s, err := sqlite.Open(t.Context(), filepath.Join(dir, "todomux.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	s.Close()
	if got := backups(t, dir); len(got) != 0 {
		t.Errorf("backups = %v, want none", got)
	}
}

func TestOpenVersionZeroDatabaseTakesNoBackup(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "todomux.db")

	// A database goose created its version table in but applied nothing to.
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TABLE goose_db_version (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		version_id INTEGER NOT NULL,
		is_applied INTEGER NOT NULL,
		tstamp TIMESTAMP DEFAULT (datetime('now')));
		INSERT INTO goose_db_version (version_id, is_applied) VALUES (0, 1);`)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}

	s := openWith(t, path, migrationSet(t, 0))
	if _, err := s.CreateCollection(t.Context(), "Groceries"); err != nil {
		t.Fatalf("CreateCollection after migrating: %v", err)
	}
	if got := backups(t, dir); len(got) != 0 {
		t.Errorf("backups = %v, want none", got)
	}
}

func TestOpenBacksUpBeforeMigrating(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "todomux.db")

	s := openWith(t, path, migrationSet(t, 0))
	if _, err := s.CreateCollection(t.Context(), "Groceries"); err != nil {
		t.Fatalf("CreateCollection: %v", err)
	}
	s.Close()
	// An older backup that the upgrade should replace.
	if err := os.WriteFile(path+".bak-v0", []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}

	v := latest(t)
	bakName := func(v int) string { return fmt.Sprintf("todomux.db.bak-v%d", v) }
	openWith(t, path, migrationSet(t, 1)).Close()
	if got, want := backups(t, dir), []string{bakName(v)}; !slices.Equal(got, want) {
		t.Fatalf("after upgrade to v%d, backups = %v, want %v", v+1, got, want)
	}

	// The backup is the database before the upgrade, with its data: the
	// current binary opens it without migrating.
	bak := openWith(t, filepath.Join(dir, bakName(v)), migrationSet(t, 0))
	cs, err := bak.ListCollections(t.Context())
	if err != nil {
		t.Fatalf("ListCollections on backup: %v", err)
	}
	if len(cs) != 1 || cs[0].Name != "Groceries" {
		t.Errorf("backup collections = %+v, want one named Groceries", cs)
	}
	bak.Close()

	// Only the latest backup is kept.
	openWith(t, path, migrationSet(t, 2)).Close()
	if got, want := backups(t, dir), []string{bakName(v + 1)}; !slices.Equal(got, want) {
		t.Errorf("after upgrade to v%d, backups = %v, want %v", v+2, got, want)
	}

	// Opening an up-to-date database takes no backup.
	openWith(t, path, migrationSet(t, 2)).Close()
	if got, want := backups(t, dir), []string{bakName(v + 1)}; !slices.Equal(got, want) {
		t.Errorf("after reopening at v%d, backups = %v, want %v", v+2, got, want)
	}
}

func TestOpenRefusesNewerDatabase(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "todomux.db")
	// One version past the embedded migrations.
	openWith(t, path, migrationSet(t, 1)).Close()

	assertRefused(t, path, func() error {
		s, err := sqlite.Open(t.Context(), path)
		if err == nil {
			s.Close()
		}
		return err
	}, latest(t)+1)
}

// TestOpenRefusesUnknownMigration checks that a database recording a
// migration the binary doesn't have is refused even when the binary's
// newest migration is above it: a database migrated by pre-release
// migrations that were later squashed into one.
func TestOpenRefusesUnknownMigration(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "todomux.db")
	v := latest(t)
	// The database applied v+1 and v+2; the binary has neither, but has v+3.
	openWith(t, path, migrationSet(t, 2)).Close()
	binary := realMigrations(t, v)
	binary[fmt.Sprintf("%05d_extra.sql", v+3)] = &fstest.MapFile{
		Data: fmt.Appendf(nil, "-- +goose Up\nCREATE TABLE extra%d (id INTEGER PRIMARY KEY);\n", v+3),
	}

	assertRefused(t, path, func() error {
		s, err := sqlite.OpenWithMigrations(t.Context(), path, binary)
		if err == nil {
			s.Close()
		}
		return err
	}, v+1)
}

// assertRefused checks that open fails, naming the database, the first
// migration it has that the binary doesn't, and where the database came
// from, and that the database file is unchanged and no backup was taken.
func assertRefused(t *testing.T, path string, open func() error, unknown int) {
	t.Helper()
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	err = open()
	if err == nil {
		t.Fatalf("Open of a database with migration v%d succeeded, want refusal", unknown)
	}
	want := fmt.Sprintf("database %s was made by a pre-release or newer todomux: "+
		"it has migration v%d, which this todomux doesn't know. "+
		"Update todomux, or move the database aside to start a new one.", path, unknown)
	if err.Error() != want {
		t.Errorf("error = %q, want %q", err, want)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Error("refused database file changed")
	}
	if got := backups(t, filepath.Dir(path)); len(got) != 0 {
		t.Errorf("backups = %v, want none", got)
	}
}

func TestDataVersionSeesOnlyOtherConnections(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "todomux.db")
	s, err := sqlite.Open(ctx, path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer s.Close()
	other, err := sqlite.Open(ctx, path)
	if err != nil {
		t.Fatalf("second Open: %v", err)
	}
	defer other.Close()

	version := func() int64 {
		t.Helper()
		v, err := s.DataVersion(ctx)
		if err != nil {
			t.Fatalf("DataVersion: %v", err)
		}
		return v
	}

	before := version()
	if _, err := s.CreateCollection(ctx, "Groceries"); err != nil {
		t.Fatalf("CreateCollection: %v", err)
	}
	if v := version(); v != before {
		t.Errorf("after own write, data version = %d, want unchanged %d", v, before)
	}

	if _, err := other.CreateCollection(ctx, "Chores"); err != nil {
		t.Fatalf("CreateCollection through other store: %v", err)
	}
	after := version()
	if after == before {
		t.Errorf("after another connection's write, data version still %d", after)
	}
	if v := version(); v != after {
		t.Errorf("with no writes, data version moved from %d to %d", after, v)
	}
}

// TestMigrateCanvasOrder upgrades a database from before canvases had an order
// of the user's own: they keep the one they were shown in, that of their IDs,
// and one in the Trash comes back to its place in it.
func TestMigrateCanvasOrder(t *testing.T) {
	ctx, path := t.Context(), filepath.Join(t.TempDir(), "todomux.db")
	openWith(t, path, realMigrations(t, 1)).Close()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO canvases (id, name, layout, deleted_at) VALUES
		(7, 'Work', 'null', NULL), (2, 'Main', 'null', NULL), (5, 'Old', 'null', '2026-12-20T10:00:00Z'), (9, 'Home', 'null', NULL)`)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}

	s := openWith(t, path, realMigrations(t, latest(t)))
	names := func() (names []string) {
		t.Helper()
		canvases, err := s.ListCanvases(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range canvases {
			names = append(names, c.Name)
		}
		return names
	}
	if got, want := names(), []string{"Main", "Work", "Home"}; !slices.Equal(got, want) {
		t.Errorf("canvases = %q, want %q", got, want)
	}
	if err := s.Restore(ctx, todo.InTrash(todo.CanvasID(5)), "Old"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateCanvas(ctx, todo.Canvas{Name: "New"}); err != nil {
		t.Fatal(err)
	}
	if got, want := names(), []string{"Main", "Old", "Work", "Home", "New"}; !slices.Equal(got, want) {
		t.Errorf("canvases = %q, want %q", got, want)
	}
}

// TestMigrateLocks upgrades a database from before anything could be locked:
// its views and canvases start unlocked, those in the Trash too, and can be
// locked.
func TestMigrateLocks(t *testing.T) {
	ctx, path := t.Context(), filepath.Join(t.TempDir(), "todomux.db")
	openWith(t, path, realMigrations(t, 2)).Close()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO canvases (id, name, layout, deleted_at) VALUES
		(1, 'Main', 'null', NULL), (2, 'Old', 'null', '2026-12-20T10:00:00Z');
		INSERT INTO views (id, name, type, definition, deleted_at) VALUES
		(1, 'Today', 'table', '{}', NULL), (2, 'Someday', 'table', '{}', '2026-12-20T10:00:00Z')`)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}

	s := openWith(t, path, realMigrations(t, latest(t)))
	if err := s.Restore(ctx, todo.InTrash(todo.CanvasID(2)), "Old"); err != nil {
		t.Fatal(err)
	}
	if err := s.Restore(ctx, todo.InTrash(todo.ViewID(2)), "Someday"); err != nil {
		t.Fatal(err)
	}
	locks := func() (locks []bool) {
		t.Helper()
		canvases, err := s.ListCanvases(ctx)
		if err != nil {
			t.Fatal(err)
		}
		views, err := s.ListViews(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range canvases {
			locks = append(locks, c.Locked)
		}
		for _, v := range views {
			locks = append(locks, v.Locked)
		}
		return locks
	}
	if got := locks(); !slices.Equal(got, make([]bool, 4)) {
		t.Errorf("two canvases and two views are locked: %v, want none", got)
	}
	if err := s.LockCanvas(ctx, 2, true); err != nil {
		t.Fatal(err)
	}
	if err := s.LockView(ctx, 1, true); err != nil {
		t.Fatal(err)
	}
	if got := locks(); !slices.Equal(got, []bool{false, true, true, false}) {
		t.Errorf("locked: %v, want the second canvas and the first view", got)
	}
}

// TestMigrateCollectionOrder upgrades a database from before collections had an
// order of the user's own: they keep the one they were shown in, that of their
// IDs, and one in the Trash comes back to its place in it.
func TestMigrateCollectionOrder(t *testing.T) {
	ctx, path := t.Context(), filepath.Join(t.TempDir(), "todomux.db")
	openWith(t, path, realMigrations(t, 3)).Close()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO collections (id, name, deleted_at) VALUES
		(7, 'Work', NULL), (2, 'Inbox', NULL), (5, 'Old', '2026-12-20T10:00:00Z'), (9, 'Home', NULL)`)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}

	s := openWith(t, path, realMigrations(t, 4))
	names := func() (names []string) {
		t.Helper()
		collections, err := s.ListCollections(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range collections {
			names = append(names, c.Name)
		}
		return names
	}
	if got, want := names(), []string{"Inbox", "Work", "Home"}; !slices.Equal(got, want) {
		t.Errorf("collections = %q, want %q", got, want)
	}
	if err := s.Restore(ctx, todo.InTrash(todo.CollectionID(5)), "Old"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateCollection(ctx, "New"); err != nil {
		t.Fatal(err)
	}
	if got, want := names(), []string{"Inbox", "Old", "Work", "Home", "New"}; !slices.Equal(got, want) {
		t.Errorf("collections = %q, want %q", got, want)
	}
}

// TestMigrateViewOrder upgrades a database from before views had an order of the
// user's own: those of each collection keep the one they were shown in, that of
// their IDs, and one in the Trash comes back to its place in it.
func TestMigrateViewOrder(t *testing.T) {
	ctx, path := t.Context(), filepath.Join(t.TempDir(), "todomux.db")
	openWith(t, path, realMigrations(t, 4)).Close()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO collections (id, name, position) VALUES (1, 'Home', 2), (2, 'Work', 1);
		INSERT INTO views (id, name, type, definition, deleted_at) VALUES
		(7, 'Week', 'table', '{"collection":2}', NULL), (2, 'Chores', 'checklist', '{"collection":1}', NULL),
		(5, 'Old', 'table', '{"collection":2}', '2026-12-20T10:00:00Z'), (3, 'Today', 'table', '{"collection":2}', NULL),
		(9, 'Garden', 'table', '{"collection":1}', NULL)`)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}

	s := openWith(t, path, realMigrations(t, 5))
	want := func(want ...string) {
		t.Helper()
		views, err := s.ListViews(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, v := range views {
			names = append(names, v.Name)
		}
		if !slices.Equal(names, want) {
			t.Errorf("views = %q, want %q", names, want)
		}
	}
	want("Chores", "Today", "Week", "Garden")
	if err := s.Restore(ctx, todo.InTrash(todo.ViewID(5)), "Old"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateView(ctx, todo.View{Name: "New", Type: todo.ViewTable, Collection: 2}); err != nil {
		t.Fatal(err)
	}
	want("Chores", "Today", "Old", "Week", "Garden", "New")
}

// TestMigrateTaskOrder upgrades a database from before tasks had an order of
// their own: they keep the one they were shown in, that of their IDs, one in
// the Trash comes back to its place in it, and a new one goes last.
func TestMigrateTaskOrder(t *testing.T) {
	ctx, path := t.Context(), filepath.Join(t.TempDir(), "todomux.db")
	openWith(t, path, realMigrations(t, 5)).Close()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO collections (id, name) VALUES (1, 'Home'), (2, 'Work');
		INSERT INTO tasks (id, collection_id, title, created_at, updated_at, deleted_at) VALUES
		(7, 1, 'Jam', '2026-12-20T10:00:00Z', '2026-12-20T10:00:00Z', NULL),
		(2, 1, 'Milk', '2026-12-20T10:00:00Z', '2026-12-20T10:00:00Z', NULL),
		(4, 1, 'Eggs', '2026-12-20T10:00:00Z', '2026-12-20T10:00:00Z', '2026-12-21T10:00:00Z'),
		(9, 2, 'Report', '2026-12-20T10:00:00Z', '2026-12-20T10:00:00Z', NULL)`)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}

	s := openWith(t, path, realMigrations(t, 6))
	want := func(want ...string) {
		t.Helper()
		tasks, err := s.ListTasks(ctx, 1)
		if err != nil {
			t.Fatal(err)
		}
		var titles []string
		for _, task := range tasks {
			titles = append(titles, task.Title)
		}
		if !slices.Equal(titles, want) {
			t.Errorf("tasks = %q, want %q", titles, want)
		}
	}
	want("Milk", "Jam")
	if err := s.Restore(ctx, todo.InTrash(todo.TaskID(4)), ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateTask(ctx, todo.Task{CollectionID: 1, Title: "New"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	want("Milk", "Eggs", "Jam", "New")
}

// TestMigrateOverdueDates upgrades a database from before Date columns could
// show past dates as overdue: they don't until it is turned on, and keep their
// other settings.
func TestMigrateOverdueDates(t *testing.T) {
	ctx, path := t.Context(), filepath.Join(t.TempDir(), "todomux.db")
	openWith(t, path, realMigrations(t, 6)).Close()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO collections (id, name) VALUES (1, 'Work');
		INSERT INTO columns (id, collection_id, name, type, position, config) VALUES
		(3, 1, 'Due', 'date', 1, '{}'), (4, 1, 'Call', 'date', 2, '{"has_time":true}')`)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}

	s := openWith(t, path, realMigrations(t, 7))
	due := todo.Column{ID: 3, CollectionID: 1, Name: "Due", Type: todo.TypeDate}
	call := todo.Column{ID: 4, CollectionID: 1, Name: "Call", Type: todo.TypeDate, HasTime: true}
	want := func() {
		t.Helper()
		if got, err := s.ListColumns(ctx, 1); err != nil || !reflect.DeepEqual(got, []todo.Column{due, call}) {
			t.Errorf("columns = %+v, %v; want %+v", got, err, []todo.Column{due, call})
		}
	}
	want()
	call.Overdue = true
	if err := s.UpdateColumn(ctx, call); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s = openWith(t, path, realMigrations(t, 7))
	want()
}

// TestOptionColors reads options stored before they had colors, and with one
// only a newer todomux knows: they are plain.
func TestOptionColors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todomux.db")
	s, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	coll, err := s.CreateCollection(t.Context(), "Work")
	if err != nil {
		t.Fatal(err)
	}
	given := todo.Column{CollectionID: coll.ID, Name: "Size", Type: todo.TypeSelect, Options: []todo.Option{{ID: 1, Label: "S", Color: todo.ColorPink}, {ID: 2, Label: "L", Color: todo.ColorNone}}}
	c, err := s.CreateColumn(t.Context(), given)
	if err != nil {
		t.Fatal(err)
	}
	given.ID = c.ID
	if got, err := s.GetColumn(t.Context(), c.ID); err != nil || !reflect.DeepEqual(got, given) {
		t.Errorf("GetColumn = %+v, %v; want %+v", got, err, given)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE columns SET config = ? WHERE id = ?`, `{"options":[{"id":1,"label":"S"},{"id":2,"label":"L","color":"teal"},{"id":3,"label":"M","color":"red"}]}`, c.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if s, err = sqlite.Open(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	want := []todo.Option{{ID: 1, Label: "S", Color: todo.ColorNone}, {ID: 2, Label: "L", Color: todo.ColorNone}, {ID: 3, Label: "M", Color: todo.ColorRed}}
	if got, err := s.ListColumns(t.Context(), coll.ID); err != nil || len(got) != 1 || !reflect.DeepEqual(got[0].Options, want) {
		t.Errorf("ListColumns = %+v, %v; want the options %+v", got, err, want)
	}
}

// TestNegativeZeroReadsAsZero reads values stored as -0, as earlier versions
// did.
func TestNegativeZeroReadsAsZero(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todomux.db")
	s, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	coll, err := s.CreateCollection(t.Context(), "Work")
	if err != nil {
		t.Fatal(err)
	}
	c, err := s.CreateColumn(t.Context(), todo.Column{CollectionID: coll.ID, Name: "Est", Type: todo.TypeNumber})
	if err != nil {
		t.Fatal(err)
	}
	negative := todo.Number(math.Copysign(0, -1))
	task, err := s.CreateTask(t.Context(), todo.Task{CollectionID: coll.ID, Title: "Plan", Values: map[todo.ColumnID]todo.Value{c.ID: negative}}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetDefaults(t.Context(), coll.ID, map[todo.ColumnID]todo.Default{c.ID: {Value: negative}}); err != nil {
		t.Fatal(err)
	}
	if task, err = s.GetTask(t.Context(), task.ID); err != nil {
		t.Fatal(err)
	}
	if n, ok := task.Values[c.ID].(todo.Number); !ok || n != 0 || math.Signbit(float64(n)) {
		t.Errorf("value = %v, want 0", task.Values[c.ID])
	}
	colls, err := s.ListCollections(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if n, ok := colls[0].Defaults[c.ID].Value.(todo.Number); !ok || n != 0 || math.Signbit(float64(n)) {
		t.Errorf("default = %v, want 0", colls[0].Defaults[c.ID].Value)
	}
}

// TestOpenSaysWhatIsWrongWithTheFile words what can't be opened for the
// user: no SQLite codes, and what to look at.
func TestOpenSaysWhatIsWrongWithTheFile(t *testing.T) {
	dir := t.TempDir()
	text := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(text, []byte(strings.Repeat("not a database ", 100)), 0o600); err != nil {
		t.Fatal(err)
	}
	locked := filepath.Join(dir, "locked.db")
	if err := os.WriteFile(locked, nil, 0o000); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		dir:    dir + " is a directory, not a database file",
		text:   text + " isn't a todomux database",
		locked: "can't open the database " + locked + ": check that you may read and change the file and the directory it is in",
	} {
		if path == locked && os.Getuid() == 0 {
			continue // root may open anything
		}
		store, err := sqlite.Open(t.Context(), path)
		if err == nil {
			store.Close()
			t.Errorf("Open(%s) succeeded", path)
			continue
		}
		if err.Error() != want {
			t.Errorf("Open(%s) = %q, want %q", path, err, want)
		}
	}
}

// TestQuestionMarkInPath shows that a path the driver would cut short is
// refused before anything is made, and that the file it would have opened,
// where tasks may be, is named if there is one.
func TestQuestionMarkInPath(t *testing.T) {
	for name, tt := range map[string]struct {
		path     string // in a directory with a file "tasks" and a directory "dir"
		existing string
	}{
		"nothing there":          {path: "a?b.db"},
		"in a missing directory": {path: "new/a?b.db"},
		"tasks there":            {path: "tasks?b.db", existing: "tasks"},
		"tasks for a directory":  {path: "tasks?b/c.db", existing: "tasks"},
		"options":                {path: "tasks?mode=ro", existing: "tasks"},
		"a directory there":      {path: "dir?b.db"},
		"nothing before it":      {path: "dir/?b.db"},
	} {
		for how, open := range map[string]func(context.Context, string) (*sqlite.Store, error){
			"Open": sqlite.Open, "OpenExisting": sqlite.OpenExisting,
		} {
			t.Run(name+"/"+how, func(t *testing.T) {
				dir := t.TempDir()
				if err := os.WriteFile(filepath.Join(dir, "tasks"), nil, 0o600); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(filepath.Join(dir, "dir"), 0o700); err != nil {
					t.Fatal(err)
				}
				t.Chdir(dir)
				for _, path := range []string{tt.path, dir + "/" + tt.path} {
					want := &sqlite.PathError{Path: path}
					if tt.existing != "" {
						want.Existing = filepath.Join(dir, tt.existing)
					}
					store, err := open(t.Context(), path)
					if err == nil {
						store.Close()
					}
					if got, ok := errors.AsType[*sqlite.PathError](err); !ok || *got != *want {
						t.Errorf("%s(%s) = %#v, want %#v", how, path, err, want)
					}
				}
				var left []string
				err := filepath.WalkDir(dir, func(path string, _ fs.DirEntry, err error) error {
					left = append(left, strings.TrimPrefix(path, dir))
					return err
				})
				if want := []string{"", "/dir", "/tasks"}; err != nil || !slices.Equal(left, want) {
					t.Errorf("there is %q, %v, want %q", left, err, want)
				}
			})
		}
	}
}

// TestNotFoundHasNoSQLInIt keeps the driver's words out of an error a user
// reads when something has gone meanwhile.
func TestNotFoundHasNoSQLInIt(t *testing.T) {
	s, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "todomux.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.GetTask(t.Context(), 99); !errors.Is(err, todo.ErrNotFound) || strings.Contains(err.Error(), "sql") {
		t.Errorf("GetTask = %v, want only that it wasn't found", err)
	}
	if _, err := s.GetView(t.Context(), 99); !errors.Is(err, todo.ErrNotFound) || strings.Contains(err.Error(), "sql") {
		t.Errorf("GetView = %v, want only that it wasn't found", err)
	}
}

// TestFailedConstraintHasNoSQLInIt breaks the schema's own rules, which the
// service checks before: another process may have written in between.
func TestFailedConstraintHasNoSQLInIt(t *testing.T) {
	s, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "todomux.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.CreateCollection(t.Context(), "Work"); err != nil {
		t.Fatal(err)
	}
	_, err = s.CreateCollection(t.Context(), "work")
	if want := `creating collection "work": the name is already taken`; !errors.Is(err, todo.ErrConflict) || err.Error() != want {
		t.Errorf("a name twice: error = %v, want ErrConflict saying %q", err, want)
	}
	_, err = s.CreateTask(t.Context(), todo.Task{CollectionID: 99, Title: "Milk"}, time.Now())
	if want := "creating task in collection 99: the collection doesn't exist"; !errors.Is(err, todo.ErrNotFound) || err.Error() != want {
		t.Errorf("a task of no collection: error = %v, want ErrNotFound saying %q", err, want)
	}
}
