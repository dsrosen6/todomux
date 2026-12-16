package sqlite_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/dsrosen6/todomux/internal/local"
	"github.com/dsrosen6/todomux/internal/sqlite"
)

func TestInTx(t *testing.T) {
	s, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "todomux.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer s.Close()
	ctx := t.Context()
	names := func() []string {
		t.Helper()
		cs, err := s.ListCollections(ctx)
		if err != nil {
			t.Fatalf("ListCollections: %v", err)
		}
		var out []string
		for _, c := range cs {
			out = append(out, c.Name)
		}
		return out
	}

	// A failing function rolls back everything it wrote, even through a
	// nested InTx.
	boom := errors.New("boom")
	err = s.InTx(ctx, func(tx local.Store) error {
		if _, err := tx.CreateCollection(ctx, "Rolled back"); err != nil {
			return err
		}
		return tx.InTx(ctx, func(inner local.Store) error {
			if _, err := inner.CreateCollection(ctx, "Also rolled back"); err != nil {
				return err
			}
			return boom
		})
	})
	if !errors.Is(err, boom) {
		t.Fatalf("InTx error = %v, want %v", err, boom)
	}
	if got := names(); len(got) != 0 {
		t.Fatalf("after a failed InTx, collections = %v, want none", got)
	}

	// A succeeding one commits.
	err = s.InTx(ctx, func(tx local.Store) error {
		for _, name := range []string{"Home", "Work"} {
			if _, err := tx.CreateCollection(ctx, name); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("InTx: %v", err)
	}
	if got := names(); len(got) != 2 {
		t.Fatalf("after InTx, collections = %v, want Home and Work", got)
	}
}
