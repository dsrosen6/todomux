package tui_test

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// narrowStore gives the Groceries Table's Store column a width of 10, so
// "Bakery on Main Street" takes three lines when it wraps.
func narrowStore(t *testing.T, svc todo.Service, v todo.View) todo.View {
	t.Helper()
	r, err := svc.QueryView(t.Context(), v.ID, todo.QueryOptions{})
	if err != nil {
		t.Fatal(err)
	}
	v = r.View.Arrange(r.Columns).WithWidth(r.Columns[1].ID, 10)
	return mustSaveView(t, svc, v)
}

// wrapStore opens the column menu on Store and its Wrap item: on a Text
// column after Done, Wrap follows Add, Rename, Delete, the two sorts and
// Pin up to here.
func (h *harness) wrapStore() {
	h.t.Helper()
	h.press("right", "right", "m")
	h.wantScreen("Wrap: off")
	h.press("down", "down", "down", "down", "down", "down", "enter")
	h.wantScreen(`Wrap "Store"`, "Off", "Full", "Up to N lines…")
}

// Wrapping a column from its menu: turning it on picks Full, and the
// row grows to the cell's lines; Up to N lines asks for N and cuts the
// rest short with …. The setting is the view's, so it survives a restart
// and shows in another window.
func TestTableWrapFromColumnMenu(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := narrowStore(t, svc, arrangeTable(t, svc, groceries...))
		h := start(t, svc, 80, 24)
		other := start(t, svc, 80, 24)
		h.wantScreen("Bakery on…")

		// The cursor starts on Full: enter turns wrapping on.
		h.wrapStore()
		h.press("enter")
		h.noScreen(`Wrap "Store"`)
		store := h.query(v).Columns[1].ID
		if got := h.view(v.ID).Wrap(store); got != todo.WrapFull {
			t.Errorf("Store wrap = %v, want Full", got)
		}
		for y, want := range map[int]string{5: "Bread", 6: "Main", 7: "Street"} {
			if line := screenLine(h.screen(), y); !strings.Contains(line, want) {
				t.Errorf("line %d = %q, want %q in it:\n%s", y, line, want, h.screen())
			}
		}
		settleAll(h, other)
		other.wantScreen("Main ", "Street")

		// Up to N lines: the field asks again until N is 2 to 20.
		h.press("m")
		h.wantScreen("Wrap: full")
		h.press("down", "down", "down", "down", "down", "down", "enter", "down", "enter")
		h.wantScreen("Lines, 2–20")
		h.typeText("1")
		h.press("enter")
		h.wantScreen("type a number of lines from 2 to 20")
		h.press("backspace")
		h.typeText("2")
		h.press("enter")
		if got := h.view(v.ID).Wrap(store); got != 2 {
			t.Errorf("Store wrap = %v, want up to 2 lines", got)
		}
		h.wantScreen("Main…")
		h.noScreen("Street")

		again := start(t, svc, 80, 24)
		again.wantScreen("Bakery on ", "Main…")

		// Off cuts it short on one line again.
		h.wrapStore2Off()
		h.wantScreen("Bakery on…")
		h.noScreen("Main…")
	})
}

// wrapStore2Off turns Store's wrap off from its menu, the Wrap item being
// on "Wrap: up to 2 lines".
func (h *harness) wrapStore2Off() {
	h.t.Helper()
	h.press("m")
	h.wantScreen("Wrap: up to 2 lines")
	h.press("down", "down", "down", "down", "down", "down", "enter", "home", "enter")
}

// Only Title, Text and Multi-select columns wrap: a Number column's menu
// has no Wrap item.
func TestTableWrapOnlyText(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := tableApp(t, groceries...)
		h.press("m")
		h.wantScreen("Wrap: off")
		h.press("esc", "right", "right", "right", "m")
		h.wantScreen("│ Qty ")
		h.noScreen("Wrap:")
	})
}

// View settings → Columns chooses the wrap too, with w, and marks the
// wrapped columns.
func TestTableWrapFromViewSettings(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := tableApp(t, groceries[:1]...)
		h.press("v")
		// Show as, Name, Collection, + New condition…, + New sort…, Done
		// when, then Title.
		h.press("down", "down", "down", "down", "down", "down", "w")
		h.wantScreen(`Wrap Title`)
		h.press("enter")
		h.wantScreen("[x] Title  wraps")
		if got := h.view(v.ID).Wrap(todo.TitleColumnID); got != todo.WrapFull {
			t.Errorf("Title wrap = %v, want Full", got)
		}
		// Store, with up to 3 lines; Done (a Checkbox) doesn't wrap.
		h.press("down", "w")
		h.noScreen("Wrap Done")
		h.press("down", "w", "down", "enter")
		h.typeText("3")
		h.press("enter")
		h.wantScreen("[x] Store  wraps up to 3")
		if got := h.view(v.ID).Wrap(h.query(v).Columns[1].ID); got != 3 {
			t.Errorf("Store wrap = %v, want up to 3 lines", got)
		}
	})
}

// Rows of several lines scroll a row at a time; the position counts rows
// (every one at least partly shown) while the scrollbar's thumb measures
// lines; clicking any line of a row picks it.
func TestTableTallRowsScroll(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		rows := make([]tableRow, 12)
		for i := range rows {
			rows[i] = tableRow{title: fmt.Sprintf("Task %d", i+1), store: "Bakery on Main Street"}
		}
		v := narrowStore(t, svc, arrangeTable(t, svc, rows...))
		mustSaveView(t, svc, v.WithWrap(storeID(t, svc, v), todo.WrapFull))
		h := start(t, svc, 80, 24)
		// 19 body lines below the header: six rows of three lines, and
		// the first line of the seventh.
		h.wantScreen("12 tasks · 1–7 of 12 ─╮", "Task 7")
		h.noScreen("Task 8")

		// The wheel scrolls a row, three lines, at a time.
		h.wheel(40, 10, tea.MouseWheelDown)
		h.wantScreen("2–8 of 12")
		h.noScreen("Task 1 ")
		h.wheel(40, 10, tea.MouseWheelUp)
		h.wantScreen("1–7 of 12")
		// No further than shows the last row whole.
		for range 10 {
			h.wheel(40, 10, tea.MouseWheelDown)
		}
		h.wantScreen("7–12 of 12", "Task 12")

		// The second line of Task 8's row (lines 3–5 of the body hold
		// Task 7) picks Task 8.
		h.click(5, 7)
		h.wantCursor("Task 8")

		// Keys move a row at a time, and the list follows the cursor.
		h.press("home")
		h.wantScreen("1–7 of 12")
		h.press("down", "down", "down", "down", "down", "down")
		h.wantCursor("Task 7")
		h.wantScreen("2–8 of 12") // Task 7 whole, Task 8 begun
	})
}

// storeID is the ID of the Groceries Table's Store column.
func storeID(t *testing.T, svc todo.Service, v todo.View) todo.ColumnID {
	t.Helper()
	r, err := svc.QueryView(t.Context(), v.ID, todo.QueryOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return r.Columns[1].ID
}

// A wrapped Table: Title pinned and wrapped up to two lines, Store
// wrapped in full with a value of two lines of its own, and Qty, which
// doesn't wrap, cut short on the first line, in the grid style.
func TestGoldenTableWrapped(t *testing.T) {
	goldenWith(t, "table-wrapped", []tui.Option{tui.WithTableDividers(widget.DividersGrid)}, func(t *testing.T, svc todo.Service) {
		v := narrowStore(t, svc, arrangeTable(t, svc,
			tableRow{title: "Milk, the oat kind in the blue carton, not the green one", store: "Aldi"},
			tableRow{title: "Eggs", store: "Aisle 3\nTop shelf, at the back", qty: "12"},
			tableRow{title: "Bread", store: "Bakery on Main Street", qty: "0.5"},
		))
		v = v.WithWrap(todo.TitleColumnID, 2).WithWrap(storeID(t, svc, v), todo.WrapFull).WithWidth(todo.TitleColumnID, 20)
		v.Pin = todo.TitleColumnID
		mustSaveView(t, svc, v)
	}, nil)
}
