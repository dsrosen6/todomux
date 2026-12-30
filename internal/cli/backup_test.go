package cli_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/dsrosen6/todomux/internal/cli"
)

// datedCopy is the name of a copy of the default database.
var datedCopy = regexp.MustCompile(`^todomux-\d{4}-\d\d-\d\d-\d{6}(-\d+)?\.db$`)

// wantCopy fails the test unless path is a dated copy beside the default
// database, with one task in Groceries.
func (h *harness) wantCopy(path string) {
	h.t.Helper()
	if filepath.Dir(path) != filepath.Dir(h.defaultDB()) || !datedCopy.MatchString(filepath.Base(path)) {
		h.t.Fatalf("the copy is at %q, want a dated name beside %s", path, h.defaultDB())
	}
	if got := taskCounts(h.t, h.service(path)); got["Groceries"] != 1 {
		h.t.Errorf("task counts in the copy = %v, want Groceries: 1", got)
	}
}

func TestBackup(t *testing.T) {
	h := newHarness(t)
	createCollections(t, h.service(h.defaultDB()), "Groceries") // which stays open
	wantSuccess(t, h.run("add", "Buy milk"))

	seen := map[string]bool{}
	for range 3 { // some of them in the same second
		r := h.run("backup")
		wantSuccess(t, r)
		path := strings.TrimSuffix(r.stdout, "\n")
		if seen[path] {
			t.Errorf("%s was replaced", path)
		}
		seen[path] = true
		h.wantCopy(path)
	}

	t.Chdir(h.home)
	named := filepath.Join(h.home, "tasks.db")
	if r := h.run("backup", "tasks.db"); r != (result{0, named + "\n", ""}) {
		t.Errorf("backup to a file = %+v, want only its path", r)
	}
	wantFailure(t, h.run("backup", "tasks.db"), "tasks.db already exists: choose another file, or replace it with --force")
	wantSuccess(t, h.run("add", "Buy eggs"))
	wantSuccess(t, h.run("backup", "tasks.db", "--force"))
	if got := taskCounts(t, h.service(named)); got["Groceries"] != 2 {
		t.Errorf("task counts in the copy replaced = %v, want Groceries: 2", got)
	}
	wantFailure(t, h.run("backup", h.defaultDB(), "--force"), "is the database itself")
	wantFailure(t, h.run("backup", ""), "is empty")
}

func TestBackupWithoutADatabase(t *testing.T) {
	h := newHarness(t)
	wantFailure(t, h.run("backup"), "no database at "+h.defaultDB())
	h.wantNoDatabase()
}

const onServer = "the tasks are on the server nas: run `todomux backup` there"

// TestBackupOnAClient refuses, though there is a database here too, unless
// --db chooses that.
func TestBackupOnAClient(t *testing.T) {
	s, _ := served(t)
	s.stop() // it isn't needed to say so
	h := newHarness(t)
	createCollections(t, h.service(h.defaultDB()), "Groceries")
	h.env["TODOMUX_SERVER"] = s.code()
	named := filepath.Join(h.home, "tasks.db")
	for _, args := range [][]string{{"backup"}, {"backup", named, "--force"}} {
		if r := h.run(args...); r != (result{1, "", strings.ReplaceAll(onServer, "`", "'") + "\n"}) {
			t.Errorf("%q = %+v, want only that it is for the server", args, r)
		}
	}
	if _, err := os.Stat(named); err == nil {
		t.Error("a copy was made")
	}
	wantSuccess(t, h.run("backup", named, "--db", h.defaultDB()))
}

// TestBackupInApp copies the database in use, and none while that is a
// server's.
func TestBackupInApp(t *testing.T) {
	s, _ := served(t)
	h := newHarness(t)
	createCollections(t, h.service(h.defaultDB()), "Groceries")
	wantSuccess(t, h.run("add", "Buy milk"))
	var opts cli.TUIOptions
	h.inTUI = func(o cli.TUIOptions) {
		opts = o
		path, err := o.Backup(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		h.wantCopy(path)
		if err := o.Connections.Connect(t.Context(), s.code(), s.addr); err != nil {
			t.Fatal(err)
		}
		if path, err := o.Backup(t.Context()); err == nil || err.Error() != onServer {
			t.Errorf("connected, Backup = %q, %v, want that it is for the server", path, err)
		}
	}
	wantSuccess(t, h.run())
	if path, err := opts.Backup(t.Context()); err == nil {
		t.Errorf("once the app has quit, it made %s", path)
	}
}

// TestBackupNames puts the dated copy beside the database, whatever that is
// called.
func TestBackupNames(t *testing.T) {
	const date = `-\d{4}-\d\d-\d\d-\d{6}(-2)?`
	for name, want := range map[string]string{
		"tasks.db":  `tasks` + date + `\.db`,
		"tasks":     `tasks` + date,
		".todomux":  `\.todomux` + date,
		".tasks.db": `\.tasks` + date + `\.db`,
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			dir := filepath.Join(h.home, "data.d")
			createCollections(t, h.service(filepath.Join(dir, name)), "Groceries")
			t.Chdir(dir)
			for _, db := range []string{name, filepath.Join(dir, name)} {
				r := h.run("backup", "--db", db)
				wantSuccess(t, r)
				path := strings.TrimSuffix(r.stdout, "\n")
				if filepath.Dir(path) != dir || !regexp.MustCompile(`^`+want+`$`).MatchString(filepath.Base(path)) {
					t.Errorf("the copy of %s is at %s, want %s in %s", db, path, want, dir)
				}
				if _, err := os.Stat(path); err != nil {
					t.Error(err)
				}
			}
		})
	}
}
