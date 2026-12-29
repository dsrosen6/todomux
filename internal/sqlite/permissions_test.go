//go:build unix

package sqlite_test

import (
	"fmt"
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

func wantPerm(t *testing.T, path string, want fs.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Error(err)
	} else if got := info.Mode().Perm(); got != want {
		t.Errorf("permissions of %s = %v, want %v", filepath.Base(path), got, want)
	}
}

func TestNewDatabaseIsItsOwnersAlone(t *testing.T) {
	umask(t)
	dir := filepath.Join(t.TempDir(), "nested", "dirs")
	path := filepath.Join(dir, "todomux.db")
	link := filepath.Join(t.TempDir(), "link.db")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		t.Fatal(err)
	}
	s, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateCollection(t.Context(), "Work"); err != nil {
		t.Fatal(err)
	}
	wantPerm(t, filepath.Dir(dir), 0o755) // it was there
	wantPerm(t, dir, 0o700)
	for _, f := range []string{path, path + "-wal", path + "-shm"} {
		wantPerm(t, f, 0o600)
	}
	s.Close()

	// So is one made through a link that leads nowhere yet.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if s, err = sqlite.Open(t.Context(), link); err != nil {
		t.Fatal(err)
	}
	s.Close()
	wantPerm(t, path, 0o600)
}

// TestOpenInMemory makes no file by the name that SQLite has for none.
func TestOpenInMemory(t *testing.T) {
	t.Chdir(t.TempDir())
	s, err := sqlite.Open(t.Context(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	if left, err := os.ReadDir("."); err != nil || len(left) != 0 {
		t.Errorf("it left %v, %v", left, err)
	}
}

// TestBackupIsItsOwnersAlone is so even where others may read the database.
func TestBackupIsItsOwnersAlone(t *testing.T) {
	umask(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "todomux.db")
	openWith(t, path, migrationSet(t, 0)).Close()
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	openWith(t, path, migrationSet(t, 1)).Close()
	wantPerm(t, path, 0o644)
	wantPerm(t, filepath.Join(dir, fmt.Sprintf("todomux.db.bak-v%d", latest(t))), 0o600)
}

func TestMakePrivate(t *testing.T) {
	umask(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "todomux.db")
	if err := sqlite.MakePrivate(path); err != nil {
		t.Errorf("with no database: %v", err)
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := sqlite.MakePrivate(dir); err != nil {
		t.Error(err)
	}
	wantPerm(t, dir, 0o755) // no database, and no use without its x

	for _, f := range []string{path, path + "-wal", path + "-shm"} {
		if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(t.TempDir(), "link.db")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if err := sqlite.MakePrivate(link); err != nil {
		t.Error(err)
	}
	for _, f := range []string{path, path + "-wal", path + "-shm"} {
		wantPerm(t, f, 0o600)
	}

	// It takes permissions, and gives none.
	if err := os.Chmod(path, 0o444); err != nil {
		t.Fatal(err)
	}
	if err := sqlite.MakePrivate(path); err != nil {
		t.Error(err)
	}
	wantPerm(t, path, 0o400)
}

// TestCopyIsItsOwnersAlone is so whatever the umask, and whoever may read the
// database or the file replaced.
func TestCopyIsItsOwnersAlone(t *testing.T) {
	umask(t)
	for _, mask := range []int{0, 0o022, 0o777} {
		dir := t.TempDir()
		path, dst := filepath.Join(dir, "todomux.db"), filepath.Join(dir, "copy.db")
		openWith(t, path, migrationSet(t, 0)).Close()
		if err := os.Chmod(path, 0o644); err != nil {
			t.Fatal(err)
		}
		for _, replace := range []bool{false, true} {
			syscall.Umask(mask)
			err := sqlite.Copy(t.Context(), path, dst, replace)
			syscall.Umask(0o022)
			if err != nil {
				t.Fatalf("umask %#o: %v", mask, err)
			}
			wantPerm(t, dst, 0o600)
			wantPerm(t, path, 0o644)
			if err := os.Chmod(dst, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
}
