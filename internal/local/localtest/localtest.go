// Package localtest builds real local services for tests outside local:
// the TUI and CLI test against the real service over a temporary SQLite
// file, never a fake.
package localtest

import (
	"path/filepath"
	"testing"

	"github.com/dsrosen6/todomux/internal/local"
	"github.com/dsrosen6/todomux/internal/sqlite"
)

// Open opens the database at path, closing the service and the database
// when the test ends.
func Open(t testing.TB, path string, opts ...local.Option) *local.Service {
	t.Helper()
	store, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	svc := local.New(store, opts...)
	t.Cleanup(svc.Close) // runs before the store closes
	return svc
}

// New returns a service over a fresh database in a temporary directory.
func New(t testing.TB, opts ...local.Option) *local.Service {
	t.Helper()
	return Open(t, filepath.Join(t.TempDir(), "todomux.db"), opts...)
}
