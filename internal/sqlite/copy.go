package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

// Copy writes a copy of the database at path to the file dst, an absolute
// path, which only its owner can read. It is safe while others use the
// database, has all that they have committed, and changes nothing there: a
// database in an older format, or a newer one, is copied as it is.
//
// If dst exists, the error wraps [fs.ErrExist], unless replace is set. The
// database itself is never replaced, however dst names it, nor is a file
// that SQLite keeps beside it, and a name that [Open] would remove with its
// own old backups is refused. So is one with such files beside it, which SQLite
// would take for the copy's. When Copy fails, dst is as it was. Without a
// database at path the error wraps [ErrNoDatabase], and nothing is made.
func Copy(ctx context.Context, path, dst string, replace bool) (err error) {
	if err := checkExisting(path); err != nil {
		return err
	}
	// Not [open], which upgrades the database and sets its journal mode.
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)")
	if err != nil {
		return fmt.Errorf("opening database %s: %w", path, err)
	}
	defer func() {
		if cerr := db.Close(); err == nil && cerr != nil {
			err = fmt.Errorf("closing database: %w", cerr)
		}
	}()
	db.SetMaxOpenConns(1)
	if _, err := appliedVersions(ctx, db); err != nil {
		return unreadable(path, err)
	}

	// A link's own file is what is replaced, not the link.
	if file, err := filepath.EvalSymlinks(dst); err == nil {
		dst = file
	}
	if err := checkCopy(path, dst); err != nil {
		return err
	}
	// Without replace, that the file exists is the first thing to say.
	if _, err := os.Lstat(dst); err != nil || replace {
		if err := checkNoneBeside(dst); err != nil {
			return err
		}
	}
	f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, ownerOnly)
	if replace && errors.Is(err, fs.ErrExist) {
		f, err = os.CreateTemp(filepath.Dir(dst), ".todomux-backup-*")
	}
	if err != nil {
		if e, ok := errors.AsType[*fs.PathError](err); ok {
			err = e.Err // without the path, which may be the temporary one
		}
		return fmt.Errorf("can't make the copy %s: %w", dst, err)
	}
	if err := copyInto(ctx, db, f); err != nil {
		return fmt.Errorf("copying the database to %s: %w", dst, err)
	}
	if f.Name() == dst {
		return nil
	}
	// Another program may have opened the file while the copy was made.
	if err := checkNoneBeside(dst); err != nil {
		os.Remove(f.Name())
		return err
	}
	if err := os.Rename(f.Name(), dst); err != nil {
		os.Remove(f.Name())
		return fmt.Errorf("replacing %s: %w", dst, err)
	}
	return nil
}

// checkExisting fails if there is no database at path, or can be none (see
// [CheckPath]). Any other trouble with the file is left to opening it, which
// words it.
func checkExisting(path string) error {
	if err := CheckPath(path); err != nil {
		return err
	}
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return fmt.Errorf("%w at %s", ErrNoDatabase, path)
	}
	return nil
}

// checkCopy fails if a copy of the database at path can't be called dst,
// whether or not there is such a file.
func checkCopy(path, dst string) error {
	if strings.Contains(dst, "?") {
		return fmt.Errorf(`the name of the copy, %s, has a "?" in it, and todomux can't open such a database: choose another name`, dst)
	}
	if info, err := os.Stat(dst); err == nil {
		db, err := os.Stat(path)
		switch {
		case err != nil:
			return err
		case os.SameFile(info, db):
			return fmt.Errorf("%s is the database itself: choose another file for the copy", dst)
		case info.IsDir():
			return fmt.Errorf("%s is a directory: name a file in it for the copy", dst)
		case !info.Mode().IsRegular():
			return fmt.Errorf("%s isn't an ordinary file: choose another for the copy", dst)
		}
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	dir, err := os.Stat(filepath.Dir(dst))
	if err != nil {
		return nil // making the file fails too, and says why
	}
	for _, db := range []string{path, real} {
		if beside, err := os.Stat(filepath.Dir(db)); err != nil || !os.SameFile(dir, beside) {
			continue
		}
		// In lower case, as some file systems don't tell the two apart.
		name := strings.ToLower(filepath.Base(dst))
		db := strings.ToLower(filepath.Base(db))
		side, ok := strings.CutPrefix(name, db)
		if ok && slices.Contains(sideFiles, side) || strings.HasPrefix(name, backupPrefix(db)) {
			return fmt.Errorf("%s is a name kept for files that belong to the database: choose another for the copy", dst)
		}
	}
	return nil
}

// sideFiles are what SQLite adds to a database's name for the files it keeps
// beside it.
var sideFiles = []string{"-wal", "-shm", "-journal"}

// checkNoneBeside fails if there are files that SQLite keeps beside a database
// at dst. They are there while a program has it open, or after one crashed,
// and SQLite would apply the changes in them to a new file of that name.
func checkNoneBeside(dst string) error {
	for _, side := range sideFiles {
		if _, err := os.Lstat(dst + side); err == nil {
			return fmt.Errorf("%s belongs to a database at %s that is open, or wasn't closed properly: close it, or choose another file for the copy", dst+side, dst)
		} else if !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, syscall.ENOTDIR) {
			return err
		}
	}
	return nil
}

// copyInto writes a copy of db to f, a new and empty file, and closes it. If
// that fails it removes the file.
func copyInto(ctx context.Context, db *sql.DB, f *os.File) error {
	// The umask may have taken permissions from the owner. A file system
	// without permissions is no reason not to have a copy on it.
	_ = f.Chmod(ownerOnly)
	// VACUUM INTO refuses a file with something in it, and one that is
	// empty keeps its permissions.
	_, err := db.ExecContext(ctx, "VACUUM INTO ?", f.Name())
	if err == nil {
		err = f.Sync() // SQLite doesn't, and the copy may replace an older one
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(f.Name()) // or it could be taken for a copy
	}
	return err
}
