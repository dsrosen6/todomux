package tui_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

var selectable = []string{"Apples", "Bread", "Cocoa", "Dates", "Eggs"}

// lit returns those of titles whose rows have a background, the cursor's
// included.
func (h *harness) lit(titles ...string) []string {
	h.t.Helper()
	out := []string{}
	for _, title := range titles {
		for y, l := range strings.Split(h.screen(), "\n") {
			before, _, ok := strings.Cut(l, title)
			if !ok {
				continue
			}
			if c := cells(h.rawLine(y))[len([]rune(before))]; c.bg != "" || c.reversed {
				out = append(out, title)
			}
			break
		}
	}
	return out
}

// wantSelected fails the test unless exactly want are highlighted, and the
// footer counts them.
func (h *harness) wantSelected(want ...string) {
	h.t.Helper()
	if got := h.lit(selectable...); !reflect.DeepEqual(got, want) {
		h.t.Errorf("highlighted = %q, want %q:\n%s", got, want, h.screen())
	}
	count := map[int]string{1: "1 selected", 2: "2 selected", 3: "3 selected", 4: "4 selected", 5: "5 selected"}[len(want)]
	if !strings.HasSuffix(strings.TrimRight(h.footer(), " "), count) {
		h.t.Errorf("footer = %q, want %q at its end", h.footer(), count)
	}
}

// wantSaid fails the test unless the footer says want, with or without a
// selection.
func (h *harness) wantSaid(want string) {
	h.t.Helper()
	if !strings.Contains(h.footer(), want) {
		h.t.Errorf("footer = %q, want %q in it", h.footer(), want)
	}
}

func (h *harness) noSelection() {
	h.t.Helper()
	if strings.Contains(h.footer(), "selected") || h.m.Stack()[0] == keymap.Selecting {
		h.t.Errorf("there is still a selection:\n%s", h.screen())
	}
}

// selectionPlace is where tasks can be selected.
type selectionPlace struct {
	name string
	open func(t *testing.T, svc todo.Service, opts ...tui.Option) (*harness, todo.View)
}

var selectionPlaces = []selectionPlace{
	{"checklist", func(t *testing.T, svc todo.Service, opts ...tui.Option) (*harness, todo.View) {
		v := arrangeChecklist(t, svc, selectable...)
		return start(t, svc, 100, 24, opts...), v
	}},
	{"table", func(t *testing.T, svc todo.Service, opts ...tui.Option) (*harness, todo.View) {
		v := arrangeTable(t, svc, selectableRows()...)
		return start(t, svc, 100, 24, opts...), v
	}},
	{"browser", func(t *testing.T, svc todo.Service, opts ...tui.Option) (*harness, todo.View) {
		v := arrangeChecklist(t, svc, selectable...)
		h := start(t, svc, 100, 24, opts...)
		h.runEntry("browse tasks: groceries")
		return h, v
	}},
}

func selectableRows() []tableRow {
	rows := make([]tableRow, len(selectable))
	for i, title := range selectable {
		rows[i] = tableRow{title: title, store: "Aldi"}
	}
	return rows
}

// eachSelection runs fn in every place tasks can be selected and with both
// keymaps; start is the key that starts a selection.
func eachSelection(t *testing.T, fn func(t *testing.T, h *harness, v todo.View, start string)) {
	t.Helper()
	for _, p := range selectionPlaces {
		for _, k := range []keymap.Keymap{keymap.Standard(), keymap.Vim()} {
			t.Run(p.name+"/"+k.Name(), func(t *testing.T) {
				t.Parallel()
				test(t, func(t *testing.T) {
					h, v := p.open(t, localtest.New(t), tui.WithKeymap(k))
					h.vim = k.LikeVim()
					start := "s"
					if h.vim {
						start = "V"
					}
					fn(t, h, v, start)
				})
			})
		}
	}
}

func TestSelect(t *testing.T) {
	eachSelection(t, func(t *testing.T, h *harness, v todo.View, start string) {
		h.noSelection()
		h.press("down", "down", start)
		h.wantSelected("Cocoa")
		h.press("down")
		h.wantSelected("Cocoa", "Dates")
		h.wantSaid("esc end selection")
		h.press("k", "k", "up")
		h.wantSelected("Apples", "Bread", "Cocoa")
		h.press("end")
		h.wantSelected("Cocoa", "Dates", "Eggs")
		h.press("home")
		h.wantSelected("Apples", "Bread", "Cocoa")
		if h.vim {
			h.press("esc", start, "3", "j")
			h.wantSelected("Apples", "Bread", "Cocoa", "Dates")
			h.press("g", "g", "2", "G")
			h.wantSelected("Apples", "Bread")
		}

		// The key that starts it ends it too, and esc, changing nothing else.
		h.press(start)
		h.noSelection()
		h.press(start, "esc")
		h.noSelection()
		h.wantTasks(v, selectable...)
		h.wantScreen("Apples") // the browser is still open
	})
}

// The cursor's row can be told from the others.
func TestSelectionShowsTheCursor(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := checklistApp(t, selectable...)
		h.press("s", "down", "down", "up")
		h.wantScreen("│  [ ] Apples", "│ ›[ ] Bread")
		h.press("esc")
		h.noScreen("›")
	})
	test(t, func(t *testing.T) {
		h, _ := tableApp(t, selectableRows()...)
		h.press("s", "down")
		h.wantScreen("│  Apples", "│ ›Bread")
	})
}

func TestDeleteSelection(t *testing.T) {
	eachSelection(t, func(t *testing.T, h *harness, v todo.View, start string) {
		for _, key := range []string{"d", "delete"} {
			h.press("home", "down", start, "down", "down", key)
			h.wantTasks(v, "Apples", "Eggs")
			h.noSelection()
			h.wantSaid("Deleted 3 tasks · u to undo")
			h.press("u")
			h.wantTasks(v, selectable...)
			h.wantSaid("Restored 3 tasks")

			// From the bottom up.
			h.press("end", start, "up", key)
			h.wantTasks(v, "Apples", "Bread", "Cocoa")
			h.press("u")
			h.wantTasks(v, selectable...)
		}
	})
}

func TestCopySelection(t *testing.T) {
	eachSelection(t, func(t *testing.T, h *harness, v todo.View, start string) {
		h.press("right", "down", start, "down", "y") // off a Table's Title
		h.wantCopied("Bread\nCocoa", "Copied 2 tasks")
		h.noSelection()
		h.press(start, "y")
		h.wantCopied("Cocoa", "Copied 1 task")
		if !h.vim {
			return
		}
		h.press("k", start, "j", "y", "G", "p")
		h.wantTasks(v, append(append([]string{}, selectable...), "Bread", "Cocoa")...)
		h.press("u")
		h.press("g", "g", start, "j", "d", "p")
		h.wantTasks(v, "Cocoa", "Apples", "Bread", "Dates", "Eggs")
	})
}

func TestToggleSelection(t *testing.T) {
	eachSelection(t, func(t *testing.T, h *harness, v todo.View, start string) {
		if h.m.Stack()[0] == keymap.Browser {
			h.press("right") // it has no "Done when": on the Done column
		}
		h.press("down", "space") // Bread is ticked
		h.wantTasks(v, "Apples", "x Bread", "Cocoa", "Dates", "Eggs")
		h.press("home", start, "down", "down")
		h.wantSaid("space toggle Done")
		h.press("space")
		h.wantTasks(v, "x Apples", "x Bread", "x Cocoa", "Dates", "Eggs")
		h.wantSelected("Apples", "Bread", "Cocoa")

		// One undo leaves each as it was, and one redo ticks them again.
		h.press("u")
		h.wantSaid("Undid Done of 2 tasks")
		h.wantTasks(v, "Apples", "x Bread", "Cocoa", "Dates", "Eggs")
		h.press("ctrl+r")
		h.wantSaid("Redid Done of 2 tasks")
		h.wantTasks(v, "x Apples", "x Bread", "x Cocoa", "Dates", "Eggs")

		h.press("space")
		h.wantTasks(v, selectable...)
		h.wantSelected("Apples", "Bread", "Cocoa")
		h.press("u")
		h.wantTasks(v, "x Apples", "x Bread", "x Cocoa", "Dates", "Eggs")
	})
}

func TestToggleSelectedCheckboxes(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := tableApp(t, groceries...)
		h.press("right", "right", "right", "right", "s", "down", "down")
		h.wantSaid("space toggle Urgent")
		h.press("space")
		h.wantRows(v, "Milk|[ ]|Aldi|2|[x]", "Eggs|[x]||12|[x]", "Bread|[ ]|Bakery on Main Street|0.5|[x]")
		h.press("space")
		h.wantRows(v, "Milk|[ ]|Aldi|2|[ ]", "Eggs|[x]||12|[ ]", "Bread|[ ]|Bakery on Main Street|0.5|[ ]")
		// Off a checkbox it is what marks tasks done.
		h.press("left", "space")
		h.wantRows(v, "Milk|[x]|Aldi|2|[ ]", "Eggs|[x]||12|[ ]", "Bread|[x]|Bakery on Main Street|0.5|[ ]")
	})
}

// With nothing that marks tasks done, space does what it does for one task.
func TestToggleSelectionWithoutACheck(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeChecklist(t, svc, selectable...)
		v.Check = todo.Check{}
		mustSaveView(t, svc, v)
		h := start(t, svc, 100, 24)
		h.press("s", "down")
		h.wantSaid("d delete · esc end selection")
		h.press("space")
		h.wantSaid("Nothing marks tasks done")
		h.press("down")
		h.wantSelected("Apples", "Bread", "Cocoa")
	})
}

// All the tasks ticked together stay for done_linger, wherever the cursor
// goes among them, and then leave together.
func TestSelectionLingers(t *testing.T) {
	for _, table := range []bool{false, true} {
		test(t, func(t *testing.T) {
			svc := localtest.New(t)
			var v todo.View
			if table {
				v = arrangeTable(t, svc, selectableRows()...)
			} else {
				v = arrangeChecklist(t, svc, selectable...)
			}
			v.Filter = todo.Filter{Conditions: []todo.Condition{{Column: doneColumn(t, svc, v.Collection).ID, Op: todo.OpUnchecked}}}
			v = mustSaveView(t, svc, v)
			h := start(t, svc, 80, 24)

			h.press("down", "s", "down", "down", "space")
			h.wantTasks(v, "Apples", "Eggs")
			h.wantScreen("Bread", "Cocoa", "Dates", "2 tasks")
			h.wantSelected("Bread", "Cocoa", "Dates")
			h.press("up")
			h.wantSelected("Bread", "Cocoa")
			h.wait(time.Second)
			h.wantScreen("Bread", "Cocoa", "Dates")

			// Pressed again within the time, it brings back those selected.
			h.press("space")
			h.wantTasks(v, "Apples", "Bread", "Cocoa", "Eggs")
			h.press("space")
			h.wait(1900 * time.Millisecond)
			h.wantScreen("Bread", "Cocoa")
			h.wait(200 * time.Millisecond)
			h.noScreen("Bread", "Cocoa", "Dates")
			h.wantScreen("2 tasks")
			h.noSelection()
			h.wantCursor("Eggs")
		})
	}
}

// Tasks that leave the view leave the selection, which doesn't take in the row
// that comes in their place.
func TestSelectionShrinks(t *testing.T) {
	eachSelection(t, func(t *testing.T, h *harness, v todo.View, start string) {
		h.press("down", start, "down", "down")
		gone := func(title string) {
			t.Helper()
			if err := h.svc.DeleteTask(t.Context(), taskTitled(t, h.svc, v, title).ID); err != nil {
				t.Fatal(err)
			}
			h.settle()
		}
		gone("Dates")
		h.wantSelected("Bread", "Cocoa")
		gone("Apples")
		h.wantSelected("Bread", "Cocoa")
		h.press("down")
		h.wantSelected("Bread", "Cocoa", "Eggs")
		gone("Cocoa")
		h.wantSelected("Bread", "Eggs")
		gone("Bread") // where it started
		h.noSelection()
		h.wantCursor("Eggs")
	})
}

// A task added by another client inside the run is selected too.
func TestSelectionTakesInNewRows(t *testing.T) {
	eachSelection(t, func(t *testing.T, h *harness, v todo.View, start string) {
		h.press("down", start, "down") // Bread and Cocoa
		cocoa, eggs := taskTitled(t, h.svc, v, "Cocoa").ID, taskTitled(t, h.svc, v, "Eggs").ID
		if _, err := h.svc.MoveTasks(t.Context(), []todo.TaskID{eggs}, cocoa); err != nil {
			t.Fatal(err)
		}
		h.settle()
		h.wantSelected("Bread", "Cocoa", "Eggs")
		h.press("d")
		h.wantTasks(v, "Apples", "Dates")
	})
}

func TestSelectionEnds(t *testing.T) {
	// Two widgets on the first canvas, the first focused, with a selection of
	// two tasks in it.
	arrange := func(t *testing.T, typ todo.ViewType) (*harness, todo.View) {
		svc := localtest.New(t)
		var v todo.View
		if typ == todo.ViewTable {
			v = arrangeTable(t, svc, selectableRows()...)
		} else {
			v = arrangeChecklist(t, svc, selectable...)
		}
		canvases, err := svc.ListCanvases(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		canvases[0].Root = todo.Split{Dir: todo.LeftRight, Ratio: 0.7, A: todo.WidgetNode{ViewID: v.ID}, B: todo.WidgetNode{ViewID: v.ID}}
		mustSaveCanvas(t, svc, canvases[0])
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Other"})
		h := start(t, svc, 140, 24)
		h.press("s", "down")
		h.wantSelected("Apples", "Bread")
		return h, v
	}
	for _, typ := range []todo.ViewType{todo.ViewChecklist, todo.ViewTable} {
		for _, tt := range []struct {
			name string
			do   func(h *harness, v todo.View)
			// back returns to the widget, if need be.
			back []string
		}{
			{"focus", func(h *harness, _ todo.View) { h.press("tab") }, []string{"tab"}},
			{"a click elsewhere", func(h *harness, _ todo.View) { h.click(120, 10) }, []string{"tab"}},
			{"split", func(h *harness, _ todo.View) { h.press("ctrl+w", "-") }, []string{"shift+tab"}},
			{"canvas", func(h *harness, _ todo.View) { h.press("]") }, []string{"["}},
			{"view", func(h *harness, _ todo.View) { h.runEntry("show view: groceries") }, nil},
			{"view's settings", func(h *harness, v todo.View) {
				v.Sorts = []todo.Sort{{Column: todo.TitleColumnID, Desc: true}}
				mustSaveView(h.t, h.svc, v)
				h.settle()
			}, nil},
			{"search", func(h *harness, _ todo.View) { h.press("/") }, []string{"esc"}},
			{"its first task gone", func(h *harness, v todo.View) {
				if err := h.svc.DeleteTask(h.t.Context(), taskTitled(h.t, h.svc, v, "Apples").ID); err != nil {
					h.t.Fatal(err)
				}
				h.settle()
			}, nil},
		} {
			t.Run(string(typ)+"/"+tt.name, func(t *testing.T) {
				t.Parallel()
				test(t, func(t *testing.T) {
					h, v := arrange(t, typ)
					tt.do(h, v)
					h.noSelection()
					h.press(tt.back...)
					h.noSelection()
				})
			})
		}
		t.Run(string(typ)+"/not with help or the palette", func(t *testing.T) {
			t.Parallel()
			test(t, func(t *testing.T) {
				h, v := arrange(t, typ)
				h.press("?")
				h.wantFooter("2 selected")
				h.press("esc")
				h.wantSelected("Apples", "Bread")
				h.press(":")
				h.wantFooter("2 selected")
				h.press("esc")
				h.wantSelected("Apples", "Bread")

				// The palette's entries act on it.
				h.runEntry("toggle")
				h.wantTasks(v, "x Apples", "x Bread", "Cocoa", "Dates", "Eggs")
				h.wantSelected("Apples", "Bread")
				h.runEntry("copy to clipboard")
				h.wantCopied("Apples\nBread", "Copied 2 tasks")
				h.noSelection()
				h.press("s", "up")
				h.runEntry("delete task")
				h.wantTasks(v, "Cocoa", "Dates", "Eggs")
				h.runEntry("select tasks")
				h.wantSelected("Cocoa")
				h.runEntry("end selection")
				h.noSelection()
			})
		})
	}
	test(t, func(t *testing.T) { // its own width of a column is a setting too
		h, _ := arrange(t, todo.ViewTable)
		h.press(">")
		h.noSelection()
	})
}

// esc ends the selection first, then the search, then the browser.
func TestSelectionInASearch(t *testing.T) {
	eachSelection(t, func(t *testing.T, h *harness, v todo.View, start string) {
		h.press("/")
		h.typeText("a") // Apples, Bread, Cocoa and Dates
		h.press("enter", "home", start, "down", "down", "down", "down", "esc")
		h.noSelection()
		h.wantScreen("/ a")
		h.press("esc")
		h.noScreen("/ a")
		h.wantScreen("Eggs")

		// Only the rows that show are acted on.
		if h.vim {
			return
		}
		h.press("/")
		h.typeText("e") // Cocoa hasn't one
		h.press("enter", "home", start, "end", "d")
		h.press("esc")
		h.wantTasks(v, "Cocoa")
	})
}

// Tasks toggled so that the search doesn't find them any more stay selected.
func TestSelectionStaysInASearch(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		s := arrangeStatuses(t, svc)
		h := start(t, svc, 120, 24)
		h.press("/")
		h.typeText("todo")
		h.press("enter", "s", "end")
		before := h.query(s).Tasks
		n := h.footer()
		h.press("space")
		if reflect.DeepEqual(h.query(s).Tasks, before) {
			t.Fatalf("nothing was toggled:\n%s", h.screen())
		}
		if !strings.HasSuffix(h.footer(), n[strings.LastIndex(n, " · "):]) {
			t.Errorf("footer = %q, was %q", h.footer(), n)
		}
		h.press("space", "esc", "esc")
		if got := h.contents(s); len(got) != len(before) {
			t.Errorf("tasks = %v", got)
		}
	})
}

// arrangeStatuses makes a Table with a Status column its tasks are done by, and
// two tasks whose status is Todo.
func arrangeStatuses(t *testing.T, svc todo.Service) todo.View {
	t.Helper()
	c := mustCreateCollection(t, svc, "Work")
	stage, err := svc.AddColumn(t.Context(), todo.Column{CollectionID: c.ID, Name: "Stage", Type: todo.TypeStatus, Categories: []todo.Category{
		{Name: "Open", Statuses: []todo.Option{{Label: "Todo"}}},
		{Name: "Closed", Statuses: []todo.Option{{Label: "Finished"}}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	for _, title := range []string{"Report", "Taxes", "Slides"} {
		task := todo.Task{CollectionID: c.ID, Title: title, Values: map[todo.ColumnID]todo.Value{stage.ID: todo.Status(stage.Categories[0].Statuses[0].ID)}}
		if _, err := svc.CreateTask(t.Context(), task, todo.QueryOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	v := mustSaveView(t, svc, todo.View{Name: "Work", Type: todo.ViewTable, Collection: c.ID, Check: todo.Check{Column: stage.ID, Category: stage.Categories[1].ID}})
	mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: v.ID}})
	return v
}

func TestOneTaskKeysDuringASelection(t *testing.T) {
	eachSelection(t, func(t *testing.T, h *harness, v todo.View, start string) {
		keys := []string{"a", "e", "enter", "o", "x"}
		if h.vim {
			h.press("d", "d", "u") // something to put
			keys = []string{"o", "e", "i", "a", "enter", "p", "P"}
		}
		h.press("home", start, "down")
		for _, key := range keys {
			h.press(key)
			h.wantSaid("Not while tasks are selected: esc ends the selection")
			h.wantSelected("Apples", "Bread")
		}
		if h.vim {
			h.press("c", "c")
			h.wantSaid("esc ends the selection")
			h.press("g", "x")
			h.wantSaid("esc ends the selection")
		}
		for _, b := range h.m.HelpBindings() {
			if b.Action.ForOneTask() {
				t.Errorf("help lists %s (%s)", b.Label(), b.Action)
			}
		}
		h.wantTasks(v, selectable...)
	})
}

func TestVimSingleDWithoutASelection(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := vimChecklist(t, selectable...)
		h.press("d", "esc", "V", "esc", "d", "esc", "y", "esc")
		h.wantTasks(v, selectable...)
		if h.clipboard != "" {
			t.Errorf("clipboard = %q", h.clipboard)
		}
		h.keys("dj")
		h.wantTasks(v, "Cocoa", "Dates", "Eggs")
	})
}

func TestClickExtendsSelection(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := checklistApp(t, selectable...)
		h.click(10, 2)
		h.press("s")
		h.click(3, 4) // its box, which isn't ticked
		h.wantSelected("Bread", "Cocoa", "Dates")
		h.click(10, 1)
		h.wantSelected("Apples", "Bread")
		h.click(10, 1) // a double click opens nothing
		h.wantSelected("Apples", "Bread")
		h.wantTasks(v, selectable...)
		h.press("esc")
		h.click(10, 4)
		h.noSelection()
		h.wantCursor("Dates")
	})
	test(t, func(t *testing.T) {
		h, v := tableApp(t, selectableRows()...)
		x, _ := h.cellSpan(1, "Done")
		h.press("s")
		h.click(x+1, 5) // Cocoa's checkbox
		h.wantSelected("Apples", "Bread", "Cocoa")
		h.wantTasks(v, selectable...)
	})
}

// q quits from a selection on the canvas, and ends it in the browser.
func TestQuitKeysDuringASelection(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := checklistApp(t, selectable...)
		h.press("s", "q")
		if !h.quit {
			t.Error("q didn't quit")
		}
	})
	test(t, func(t *testing.T) {
		h, _ := startBrowser(t)
		h.press("s", "z", "q")
		if h.quit || h.browser() == "" {
			t.Fatalf("q left the browser:\n%s", h.screen())
		}
		h.noSelection()
	})
}

// Undo leaves alone what someone else has changed since, and says so.
func TestUndoSomeOfASelection(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeChecklist(t, svc, selectable...)
		h := start(t, svc, 120, 24)
		h.press("s", "down", "down", "space")
		h.setElsewhere(v, "Bread", "Done", nil)
		h.press("u")
		h.wantSaid(`Undid Done of 2 tasks, but not of "Bread": it has been changed since`)
		h.wantTasks(v, selectable...)

		// Redone, only what was undone is ticked again.
		h.press("ctrl+r")
		h.wantSaid("Redid Done of 2 tasks")
		h.wantTasks(v, "x Apples", "Bread", "x Cocoa", "Dates", "Eggs")

		h.setElsewhere(v, "Apples", "Done", nil)
		if err := h.svc.DeleteTask(t.Context(), taskTitled(t, h.svc, v, "Cocoa").ID); err != nil {
			t.Fatal(err)
		}
		h.settle()
		h.press("u")
		h.wantSaid("Can't undo Done of 2 tasks: they have been changed or deleted since")
		h.press("u")
		h.wantSaid("Nothing to undo")
	})
}

// Keys pressed while a selection is being saved are carried out after it, and
// what is on screen doesn't flicker meanwhile.
func TestSelectionBeingSaved(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeChecklist(t, svc, selectable...)
		h := start(t, slowUpdates{svc}, 80, 24, tui.WithDoneLinger(time.Minute))
		h.svc = svc
		h.press("s", "down", "down", "space")
		for range 4 {
			h.wantScreen("[x] Apples", "[x] Bread", "[x] Cocoa")
			wait(h, 700*time.Millisecond)
		}
		h.press("space", "space", "space")
		h.wantScreen("[ ] Apples", "[ ] Bread", "[ ] Cocoa")
		wait(h, 12*time.Second)
		h.wantTasks(v, selectable...)
		h.wantScreen("[ ] Apples", "[ ] Bread", "[ ] Cocoa")
		h.press("space", "d")
		wait(h, 5*time.Second)
		h.wantTasks(v, "Dates", "Eggs")
		h.wantSaid("Deleted 3 tasks")
		h.press("u")
		wait(h, time.Second)
		h.wantTasks(v, "x Apples", "x Bread", "x Cocoa", "Dates", "Eggs")
	})
}

// failingUpdate can't edit the task it names.
type failingUpdate struct {
	todo.Service
	id todo.TaskID
}

func (f *failingUpdate) UpdateTask(ctx context.Context, id todo.TaskID, p todo.TaskPatch, opts todo.QueryOptions) (todo.Task, error) {
	if id == f.id {
		return todo.Task{}, errors.New("the disk is full")
	}
	return f.Service.UpdateTask(ctx, id, p, opts)
}

// When one of several can't be ticked, the others are, and can be undone.
func TestToggleSomeOfASelection(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := &failingUpdate{Service: localtest.New(t)}
		v := arrangeChecklist(t, svc, selectable...)
		svc.id = taskTitled(t, svc, v, "Bread").ID
		h := start(t, svc, 80, 24)
		h.press("s", "down", "down", "space")
		h.wantSaid("the disk is full")
		h.wantTasks(v, "x Apples", "Bread", "x Cocoa", "Dates", "Eggs")
		h.wantScreen("[x] Apples", "[ ] Bread", "[x] Cocoa")
		h.press("u")
		h.wantTasks(v, selectable...)
	})
}

// Without the server a selection can be made and copied but not changed, and an
// undo or redo cut short goes on with the rest the next time.
func TestSelectionOffline(t *testing.T) {
	test(t, func(t *testing.T) {
		o, v := onlineChecklist(t, selectable...)
		o.drop(errUnreachable)
		o.press("s", "down", "space")
		o.wantTasks(v, selectable...)
		o.press("d")
		o.wantTasks(v, selectable...)
		o.press("y")
		if o.clipboard != "Apples\nBread" {
			t.Errorf("clipboard = %q", o.clipboard)
		}
		o.restore()

		o.press("home", "s", "down", "space")
		o.wantTasks(v, "x Apples", "x Bread", "Cocoa", "Dates", "Eggs")
		for _, key := range []string{"u", "ctrl+r"} {
			for _, c := range []cut{cutBefore, cutSaved} {
				o.r.cutNext(c)
				o.press(key)
				o.restore()
				o.press(key)
				want := selectable
				if key == "ctrl+r" {
					want = []string{"x Apples", "x Bread", "Cocoa", "Dates", "Eggs"}
				}
				o.wantTasks(v, want...)
				if c == cutBefore { // back, for the other cut
					o.press(map[string]string{"u": "ctrl+r", "ctrl+r": "u"}[key])
				}
			}
		}

		// Cut as it is toggled, what was on screen goes back to what is saved.
		o.press("home", "esc", "s", "down")
		o.r.cutNext(cutBefore)
		o.press("space")
		o.restore()
		o.wantTasks(v, "x Apples", "x Bread", "Cocoa", "Dates", "Eggs")
		o.wantScreen("[x] Apples", "[x] Bread", "[ ] Cocoa")
	})
}

// Selected rows have the selection's background, or reverse video on a terminal
// with 16 colors, striped or not.
func TestSelectionIsDrawn(t *testing.T) {
	for _, profile := range []colorprofile.Profile{colorprofile.TrueColor, colorprofile.ANSI256, colorprofile.ANSI} {
		test(t, func(t *testing.T) {
			svc := localtest.New(t)
			arrangeTable(t, svc, selectableRows()...)
			h := start(t, svc, 80, 24, tui.WithTableDividers(widget.DividersStripes))
			h.send(tea.ColorProfileMsg{Profile: profile})
			t.Cleanup(func() { widget.SetColorProfile(colorprofile.TrueColor) })
			h.press("s", "down", "down", "down")
			x, _ := h.cellSpan(1, "Store")
			row := func(y int) cell { return cells(h.rawLine(y))[x] }
			want := row(6) // the cursor's
			if want.bg == "" && !want.reversed {
				t.Fatalf("%v: the cursor's row has no background: %+v", profile, want)
			}
			for y := 3; y < 6; y++ {
				if got := row(y); got.bg != want.bg || got.reversed != want.reversed {
					t.Errorf("%v: line %d is %+v, want %+v as the cursor's", profile, y, got, want)
				}
			}
			if got := row(7); got.bg == want.bg && got.reversed == want.reversed {
				t.Errorf("%v: the row below is drawn as selected: %+v", profile, got)
			}
		})
	}
}

func TestGoldenSelection(t *testing.T) {
	golden(t, "selection", func(t *testing.T, svc todo.Service) { arrangeTable(t, svc, groceries...) }, func(h *harness) {
		h.press("s", "down")
	})
}
