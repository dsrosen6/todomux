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
		now := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
		svc := local.New(store, local.WithClock(func() time.Time { return now }))
		t.Cleanup(svc.Close)
		return svc
	})
}
