package sqlite_test

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/dsrosen6/todomux/internal/sqlite"
)

// read returns what is in the file at path.
func read(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// names returns the names of the files in dir.
func names(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func wantCollections(t *testing.T, s *sqlite.Store, want ...string) {
	t.Helper()
	cs, err := s.ListCollections(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range cs {
		got = append(got, c.Name)
	}
	if !slices.Equal(got, want) {
		t.Errorf("collections = %q, want %q", got, want)
	}
}

// TestCopyOfAnOpenDatabase has what was just written, which SQLite still
// keeps in a file beside the database.
func TestCopyOfAnOpenDatabase(t *testing.T) {
	dir := t.TempDir()
	path, dst := filepath.Join(dir, "todomux.db"), filepath.Join(dir, "copy.db")
	s := openWith(t, path, migrationSet(t, 0))
	for i, name := range []string{"Groceries", "Work"} {
		if _, err := s.CreateCollection(t.Context(), name); err != nil {
			t.Fatal(err)
		}
		if err := sqlite.Copy(t.Context(), path, dst, i > 0); err != nil {
			t.Fatal(err)
		}
	}
	wantCollections(t, openWith(t, dst, migrationSet(t, 0)), "Groceries", "Work")
	if _, err := s.CreateCollection(t.Context(), "Home"); err != nil {
		t.Errorf("the database can't be used after the copy: %v", err)
	}
}

// TestCopyChangesNothing copies a database in an older format and one in a
// newer as they are.
func TestCopyChangesNothing(t *testing.T) {
	for name, migrations := range map[string]fs.FS{
		"older": realMigrations(t, 1), "newer": migrationSet(t, 1),
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path, dst := filepath.Join(dir, "todomux.db"), filepath.Join(dir, "copy.db")
			openWith(t, path, migrations).Close()
			before := read(t, path)
			if err := sqlite.Copy(t.Context(), path, dst, false); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(read(t, path), before) {
				t.Error("the database was changed")
			}
			if got, want := names(t, dir), []string{"copy.db", "todomux.db"}; !slices.Equal(got, want) {
				t.Errorf("there is %q, want %q", got, want)
			}
			// It opens with the same migrations, which make no backup of it,
			// as there is nothing to upgrade.
			openWith(t, dst, migrations).Close()
			if got := backups(t, dir); len(got) != 0 {
				t.Errorf("the copy was upgraded: %q", got)
			}
		})
	}
}

func TestCopyOntoAFile(t *testing.T) {
	dir := t.TempDir()
	path, dst := filepath.Join(dir, "todomux.db"), filepath.Join(dir, "copy.db")
	openWith(t, path, migrationSet(t, 0)).Close()
	if err := os.WriteFile(dst, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.db")
	if err := os.Symlink(dst, link); err != nil {
		t.Fatal(err)
	}
	before := names(t, dir)

	for _, to := range []string{dst, link} {
		if err := sqlite.Copy(t.Context(), path, to, false); !errors.Is(err, fs.ErrExist) {
			t.Errorf("Copy onto %s = %v, want that it exists", to, err)
		}
	}
	// A copy that fails once the file to replace it with is there.
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := sqlite.Copy(ctx, path, dst, true); err == nil {
		t.Error("a cancelled Copy succeeded")
	}
	if got := read(t, dst); string(got) != "mine" {
		t.Errorf("the file holds %q, want it as it was", got)
	}

	// Through a link it is the link's file that is replaced.
	if err := sqlite.Copy(t.Context(), path, link, true); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&fs.ModeSymlink == 0 {
		t.Errorf("the link is now %v, %v", info, err)
	}
	if got := names(t, dir); !slices.Equal(got, before) {
		t.Errorf("there is %q, want %q", got, before)
	}
	openWith(t, dst, migrationSet(t, 0)).Close()
}

// TestCopyRefuses the database itself, whatever it is called, and names that
// SQLite or an upgrade uses beside it, with replace or without.
func TestCopyRefuses(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "todomux.db")
	s := openWith(t, path, migrationSet(t, 0)) // stays open, so there is a -wal
	if _, err := s.CreateCollection(t.Context(), "Groceries"); err != nil {
		t.Fatal(err)
	}
	link, hard := filepath.Join(dir, "link.db"), filepath.Join(dir, "hard.db")
	linked := filepath.Join(t.TempDir(), "dir")
	for _, err := range []error{os.Symlink(path, link), os.Link(path, hard), os.Symlink(dir, linked)} {
		if err != nil {
			t.Fatal(err)
		}
	}
	const itself, kept = "is the database itself", "is a name kept for files that belong to the database"
	before, wal := names(t, dir), read(t, path+"-wal")
	for _, tt := range []struct{ path, dst, want string }{
		{path, path, itself},
		{path, link, itself},
		{path, hard, itself},
		{path, filepath.Join(linked, "todomux.db"), itself},
		{link, path, itself},
		{path, path + "-wal", kept},
		{path, path + "-shm", kept},
		{path, path + "-journal", kept},
		{link, path + "-wal", kept},
		{path, filepath.Join(linked, "todomux.db-wal"), kept},
		{path, path + ".bak-v3", kept},
		{path, path + ".bak-vacation", kept},
		{path, dir, "is a directory"},
		{path, filepath.Join(dir, "a?b.db"), `has a "?" in it`},
		{path, filepath.Join(dir, "new", "copy.db"), "no such file or directory"},
	} {
		for _, replace := range []bool{false, true} {
			err := sqlite.Copy(t.Context(), tt.path, tt.dst, replace)
			if err == nil || !strings.Contains(err.Error(), tt.want) || errors.Is(err, fs.ErrExist) {
				t.Errorf("Copy(%s, %s, %t) = %v, want that it %s", tt.path, tt.dst, replace, err, tt.want)
			}
		}
	}
	if got := names(t, dir); !slices.Equal(got, before) {
		t.Errorf("there is %q, want %q", got, before)
	}
	if !bytes.Equal(read(t, path+"-wal"), wal) {
		t.Error("the -wal file was changed")
	}
	wantCollections(t, s, "Groceries")
}

// TestCopyOntoAnOpenDatabase refuses a file with changes of its own in a file
// beside it, which SQLite would apply to the copy: while it is open, after a
// crash, and when only the file beside it is left.
func TestCopyOntoAnOpenDatabase(t *testing.T) {
	dir := t.TempDir()
	path, dst := filepath.Join(dir, "todomux.db"), filepath.Join(dir, "copy.db")
	openWith(t, path, migrationSet(t, 0)).Close()
	if err := sqlite.Copy(t.Context(), path, dst, false); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.db")
	if err := os.Symlink(dst, link); err != nil {
		t.Fatal(err)
	}
	s := openWith(t, dst, migrationSet(t, 0))
	if _, err := s.CreateCollection(t.Context(), "Mine"); err != nil {
		t.Fatal(err)
	}
	wal, before := read(t, dst+"-wal"), names(t, dir)
	refused := func(when, to string, replace bool) {
		t.Helper()
		err := sqlite.Copy(t.Context(), path, to, replace)
		if err == nil || !strings.Contains(err.Error(), "is open, or wasn't closed properly") {
			t.Errorf("%s: Copy onto %s = %v, want it refused", when, to, err)
		}
	}
	refused("open", dst, true)
	refused("open", link, true)
	if err := sqlite.Copy(t.Context(), path, dst, false); !errors.Is(err, fs.ErrExist) {
		t.Errorf("without replace, Copy = %v, want that it exists", err)
	}
	if got := names(t, dir); !slices.Equal(got, before) {
		t.Errorf("there is %q, want %q", got, before)
	}
	wantCollections(t, s, "Mine")
	s.Close()

	for _, side := range []string{"-wal", "-shm", "-journal"} { // as a crash leaves them
		if err := os.WriteFile(dst+side, wal, 0o600); err != nil {
			t.Fatal(err)
		}
		refused("after a crash with "+side, dst, true)
		if err := os.Rename(dst, dst+".away"); err != nil {
			t.Fatal(err)
		}
		refused("with only "+side+" left", dst, false)
		if _, err := os.Stat(dst); err == nil {
			t.Error("a copy was made")
		}
		if err := errors.Join(os.Rename(dst+".away", dst), os.Remove(dst+side)); err != nil {
			t.Fatal(err)
		}
	}
	// Closed properly, it can be replaced.
	if err := sqlite.Copy(t.Context(), path, dst, true); err != nil {
		t.Fatal(err)
	}
	wantCollections(t, openWith(t, dst, migrationSet(t, 0)))
}
