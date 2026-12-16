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
	latest := latest(t)
	openWith(t, path, migrationSet(t, 1)).Close()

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
	openWith(t, path, realMigrations(t, 1)).Close()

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

	// Up to this migration only: later ones change the views again.
	s := openWith(t, path, realMigrations(t, 2))
	views, err := s.ListViews(t.Context())
	if err != nil {
		t.Fatalf("ListViews: %v", err)
	}
	const oldDone = -1 // the built-in Done's ID before migration 3
	want := []todo.View{
		{
			ID: 1, Name: "Both", Type: todo.ViewNumber, Collection: 1,
			Sorts:   []todo.Sort{{Column: todo.TitleColumnID}, {Column: 10}},
			Columns: []todo.ColumnEntry{{Column: oldDone, Hidden: true}, {Column: 11}},
			Number:  todo.NumberSettings{Aggregate: todo.AggSum, Title: "Hours"},
			Filter: todo.Filter{Join: todo.Or, Conditions: []todo.Condition{
				{Column: oldDone, Op: todo.OpUnchecked},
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

// TestMigrateOptionalDone checks migration 3: the built-in Done becomes a
// Checkbox column named Done in every collection, holding the done flags,
// and views refer to it wherever they referred to Done (-1), including
// inside nested filter groups, and check tasks off with it.
func TestMigrateOptionalDone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todomux.db")
	openWith(t, path, realMigrations(t, 2)).Close()

	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`
		INSERT INTO collections (id, name) VALUES (1, 'Home'), (2, 'Work'), (3, 'Empty');
		INSERT INTO columns (id, collection_id, name, type, position) VALUES
			(10, 1, 'Est', 'number', 1), (11, 1, 'Flag', 'checkbox', 2), (20, 2, 'Notes', 'text', 1);
		INSERT INTO tasks (id, collection_id, title, done, data, created_at, updated_at) VALUES
			(1, 1, 'Milk', 1, '{"10":3}', '2026-01-02T03:04:05Z', '2026-01-02T03:04:05Z'),
			(2, 1, 'Eggs', 0, '{"11":true}', '2026-01-02T03:04:05Z', '2026-01-02T03:04:05Z'),
			(3, 2, 'Report', 1, '{}', '2026-01-02T03:04:05Z', '2026-01-02T03:04:05Z');
		INSERT INTO views (id, name, type, definition) VALUES
			(1, 'Home', 'table', '{"collection": 1,
				"sorts": [{"column": -1, "desc": true}, {"column": -10}, {"column": 10}],
				"columns": [{"column": 10}, {"column": -1, "hidden": true}, {"column": 11}],
				"filter": {"join": "or", "conditions": [
					{"column": -1, "op": "unchecked"},
					{"group": {"conditions": [{"column": -1, "op": "checked"}, {"column": 10, "op": "gt", "number": -1}]}}]}}'),
			(2, 'Work', 'checklist', '{"collection":2,"columns":[{"column":20}]}'),
			(3, 'Empty', 'number', '{"collection":3}');`)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}

	s, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer s.Close()

	collections, err := s.ListCollections(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	done := map[todo.CollectionID]todo.ColumnID{}
	for _, c := range collections {
		if c.TitleName != todo.TitleColumn {
			t.Errorf("collection %q TitleName = %q, want %q", c.Name, c.TitleName, todo.TitleColumn)
		}
		cols, err := s.ListColumns(t.Context(), c.ID)
		if err != nil {
			t.Fatal(err)
		}
		// Done comes first, as the built-in Done was drawn first.
		if len(cols) == 0 || cols[0].Name != "Done" || cols[0].Type != todo.TypeCheckbox {
			t.Fatalf("collection %q columns = %+v, want Done first", c.Name, cols)
		}
		done[c.ID] = cols[0].ID
	}
	homeDone, workDone, emptyDone := done[1], done[2], done[3]

	checked := func(id todo.ColumnID) map[todo.ColumnID]todo.Value {
		return map[todo.ColumnID]todo.Value{id: todo.Checkbox(true)}
	}
	home, err := s.ListTasks(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
	wantHome := []todo.Task{
		{ID: 1, CollectionID: 1, Title: "Milk", Values: map[todo.ColumnID]todo.Value{10: todo.Number(3), homeDone: todo.Checkbox(true)}, Created: at, Updated: at},
		{ID: 2, CollectionID: 1, Title: "Eggs", Values: checked(11), Created: at, Updated: at},
	}
	if !reflect.DeepEqual(home, wantHome) {
		t.Errorf("Home tasks = %+v, want %+v", home, wantHome)
	}
	if work, err := s.ListTasks(t.Context(), 2); err != nil || !reflect.DeepEqual(work, []todo.Task{{ID: 3, CollectionID: 2, Title: "Report", Values: checked(workDone), Created: at, Updated: at}}) {
		t.Errorf("Work tasks = %+v, %v", work, err)
	}

	views, err := s.ListViews(t.Context())
	if err != nil {
		t.Fatalf("ListViews: %v", err)
	}
	want := []todo.View{
		{
			ID: 1, Name: "Home", Type: todo.ViewTable, Collection: 1,
			Sorts:   []todo.Sort{{Column: homeDone, Desc: true}, {Column: -10}, {Column: 10}},
			Columns: []todo.ColumnEntry{{Column: homeDone, Hidden: true}, {Column: 10}, {Column: 11}},
			Filter: todo.Filter{Join: todo.Or, Conditions: []todo.Condition{
				{Column: homeDone, Op: todo.OpUnchecked},
				{Group: &todo.Filter{Conditions: []todo.Condition{
					{Column: homeDone, Op: todo.OpChecked},
					{Column: 10, Op: todo.OpGt, Number: -1},
				}}},
			}},
			Check: todo.Check{Column: homeDone},
		},
		{
			ID: 2, Name: "Work", Type: todo.ViewChecklist, Collection: 2,
			Columns: []todo.ColumnEntry{{Column: workDone}, {Column: 20}},
			Check:   todo.Check{Column: workDone},
		},
		{ID: 3, Name: "Empty", Type: todo.ViewNumber, Collection: 3, Check: todo.Check{Column: emptyDone}},
	}
	if !reflect.DeepEqual(views, want) {
		t.Errorf("views after migrating =\n %+v\nwant\n %+v", views, want)
	}
}

// TestMigrateCreatedUpdated checks migration 5: every collection names
// its new Created and Updated columns, avoiding a name its Title or a
// custom column already has.
func TestMigrateCreatedUpdated(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todomux.db")
	openWith(t, path, realMigrations(t, 4)).Close()

	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`
		INSERT INTO collections (id, name, title_name) VALUES (1, 'Home', 'Title'), (2, 'Log', 'updated'), (3, 'Work', 'Title');
		INSERT INTO columns (id, collection_id, name, type, position) VALUES (10, 3, 'CREATED', 'date', 1);`)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}

	s, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer s.Close()
	collections, err := s.ListCollections(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][2]string{
		"Home": {"Created", "Updated"},
		"Log":  {"Created", "Updated at"},
		"Work": {"Created at", "Updated"},
	}
	for _, c := range collections {
		if got := [2]string{c.CreatedName, c.UpdatedName}; got != want[c.Name] {
			t.Errorf("collection %q names Created and Updated %q, want %q", c.Name, got, want[c.Name])
		}
	}
}

// TestMigrateTaskBody checks migration 6: every collection names its new
// body column Notes, or Body when it already has a column called Notes,
// or Task body when it has both; existing tasks have no body.
func TestMigrateTaskBody(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todomux.db")
	openWith(t, path, realMigrations(t, 5)).Close()

	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`
		INSERT INTO collections (id, name, title_name) VALUES (1, 'Home', 'Title'), (2, 'Log', 'Title'), (3, 'Work', 'notes'), (4, 'Old', 'Title');
		UPDATE collections SET updated_name = 'NOTES' WHERE id = 4;
		INSERT INTO columns (id, collection_id, name, type, position) VALUES (10, 2, 'Notes', 'text', 1), (11, 3, 'BODY', 'text', 1);
		INSERT INTO tasks (id, collection_id, title, created_at, updated_at) VALUES (1, 1, 'Milk', '2026-12-14T09:30:00Z', '2026-12-14T09:30:00Z');`)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}

	s, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer s.Close()
	collections, err := s.ListCollections(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"Home": "Notes", "Log": "Body", "Work": "Task body", "Old": "Body"}
	for _, c := range collections {
		if c.BodyName != want[c.Name] || c.BodyDefault != "" {
			t.Errorf("collection %q names its body %q with default %q, want %q and none", c.Name, c.BodyName, c.BodyDefault, want[c.Name])
		}
	}
	milk, err := s.GetTask(t.Context(), 1)
	if err != nil || milk.Title != "Milk" || milk.Body != "" {
		t.Errorf("GetTask = %+v, %v; want Milk with no body", milk, err)
	}
}
