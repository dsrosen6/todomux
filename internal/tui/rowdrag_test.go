package tui_test

import (
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// dragRow is a column of the screen that is in every selectionPlace's titles.
const dragRow = 10

// pressRow presses the mouse button on title's row, and dragRowTo moves it to
// one with the button held.
func (h *harness) pressRow(title string) {
	h.t.Helper()
	h.click(dragRow, h.rowOf(title))
}

func (h *harness) dragRowTo(title string) {
	h.t.Helper()
	h.drag(dragRow, h.rowOf(title))
}

// still lets d pass in short steps, for the timer that scrolls a list, each
// tick of which starts the next.
func (h *harness) still(d time.Duration) {
	h.t.Helper()
	for ; d > 0; d -= 10 * time.Millisecond {
		h.wait(10 * time.Millisecond)
	}
}

func TestDragSelects(t *testing.T) {
	eachSelection(t, func(t *testing.T, h *harness, v todo.View, _ string) {
		h.pressRow("Bread")
		h.noSelection()
		h.drag(dragRow+5, h.rowOf("Bread")) // sideways
		h.noSelection()
		h.dragRowTo("Cocoa")
		h.wantSelected("Bread", "Cocoa")
		h.dragRowTo("Eggs") // skipping one
		h.wantSelected("Bread", "Cocoa", "Dates", "Eggs")
		h.dragRowTo("Dates")
		h.wantSelected("Bread", "Cocoa", "Dates")
		h.dragRowTo("Apples") // past where it started
		h.wantSelected("Apples", "Bread")
		h.drag(99, h.rowOf("Cocoa")) // off to the side
		h.wantSelected("Bread", "Cocoa")
		h.dragRowTo("Bread")
		h.wantSelected("Bread")
		h.release(dragRow, h.rowOf("Bread"))
		h.wantSelected("Bread")
		h.dragRowTo("Eggs") // released
		h.wantSelected("Bread")

		// Another drag extends it from where it was started.
		h.pressRow("Cocoa")
		h.wantSelected("Bread", "Cocoa")
		h.dragRowTo("Dates")
		h.wantSelected("Bread", "Cocoa", "Dates")
		h.dragRowTo("Apples")
		h.wantSelected("Apples", "Bread")
		h.release(dragRow, h.rowOf("Apples"))

		h.press("d")
		h.wantTasks(v, "Cocoa", "Dates", "Eggs")
		h.press("u")
		h.wantTasks(v, selectable...)
	})
}

func TestCopyAndToggleDragged(t *testing.T) {
	eachSelection(t, func(t *testing.T, h *harness, v todo.View, _ string) {
		dragged := func() {
			h.pressRow("Dates")
			h.dragRowTo("Cocoa")
			h.release(dragRow, h.rowOf("Cocoa"))
			h.wantSelected("Cocoa", "Dates")
		}
		dragged()
		h.press("y")
		h.wantCopied("Cocoa\nDates", "Copied 2 tasks")
		dragged()
		if h.m.Stack()[0] == keymap.Browser {
			h.press("right") // onto Done
		}
		h.press("space")
		h.wantTasks(v, "Apples", "Bread", "x Cocoa", "x Dates", "Eggs")
		h.press("u")
		h.wantTasks(v, selectable...)
	})
}

// Once the selection has ended, by whatever, a drag does nothing more.
func TestDragEndsWithItsSelection(t *testing.T) {
	eachSelection(t, func(t *testing.T, h *harness, v todo.View, start string) {
		h.pressRow("Bread")
		h.dragRowTo("Cocoa")
		h.press("esc")
		h.noSelection()
		h.dragRowTo("Eggs")
		h.noSelection()
		h.press(start) // nor does it take over another
		h.dragRowTo("Apples")
		h.wantSelected("Cocoa")
		h.press("esc")
		h.release(dragRow, 5)

		h.pressRow("Bread")
		h.dragRowTo("Cocoa")
		if err := h.svc.DeleteTask(t.Context(), taskTitled(t, h.svc, v, "Bread").ID); err != nil {
			t.Fatal(err)
		}
		h.settle()
		h.noSelection()
		h.dragRowTo("Eggs")
		h.noSelection()
		h.release(dragRow, 5)

		// The task pressed goes before there is a selection.
		h.pressRow("Cocoa")
		if err := h.svc.DeleteTask(t.Context(), taskTitled(t, h.svc, v, "Cocoa").ID); err != nil {
			t.Fatal(err)
		}
		h.settle()
		h.dragRowTo("Apples")
		h.noSelection()
	})
}

// A checkbox is ticked by the press alone, unless tasks are selected.
func TestDragFromACheckbox(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := checklistApp(t, selectable...)
		h.click(3, 2)
		h.drag(3, 4)
		h.drag(3, 30)
		h.noSelection()
		h.release(3, 4)
		h.wantTasks(v, "Apples", "x Bread", "Cocoa", "Dates", "Eggs")
		h.press("s")
		h.click(3, 3)
		h.drag(3, 4)
		h.wantSelected("Bread", "Cocoa", "Dates")
		h.wantTasks(v, "Apples", "x Bread", "Cocoa", "Dates", "Eggs")
	})
	test(t, func(t *testing.T) {
		h, v := tableApp(t, selectableRows()...)
		x, _ := h.cellSpan(1, "Done")
		h.click(x+1, 4)
		h.drag(x+1, 6)
		h.noSelection()
		h.release(x+1, 6)
		h.wantTasks(v, "Apples", "x Bread", "Cocoa", "Dates", "Eggs")
		h.press("s")
		h.click(x+1, 5)
		h.drag(x+1, 6)
		h.wantSelected("Bread", "Cocoa", "Dates")
		h.wantTasks(v, "Apples", "x Bread", "Cocoa", "Dates", "Eggs")
	})
}

// The cursor stays in the column pressed, and headers, dividers and what is
// under the rows start nothing.
func TestDragInATable(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := tableApp(t, selectableRows()...)
		store, _ := h.cellSpan(1, "Store")
		h.click(store+1, 3)
		h.drag(dragRow, 5)
		h.wantSelected("Apples", "Bread", "Cocoa")
		h.release(dragRow, 5)
		h.press("esc")
		h.wantCell("Cocoa", "Store")

		for _, y := range []int{1, 2, 12} {
			h.click(dragRow, y)
			h.drag(dragRow, 4)
			h.noSelection()
			h.release(dragRow, 4)
		}
		border := strings.Index(screenLine(h.screen(), 3)[len("│"):], "│") + 1 // the line starts with one
		h.click(border, 3)
		h.drag(border+4, 6)
		h.noSelection()
		h.release(border+4, 6)
		if got := h.view(v.ID).Width(todo.TitleColumnID); got == 0 {
			t.Errorf("the divider didn't resize Title:\n%s", h.screen())
		}
	})
}

// A rule between two rows belongs to the one nearer to where the drag started.
func TestDragOverRules(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeTable(t, svc, selectableRows()...)
		h := start(t, svc, 80, 24, tui.WithTableDividers(widget.DividersGrid))
		y := h.rowOf("Cocoa")
		h.click(dragRow, y)
		h.drag(dragRow, y+1)
		h.noSelection()
		h.drag(dragRow, y-1)
		h.noSelection()
		h.drag(dragRow, y+3)
		h.wantSelected("Cocoa", "Dates")
		h.drag(dragRow, y-3)
		h.wantSelected("Bread", "Cocoa")
	})
}

func TestDragWithinAWrappedRow(t *testing.T) {
	long := "Call the dentist about the appointment on Tuesday"
	for _, typ := range []todo.ViewType{todo.ViewChecklist, todo.ViewTable} {
		test(t, func(t *testing.T) {
			svc := localtest.New(t)
			v := arrangeChecklist(t, svc, "Apples", long, "Bread")
			v.Type = typ
			mustSaveView(t, svc, v.WithWrap(todo.TitleColumnID, todo.WrapFull))
			h := start(t, svc, 30, 24)
			h.pressRow("Call")
			h.dragRowTo("Tuesday")
			h.drag(dragRow+4, h.rowOf("Tuesday"))
			h.dragRowTo("Call")
			h.noSelection()
			h.dragRowTo("Bread")
			h.wantSaid("2 selected")
			h.dragRowTo("Tuesday")
			h.wantSaid("1 selected")
		})
	}
}

// When a press moves the rows, by leaving a lingering task, the pointer is on
// another row but hasn't been moved to it.
func TestDragAfterThePressMovesRows(t *testing.T) {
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
			mustSaveView(t, svc, v)
			h := start(t, svc, 80, 24)
			h.press("space") // Apples lingers
			y := h.rowOf("Bread")
			h.click(dragRow, y)
			if got := h.rowOf("Cocoa"); got != y {
				t.Fatalf("Cocoa is on line %d, want %d:\n%s", got, y, h.screen())
			}
			h.drag(dragRow+1, y)
			h.drag(dragRow+9, y)
			h.noSelection()
			h.dragRowTo("Dates")
			h.wantSelected("Bread", "Cocoa", "Dates")
		})
	}
}

// eachLongList runs fn on lists of 30 tasks, which don't fit.
func eachLongList(t *testing.T, fn func(t *testing.T, h *harness)) {
	t.Helper()
	for _, name := range []string{"checklist", "table", "browser"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			test(t, func(t *testing.T) {
				svc := localtest.New(t)
				v := arrangeChecklist(t, svc, numbered(30)...)
				if name == "table" {
					v.Type = todo.ViewTable
					mustSaveView(t, svc, v)
				}
				h := start(t, svc, 80, 24)
				if name == "browser" {
					h.runEntry("browse tasks: groceries")
				}
				fn(t, h)
			})
		})
	}
}

// selectedCount is how many tasks the footer says are selected.
func (h *harness) selectedCount() string {
	h.t.Helper()
	words := strings.Fields(h.footer())
	if n := len(words); n > 1 && words[n-1] == "selected" {
		return words[n-2]
	}
	h.t.Fatalf("footer = %q, want it to count a selection", h.footer())
	return ""
}

func TestDragPastTheEdges(t *testing.T) {
	eachLongList(t, func(t *testing.T, h *harness) {
		h.pressRow("Task 3 ")
		h.drag(dragRow, 23) // the footer
		before, at := h.selectedCount(), h.positions()
		h.still(110 * time.Millisecond)
		if h.selectedCount() == before || reflect.DeepEqual(h.positions(), at) {
			t.Fatalf("it doesn't scroll while the mouse is still:\n%s", h.screen())
		}

		// Moving along the edge neither stops it nor scrolls it by itself.
		at = h.positions()
		for range 20 {
			h.drag(dragRow+1, 23)
			h.drag(dragRow, 23)
		}
		if got := h.positions(); !reflect.DeepEqual(got, at) {
			t.Errorf("moves scroll it from %q to %q", at, got)
		}

		// Back over the rows it stops.
		h.dragRowTo("Task 10 ")
		h.wantSaid("8 selected")
		at = h.positions()
		h.still(time.Second)
		h.wantSaid("8 selected")
		if got := h.positions(); !reflect.DeepEqual(got, at) {
			t.Errorf("it went on scrolling from %q to %q", at, got)
		}

		// To the end of the list, and then up to its start.
		h.drag(dragRow, 23)
		h.still(3 * time.Second)
		h.wantSaid("28 selected")
		h.wantScreen("–30 of 30", "Task 30")
		h.drag(dragRow, 0)
		h.still(3 * time.Second)
		h.wantSaid("3 selected")
		h.wantScreen(" 1–", "Task 1 ")

		// Released, it stops too.
		h.drag(dragRow, 23)
		h.still(110 * time.Millisecond)
		h.release(dragRow, 23)
		at, before = h.positions(), h.selectedCount()
		h.still(time.Second)
		if got := h.positions(); !reflect.DeepEqual(got, at) || h.selectedCount() != before {
			t.Errorf("after the release it scrolls from %q to %q", at, got)
		}
	})
}

// The further the pointer is past the edge, the faster the list scrolls, up to a
// limit, also when it moves there while the list scrolls already.
func TestDragSpeed(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeChecklist(t, svc, numbered(400)...)
		mustSaveCanvas(t, svc, todo.Canvas{ID: mustListCanvases(t, svc)[0].ID, Name: "Main", Root: todo.Split{Dir: todo.TopBottom, Ratio: 0.5,
			A: todo.WidgetNode{ViewID: v.ID}, B: todo.WidgetNode{ViewID: v.ID}}})
		h := start(t, svc, 80, 41) // two widgets of 20 lines
		selected := func() int {
			n, err := strconv.Atoi(h.selectedCount())
			if err != nil {
				t.Fatal(err)
			}
			return n
		}
		// Every speed's interval is a whole number of these steps.
		still := func(d time.Duration) {
			for ; d > 0; d -= 5 * time.Millisecond {
				h.wait(5 * time.Millisecond)
			}
		}
		// scrolled is how many rows go by in half a second, with the pointer
		// the given lines past the edge line.
		scrolled := func(edge, past int) int {
			h.drag(dragRow, edge+past)
			still(100 * time.Millisecond) // until it has the new speed
			before := selected()
			still(500 * time.Millisecond)
			return selected() - before
		}
		check := func(edge, dir int) {
			t.Helper()
			for _, c := range []struct{ past, want int }{{1, 10}, {2, 20}, {5, 50}, {9, 50}, {1, 10}} {
				if got := scrolled(edge, dir*c.past); got < c.want-1 || got > c.want+1 {
					t.Errorf("%d lines past line %d it scrolls %d rows, want %d", c.past, edge, got, c.want)
				}
			}
		}
		h.click(dragRow, 2)
		check(18, 1) // the last row of the upper widget
		h.release(dragRow, 19)
		h.press("esc")

		h.click(dragRow, 30) // the lower one, from its end
		h.press("end")
		h.click(dragRow, 30)
		check(21, -1) // its first row
	})
}

// From the last row in sight the pointer needn't touch another first, and rows
// taller than a line are all passed.
func TestDragPastTheEdgeFromTheLastRow(t *testing.T) {
	test(t, func(t *testing.T) {
		h := longChecklist(t)
		h.pressRow("Task 21 ")
		h.drag(dragRow, 22)
		h.noSelection()
		h.still(60 * time.Millisecond)
		h.wantSaid("2 selected")
		h.press("esc")
		h.still(time.Second)
		h.noSelection()
		h.wantScreen("2–22 of 30")
	})
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		titles := numbered(12)
		for i := range titles {
			titles[i] += " is long enough for three lines of a narrow widget, or so"
		}
		v := arrangeChecklist(t, svc, titles...)
		mustSaveView(t, svc, v.WithWrap(todo.TitleColumnID, todo.WrapFull))
		h := start(t, svc, 34, 13)
		h.click(dragRow, 1)
		h.drag(dragRow, 11)
		h.still(3 * time.Second)
		h.wantScreen("12 of 12")
		h.press("y")
		if h.clipboard != strings.Join(titles, "\n") {
			t.Errorf("clipboard = %q", h.clipboard)
		}
	})
}

// What opens over a widget ends the drag in it.
func TestDragBehindSomethingOpen(t *testing.T) {
	eachLongList(t, func(t *testing.T, h *harness) {
		h.doubleClick(dragRow, h.rowOf("Task 2 "))
		h.wantScreen("Groceries · task")
		want := h.drawn()
		h.drag(dragRow, 10)
		h.drag(dragRow, 23)
		h.still(time.Second)
		if h.drawn() != want {
			t.Errorf("a drag behind the task page shows\n%s", h.screen())
		}
		h.release(dragRow, 23)
		h.press("esc")
		h.noSelection()

		h.pressRow("Task 3 ")
		h.drag(dragRow, 23)
		h.still(110 * time.Millisecond)
		n := h.selectedCount()
		h.press("?")
		h.drag(dragRow, 8)
		h.drag(dragRow, 23)
		h.still(time.Second)
		h.press("esc")
		if got := h.selectedCount(); got != n {
			t.Errorf("%q selected after help, want %q", got, n)
		}
		h.drag(dragRow, 8) // nor once it has closed
		if got := h.selectedCount(); got != n {
			t.Errorf("%q selected by a move after help, want %q", got, n)
		}
	})
}

// A selection needs a task that is there, and nothing being typed.
func TestNoDragWhileTyping(t *testing.T) {
	eachSelection(t, func(t *testing.T, h *harness, v todo.View, start string) {
		for _, keys := range [][]string{{"/"}, {"e"}} {
			h.press(keys...)
			h.pressRow("Bread")
			h.dragRowTo("Dates")
			h.noSelection()
			h.release(dragRow, h.rowOf("Dates"))
			h.press("ctrl+c")
			h.wait(time.Second) // no double click
		}
		// Nor does a drag go on once something is.
		h.pressRow("Bread")
		h.press("/")
		h.dragRowTo("Dates")
		h.press("ctrl+c")
		h.dragRowTo("Eggs")
		h.noSelection()
		h.release(dragRow, h.rowOf("Eggs"))
		h.wait(time.Second)

		// With a search kept, the rows are a line lower.
		h.press("/")
		h.typeText("a")
		h.press("enter")
		h.pressRow("Bread")
		h.dragRowTo("Dates")
		h.press("y")
		if h.clipboard != "Bread\nCocoa\nDates" {
			t.Errorf("clipboard = %q", h.clipboard)
		}
	})
}

// The pointer may be over another widget, which the drag leaves alone, and one
// from a scrollbar selects nothing.
func TestDragBesideOtherWidgets(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeChecklist(t, svc, numbered(30)...)
		mustSaveCanvas(t, svc, todo.Canvas{ID: mustListCanvases(t, svc)[0].ID, Name: "Main", Root: todo.Split{Dir: todo.LeftRight, Ratio: 0.5,
			A: todo.WidgetNode{ViewID: v.ID}, B: todo.WidgetNode{ViewID: v.ID}}})
		h := start(t, svc, 100, 24)
		h.click(dragRow, 2)
		h.drag(70, 5)
		h.wantSaid("4 selected")
		h.release(70, 5)
		h.wantSaid("4 selected")
		h.press("y")
		if h.clipboard != "Task 2\nTask 3\nTask 4\nTask 5" {
			t.Errorf("clipboard = %q", h.clipboard)
		}
		h.click(49, 3) // the scrollbar of the left one
		h.drag(20, 12)
		h.noSelection()
		h.release(20, 12)
	})
}

func TestDragInALockedView(t *testing.T) {
	test(t, func(t *testing.T) {
		for _, table := range []bool{false, true} {
			svc := localtest.New(t)
			var v todo.View
			if table {
				v = arrangeTable(t, svc, selectableRows()...)
			} else {
				v = arrangeChecklist(t, svc, selectable...)
			}
			h := start(t, svc, 100, 24)
			h.lockView(v.ID, true)
			h.pressRow("Bread")
			h.dragRowTo("Dates")
			h.wantSelected("Bread", "Cocoa", "Dates")
		}
	})
}

// Settings changed elsewhere wait for the drag to end.
func TestSettingsWaitForADrag(t *testing.T) {
	for _, browser := range []bool{false, true} {
		test(t, func(t *testing.T) {
			f := newFakeSettings()
			h := startTrips(t, f)
			if browser {
				h.runEntry("browse tasks: trips")
			}
			h.pressRow("Flight")
			h.dragRowTo("Train")
			f.elsewhere("date_format", "us")
			h.later()
			h.wantScreen("2026-12-15")
			h.release(dragRow, h.rowOf("Train"))
			h.wantScreen("12/15/2026")
		})
	}
}

// A move without the button selects nothing, even if the release was never
// reported.
func TestHoverSelectsNothing(t *testing.T) {
	eachSelection(t, func(t *testing.T, h *harness, v todo.View, _ string) {
		h.pressRow("Bread")
		h.send(tea.MouseMotionMsg{X: dragRow, Y: h.rowOf("Dates")})
		h.noSelection()
	})
}
