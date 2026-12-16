// Package sqlite is the SQLite store behind the local todo service. It owns
// the schema and its migrations, the sqlc queries (generated into sqlcgen)
// and opening the database file.
package sqlite

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/pressly/goose/v3"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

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
	db *sql.DB
	q  *sqlcgen.Queries
}

// Open opens the database at path, creating the file and its directories if
// they are missing, and applies any pending migrations.
func Open(ctx context.Context, path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("creating database directory: %w", err)
	}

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

	if err := migrate(ctx, db); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrating database %s: %w", path, err)
	}
	return &Store{db: db, q: sqlcgen.New(db)}, nil
}

func migrate(ctx context.Context, db *sql.DB) error {
	p, err := goose.NewProvider(goose.DialectSQLite3, db, migrations,
		goose.WithDisableGlobalRegistry(true))
	if err != nil {
		return err
	}
	_, err = p.Up(ctx)
	return err
}

// Close closes the database.
func (s *Store) Close() error {
	return s.db.Close()
}

// CreateCollection inserts a collection. A name already taken (ignoring
// ASCII case) gives an error wrapping [todo.ErrConflict].
func (s *Store) CreateCollection(ctx context.Context, name string) (todo.Collection, error) {
	row, err := s.q.CreateCollection(ctx, name)
	if err != nil {
		return todo.Collection{}, fmt.Errorf("creating collection %q: %w", name, mapErr(err))
	}
	return todo.Collection{ID: todo.CollectionID(row.ID), Name: row.Name}, nil
}

// ListCollections returns every collection with its task count, in
// creation order.
func (s *Store) ListCollections(ctx context.Context) ([]todo.Collection, error) {
	rows, err := s.q.ListCollections(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing collections: %w", err)
	}
	cols := make([]todo.Collection, len(rows))
	for i, r := range rows {
		cols[i] = todo.Collection{ID: todo.CollectionID(r.ID), Name: r.Name, TaskCount: int(r.TaskCount)}
	}
	return cols, nil
}

// CreateTask inserts t, created at now, and returns it with its new ID. A
// missing collection gives an error wrapping [todo.ErrNotFound].
func (s *Store) CreateTask(ctx context.Context, t todo.Task, now time.Time) (todo.Task, error) {
	if len(t.Values) > 0 {
		// yagni: custom values arrive with columns.
		return todo.Task{}, fmt.Errorf("storing custom values: %w", errors.ErrUnsupported)
	}
	id, err := s.q.CreateTask(ctx, sqlcgen.CreateTaskParams{
		CollectionID: int64(t.CollectionID),
		Title:        t.Title,
		Done:         boolInt(t.Done),
		Data:         "{}",
		CreatedAt:    now.UTC().Format(time.RFC3339Nano),
	})
	if err != nil {
		return todo.Task{}, fmt.Errorf("creating task in collection %d: %w", t.CollectionID, mapErr(err))
	}
	t.ID = todo.TaskID(id)
	return t, nil
}

// mapErr wraps constraint violations in the matching todo sentinel.
func mapErr(err error) error {
	if e, ok := errors.AsType[*sqlite.Error](err); ok {
		switch e.Code() {
		case sqlite3.SQLITE_CONSTRAINT_UNIQUE:
			return fmt.Errorf("%w: %w", todo.ErrConflict, err)
		case sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY:
			return fmt.Errorf("%w: %w", todo.ErrNotFound, err)
		}
	}
	return err
}

func boolInt(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
