//go:build unix

package cli_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/dsrosen6/todomux/internal/sqlite"
)

// umask has new files readable by everybody, unless they are made
// otherwise, whatever the umask of who runs the tests.
func umask(t *testing.T) {
	old := syscall.Umask(0o022)
	t.Cleanup(func() { syscall.Umask(old) })
}

func perm(t *testing.T, path string) fs.FileMode {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

// TestDatabasePermissions makes a database at the default path its owner's
// alone, and leaves one at a path the user chose as it is.
func TestDatabasePermissions(t *testing.T) {
	umask(t)
	chosen := func(h *harness) string { return filepath.Join(h.home, "shared", "tasks.db") }
	tests := []struct {
		name  string
		path  func(h *harness) string
		setup func(h *harness)
		args  []string
		want  fs.FileMode
	}{
		{"default", (*harness).defaultDB, func(*harness) {}, nil, 0o600},
		{"XDG_DATA_HOME", func(h *harness) string { return filepath.Join(h.home, "data", "todomux", "todomux.db") },
			func(h *harness) { h.env["XDG_DATA_HOME"] = filepath.Join(h.home, "data") }, nil, 0o600},
		{"--db", chosen, func(*harness) {}, []string{"--db"}, 0o644},
		{"TODOMUX_DB", chosen, func(h *harness) { h.env["TODOMUX_DB"] = chosen(h) }, nil, 0o644},
		{"db in the file", chosen, func(h *harness) {
			h.writeConfig(filepath.Join(h.home, ".config", "todomux", "config.json"), `{"db": "`+chosen(h)+`"}`)
		}, nil, 0o644},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			tt.setup(h)
			path := tt.path(h)
			args := tt.args
			if args != nil {
				args = append(args, path)
			}
			wantSuccess(t, h.run(args...)) // the app makes it
			if got := perm(t, path); got != 0o600 {
				t.Errorf("a new database's permissions = %v, want 0600", got)
			}
			if got := perm(t, filepath.Dir(path)); got != 0o700 {
				t.Errorf("a new directory's permissions = %v, want 0700", got)
			}
			for _, cmd := range [][]string{nil, {"add", "Buy milk", "-c", "Groceries"}} {
				if cmd != nil {
					createCollections(t, h.service(path), "Groceries")
				}
				if err := os.Chmod(path, 0o644); err != nil {
					t.Fatal(err)
				}
				wantSuccess(t, h.run(append(cmd, args...)...))
				if got := perm(t, path); got != tt.want {
					t.Errorf("after todomux %v, an existing database's permissions = %v, want %v", cmd, got, tt.want)
				}
			}
		})
	}
}

// TestServeMakesItsDirectoryPrivate is about the certificate too, which it
// makes first, beside the default database.
func TestServeMakesItsDirectoryPrivate(t *testing.T) {
	umask(t)
	h := newHarness(t)
	h.env["TODOMUX_TOKEN"] = token
	h.serve("--listen", "127.0.0.1:0").stop()
	if got := perm(t, filepath.Dir(h.defaultDB())); got != 0o700 {
		t.Errorf("the directory's permissions = %v, want 0700", got)
	}
	if got := perm(t, h.defaultDB()); got != 0o600 {
		t.Errorf("the database's permissions = %v, want 0600", got)
	}
}

// TestDatabaseThatStaysReadable opens a database whose permissions can't all
// be changed.
func TestDatabaseThatStaysReadable(t *testing.T) {
	h := newHarness(t)
	createCollections(t, h.service(h.defaultDB()), "Groceries")
	// Changing another user's file fails, which takes another user to test.
	// So does a link that leads to itself, where SQLite looks for a file it
	// can do without.
	loop := h.defaultDB() + "-journal"
	if err := os.Symlink(loop, loop); err != nil {
		t.Fatal(err)
	}
	if err := sqlite.MakePrivate(h.defaultDB()); err == nil {
		t.Fatal("MakePrivate succeeded, so this shows nothing")
	}
	wantSuccess(t, h.run("add", "Buy milk"))
	if got := taskCounts(t, h.service(h.defaultDB())); got["Groceries"] != 1 {
		t.Errorf("task counts = %v, want Groceries: 1", got)
	}
}
