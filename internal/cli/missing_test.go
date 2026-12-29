package cli_test

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// choosing are the ways to choose a database: each sets h up for the one at
// db, and returns the arguments that takes.
var choosing = map[string]func(h *harness, db string) []string{
	"flag": func(_ *harness, db string) []string { return []string{"--db", db} },
	"env":  func(h *harness, db string) []string { h.env["TODOMUX_DB"] = db; return nil },
	"file": func(h *harness, db string) []string {
		h.writeConfig(h.configFile(), `{"db": "`+db+`"}`)
		return nil
	},
}

func wantFile(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); err != nil {
		t.Errorf("no database was made: %v", err)
	}
}

// TestNoDatabaseAtAChosenPath shows that a path the user chose, which may
// be mistyped, gets a database from the app and `todomux serve` only.
func TestNoDatabaseAtAChosenPath(t *testing.T) {
	for how, choose := range choosing {
		t.Run(how, func(t *testing.T) {
			setUp := func() (h *harness, db string, chosen []string) {
				h = newHarness(t)
				h.stdin = strings.NewReader("")
				db = filepath.Join(h.home, "typo", "deep", "tasks.db")
				return h, db, choose(h, db)
			}
			h, db, chosen := setUp()
			wantNothing := func(args []string) {
				t.Helper()
				if _, err := os.Stat(filepath.Join(h.home, "typo")); err == nil {
					t.Fatalf("%q made a directory", args)
				}
				h.wantNoDatabase()
			}
			for _, args := range [][]string{
				{"add", "Milk"}, {"add", "Milk", "-c", "Inbox"},
				{"show"}, {"show", "--json"}, {"show", "Today"}, {"show", "-c", "Work"},
				{"backup"}, {"backup", filepath.Join(h.home, "copy.db")},
			} {
				args = append(args, chosen...)
				if r := h.run(args...); r != (result{1, "", "no database at " + db + "\n"}) {
					t.Errorf("%q = %+v, want only that there is no database", args, r)
				}
				wantNothing(args)
			}
			args := append([]string{"mcp"}, chosen...) // it tells the assistant
			if r := h.run(args...); r != (result{0, "", "no database at " + db + "\n"}) {
				t.Errorf("%q = %+v, want only that there is no database", args, r)
			}
			wantNothing(args)
			for _, args := range [][]string{{"show", ""}, {"show", "-c", ""}, {"add", "Milk", "-c", ""}, {"--canvas", ""}} {
				args = append(chosen, args...)
				(&showing{harness: h}).wantCompletions(nil, args...)
				wantNothing(args)
			}

			wantSuccess(t, h.run(chosen...))
			wantFile(t, db)
			wantSuccess(t, h.run(append([]string{"add", "Milk"}, chosen...)...))

			h, db, chosen = setUp()
			h.env["TODOMUX_TOKEN"] = token
			wantSuccess(t, h.serve(append(chosen, "--listen", "127.0.0.1:0")...).stop())
			wantFile(t, db)
		})
	}
}

// TestQuestionMarkInDatabasePath shows that a path with a "?" is refused
// however it was chosen, by whatever opens or sets up a database, and that
// nothing is made.
func TestQuestionMarkInDatabasePath(t *testing.T) {
	choosing := maps.Clone(choosing)
	choosing["default"] = func(h *harness, db string) []string {
		h.env["XDG_DATA_HOME"] = filepath.Dir(filepath.Dir(db))
		return nil
	}
	for how, choose := range choosing {
		for _, tasks := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/tasks=%t", how, tasks), func(t *testing.T) {
				h := newHarness(t)
				h.stdin = strings.NewReader("")
				h.host, _ = assistantHost(t, h.home)
				h.env["TODOMUX_TOKEN"] = token
				db := filepath.Join(h.home, "a?b", "todomux", "todomux.db")
				chosen := choose(h, db)
				want := `the database path ` + db + ` has a "?" in it, and SQLite takes what follows that for options`
				if cut := filepath.Join(h.home, "a"); tasks {
					h.service(cut)
					want += `. Your tasks may be in ` + cut + `: set the path to that file, or move it to another path without a "?" and set the path to that`
				} else {
					want += `: choose a path without a "?"`
				}
				files := func() (all []string) {
					err := filepath.WalkDir(h.home, func(path string, _ fs.DirEntry, err error) error {
						all = append(all, path)
						return err
					})
					if err != nil {
						t.Fatal(err)
					}
					return all
				}
				before := files()
				for _, args := range [][]string{
					{}, {"add", "Milk"}, {"show"}, {"show", "--json"}, {"backup"}, {"serve", "--listen", "127.0.0.1:0"}, {"mcp", "setup"},
				} {
					if r := h.run(append(args, chosen...)...); r != (result{1, "", want + "\n"}) {
						t.Errorf("%q = %+v, want only %q", args, r, want)
					}
				}
				if h.tuiRan {
					t.Error("the app ran")
				}
				if after := files(); !slices.Equal(after, before) {
					t.Errorf("there is %q, want %q", after, before)
				}
			})
		}
	}
}

// TestNoDatabaseAtTheDefaultPath is a machine that todomux is new on.
// [TestShowWithNothingYet] and [TestCompleteOffersNothingOnFailure] are the
// commands that make nothing there.
func TestNoDatabaseAtTheDefaultPath(t *testing.T) {
	for name, run := range map[string]func(*harness) result{
		"app": func(h *harness) result { return h.run() },
		"add": func(h *harness) result { return h.run("add", "Milk") },
		"mcp": func(h *harness) result {
			call, stop := h.startMCP()
			call("list_collections") // waits for the database
			return stop()
		},
		"serve": func(h *harness) result { return h.serve("--listen", "127.0.0.1:0").stop() },
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.stdin = strings.NewReader("")
			h.env["TODOMUX_TOKEN"] = token
			wantSuccess(t, run(h))
			wantFile(t, h.defaultDB())
		})
	}
}

// TestChosenPathThatCantBeOpened shows that only a missing file is called
// missing.
func TestChosenPathThatCantBeOpened(t *testing.T) {
	h := newHarness(t)
	text := filepath.Join(h.home, "notes.txt")
	h.writeConfig(text, strings.Repeat("not a database ", 100))
	locked := filepath.Join(h.home, "locked.db")
	h.writeConfig(locked, "")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		h.home: "is a directory, not a database file",
		text:   "isn't a todomux database",
		locked: "can't open the database " + locked,
	} {
		if path == locked && os.Getuid() == 0 {
			continue // root may open anything
		}
		for _, args := range [][]string{{"add", "Milk"}, {"show"}, {"backup"}} {
			wantFailure(t, h.run(append(args, "--db", path)...), want)
		}
	}
}

// TestServerWithAMissingDatabase shows that a configured server is used
// though the database it is used instead of isn't there.
func TestServerWithAMissingDatabase(t *testing.T) {
	s, _ := served(t)
	h := newHarness(t)
	h.stdin = strings.NewReader("")
	h.env["TODOMUX_SERVER"] = s.code()
	h.env["TODOMUX_DB"] = filepath.Join(h.home, "typo", "tasks.db")
	for _, args := range [][]string{{"add", "Milk"}, {"show"}, {"mcp"}} {
		wantSuccess(t, h.run(args...))
	}
	(&showing{harness: h}).wantCompletions([]string{"Work"}, "add", "Milk", "-c", "")
	if _, err := os.Stat(filepath.Dir(h.env["TODOMUX_DB"])); err == nil {
		t.Error("a directory was made for the database")
	}
}
