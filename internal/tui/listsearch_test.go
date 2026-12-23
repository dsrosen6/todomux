package tui_test

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/local/localtest"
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
// keymaps: / opens the search on a line that a window always has, the rows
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
					if window := !slices.Contains(h.m.Stack(), keymap.Canvas); window != (at >= 0) {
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
