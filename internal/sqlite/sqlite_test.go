package sqlite_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dsrosen6/todomux/internal/sqlite"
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
