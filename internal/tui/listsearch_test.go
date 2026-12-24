package tui_test

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
)

// A listSearch is a search of a list of listPlaces: text is typed, which leaves
// the row finds under the cursor and the row stays, if the list has one that
// isn't data, and hides the row hides.
type listSearch struct {
	text, finds, stays, hides string
}

// ownSearch are the lists with a search of their own: of tasks, help's
// bindings, and those that search as soon as something is typed.
var ownSearch = []keymap.Context{
	keymap.Checklist, keymap.Table, keymap.Browser, keymap.HelpPage, keymap.CommandPalette, keymap.OptionFilter,
}

// Every list whose length follows the user's data is searched alike, in both
// keymaps: / opens the search on a line that a window, or the box of a column's
// options or statuses, always has, the rows
// narrow as it is typed, enter keeps it, and esc clears it before it closes
// anything. No other list has a key for it.
func TestListsSearch(t *testing.T) {
	for _, name := range keymap.Presets() {
		km, err := keymap.Preset(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range listPlaces {
			if slices.Contains(ownSearch, p.top) || p.top == keymap.ThemeList { // that one draws in other themes, which all apps of a process share
				continue
			}
			if name != "vim" && p.search == nil {
				continue // the contexts are the same, and these are opened with vim's keys
			}
			t.Run(name+"/"+p.name, func(t *testing.T) {
				t.Parallel()
				test(t, func(t *testing.T) {
					h := openListIn(t, p, km)
					s := p.search
					if s == nil {
						if keys := km.KeysFor(keymap.FilterItems, h.m.Stack()); len(keys) > 0 {
							t.Errorf("%q searches it, and listPlaces doesn't say so", keys)
						}
						return
					}
					line := func(text string) int {
						return slices.IndexFunc(strings.Split(h.screen(), "\n"), func(l string) bool {
							return strings.Contains(l, text) && !strings.Contains(l, "·")
						})
					}
					wantFound := func() {
						t.Helper()
						h.wantScreen("/ "+s.text, s.finds, s.stays)
						h.noScreen(s.hides)
					}
					if !strings.Contains(h.footer(), "/ search") {
						t.Errorf("the footer has no hint for it: %q", h.footer())
					}
					at := line("/ search")
					if window := !slices.Contains(h.m.Stack(), keymap.Canvas) || p.top == keymap.OptionEditor; window != (at >= 0) {
						t.Errorf("the search line shows = %v, want %v:\n%s", at >= 0, window, h.screen())
					}

					h.press("/")
					if got := h.m.Stack()[0]; got != keymap.Searching {
						t.Fatalf("/ leads to %s:\n%s", got, h.screen())
					}
					h.typeText(s.text)
					wantFound()
					if got := line("/ " + s.text); at >= 0 && got != at {
						t.Errorf("the search is on line %d, want %d:\n%s", got, at, h.screen())
					}
					if s.stays != "" {
						was := h.drawn()
						to, back := "down", "up"
						h.press(to)
						if h.drawn() == was { // what stays is above
							to, back = back, to
							h.press(to)
						}
						if h.drawn() == was {
							t.Errorf("up and down don't move while typing:\n%s", h.screen())
						}
						h.press(back)
						if h.drawn() != was {
							t.Errorf("%s isn't back where %s came from:\n%s", back, to, h.screen())
						}
					}
					h.press("enter")
					if got := h.m.Stack()[0]; got != p.top {
						t.Fatalf("enter leads to %s, want %s:\n%s", got, p.top, h.screen())
					}
					wantFound()
					was := h.drawn()
					h.press("n", "N")
					if h.drawn() != was {
						t.Errorf("n or N does something:\n%s", h.screen())
					}
					h.press("esc")
					if got := h.m.Stack()[0]; got != p.top {
						t.Fatalf("esc leads to %s, want the list with its search cleared:\n%s", got, h.screen())
					}
					h.noScreen("/ " + s.text)

					h.press("/")
					h.typeText(s.text)
					h.press("esc")
					if got := h.m.Stack()[0]; got != p.top {
						t.Fatalf("esc while typing leads to %s:\n%s", got, h.screen())
					}
					h.noScreen("/ " + s.text)
				})
			})
		}
	}
}

// The search line names the key of item.filter, and is empty without one.
func TestSearchLineNamesKey(t *testing.T) {
	for _, tt := range []struct {
		keys []string
		line string
	}{{[]string{"ctrl+f"}, "ctrl+f search"}, {nil, ""}} {
		k, err := keymap.Standard().WithOverrides(map[string][]string{"item.filter": tt.keys})
		if err != nil {
			t.Fatal(err)
		}
		for title, open := range map[string]func(h *harness){
			"Collections":                func(h *harness) { h.press("M") },
			"Canvases":                   func(h *harness) { h.press("ctrl+w", "s") },
			"Trash":                      func(h *harness) { h.press("d"); h.runEntry("trash") },
			"Help":                       func(h *harness) { h.press("?") },
			"Work · collection settings": func(h *harness) { h.press("C") },
		} {
			test(t, func(t *testing.T) {
				svc := localtest.New(t)
				arrangeLists(t, svc)
				h := start(t, svc, 100, 30, tui.WithKeymap(k))
				open(h)
				if got := strings.TrimSpace(h.modalLines(title)[0]); got != tt.line {
					t.Errorf("%s: the search line is %q, want %q", title, got, tt.line)
				}
			})
		}
	}
}

// startSearch starts the app on the lists of arrangeLists and presses keys.
func startSearch(t *testing.T, keys ...string) *harness {
	t.Helper()
	svc := localtest.New(t)
	arrangeLists(t, svc)
	h := start(t, svc, 100, 30)
	h.press(keys...)
	return h
}

// The cursor stays on its row while that matches, and else goes to the first
// match. With nothing found it is on a row that is no data, and it goes back
// once there is a match again or the search is cleared.
func TestListSearchCursor(t *testing.T) {
	test(t, func(t *testing.T) {
		h := startSearch(t, "M", "down", "down", "down", "down", "/")
		h.wantScreen("› Collection 03")
		h.typeText("coll 03")
		h.wantScreen("› Collection 03")
		h.press("ctrl+u")
		h.wantScreen("› Collection 03", "Collection 04")
		h.typeText("coll 1")
		h.wantScreen("› Collection 01")
		h.typeText("zz")
		h.wantScreen("› + New collection…", "Trash")
		h.noScreen("Collection 1")
		h.press("backspace", "backspace")
		h.wantScreen("› Collection 01", "Collection 14")
		h.typeText("zz")
		h.press("esc")
		h.wantScreen("› Collection 01", "Collection 02")
		// A paste is typed too, and enter on what is found opens it.
		h.press("/")
		h.send(tea.PasteMsg{Content: "tion 12"})
		h.press("enter", "enter")
		h.wantScreen("Collection 12 · collection settings")
		h.press("esc")
		h.wantScreen("/ tion 12", "› Collection 12")
		h.press("esc")
		h.wantScreen("─ Collections ", "› Collection 12", "Collection 11")
	})
}

// In a list with no row left to choose, enter does nothing.
func TestListSearchFindsNothing(t *testing.T) {
	test(t, func(t *testing.T) {
		h := startSearch(t, "v")
		h.toRow("Collection")
		h.press("enter", "/")
		h.typeText("zzz")
		h.press("enter")
		h.wantScreen("No collections match")
		want := dump(t, h.svc)
		h.press("enter", "down", "enter")
		h.wantScreen("No collections match")
		if dump(t, h.svc) != want {
			t.Error("enter chose something out of sight")
		}
		h.press("esc")
		h.wantScreen("› Work", "Collection 01")
	})
	test(t, func(t *testing.T) { // nor does a key for the column of a condition
		h := startSearch(t, "v")
		h.toRow("Filter")
		h.press("enter", "/")
		h.typeText("zzz")
		h.press("enter", "enter")
		h.wantScreen("No columns match", "Column")
		h.press("esc", "esc")
		h.wantScreen("+ New condition…")
	})
}

// What is renamed so that it no longer matches stays until the cursor leaves
// it.
func TestListSearchKeepsRenamed(t *testing.T) {
	for name, open := range map[string][]string{"Collection": {"M"}, "Canvas": {"ctrl+w", "s"}, "View": {"C"}} {
		t.Run(name, func(t *testing.T) {
			test(t, func(t *testing.T) {
				h := startSearch(t, append(slices.Clone(open), "/")...)
				h.typeText(name[1:] + " 0")
				h.press("enter", "down", "r", "ctrl+u")
				h.typeText("Zebra")
				h.press("enter")
				h.wantScreen("Zebra", name+" 00", name+" 02")
				h.press("down")
				h.noScreen("Zebra")
				h.wantScreen(name+" 00", name+" 02")
			})
		})
	}
}

// Adding something ends the search, which might hide it.
func TestAddingEndsListSearch(t *testing.T) {
	for name, tt := range map[string]struct {
		open []string
		keys []string
		text string
	}{
		"collection": {[]string{"M"}, []string{"a"}, "Zebra"},
		"last row":   {[]string{"M"}, []string{"enter"}, "Zebra"}, // where the cursor is with nothing found
		"column":     {[]string{"C"}, []string{"a"}, "Zebra"},
	} {
		t.Run(name, func(t *testing.T) {
			test(t, func(t *testing.T) {
				h := startSearch(t, append(slices.Clone(tt.open), "/")...)
				h.typeText("qqq")
				h.press("enter")
				h.press(tt.keys...)
				h.noScreen("/ qqq")
				h.typeText(tt.text)
				h.wantScreen(tt.text)
				h.press("enter")
				if name == "column" {
					h.press("enter") // its type
				}
				h.wantScreen(tt.text)
			})
		})
	}
}

// Deleting what was found goes on to the next match.
func TestDeletingInListSearch(t *testing.T) {
	test(t, func(t *testing.T) {
		h := startSearch(t, "C", "/")
		h.typeText("view 0")
		h.press("enter", "down", "d")
		h.wantScreen("› View 02", "View 00")
		h.noScreen("View 01  ", "View 11")
	})
}

// Collection settings finds views by type too, and columns with their defaults.
func TestCollectionSettingsSearch(t *testing.T) {
	test(t, func(t *testing.T) {
		h := startSearch(t, "C", "/")
		h.typeText("checklist")
		h.wantScreen("› Checks", "+ New view…", "Browse tasks")
		h.noScreen("View 0")
		h.press("ctrl+u")
		h.typeText("status")
		if got, want := h.modalAll("Work · collection settings"), "/ status Name Work Tasks Browse tasks › Done when Done VIEWS + New view… "+
			"COLUMNS › ◑ Stage Status · 28 statuses + New column… NEW TASKS START WITH ◑ Stage"; !strings.HasPrefix(got, want) {
			t.Errorf("it reads\n%q\nwant\n%q", got, want)
		}
	})
}

// Options are ticked for a condition as they are found, and those out of sight
// stay ticked.
func TestFilterLabelsSearch(t *testing.T) {
	test(t, func(t *testing.T) {
		h := startSearch(t)
		h.toLabels()
		for _, text := range []string{"03", "07"} {
			h.press("/", "ctrl+u")
			h.typeText(text)
			h.press("enter", "space")
		}
		h.press("enter")
		h.wantScreen("Size is any of Size 03, Size 07")
	})
}

// Up and down scroll help while its search is typed.
func TestHelpScrollsWhileSearching(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		mustCreateCollection(t, svc, "Work")
		h := start(t, svc, 50, 16)
		h.press("?", "/", "down", "down")
		h.wantScreen(" 3–14 of ")
		h.press("up")
		h.wantScreen(" 2–13 of ")
	})
}

// A click picks a row of what was found, while the search is typed too.
func TestClickInListSearch(t *testing.T) {
	test(t, func(t *testing.T) {
		h := startSearch(t, "M", "/")
		h.typeText("tion 1")
		y := h.rowOf("Collection 12")
		h.doubleClick(50, y)
		h.wantScreen("Collection 12 · collection settings")
	})
}

// optionEditors open the editor of the options of Size and that of the statuses
// of Stage of arrangeLists, in both of their places.
var optionEditors = map[string]struct{ options, statuses func(h *harness) }{
	"collection settings": {
		func(h *harness) { h.openOptions("Size") },
		func(h *harness) { h.openOptions("Stage") },
	},
	"column menu": {
		func(h *harness) { h.press("right", "right", "m", "down", "down", "enter") },
		func(h *harness) { h.press("right", "right", "right", "m", "down", "down", "enter") },
	},
}

// searchList types a search in the open list and keeps it.
func (h *harness) searchList(text string) {
	h.t.Helper()
	h.press("/")
	h.typeText(text)
	h.press("enter")
}

// column is the column named name of Work, as stored.
func (h *harness) column(name string) todo.Column {
	h.t.Helper()
	collections, err := h.svc.ListCollections(h.t.Context())
	if err != nil {
		h.t.Fatal(err)
	}
	for _, c := range collections {
		for _, col := range h.columns(c.ID) {
			if c.Name == "Work" && col.Name == name {
				return col
			}
		}
	}
	h.t.Fatalf("no column %q", name)
	return todo.Column{}
}

// wantLabels fails the test unless the options or statuses in got have the
// labels want.
func (h *harness) wantLabels(what string, got []todo.Option, want ...string) {
	h.t.Helper()
	var labels []string
	for _, o := range got {
		labels = append(labels, o.Label)
	}
	if !slices.Equal(labels, want) {
		h.t.Errorf("%s are %q, want %q", what, labels, want)
	}
}

// Moving an option while searching takes it past the next one that shows, and
// the cursor with it.
func TestMovingOptionWhileSearching(t *testing.T) {
	for name, open := range optionEditors {
		t.Run(name, func(t *testing.T) {
			test(t, func(t *testing.T) {
				h := startSearch(t)
				open.options(h)
				h.searchList("ze 1")
				h.press("home", "down") // Size 01, then Size 10
				h.press("shift+up")
				h.wantLabels("the first options", h.column("Size").Options[:4], "Size 00", "Size 10", "Size 01", "Size 02")
				h.press("shift+up") // it is the first that shows
				h.wantLabels("the first options", h.column("Size").Options[:4], "Size 00", "Size 10", "Size 01", "Size 02")
				h.press("shift+down", "shift+down")
				h.wantLabels("the options", h.column("Size").Options[9:13], "Size 09", "Size 11", "Size 10", "Size 12")
				h.press("end", "up", "shift+down") // the last, above "+ New option…"
				h.wantLabels("the last options", h.column("Size").Options[18:], "Size 18", "Size 19")
				h.wantScreen("/ ze 1", "Size 10")
				h.noScreen("Size 02")
			})
		})
	}
}

// Moving a status while searching takes it past the next one that shows in its
// category, and past the last of those into the category beside it, whether or
// not that shows. A category goes past the next that shows.
func TestMovingStatusWhileSearching(t *testing.T) {
	for name, open := range optionEditors {
		t.Run(name, func(t *testing.T) {
			test(t, func(t *testing.T) {
				svc := localtest.New(t)
				c := mustCreateCollection(t, svc, "Work")
				mustAddColumnWith(t, svc, todo.Column{CollectionID: c.ID, Name: "Size", Type: todo.TypeSelect})
				mustAddColumnWith(t, svc, todo.Column{CollectionID: c.ID, Name: "Stage", Type: todo.TypeStatus, Categories: []todo.Category{
					{Name: "Open", Statuses: options("Fix one", "Wait", "Fix two", "Later")},
					{Name: "Between", Statuses: options("Review")},
					{Name: "Closed", Statuses: options("Fixed", "Gone")},
				}})
				v := mustSaveView(t, svc, todo.View{Name: "Work", Type: todo.ViewTable, Collection: c.ID})
				mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: v.ID}})
				h := start(t, svc, 100, 30)
				category := func(i int) todo.Category { h.t.Helper(); return h.column("Stage").Categories[i] }

				open.statuses(h)
				h.searchList("fix")
				h.noScreen("Wait", "Between", "Review", "Gone")
				h.press("shift+down") // Fix one, the first match
				h.wantLabels("Open's", category(0).Statuses, "Wait", "Fix two", "Fix one", "Later")
				h.press("shift+down")
				h.wantLabels("Open's", category(0).Statuses, "Wait", "Fix two", "Later")
				h.wantLabels("Between's", category(1).Statuses, "Fix one", "Review")
				h.wantScreen("Between", "Fix one")
				h.press("shift+up")
				h.wantLabels("Open's", category(0).Statuses, "Wait", "Fix two", "Later", "Fix one")
				h.wantLabels("Between's", category(1).Statuses, "Review")
				h.noScreen("Between")

				h.press("home", "shift+down")
				if a, b, c := category(0).Name, category(1).Name, category(2).Name; a != "Between" || b != "Closed" || c != "Open" {
					t.Errorf("the categories are %s, %s, %s, want Open after Closed", a, b, c)
				}
				h.wantScreen("/ fix")
			})
		})
	}
}

// A category that matches shows with all its statuses, and a status that
// matches under its category, on which the cursor is.
func TestStatusSearch(t *testing.T) {
	for name, open := range optionEditors {
		t.Run(name, func(t *testing.T) {
			test(t, func(t *testing.T) {
				h := startSearch(t)
				open.statuses(h)
				h.press("/")
				h.typeText("group 07")
				h.wantScreen("› Group 07", "Stage 07a", "Stage 07b", "+ New category…")
				h.noScreen("Group 06", "Stage 06b", "Group 08")
				h.press("ctrl+u")
				h.typeText("07b")
				h.wantScreen("Group 07", "›   Stage 07b")
				h.noScreen("Stage 07a", "Group 06")

				// Its category renamed, only what showed still does.
				h.press("enter", "up", "r")
				h.typeText("X")
				h.press("enter")
				h.wantScreen("› Group 07X", "Stage 07b")
				h.noScreen("Stage 07a")
				h.press("ctrl+u") // half a page up: nowhere to go
				h.press("esc", "/")

				// So does a category that no longer matches, until the cursor moves.
				h.typeText("group 03")
				h.press("enter", "r", "ctrl+u")
				h.typeText("Zebra")
				h.press("enter")
				h.wantScreen("› Zebra", "Stage 03a", "Stage 03b")
				h.press("end")
				h.noScreen("Zebra", "Stage 03a")
			})
		})
	}
}

// A default's statuses are found by their own names alone, under their
// categories.
func TestDefaultStatusSearch(t *testing.T) {
	test(t, func(t *testing.T) {
		h := startSearch(t, "C", "end", "up", "enter", "/")
		h.typeText("07b")
		h.wantScreen("Group 07", "›     Stage 07b")
		h.noScreen("Group 06", "Stage 07a")
		h.press("ctrl+u")
		h.typeText("group")
		h.wantScreen("No statuses match")
		h.noScreen("Group 0")
		want := dump(t, h.svc)
		h.press("enter", "enter")
		h.wantScreen("No statuses match")
		if dump(t, h.svc) != want {
			t.Error("enter chose something out of sight")
		}
		h.press("esc", "/")
		h.typeText("07b")
		h.press("enter", "enter")
		h.wantScreen("Stage 07b")
		h.noScreen("Stage 07a", "/ 07b")
	})
}

// The options of a Multi-select's default that are ticked stay so, and are
// saved, when a search hides them.
func TestDefaultKeepsTickedOptionsHidden(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		c := mustCreateCollection(t, svc, "Work")
		mustAddColumnWith(t, svc, todo.Column{CollectionID: c.ID, Name: "Tags", Type: todo.TypeMultiSelect, Options: options("home", "shop", "garden")})
		v := mustSaveView(t, svc, todo.View{Name: "Work", Type: todo.ViewTable, Collection: c.ID})
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: v.ID}})
		h := start(t, svc, 80, 24)
		h.press("C", "end", "up", "enter", "space")
		h.searchList("gard")
		h.noScreen("✓ home")
		h.press("space", "enter")
		h.wantScreen("home, garden")
	})
}

// A letter that does something in one of these lists is typed while the search
// is open.
func TestLettersAreTypedIntoSearch(t *testing.T) {
	for _, name := range keymap.Presets() {
		km, err := keymap.Preset(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range listPlaces {
			if !slices.Contains([]keymap.Context{keymap.SettingsMenu, keymap.OptionEditor}, p.top) {
				continue
			}
			t.Run(name+"/"+p.name, func(t *testing.T) {
				test(t, func(t *testing.T) {
					h := openListIn(t, p, km)
					want := dump(t, h.svc)
					h.press("/")
					for _, key := range strings.Split("rdcaohl/", "") {
						h.press(key)
					}
					h.wantScreen("/ rdcaohl/")
					if got := h.m.Stack()[0]; got != keymap.Searching {
						t.Errorf("the letters lead to %s:\n%s", got, h.screen())
					}
					if dump(t, h.svc) != want {
						t.Error("the letters changed something")
					}
				})
			})
		}
	}
}

// Changing a setting that was searched for keeps the search and the cursor.
func TestSettingsSearch(t *testing.T) {
	test(t, func(t *testing.T) {
		f := newFakeSettings()
		h := start(t, localtest.New(t), 80, 24, tui.WithSettings(f))
		h.press(",", "/")
		h.typeText("table")
		h.wantScreen("› Table dividers", "Table lines")
		h.noScreen("Task page size")
		h.press("enter", "down", "right")
		h.wantScreen("/ table", "› Table lines", "plain")
		if got := f.value("table_lines"); got != "plain" {
			t.Errorf("table_lines = %s, want plain", got)
		}
		h.press("/", "ctrl+u")
		h.typeText("fitted") // a value
		h.press("enter")
		h.wantScreen("No settings match")
		h.press("enter", "right", "left")
		if len(f.saved) != 1 {
			t.Errorf("something out of sight was changed: %q", f.saved)
		}
		h.press("esc")
		h.wantScreen("Table lines", "Task page size")
	})
}

// Adding an option, a status or a category ends the search, which might hide it.
func TestAddingToColumnEndsSearch(t *testing.T) {
	for name, open := range optionEditors {
		for what, tt := range map[string]struct {
			open func(h *harness)
			keys []string
		}{
			"option":   {open.options, []string{"a"}},
			"last row": {open.options, []string{"end", "enter"}},
			"status":   {open.statuses, []string{"a"}},
			"category": {open.statuses, []string{"end", "enter"}},
		} {
			t.Run(name+"/"+what, func(t *testing.T) {
				test(t, func(t *testing.T) {
					h := startSearch(t)
					tt.open(h)
					h.searchList("07")
					h.press(tt.keys...)
					h.typeText("Zebra")
					h.press("enter")
					h.wantScreen("/ search", "Zebra")
					h.noScreen("/ 07")
				})
			})
		}
	}
}

// What is renamed, colored or deleted is what the search found.
func TestChangingSearchedOption(t *testing.T) {
	for name, open := range optionEditors {
		t.Run(name, func(t *testing.T) {
			test(t, func(t *testing.T) {
				h := startSearch(t)
				open.options(h)
				h.searchList("ze 07")
				h.press("c", "down", "enter")
				if o := h.column("Size").Options[7]; o.Label != "Size 07" || o.Color == "" {
					t.Errorf("option 7 is %+v, want Size 07 with a color", o)
				}
				h.press("r", "ctrl+u")
				h.typeText("Zebra")
				h.press("enter")
				h.wantScreen("Zebra", "/ ze 07")
				h.press("d", "y")
				h.noScreen("Zebra")
				h.wantLabels("the options", h.column("Size").Options[6:8], "Size 06", "Size 08")
			})
		})
	}
}

// After a status is deleted in a search the cursor is on another that shows, of
// its own category while there is one, and never on a category that shows only
// for its statuses: deleting again would be about all of that.
func TestDeletingSearchedStatus(t *testing.T) {
	for name, open := range optionEditors {
		t.Run(name, func(t *testing.T) {
			test(t, func(t *testing.T) {
				svc := localtest.New(t)
				c := mustCreateCollection(t, svc, "Work")
				mustAddColumnWith(t, svc, todo.Column{CollectionID: c.ID, Name: "Size", Type: todo.TypeSelect})
				mustAddColumnWith(t, svc, todo.Column{CollectionID: c.ID, Name: "Stage", Type: todo.TypeStatus, Categories: []todo.Category{
					{Name: "Open", Statuses: options("Fix one", "Wait", "Fix two", "Later", "Fix three")},
					{Name: "Closed", Statuses: options("Fixed", "Gone")},
				}})
				v := mustSaveView(t, svc, todo.View{Name: "Work", Type: todo.ViewTable, Collection: c.ID})
				mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: v.ID}})
				h := start(t, svc, 100, 30)

				open.statuses(h)
				h.searchList("fix")
				h.press("down", "d", "y") // Fix two: past Wait, which is hidden
				h.wantScreen("›   Fix one")
				h.press("d", "y") // the first that shows
				h.wantScreen("›   Fix three")
				h.press("d", "y") // the last that shows, with its category
				h.noScreen("Open")
				h.wantScreen("Closed", "›   Fixed")
				h.press("d", "y")
				h.wantLabels("Open's", h.column("Stage").Categories[0].Statuses, "Wait", "Later")
				h.wantLabels("Closed's", h.column("Stage").Categories[1].Statuses, "Gone")
			})
		})
	}
}

// An option renamed so that it no longer matches stays only until another row is
// clicked.
func TestClickLeavesRenamedOption(t *testing.T) {
	for name, open := range optionEditors {
		t.Run(name, func(t *testing.T) {
			test(t, func(t *testing.T) {
				h := startSearch(t)
				open.options(h)
				h.searchList("ze 1")
				h.press("home", "r", "ctrl+u")
				h.typeText("Zebra")
				h.press("enter")
				h.wantScreen("Zebra", "Size 12")
				for y, line := range strings.Split(h.screen(), "\n") {
					if x := strings.Index(line, "Size 12"); x >= 0 {
						h.click(ansi.StringWidth(line[:x]), y)
						break
					}
				}
				h.noScreen("Zebra")
				h.wantScreen("Size 12")
			})
		})
	}
}

// The list of a default's options closes when the column has none left.
func TestDefaultLosesItsOptions(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		c := mustCreateCollection(t, svc, "Work")
		col := mustAddColumnWith(t, svc, todo.Column{CollectionID: c.ID, Name: "Size", Type: todo.TypeSelect, Options: options("Small")})
		v := mustSaveView(t, svc, todo.View{Name: "Work", Type: todo.ViewTable, Collection: c.ID})
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: v.ID}})
		h := start(t, svc, 80, 24)
		h.press("C", "end", "up", "enter")
		h.wantScreen("Small")
		col.Options = nil
		if _, err := svc.UpdateColumn(t.Context(), col); err != nil {
			t.Fatal(err)
		}
		h.settle()
		h.noScreen("No options match", "Small")
		h.press("enter")
		h.wantFooter("Size has no options yet: add some with o on its column")
	})
}
