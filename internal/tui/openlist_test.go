package tui_test

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
)

// arrangeLong saves Work, whose Collection settings and task page are longer
// than any window: 32 Text columns, then Size, a Select with sizes options, and
// Stage, a Status; and 14 views.
func arrangeLong(t *testing.T, svc todo.Service, sizes int) {
	t.Helper()
	c := mustCreateCollection(t, svc, "Work")
	for i := range 32 {
		mustAddColumn(t, svc, c.ID, fmt.Sprintf("Text %02d", i), todo.TypeText)
	}
	var labels []string
	for i := range sizes {
		labels = append(labels, fmt.Sprintf("Size %02d", i))
	}
	mustAddColumnWith(t, svc, todo.Column{CollectionID: c.ID, Name: "Size", Type: todo.TypeSelect, Options: options(labels...)})
	mustAddColumn(t, svc, c.ID, "Stage", todo.TypeStatus)
	mustCreateTask(t, svc, c.ID, "Report")
	v := mustSaveView(t, svc, todo.View{Name: "Work", Type: todo.ViewChecklist, Collection: c.ID})
	for i := range 13 {
		mustSaveView(t, svc, todo.View{Name: fmt.Sprintf("View %02d", i), Type: todo.ViewTable, Collection: c.ID})
	}
	mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: v.ID}})
}

// toDefault moves the cursor down to a column's row among the default values.
func toDefault(column string) func(h *harness) {
	return func(h *harness) {
		h.toRow("+ New column…")
		for range 60 {
			h.press("down")
			if regexp.MustCompile(`› \S+ +` + column).MatchString(h.screen()) {
				return
			}
		}
		h.t.Fatalf("no default for %s:\n%s", column, h.screen())
	}
}

// A list that opens under the last row in sight scrolls the page, so that all
// of it shows with its row, or as much as there is room for.
func TestListsOpenInSight(t *testing.T) {
	const settings, page = "Work · collection settings", "Work · task"
	types := []string{"Text", "Number", "Date", "Checkbox", "Select", "Multi-select", "Status"}
	statuses := []string{"Not started", "To do", "In progress", "Doing", "Complete", "Done", "Cancelled"}
	sizes := []string{"Size 00", "Size 01", "Size 02", "Size 03", "+ New option…"}
	for _, tt := range []struct {
		name, window string
		// row is the start of the row the list opens under, and to goes there.
		row string
		to  func(h *harness)
		// open are the keys that open the list, and list its lines.
		open []string
		list []string
	}{
		{"types of a new view", settings, "+ New view…", func(h *harness) { h.toRow("+ New view…") }, []string{"enter"}, []string{"Checklist", "Table", "Number"}},
		{"a column's type", settings, "Aa Text 31", func(h *harness) { h.toColumn("Text 31") }, []string{"t"}, types},
		{"a new column's type", settings, "+ X", func(h *harness) { h.toRow("+ New column…") }, []string{"enter", "X", "enter"}, types},
		{"options", settings, "▾ Size", func(h *harness) { h.toColumn("Size") }, []string{"o"}, sizes},
		{"statuses", settings, "◑ Stage", func(h *harness) { h.toColumn("Stage") }, []string{"o"}, append(slices.Clone(statuses), "+ New category…")},
		{"a default's options", settings, "▾ Size", toDefault("Size"), []string{"enter"}, sizes[:4]},
		{"a default's statuses", settings, "◑ Stage", toDefault("Stage"), []string{"enter"}, statuses},
		{"task page's options", page, "Size:", func(h *harness) { h.toRow("Size:") }, []string{"enter"}, append([]string{"type to filter"}, sizes...)},
		{"task page's statuses", page, "Stage:", func(h *harness) { h.toRow("Stage:") }, []string{"enter"}, append([]string{"type to filter"}, statuses...)},
	} {
		for _, height := range []int{40, 13} {
			t.Run(fmt.Sprintf("%s, %d lines", tt.name, height), func(t *testing.T) {
				test(t, func(t *testing.T) {
					svc := localtest.New(t)
					arrangeLong(t, svc, 4)
					h := start(t, svc, 120, height)
					h.press(map[string]string{settings: "C", page: "o"}[tt.window])
					// shown are the window's lines without cursor, marks and extra spaces.
					shown := func() []string {
						lines := h.listLines(tt.window)
						for i, l := range lines {
							lines[i] = strings.TrimPrefix(collapse([]string{l}), "› ")
						}
						return lines
					}
					tt.to(h)
					if lines := h.modalLines(tt.window); !strings.Contains(lines[len(lines)-1], "› ") {
						t.Fatalf("the row isn't the last in sight:\n%s", h.screen())
					}
					h.press(tt.open...)

					lines := shown()
					at := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, tt.row) })
					if at < 0 {
						t.Fatalf("the row %q is out of sight:\n%s", tt.row, h.screen())
					}
					want := tt.list[:min(len(tt.list), len(lines)-1)]
					if at+len(want) >= len(lines) {
						t.Fatalf("%d lines of the list show, want %d:\n%s", len(lines)-1-at, len(want), h.screen())
					}
					for i, w := range want {
						if !strings.Contains(lines[at+1+i], w) {
							t.Errorf("line %d of the list is %q, want %q:\n%s", i, lines[at+1+i], w, h.screen())
						}
					}
				})
			})
		}
	}
}

// A list too long for the page scrolls inside it, filling the window, and its
// first entry shows with the row it is under.
func TestLongListScrollsInPage(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeLong(t, svc, 30)
		h := start(t, svc, 120, 40)
		h.openOptions("Size")
		const window = "Work · collection settings"
		h.press("end")
		if lines := h.modalLines(window); !strings.Contains(lines[len(lines)-1], "+ New option…") || !strings.Contains(lines[1], "Size") {
			t.Errorf("at the end, the list doesn't fill the page:\n%s", h.screen())
		}
		h.press("home")
		if lines := h.modalLines(window); !strings.Contains(lines[1], "▾   Size") || !strings.Contains(lines[2], "› Size 00") {
			t.Errorf("at the top, the list isn't under its column:\n%s", h.screen())
		}
	})
}

// Every key that help lists in the editors of options and statuses, and in a
// Table's column menu, does something there.
func TestHelpListsOnlyKeysThatWork(t *testing.T) {
	places := []listPlace{}
	for _, p := range listPlaces {
		if slices.Contains([]string{"options", "statuses", "column menu", "column menu's options", "column menu's statuses"}, p.name) {
			places = append(places, p)
		}
	}
	if len(places) != 5 {
		t.Fatalf("found %d places, want 5", len(places))
	}
	for _, p := range places {
		for _, k := range keymap.Presets() {
			t.Run(p.name+", "+k, func(t *testing.T) {
				t.Parallel()
				km, err := keymap.Preset(k)
				if err != nil {
					t.Fatal(err)
				}
				// Off the first entry, for the keys that go up, and on a status, as a
				// category has no color.
				place := func(h *harness) { h.press("home", "down", "down", "down", "down") }
				test(t, func(t *testing.T) {
					h := openListIn(t, p, km)
					place(h)
					was := h.drawn()
					listed := h.m.HelpBindings()
					if !slices.ContainsFunc(listed, func(b keymap.Binding) bool { return b.Context == p.top }) {
						t.Fatalf("help lists nothing of %s", p.top)
					}
					for _, b := range listed {
						if b.Action.Description() == "toggle" {
							t.Errorf("%s is said to toggle", b.Label())
						}
						// Keys of the canvas still work in a widget's menu, but some
						// need another widget or canvas.
						if b.Context == keymap.Canvas || b.Action == keymap.FocusNext || b.Action == keymap.FocusPrev {
							continue
						}
						if h.drawn() != was { // start over only after a key that did more than move
							if h.m.Stack()[0] == p.top {
								place(h)
							}
							if h.drawn() != was {
								h = openListIn(t, p, km)
								place(h)
							}
						}
						if h.drawn() != was {
							t.Fatalf("not where it started:\n%s", h.screen())
						}
						h.press(b.Keys...)
						if h.drawn() == was {
							t.Errorf("%s (%s) does nothing:\n%s", b.Label(), b.Action, h.screen())
						}
					}
				})
			})
		}
	}
}
