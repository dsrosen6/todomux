// Package sqlite is the SQLite store behind the local todo service. It owns
// the schema and its migrations, the sqlc queries (generated into sqlcgen)
// and opening the database file.
package sqlite

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/pressly/goose/v3"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/dsrosen6/todomux/internal/local"
	"github.com/dsrosen6/todomux/internal/sqlite/sqlcgen"
	"github.com/dsrosen6/todomux/internal/todo"
)

//go:embed migrations/*.sql
var embedded embed.FS

// migrations is the goose migration set. sqlc reads the same directory as
// its schema (see sqlc.yaml).
var migrations = must(fs.Sub(embedded, "migrations"))

// Store is a todomux database file. It is safe for concurrent use.
type Store struct {
	db *sql.DB // nil inside a transaction
	q  *sqlcgen.Queries
}

var _ local.Store = (*Store)(nil)

// InTx runs fn in a transaction, passing it a Store whose every call is part
// of the transaction. The transaction commits if fn returns nil and rolls
// back otherwise. Inside a transaction, InTx just calls fn.
//
// fn must make all its calls through the Store it is given: the database
// has one connection, so a call on the outer Store would wait forever.
func (s *Store) InTx(ctx context.Context, fn func(local.Store) error) error {
	if s.db == nil {
		return fn(s)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("starting transaction: %w", err)
	}
	if err := fn(&Store{q: s.q.WithTx(tx)}); err != nil {
		return errors.Join(err, tx.Rollback())
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing transaction: %w", err)
	}
	return nil
}

// ErrNoDatabase is what [OpenExisting] fails with, naming the path, when
// there is no file there.
var ErrNoDatabase = errors.New("no database")

// A PathError is the refusal of a database path with a "?" in it. SQLite's
// driver takes what follows the "?" for options, and would open the file
// named by what is before it. The error says all there is to say to the
// user, what to do included.
type PathError struct {
	Path string
	// Existing is the file, if there is one, that the driver would have
	// opened for Path. Tasks may be in it, as todomux didn't always refuse
	// such a path.
	Existing string
}

func (e *PathError) Error() string {
	problem := fmt.Sprintf(`the database path %s has a "?" in it, and SQLite takes what follows that for options`, e.Path)
	if e.Existing == "" {
		return problem + `: choose a path without a "?"`
	}
	return problem + fmt.Sprintf(`. Your tasks may be in %s: set the path to that file, or move it to another path without a "?" and set the path to that`, e.Existing)
}

// CheckPath fails with a [*PathError] if there can't be a database at path,
// whether or not there is a file. [Open] and [OpenExisting] do so too: it is
// for who does something else first.
func CheckPath(path string) error {
	opened, _, found := strings.Cut(path, "?")
	if !found {
		return nil
	}
	e := &PathError{Path: path}
	if info, err := os.Stat(opened); err == nil && info.Mode().IsRegular() {
		e.Existing = opened
		if abs, err := filepath.Abs(opened); err == nil {
			e.Existing = abs
		}
	}
	return e
}

// Open opens the database at path, creating the file and its directories if
// they are missing, and applies any pending migrations. It is for who may
// start a database there: [OpenExisting] is for everyone else, since a path
// may be mistyped.
//
// A database that records a migration this binary doesn't have is refused
// before anything is written to it: one written by a newer todomux, or by a
// pre-release todomux whose migrations were later squashed. Before
// migrating a database that already has a schema, Open writes a backup next
// to it named "<path>.bak-v<old version>" and removes older backups. A new database, or
// one at version 0, gets no backup.
//
// What Open creates, backups included, is its owner's alone. The
// permissions of a database that is there stay as they are: see
// [MakePrivate].
//
// A path that [CheckPath] refuses fails before anything is made.
func Open(ctx context.Context, path string) (*Store, error) {
	if err := CheckPath(path); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("creating database directory: %w", err)
	}
	if err := create(path); err != nil {
		return nil, err
	}
	return open(ctx, path, migrations)
}

// ownerOnly are the permissions of a database file and all that goes with
// it.
const ownerOnly fs.FileMode = 0o600

// create makes an empty file for the database at path if there is none,
// which SQLite takes for a new database. SQLite would let others read one
// it made itself; the files it puts beside a database get that one's
// permissions.
func create(path string) error {
	if path == ":memory:" {
		return nil // SQLite's name for no file at all
	}
	// A file that is there isn't opened, not even to look: closing it would
	// drop the locks that this process has on it through SQLite.
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		return nil // any other failure is left to open, which words it
	}
	// Without O_EXCL, this follows a link to a file that isn't there yet.
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, ownerOnly)
	if err != nil {
		return cantOpen(path)
	}
	return f.Close()
}

// MakePrivate takes the permissions that others have on the database at
// path, if there is one, and on the files SQLite keeps beside it.
func MakePrivate(path string) error {
	// SQLite keeps them beside the file that a link leads to.
	path, err := filepath.EvalSymlinks(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var errs []error
	for _, name := range []string{path, path + "-wal", path + "-shm", path + "-journal"} {
		info, err := os.Stat(name)
		if err == nil && info.Mode().IsRegular() && info.Mode().Perm()&^ownerOnly != 0 {
			err = os.Chmod(name, info.Mode().Perm()&ownerOnly)
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// OpenExisting is [Open] for a database that must be there already. Where
// there is no file, it creates nothing and the error wraps [ErrNoDatabase].
func OpenExisting(ctx context.Context, path string) (*Store, error) {
	if err := CheckPath(path); err != nil {
		return nil, err
	}
	// Any other failure is left to open, which words it.
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return nil, fmt.Errorf("%w at %s", ErrNoDatabase, path)
	}
	return open(ctx, path, migrations)
}

// OpenEmpty opens a new database that is only in memory, and gone once
// closed. It stands in for one that doesn't exist yet where reading must
// not create it.
func OpenEmpty(ctx context.Context) (*Store, error) {
	return open(ctx, ":memory:", migrations)
}

// open opens the database at path, whose directory exists and which
// [CheckPath] accepts.
func open(ctx context.Context, path string, migrations fs.FS) (*Store, error) {
	// busy_timeout lets a second process (a `todomux add` beside an open
	// TUI) wait for a write lock instead of failing at once.
	dsn := path + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("opening database %s: %w", path, err)
	}
	// One connection: SQLite serialises writes anyway, and a single
	// connection keeps per-connection state (PRAGMA data_version) meaningful.
	db.SetMaxOpenConns(1)

	// migrate's errors are returned as is: the refusal of a newer database
	// is a complete message for the user.
	if err := migrate(ctx, db, path, migrations); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db, q: sqlcgen.New(db)}, nil
}

// unreadable words err, the failure of the first read of the database at
// path, which is when SQLite opens the file: what is wrong with it, for the
// user, where that can be told.
func unreadable(path string, err error) error {
	e, ok := errors.AsType[*sqlite.Error](err)
	switch {
	case ok && e.Code()&0xff == sqlite3.SQLITE_NOTADB:
		return fmt.Errorf("%s isn't a todomux database", path)
	case ok && e.Code()&0xff == sqlite3.SQLITE_CANTOPEN:
		if info, serr := os.Stat(path); serr == nil && info.IsDir() {
			return fmt.Errorf("%s is a directory, not a database file", path)
		}
		return cantOpen(path)
	}
	return fmt.Errorf("reading applied migrations of %s: %w", path, err)
}

func cantOpen(path string) error {
	return fmt.Errorf("can't open the database %s: check that you may read and change the file and the directory it is in", path)
}

// migrate brings the database at path up to the newest migration in
// migrations, refusing a database that records a migration not among them
// and backing up one with a schema before changing it.
func migrate(ctx context.Context, db *sql.DB, path string, migrations fs.FS) error {
	p, err := goose.NewProvider(goose.DialectSQLite3, db, migrations,
		goose.WithDisableGlobalRegistry(true))
	if err != nil {
		return fmt.Errorf("loading migrations: %w", err)
	}
	applied, err := appliedVersions(ctx, db)
	if err != nil {
		return unreadable(path, err)
	}
	sources := p.ListSources()
	if err := refuseUnknown(path, applied, sources); err != nil {
		return err
	}
	var current int64
	if len(applied) > 0 {
		current = applied[len(applied)-1]
	}
	latest := sources[len(sources)-1].Version
	switch {
	case current == latest:
		return nil
	case current > 0:
		if err := backup(ctx, db, path, current); err != nil {
			return err
		}
	}
	if _, err := p.Up(ctx); err != nil {
		return fmt.Errorf("migrating database %s: %w", path, err)
	}
	return nil
}

// An UnknownMigrationError is the refusal of a database that records a
// migration this todomux doesn't have. It says all there is to say to the
// user, what to do included.
type UnknownMigrationError struct {
	Path    string
	Version int64
}

func (e *UnknownMigrationError) Error() string {
	return fmt.Sprintf("database %s was made by a pre-release or newer todomux: "+
		"it has migration v%d, which this todomux doesn't know. "+
		"Update todomux, or move the database aside to start a new one.", e.Path, e.Version)
}

// refuseUnknown fails if the database at path has applied a migration that
// isn't among sources.
func refuseUnknown(path string, applied []int64, sources []*goose.Source) error {
	known := map[int64]bool{}
	for _, src := range sources {
		known[src.Version] = true
	}
	for _, v := range applied {
		if !known[v] {
			return &UnknownMigrationError{Path: path, Version: v}
		}
	}
	return nil
}

// appliedVersions returns the migrations goose records as applied, lowest
// first: those whose latest row says so (an old goose rolled back by adding
// a row). goose's own version 0 is left out, and a database goose has never
// touched has none. It only reads, so a database migrate refuses is left as
// it was, and goose creates its table only once migrating.
func appliedVersions(ctx context.Context, db *sql.DB) ([]int64, error) {
	var n int
	err := db.QueryRowContext(ctx,
		`SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'goose_db_version'`).Scan(&n)
	if err != nil || n == 0 {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `
		SELECT g.version_id FROM goose_db_version g
		WHERE g.version_id > 0 AND g.is_applied
		  AND g.id = (SELECT max(id) FROM goose_db_version WHERE version_id = g.version_id)
		ORDER BY g.version_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var vs []int64
	for rows.Next() {
		var v int64
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		vs = append(vs, v)
	}
	return vs, rows.Err()
}

// backupPrefix is the name, minus the version, of the backups of the
// database at path.
func backupPrefix(path string) string {
	return path + ".bak-v"
}

// backup writes a copy of the database, at schema version, to
// "<path>.bak-v<version>", which only its owner can read whoever can read
// the database, and then removes every other backup of it, so only the
// latest is kept.
func backup(ctx context.Context, db *sql.DB, path string, version int64) error {
	dst := backupPrefix(path) + strconv.FormatInt(version, 10)
	// VACUUM INTO refuses to overwrite. A backup already at this version is
	// from an earlier failed upgrade of the same, still intact, database.
	if err := os.Remove(dst); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("removing stale backup: %w", err)
	}
	// An empty file it does write to, and keeps that one's permissions.
	f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, ownerOnly)
	if err == nil {
		err = f.Close()
	}
	if err != nil {
		return fmt.Errorf("backing up to %s: %w", dst, err)
	}
	if _, err := db.ExecContext(ctx, "VACUUM INTO ?", dst); err != nil {
		os.Remove(dst) // or it could be taken for a backup
		return fmt.Errorf("backing up to %s: %w", dst, err)
	}

	dir := filepath.Dir(path)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("listing old backups: %w", err)
	}
	prefix := filepath.Base(backupPrefix(path))
	for _, e := range entries {
		name := filepath.Join(dir, e.Name())
		if !strings.HasPrefix(e.Name(), prefix) || name == dst {
			continue
		}
		if err := os.Remove(name); err != nil {
			return fmt.Errorf("removing old backup: %w", err)
		}
	}
	return nil
}

// Close closes the database.
func (s *Store) Close() error {
	return s.db.Close()
}

// DataVersion returns SQLite's PRAGMA data_version for the store's
// connection. It changes when another connection (another Store, or
// another process) commits a write, and never for the store's own writes.
// Only compare values from the same Store. It is unsupported inside a
// transaction, where nothing needs it.
func (s *Store) DataVersion(ctx context.Context) (int64, error) {
	if s.db == nil {
		return 0, fmt.Errorf("reading data version in a transaction: %w", errors.ErrUnsupported)
	}
	// Not a sqlc query: sqlc skips PRAGMAs.
	var v int64
	if err := s.db.QueryRowContext(ctx, "PRAGMA data_version").Scan(&v); err != nil {
		return 0, fmt.Errorf("reading data version: %w", err)
	}
	return v, nil
}

// CreateCollection inserts a collection, after every other. A name already taken (ignoring
// ASCII case) gives an error wrapping [todo.ErrConflict].
func (s *Store) CreateCollection(ctx context.Context, name string) (todo.Collection, error) {
	row, err := s.q.CreateCollection(ctx, name)
	if err != nil {
		return todo.Collection{}, fmt.Errorf("creating collection %q: %w", name, mapErr(err))
	}
	return todo.Collection{ID: todo.CollectionID(row.ID), Name: row.Name, TitleName: row.TitleName,
		CreatedName: row.CreatedName, UpdatedName: row.UpdatedName, BodyName: row.BodyName,
		BodyDefault: row.BodyDefault}, nil
}

// CollectionOrder returns every collection, those in the Trash too, in their
// order.
func (s *Store) CollectionOrder(ctx context.Context) ([]todo.CollectionID, error) {
	rows, err := s.q.CollectionOrder(ctx)
	if err != nil {
		return nil, fmt.Errorf("reading the order of collections: %w", err)
	}
	ids := make([]todo.CollectionID, len(rows))
	for i, id := range rows {
		ids[i] = todo.CollectionID(id)
	}
	return ids, nil
}

// SetCollectionOrder gives collections the order of ids, which must be every
// collection, as [Store.CollectionOrder] returns them.
func (s *Store) SetCollectionOrder(ctx context.Context, ids []todo.CollectionID) error {
	for i, id := range ids {
		if err := s.q.SetCollectionPosition(ctx, sqlcgen.SetCollectionPositionParams{ID: int64(id), Position: int64(i + 1)}); err != nil {
			return fmt.Errorf("ordering collection %d: %w", id, err)
		}
	}
	return nil
}

// ListCollections returns every collection with its task count, in the order
// of [Store.CollectionOrder].
func (s *Store) ListCollections(ctx context.Context) ([]todo.Collection, error) {
	rows, err := s.q.ListCollections(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing collections: %w", err)
	}
	cols := make([]todo.Collection, len(rows))
	for i, r := range rows {
		c := todo.Collection{ID: todo.CollectionID(r.ID), Name: r.Name, TitleName: r.TitleName,
			CreatedName: r.CreatedName, UpdatedName: r.UpdatedName, BodyName: r.BodyName,
			BodyDefault: r.BodyDefault, TaskCount: int(r.TaskCount)}
		if r.Defaults != "{}" || r.DoneWhen != "{}" {
			types, err := s.columnTypes(ctx, c.ID)
			if err != nil {
				return nil, err
			}
			if c.Defaults, err = decodeDefaults(r.Defaults, types); err != nil {
				return nil, fmt.Errorf("collection %d: %w", c.ID, err)
			}
			var check checkDefinition
			if err := json.Unmarshal([]byte(r.DoneWhen), &check); err != nil {
				return nil, fmt.Errorf("collection %d: decoding its check: %w", c.ID, err)
			}
			// One that names a column in the Trash is none for now.
			if _, ok := types[check.Column]; ok {
				c.Check = todo.Check(check)
			}
		}
		cols[i] = c
	}
	return cols, nil
}

// SetDefaults replaces the defaults of the collection with the given ID,
// keeping those of its columns in the Trash, which no read returns.
// A missing collection gives an error wrapping [todo.ErrNotFound].
func (s *Store) SetDefaults(ctx context.Context, id todo.CollectionID, defaults map[todo.ColumnID]todo.Default) error {
	data, err := encodeDefaults(defaults)
	if err != nil {
		return err
	}
	old, err := s.q.GetDefaults(ctx, int64(id))
	if err != nil {
		return rowErr("collection", id, err)
	}
	if data, err = s.keepTrashed(ctx, id, old, data); err != nil {
		return err
	}
	n, err := s.q.SetDefaults(ctx, sqlcgen.SetDefaultsParams{ID: int64(id), Defaults: data})
	if err != nil {
		return fmt.Errorf("setting defaults of collection %d: %w", id, mapErr(err))
	}
	if n == 0 {
		return todo.NotFoundf("there is no collection %d", id)
	}
	return nil
}

// SetBodyDefault sets the text the bodies of new tasks of the collection
// with the given ID start as. A missing collection gives an error
// wrapping [todo.ErrNotFound].
func (s *Store) SetBodyDefault(ctx context.Context, id todo.CollectionID, body string) error {
	n, err := s.q.SetBodyDefault(ctx, sqlcgen.SetBodyDefaultParams{ID: int64(id), BodyDefault: body})
	if err != nil {
		return fmt.Errorf("setting the body default of collection %d: %w", id, err)
	}
	if n == 0 {
		return todo.NotFoundf("there is no collection %d", id)
	}
	return nil
}

// SetCheck sets what new views of the collection with the given ID check
// tasks off with. A missing collection gives an error wrapping
// [todo.ErrNotFound].
func (s *Store) SetCheck(ctx context.Context, id todo.CollectionID, c todo.Check) error {
	data, err := json.Marshal(checkDefinition(c))
	if err != nil {
		return fmt.Errorf("encoding the check of collection %d: %w", id, err)
	}
	n, err := s.q.SetDoneWhen(ctx, sqlcgen.SetDoneWhenParams{ID: int64(id), DoneWhen: string(data)})
	if err != nil {
		return fmt.Errorf("setting the check of collection %d: %w", id, err)
	}
	if n == 0 {
		return todo.NotFoundf("there is no collection %d", id)
	}
	return nil
}

// RenameCollection renames the collection with the given ID. A missing
// collection gives an error wrapping [todo.ErrNotFound], and a name already
// taken (ignoring ASCII case) one wrapping [todo.ErrConflict].
func (s *Store) RenameCollection(ctx context.Context, id todo.CollectionID, name string) error {
	n, err := s.q.RenameCollection(ctx, sqlcgen.RenameCollectionParams{ID: int64(id), Name: name})
	if err != nil {
		return fmt.Errorf("renaming collection %d to %q: %w", id, name, mapErr(err))
	}
	if n == 0 {
		return todo.NotFoundf("there is no collection %d", id)
	}
	return nil
}

// RenameBuiltIns writes the names c gives its built-in columns over
// those of the collection with c.ID. A missing collection gives an error
// wrapping [todo.ErrNotFound].
func (s *Store) RenameBuiltIns(ctx context.Context, c todo.Collection) error {
	n, err := s.q.RenameBuiltIns(ctx, sqlcgen.RenameBuiltInsParams{
		ID:          int64(c.ID),
		TitleName:   c.Title().Name,
		CreatedName: c.Created().Name,
		UpdatedName: c.Updated().Name,
		BodyName:    c.Body().Name,
	})
	if err != nil {
		return fmt.Errorf("renaming the built-in columns of collection %d: %w", c.ID, err)
	}
	if n == 0 {
		return todo.NotFoundf("there is no collection %d", c.ID)
	}
	return nil
}

// DeleteCollection deletes the collection with the given ID for good, and with it
// its columns and tasks. A missing collection gives an error wrapping
// [todo.ErrNotFound].
func (s *Store) DeleteCollection(ctx context.Context, id todo.CollectionID) error {
	n, err := s.q.DeleteCollection(ctx, int64(id))
	if err != nil {
		return fmt.Errorf("deleting collection %d: %w", id, err)
	}
	if n == 0 {
		return todo.NotFoundf("there is no collection %d", id)
	}
	return nil
}

// CreateTask inserts t, created (and updated) at now, and returns it with
// its new ID and times, which are in UTC. A missing collection gives an
// error wrapping [todo.ErrNotFound].
func (s *Store) CreateTask(ctx context.Context, t todo.Task, now time.Time) (todo.Task, error) {
	data, err := encodeValues(t.Values)
	if err != nil {
		return todo.Task{}, err
	}
	stamp := formatTime(now)
	id, err := s.q.CreateTask(ctx, sqlcgen.CreateTaskParams{
		CollectionID: int64(t.CollectionID),
		Title:        t.Title,
		Body:         t.Body,
		Data:         data,
		CreatedAt:    stamp,
	})
	if err != nil {
		return todo.Task{}, fmt.Errorf("creating task in collection %d: %w", t.CollectionID, mapErr(err))
	}
	t.ID = todo.TaskID(id)
	t.Created, _ = time.Parse(time.RFC3339Nano, stamp)
	t.Updated = t.Created
	return t, nil
}

// CopyTask adds a copy of the task with the given ID, created at now, as the
// last of its collection, and returns its ID. A missing task gives an error
// wrapping [todo.ErrNotFound].
func (s *Store) CopyTask(ctx context.Context, id todo.TaskID, now time.Time) (todo.TaskID, error) {
	copied, err := s.q.CopyTask(ctx, sqlcgen.CopyTaskParams{ID: int64(id), CreatedAt: formatTime(now)})
	if err != nil {
		return 0, rowErr("task", id, err)
	}
	return todo.TaskID(copied), nil
}

// PlaceTasks puts tasks of the given collection just before another of its
// tasks, or last if before is 0, in the order they are given.
func (s *Store) PlaceTasks(ctx context.Context, collection todo.CollectionID, ids []todo.TaskID, before todo.TaskID) error {
	at, err := s.q.LastTaskPosition(ctx, int64(collection))
	at++
	if before != 0 && err == nil {
		if at, err = s.q.GetTaskPosition(ctx, int64(before)); err != nil {
			return rowErr("task", before, err)
		}
		err = s.q.ShiftTasks(ctx, sqlcgen.ShiftTasksParams{CollectionID: int64(collection), From: at, By: int64(len(ids))})
	}
	for i, id := range ids {
		if err != nil {
			break
		}
		err = s.q.SetTaskPosition(ctx, sqlcgen.SetTaskPositionParams{ID: int64(id), Position: at + int64(i)})
	}
	if err != nil {
		return fmt.Errorf("moving tasks: %w", err)
	}
	return nil
}

// TaskOrder returns every task in the given collection, those in the Trash
// too, in their order.
func (s *Store) TaskOrder(ctx context.Context, collection todo.CollectionID) ([]todo.TaskID, error) {
	rows, err := s.q.TaskOrder(ctx, int64(collection))
	if err != nil {
		return nil, fmt.Errorf("reading the order of tasks: %w", err)
	}
	ids := make([]todo.TaskID, len(rows))
	for i, id := range rows {
		ids[i] = todo.TaskID(id)
	}
	return ids, nil
}

// formatTime returns t as stored: RFC 3339 in UTC, to the nanosecond.
func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}

// ListTasks returns every task in the given collection, in their order.
// Times are in UTC.
func (s *Store) ListTasks(ctx context.Context, collection todo.CollectionID) ([]todo.Task, error) {
	rows, err := s.q.ListTasks(ctx, int64(collection))
	if err != nil {
		return nil, fmt.Errorf("listing tasks: %w", err)
	}
	return s.decodeTasks(ctx, collection, rows)
}

// ListTrashedTasks is [Store.ListTasks] for the collection's tasks in the
// Trash.
func (s *Store) ListTrashedTasks(ctx context.Context, collection todo.CollectionID) ([]todo.Task, error) {
	rows, err := s.q.ListTrashedTasks(ctx, int64(collection))
	if err != nil {
		return nil, fmt.Errorf("listing tasks in the trash: %w", err)
	}
	return s.decodeTasks(ctx, collection, rows)
}

func (s *Store) decodeTasks(ctx context.Context, collection todo.CollectionID, rows []sqlcgen.Task) ([]todo.Task, error) {
	types, err := s.columnTypes(ctx, collection)
	if err != nil {
		return nil, err
	}
	tasks := make([]todo.Task, len(rows))
	for i, r := range rows {
		if tasks[i], err = decodeTask(r, types); err != nil {
			return nil, err
		}
	}
	return tasks, nil
}

// GetTask returns the task with the given ID, or an error wrapping
// [todo.ErrNotFound]. Times are in UTC.
func (s *Store) GetTask(ctx context.Context, id todo.TaskID) (todo.Task, error) {
	r, err := s.q.GetTask(ctx, int64(id))
	if err != nil {
		return todo.Task{}, rowErr("task", id, err)
	}
	types, err := s.columnTypes(ctx, todo.CollectionID(r.CollectionID))
	if err != nil {
		return todo.Task{}, err
	}
	return decodeTask(r, types)
}

// decodeTask converts a tasks row. types gives the type of each column in
// the task's collection.
func decodeTask(r sqlcgen.Task, types map[todo.ColumnID]todo.ColumnType) (todo.Task, error) {
	values, err := decodeValues(r.Data, types)
	if err != nil {
		return todo.Task{}, fmt.Errorf("task %d: %w", r.ID, err)
	}
	created, err := time.Parse(time.RFC3339Nano, r.CreatedAt)
	if err != nil {
		return todo.Task{}, fmt.Errorf("task %d: created_at: %w", r.ID, err)
	}
	updated, err := time.Parse(time.RFC3339Nano, r.UpdatedAt)
	if err != nil {
		return todo.Task{}, fmt.Errorf("task %d: updated_at: %w", r.ID, err)
	}
	return todo.Task{
		ID:           todo.TaskID(r.ID),
		CollectionID: todo.CollectionID(r.CollectionID),
		Title:        r.Title,
		Body:         r.Body,
		Values:       values,
		Created:      created,
		Updated:      updated,
	}, nil
}

// UpdateTask writes t's title, body and custom values, updated at
// now, keeping its values in columns in the Trash, which no read returns.
// A missing task gives an error wrapping [todo.ErrNotFound].
func (s *Store) UpdateTask(ctx context.Context, t todo.Task, now time.Time) error {
	data, err := s.encodeTask(ctx, t)
	if err != nil {
		return err
	}
	n, err := s.q.UpdateTask(ctx, sqlcgen.UpdateTaskParams{
		ID:        int64(t.ID),
		Title:     t.Title,
		Body:      t.Body,
		Data:      data,
		UpdatedAt: formatTime(now),
	})
	if err != nil {
		return fmt.Errorf("updating task %d: %w", t.ID, mapErr(err))
	}
	if n == 0 {
		return todo.NotFoundf("there is no task %d", t.ID)
	}
	return nil
}

// SetValues writes t's custom values over the task with t.ID, leaving
// its title and updated time alone, and keeping its values in columns in
// the Trash, as [Store.UpdateTask] does. A missing task gives an error
// wrapping [todo.ErrNotFound].
func (s *Store) SetValues(ctx context.Context, t todo.Task) error {
	data, err := s.encodeTask(ctx, t)
	if err != nil {
		return err
	}
	n, err := s.q.SetTaskData(ctx, sqlcgen.SetTaskDataParams{ID: int64(t.ID), Data: data})
	if err != nil {
		return fmt.Errorf("setting values of task %d: %w", t.ID, mapErr(err))
	}
	if n == 0 {
		return todo.NotFoundf("there is no task %d", t.ID)
	}
	return nil
}

// TaskCollection returns the collection of the task with the given ID,
// either of which may be in the Trash. A missing task gives an error
// wrapping [todo.ErrNotFound].
func (s *Store) TaskCollection(ctx context.Context, id todo.TaskID) (todo.CollectionID, error) {
	r, err := s.q.GetTaskData(ctx, int64(id))
	if err != nil {
		return 0, rowErr("task", id, err)
	}
	return todo.CollectionID(r.CollectionID), nil
}

// encodeTask returns the tasks.data JSON for t's values over those of the
// task with t.ID.
func (s *Store) encodeTask(ctx context.Context, t todo.Task) (string, error) {
	data, err := encodeValues(t.Values)
	if err != nil {
		return "", err
	}
	old, err := s.q.GetTaskData(ctx, int64(t.ID))
	if err != nil {
		return "", rowErr("task", t.ID, err)
	}
	return s.keepTrashed(ctx, todo.CollectionID(old.CollectionID), old.Data, data)
}

// DeleteTask deletes the task with the given ID for good. A missing task gives an
// error wrapping [todo.ErrNotFound].
func (s *Store) DeleteTask(ctx context.Context, id todo.TaskID) error {
	n, err := s.q.DeleteTask(ctx, int64(id))
	if err != nil {
		return fmt.Errorf("deleting task %d: %w", id, err)
	}
	if n == 0 {
		return todo.NotFoundf("there is no task %d", id)
	}
	return nil
}

// rowErr returns err, from reading the row of the kind of thing with the
// given ID, as the service reports it: a missing row wraps
// [todo.ErrNotFound].
func rowErr[ID ~int64](kind string, id ID, err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return todo.NotFoundf("there is no %s %d", kind, id)
	}
	return fmt.Errorf("%s %d: %w", kind, id, err)
}

// mapErr replaces the constraint violations that a write can meet with an
// error of the matching todo kind, in words of its own: SQLite's name the
// table and column. A unique constraint is always a name's, and a foreign
// key a collection's.
func mapErr(err error) error {
	if e, ok := errors.AsType[*sqlite.Error](err); ok {
		switch e.Code() {
		case sqlite3.SQLITE_CONSTRAINT_UNIQUE:
			return todo.Conflictf("the name is already taken")
		case sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY:
			return todo.NotFoundf("the collection doesn't exist")
		}
	}
	return err
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
