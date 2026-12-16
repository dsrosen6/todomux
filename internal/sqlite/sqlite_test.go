package sqlite_test

import (
	"database/sql"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"testing/fstest"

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

// migrationSet returns the embedded init migration followed by n extra
// test-only migrations, versions 2 through n+1, to simulate upgrades.
func migrationSet(t *testing.T, n int) fstest.MapFS {
	t.Helper()
	init, err := os.ReadFile(filepath.Join("migrations", "00001_init.sql"))
	if err != nil {
		t.Fatal(err)
	}
	fsys := fstest.MapFS{"00001_init.sql": {Data: init}}
	for v := 2; v <= n+1; v++ {
		fsys[fmt.Sprintf("%05d_extra.sql", v)] = &fstest.MapFile{
			Data: fmt.Appendf(nil, "-- +goose Up\nCREATE TABLE extra%d (id INTEGER PRIMARY KEY);\n", v),
		}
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

	openWith(t, path, migrationSet(t, 1)).Close()
	if got, want := backups(t, dir), []string{"todomux.db.bak-v1"}; !slices.Equal(got, want) {
		t.Fatalf("after upgrade to v2, backups = %v, want %v", got, want)
	}

	// The backup is the v1 database with its data: the current binary opens
	// it without migrating.
	bak := openWith(t, filepath.Join(dir, "todomux.db.bak-v1"), migrationSet(t, 0))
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
	if got, want := backups(t, dir), []string{"todomux.db.bak-v2"}; !slices.Equal(got, want) {
		t.Errorf("after upgrade to v3, backups = %v, want %v", got, want)
	}

	// Opening an up-to-date database takes no backup.
	openWith(t, path, migrationSet(t, 2)).Close()
	if got, want := backups(t, dir), []string{"todomux.db.bak-v2"}; !slices.Equal(got, want) {
		t.Errorf("after reopening at v3, backups = %v, want %v", got, want)
	}
}

func TestOpenRefusesNewerDatabase(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "todomux.db")
	// One version past the embedded migrations.
	entries, err := os.ReadDir("migrations")
	if err != nil {
		t.Fatal(err)
	}
	latest := len(entries)
	openWith(t, path, migrationSet(t, latest)).Close()

	s, err := sqlite.Open(t.Context(), path)
	if err == nil {
		s.Close()
		t.Fatalf("Open of a v%d database by a v%d binary succeeded, want refusal", latest+1, latest)
	}
	want := fmt.Sprintf("database is schema v%d; this todomux knows up to v%d. Upgrade todomux.", latest+1, latest)
	if err.Error() != want {
		t.Errorf("error = %q, want %q", err, want)
	}
	if got := backups(t, dir); len(got) != 0 {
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

// TestMigrateSingleCollectionViews checks migration 2: a view saved with
// several sources keeps the first, and loses its references to the
// columns of the others.
func TestMigrateSingleCollectionViews(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todomux.db")
	openWith(t, path, migrationSet(t, 0)).Close()

	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`
		INSERT INTO collections (id, name) VALUES (1, 'Home'), (2, 'Work');
		INSERT INTO columns (id, collection_id, name, type, position) VALUES
			(10, 1, 'Est', 'number', 1), (11, 1, 'Notes', 'text', 2), (20, 2, 'Est', 'number', 1);
		INSERT INTO views (id, name, type, definition) VALUES
			(1, 'Both', 'number', '{"sources":[1,2],
				"sorts":[{"column":20,"desc":true},{"column":-2},{"column":10}],
				"columns":[{"column":-3},{"column":20,"hidden":true},{"column":-1,"hidden":true},{"column":11}],
				"number":{"aggregate":"sum","column":20,"title":"Hours"},
				"filter":{"join":"or","conditions":[
					{"column":20,"op":"gt","number":1},
					{"column":-1,"op":"unchecked"},
					{"column":11,"op":"empty"},
					{"group":{"conditions":[{"column":-2,"op":"empty"}]}}]}}'),
			(2, 'Work', 'checklist', '{"sources":[2]}');`)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}

	s, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer s.Close()
	views, err := s.ListViews(t.Context())
	if err != nil {
		t.Fatalf("ListViews: %v", err)
	}
	want := []todo.View{
		{
			ID: 1, Name: "Both", Type: todo.ViewNumber, Collection: 1,
			Sorts:   []todo.Sort{{Column: todo.TitleColumnID}, {Column: 10}},
			Columns: []todo.ColumnEntry{{Column: todo.DoneColumnID, Hidden: true}, {Column: 11}},
			Number:  todo.NumberSettings{Aggregate: todo.AggSum, Title: "Hours"},
			Filter: todo.Filter{Join: todo.Or, Conditions: []todo.Condition{
				{Column: todo.DoneColumnID, Op: todo.OpUnchecked},
				{Column: 11, Op: todo.OpEmpty},
				{Group: &todo.Filter{Conditions: []todo.Condition{{Column: todo.TitleColumnID, Op: todo.OpEmpty}}}},
			}},
		},
		{ID: 2, Name: "Work", Type: todo.ViewChecklist, Collection: 2},
	}
	if !reflect.DeepEqual(views, want) {
		t.Errorf("views after migrating =\n %+v\nwant\n %+v", views, want)
	}
}
