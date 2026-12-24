package tui_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
)

// madeThings is a kind of thing the user made, in a list of them, and which of
// adding, renaming, deleting and reordering its rows offer. What is left out is
// left out on purpose: the list's doc comment says why.
type madeThings struct {
	kind string
	// to goes from the open list to the row of one that is neither the first
	// nor the last.
	to func(h *harness)
	// thing is that one's name, "" if it has none.
	thing string

	// The actions of a row, "" for one it doesn't have.
	add, rename, del keymap.Action
	reorder          bool
	// toNew goes from the open list to its "+ New …" row, where enter does
	// what add does; nil if there is none, or it adds something else.
	toNew func(h *harness)
}

// down moves the cursor to row n of a list, from 0.
func down(n int) func(h *harness) {
	return func(h *harness) {
		h.press("home")
		h.press(slices.Repeat([]string{"down"}, n)...)
	}
}

func toRow(label string) func(h *harness) { return func(h *harness) { h.toRow(label) } }

var (
	checklistTasks = madeThings{kind: "tasks", to: down(3), thing: "Task 03",
		add: keymap.AddTask, rename: keymap.EditTask, del: keymap.DeleteTask}
	tableTasks = madeThings{kind: "tasks", to: down(3), thing: "Task 03",
		add: keymap.AddTask, rename: keymap.EditCell, del: keymap.DeleteTask}
	pageTask = madeThings{kind: "the task", to: down(0), thing: "Task 00",
		rename: keymap.EditField, del: keymap.DeleteTask}

	madeCollections = madeThings{kind: "collections", to: toRow("Collection 03"), thing: "Collection 03",
		add: keymap.AddItem, rename: keymap.RenameItem, del: keymap.DeleteItem, reorder: true, toNew: toRow("+ New collection…")}
	madeCanvases = madeThings{kind: "canvases", to: down(3), thing: "Canvas 03",
		add: keymap.AddItem, rename: keymap.RenameItem, del: keymap.DeleteItem, reorder: true, toNew: func(h *harness) { h.press("end") }}
	deletedThings = madeThings{kind: "what was deleted", to: down(3), del: keymap.DeleteItem}

	collectionViews = madeThings{kind: "views", to: toRow("View 03"), thing: "View 03",
		add: keymap.AddItem, rename: keymap.RenameItem, del: keymap.DeleteItem, reorder: true, toNew: toRow("+ New view…")}
	collectionColumns = madeThings{kind: "columns", to: func(h *harness) { h.toColumn("Size") }, thing: "Size",
		add: keymap.AddItem, rename: keymap.RenameItem, del: keymap.DeleteItem, toNew: toRow("+ New column…")}
	columnOptions = madeThings{kind: "options", to: down(3), thing: "Size 03",
		add: keymap.AddItem, rename: keymap.RenameItem, del: keymap.DeleteItem, reorder: true, toNew: func(h *harness) { h.press("end") }}
	columnStatuses = madeThings{kind: "statuses", to: down(4), thing: "Stage 01a",
		add: keymap.AddItem, rename: keymap.RenameItem, del: keymap.DeleteItem, reorder: true}

	viewSorts = madeThings{kind: "sorts", to: func(h *harness) { h.narrowed(); h.toRow("Sort"); h.press("down") },
		add: keymap.AddItem, del: keymap.DeleteItem, reorder: true}
	viewConditions = madeThings{kind: "conditions", to: func(h *harness) { h.narrowed(); h.toRow(`            Title contains "sk"`) },
		add: keymap.AddItem, del: keymap.DeleteItem, toNew: func(h *harness) { h.narrowed(); h.toRow("            + New condition…") }}
)

// narrowed gives the Table of arrangeLists three sorts and three conditions.
func (h *harness) narrowed() {
	h.t.Helper()
	views := mustListViews(h.t, h.svc)
	v := views[slices.IndexFunc(views, func(v todo.View) bool { return v.Name == "Work" })]
	cols := h.columns(v.Collection)
	col := func(name string) todo.ColumnID {
		return cols[slices.IndexFunc(cols, func(c todo.Column) bool { return c.Name == name })].ID
	}
	v.Sorts = []todo.Sort{{Column: col("Size")}, {Column: todo.TitleColumnID}, {Column: col("Stage")}}
	for _, text := range []string{"ta", "sk", "k"} {
		v.Filter.Conditions = append(v.Filter.Conditions, todo.Condition{Column: todo.TitleColumnID, Op: todo.OpContains, Text: text})
	}
	mustSaveView(h.t, h.svc, v)
	h.settle()
}

// itemActions are the actions of rows for what the user made.
var itemActions = []keymap.Action{
	keymap.AddItem, keymap.RenameItem, keymap.DeleteItem, keymap.MoveItemUp, keymap.MoveItemDown, keymap.AddTask, keymap.DeleteTask,
}

// Every list of things the user made adds, renames, deletes and reorders them
// with the keys of those actions, all of them, and does nothing on the keys of
// what it leaves out. The delete key deletes wherever anything does, in both
// keymaps, and what is added with a key is what enter adds on the last row.
func TestListsOfThingsTheUserMade(t *testing.T) {
	for _, name := range keymap.Presets() {
		km, err := keymap.Preset(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range listPlaces {
			for _, m := range p.made {
				t.Run(name+"/"+p.name+"/"+m.kind, func(t *testing.T) {
					t.Parallel()
					open := func(t *testing.T) *harness {
						t.Helper()
						h := openListIn(t, p, km)
						m.to(h)
						return h
					}
					// stored is everything there is, and what is in the Trash.
					stored := func(h *harness) string {
						return dump(h.t, h.svc) + strings.Join(trashed(h.t, h.svc), "\n")
					}
					var bindings []keymap.Binding // of the row
					test(t, func(t *testing.T) { bindings = km.Effective(open(t).m.Stack()) })
					keysOf := func(a keymap.Action) (keys [][]string) {
						for _, b := range bindings {
							if b.Action == a {
								keys = append(keys, b.Keys)
							}
						}
						return keys
					}
					// each tries every key of a on the row.
					each := func(a keymap.Action, try func(h *harness, keys []string)) {
						t.Helper()
						keys := keysOf(a)
						if len(keys) == 0 {
							t.Errorf("no key for %s", a)
						}
						for _, k := range keys {
							test(t, func(t *testing.T) { try(open(t), k) })
						}
					}

					if m.add != "" {
						each(m.add, func(h *harness, keys []string) {
							was, screen := stored(h), h.drawn()
							h.press(keys...)
							if h.drawn() == screen || stored(h) != was {
								h.t.Errorf("%q opens nothing to add with:\n%s", keys, h.screen())
							}
							if m.toNew == nil {
								return
							}
							added := h.drawn()
							n := openListIn(h.t, p, km)
							m.toNew(n)
							n.press("enter")
							if n.drawn() != added {
								h.t.Errorf("%q shows\n%s\nwant what enter does on the last row\n%s", keys, h.screen(), n.screen())
							}
						})
					}
					if m.rename != "" {
						each(m.rename, func(h *harness, keys []string) {
							h.press(keys...)
							if got := h.m.Stack()[0]; got != keymap.Editing {
								h.t.Fatalf("%q is in the context %s, want a name's:\n%s", keys, got, h.screen())
							}
							if strings.HasSuffix(strings.TrimSpace(h.footer()), "NORMAL") {
								h.press("A") // text that is there opens to go through it first
							}
							h.typeText("ZZ")
							h.press("enter")
							if !strings.Contains(stored(h), m.thing+"ZZ") {
								h.t.Errorf("%q didn't rename %s:\n%s", keys, m.thing, h.screen())
							}
						})
					}
					if m.del != "" {
						if !slices.ContainsFunc(keysOf(m.del), func(k []string) bool { return slices.Equal(k, []string{"delete"}) }) {
							t.Errorf("the delete key isn't one of %s", m.del)
						}
						each(m.del, func(h *harness, keys []string) {
							was := stored(h)
							h.press(keys...)
							if h.m.Stack()[0] == keymap.Confirm {
								h.press("y")
							}
							if stored(h) == was || m.thing != "" && strings.Contains(dump(h.t, h.svc), m.thing) {
								h.t.Errorf("%q didn't delete it:\n%s", keys, h.screen())
							}
						})
					}
					if m.reorder {
						each(keymap.MoveItemDown, func(h *harness, keys []string) {
							was := stored(h)
							h.press(keys...)
							moved := stored(h)
							if moved == was {
								h.t.Errorf("%q moved nothing:\n%s", keys, h.screen())
							}
							h.press(keysOf(keymap.MoveItemUp)[0]...)
							if stored(h) != was {
								h.t.Errorf("moving up after %q isn't back where it was:\n%s", keys, h.screen())
							}
						})
					}

					offered := []keymap.Action{m.add, m.rename, m.del}
					if m.reorder {
						offered = append(offered, keymap.MoveItemUp, keymap.MoveItemDown)
					}
					for _, a := range itemActions {
						if slices.Contains(offered, a) {
							continue
						}
						for _, k := range keysOf(a) {
							test(t, func(t *testing.T) {
								h := open(t)
								was, screen := stored(h), h.drawn()
								h.press(k...)
								if h.drawn() != screen || stored(h) != was {
									t.Errorf("%q does %s, which the list is said not to have:\n%s", k, a, h.screen())
								}
							})
						}
					}
				})
			}
		}
	}
}

// A list whose rows can be added to, renamed, deleted or moved is said to be
// one of things the user made, so that a new one is tried too.
func TestMadeListsAreAll(t *testing.T) {
	for _, p := range listPlaces {
		if len(p.made) > 0 || p.top == keymap.ThemeList { // that one draws in other themes, which all apps of a process share
			continue
		}
		t.Run(p.name, func(t *testing.T) {
			t.Parallel()
			test(t, func(t *testing.T) {
				h := openList(t, p)
				for _, a := range itemActions {
					if keys := keymap.Vim().KeysFor(a, h.m.Stack()); len(keys) > 0 {
						t.Errorf("%s has the keys %q for %s, and no made things in listPlaces", p.name, keys, a)
					}
				}
			})
		})
	}
}

// Every row that adds something reads "+ New <thing>…", and the footer says
// that enter makes one.
func TestAddRowsNameTheThing(t *testing.T) {
	end := func(keys ...string) func(h *harness) {
		return func(h *harness) { h.press(append(keys, "end")...) }
	}
	row := func(key, label string) func(h *harness) {
		return func(h *harness) { h.press(key); h.toRow(label) }
	}
	for _, tt := range []struct {
		name, thing string
		open        func(h *harness)
	}{
		{"collections", "collection", row("M", "+ New")},
		{"canvases", "canvas", end("ctrl+w", "s")},
		{"collection settings' views", "view", row("C", "+ New view")},
		{"collection settings' columns", "column", row("C", "+ New column")},
		{"collection settings' options", "option", func(h *harness) { h.openOptions("Size"); h.press("end") }},
		{"collection settings' categories", "category", func(h *harness) { h.openOptions("Stage"); h.press("end") }},
		{"column menu's options", "option", end("right", "right", "m", "down", "down", "enter")},
		{"column menu's categories", "category", end("right", "right", "right", "m", "down", "down", "enter")},
		{"view settings' conditions", "condition", row("v", "Filter      + New")},
		{"view settings' sorts", "sort", row("v", "Sort        + New")},
		{"a cell's options", "option", end("right", "right", "enter")},
		{"empty widget's collections", "collection", end("ctrl+w", "|")},
		{"empty widget's views", "view", end("ctrl+w", "|", "enter")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			test(t, func(t *testing.T) {
				h := startSearch(t)
				tt.open(h)
				h.wantScreen("+ New " + tt.thing + "…")
				if got := h.footer(); !strings.Contains(got, "enter new "+tt.thing+" ·") {
					t.Errorf("footer = %q, want it to say that enter makes a new %s", got, tt.thing)
				}
			})
		})
	}
}
