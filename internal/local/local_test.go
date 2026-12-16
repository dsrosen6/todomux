package local_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/dsrosen6/todomux/internal/local"
	"github.com/dsrosen6/todomux/internal/sqlite"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/todo/todotest"
)

func TestService(t *testing.T) {
	todotest.Run(t, func(t *testing.T) todo.Service {
		store, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "todomux.db"))
		if err != nil {
			t.Fatalf("sqlite.Open: %v", err)
		}
		t.Cleanup(func() { store.Close() })
		// The real clock: the contract says relative dates in filters
		// follow the local wall clock. Pure compute tests fix the time.
		svc := local.New(store)
		t.Cleanup(svc.Close)
		return svc
	})
}

func TestServiceClocked(t *testing.T) {
	todotest.RunClocked(t, func(t *testing.T, now func() time.Time) todo.Service {
		store, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "todomux.db"))
		if err != nil {
			t.Fatalf("sqlite.Open: %v", err)
		}
		t.Cleanup(func() { store.Close() })
		svc := local.New(store, local.WithClock(now))
		t.Cleanup(svc.Close)
		return svc
	})
}
