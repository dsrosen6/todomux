package tui_test

import (
	"fmt"
	"testing"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
)

// arrangeWide creates Wide, a collection with six Text columns "Col A" to
// "Col F" (and no Done) whose values are 15 cells wide, two tasks, and a
// canvas showing a Table of it: at 80 cells only three of the columns
// fit.
func arrangeWide(t *testing.T, svc todo.Service) todo.View {
	t.Helper()
	c := mustCreateCollection(t, svc, "Wide")
	if err := svc.DeleteColumn(t.Context(), doneColumn(t, svc, c.ID).ID); err != nil {
		t.Fatal(err)
	}
	values := map[todo.ColumnID]todo.Value{}
	for _, name := range []string{"A", "B", "C", "D", "E", "F"} {
		col := mustAddColumn(t, svc, c.ID, "Col "+name, todo.TypeText)
		values[col.ID] = todo.Text(fmt.Sprintf("%s value here...", name))
	}
	for _, title := range []string{"First", "Second"} {
		if _, err := svc.CreateTask(t.Context(), todo.Task{CollectionID: c.ID, Title: title, Values: values}); err != nil {
			t.Fatal(err)
		}
	}
	v := mustSaveView(t, svc, todo.View{Name: "Wide", Type: todo.ViewTable, Collection: c.ID})
	mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: v.ID}})
	return v
}

func TestTableScrollsWithCursor(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeWide(t, svc)
		h := start(t, svc, 80, 24)
		h.wantScreen("Title", "Col A", "Col B", "Col C", "+3›")
		h.noScreen("‹", "Col D")

		// Moving onto a column off-screen scrolls just enough to show it;
		// Title stays pinned.
		h.press("right", "right", "right", "right")
		h.wantCell("First", "Col D")
		h.wantScreen("Title", "‹1", "Col B", "Col D", "+2›")
		h.noScreen("Col A", "Col E")
		// At the right end, columns fill back in from the left.
		h.press("right", "right")
		h.wantCell("First", "Col F")
		h.wantScreen("‹3", "Col D", "Col E", "Col F")
		h.noScreen("+")

		// Moving left within what shows doesn't scroll; past it does.
		h.press("left", "left")
		h.wantScreen("‹3", "Col D")
		h.press("left")
		h.wantScreen("‹2", "Col C", "Col E", "+1›")

		// A click on a pinned column keeps the table scrolled.
		h.click(4, 2)
		h.wantCell("First", "Title")
		h.wantScreen("‹2", "Col C")
	})
}

func TestGoldenTableScrolled(t *testing.T) {
	golden(t, "table-scrolled", func(t *testing.T, svc todo.Service) { arrangeWide(t, svc) }, func(h *harness) {
		h.press("right", "right", "right", "right", "down")
	})
}

func TestTableColumnMenuMove(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := tableApp(t, groceries[:1]...)
		// On the first custom column, Done, Move left is greyed out: down
		// skips it to Move right.
		h.press("right", "m", "down", "down", "down", "down", "down", "enter")
		h.wantRows(v, "Milk|Aldi|[ ]|2|[ ]")
		h.wantScreen("Title", "Store Done Qty")
		h.wantCell("Milk", "Done")

		// Move left brings it back.
		h.press("m", "down", "down", "down", "down", "down", "enter")
		h.wantRows(v, "Milk|[ ]|Aldi|2|[ ]")
		h.wantCell("Milk", "Done")
	})
}

func TestTableColumnMenuHide(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := tableApp(t, groceries[:1]...)
		h.press("right", "right", "m", "end", "enter")
		h.noScreen("Store", "Aldi")
		// The cursor keeps its place, now on the next column; the column
		// and its values are still there.
		h.wantCell("Milk", "Qty")
		h.wantRows(v, "Milk|[ ]|Aldi|2|[ ]")
		if got := h.view(v.ID).Columns; len(got) < 2 || !got[1].Hidden {
			t.Errorf("view entries = %+v, want Store hidden, after Done", got)
		}

		// Moving passes over hidden columns: Qty moves left past Store
		// to before Done.
		h.press("m", "down", "down", "down", "down", "down", "enter")
		h.wantRows(v, "Milk|2|[ ]|Aldi|[ ]")
	})
}

func TestTableSpaceWithDoneHidden(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := tableApp(t, groceries[:1]...)
		h.press("right", "m", "end", "enter")
		h.noScreen("Done")
		h.wantCell("Milk", "Store")
		// space on a row still toggles the view's check, Done, while
		// Done is hidden …
		h.press("space")
		h.wantRows(v, "Milk|[x]|Aldi|2|[ ]")
		// … and toggles a Checkbox cell when on one.
		h.press("right", "right", "space")
		h.wantRows(v, "Milk|[x]|Aldi|2|[x]")
	})
}

func TestViewSettingsColumns(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := tableApp(t, groceries[:1]...)
		// Hide Store and Done from the column menu.
		h.press("right", "right", "m", "end", "enter")
		h.press("left", "m", "end", "enter")
		h.noScreen("Store", "Done")

		h.press("v")
		h.wantScreen("Columns     [x] Title", "[ ] Done", "[ ] Store", "[x] Qty", "[x] Urgent")
		// Show as, Name, Collection, + Add condition, + Add sort…, Check
		// with, then Done; Title is skipped.
		h.press("down", "down", "down", "down", "down", "down", "space")
		h.wantScreen("[x] Done")
		h.press("down", "space")
		h.wantScreen("[x] Store")
		// shift+down moves Store below Qty, and the cursor goes with it.
		h.press("shift+down", "shift+down")
		h.wantScreen("[x] Qty", "[x] Urgent", "[x] Store")
		h.press("esc")
		h.wantScreen("Title", "Done Qty Urgent Store")
		h.wantRows(v, "Milk|[ ]|2|[ ]|Aldi")
	})
}

func TestViewSettingsColumnsOnlyForTables(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := startShared(t)
		h.press("v")
		h.noScreen("Columns")
	})
}
