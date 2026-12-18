package tui_test

import (
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
)

// width returns the width view v sets for the column named name, as
// saved: 0 for automatic.
func (h *harness) width(v todo.View, name string) int {
	h.t.Helper()
	r, err := h.svc.QueryView(h.t.Context(), v.ID, todo.QueryOptions{})
	if err != nil {
		h.t.Fatal(err)
	}
	if name == r.Collection.Title().Name {
		return r.View.Width(todo.TitleColumnID)
	}
	for _, c := range r.Columns {
		if c.Name == name {
			return r.View.Width(c.ID)
		}
	}
	h.t.Fatalf("view %q has no column %q", v.Name, name)
	return 0
}

// headerX returns the screen column where the header named name starts.
func (h *harness) headerX(name string) int {
	h.t.Helper()
	line := screenLine(h.screen(), 1)
	i := strings.Index(line, name)
	if i < 0 {
		h.t.Fatalf("no header %q:\n%s", name, h.screen())
	}
	return ansi.StringWidth(line[:i])
}

// dividerX returns the screen column of the divider just left of the
// header named name: the right border of the column before it.
func (h *harness) dividerX(name string) int {
	h.t.Helper()
	return h.headerX(name) - 2
}

func TestTableResizeKeys(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeTable(t, svc, groceries...)
		h := start(t, svc, 80, 24)
		// Store is as wide as its widest value.
		h.press("right", "right")
		h.wantScreen("Bakery on Main Street │ 0.5")
		qty := h.headerX("Qty")

		// Its right border moves; the columns after it shift.
		h.press("<", "<", "<")
		h.wantScreen("Bakery on Main St… │ 0.5")
		if got := h.headerX("Qty"); got != qty-3 {
			t.Errorf("Qty starts at %d after narrowing Store by 3, want %d", got, qty-3)
		}
		if got := h.width(v, "Store"); got != 18 {
			t.Errorf("Store width = %d, want 18", got)
		}
		h.press(">", ">", ">", ">", ">")
		h.wantScreen("Bakery on Main Street   │ 0.5")
		if got := h.width(v, "Store"); got != 23 {
			t.Errorf("Store width = %d, want 23", got)
		}
		h.wantFilled()

		// No narrower than a checkbox.
		for range 30 {
			h.press("<")
		}
		h.wantScreen("Ba… │ 0.5")
		if got := h.width(v, "Store"); got != 3 {
			t.Errorf("Store width = %d, want 3", got)
		}

		// The width survives a restart.
		again := start(t, svc, 80, 24)
		again.wantScreen("Ba… │ 0.5")

		// = makes it automatic again.
		h.press("=")
		h.wantScreen("Bakery on Main Street │ 0.5")
		if got := h.width(v, "Store"); got != 0 {
			t.Errorf("Store width = %d, want 0 (automatic)", got)
		}
	})
}

// The last column fills the pane; its own width is the least it takes.
// Title's width is its own, like any other column's.
func TestTableLastColumnFills(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeTable(t, svc, groceries...)
		h := start(t, svc, 80, 24)
		h.wantFilled()

		// Widening Title moves every column after it; the last still
		// reaches the edge.
		done := h.headerX("Done")
		h.press(">", ">")
		if got := h.headerX("Done"); got != done+2 {
			t.Errorf("Done starts at %d after widening Title by 2, want %d", got, done+2)
		}
		h.wantFilled()
		if got := h.width(v, "Title"); got != 22 {
			t.Errorf("Title width = %d, want 22", got)
		}

		// Widening the last column past the room left makes the table
		// scroll; it still ends at the edge once scrolled to.
		h.press("=", "end", "right", "right", "right", "right")
		for range 60 {
			h.press(">")
		}
		h.wantScreen("‹")
		h.wantFilled()
		if got := h.width(v, "Urgent"); got != 66 {
			t.Errorf("Urgent width = %d, want 66", got)
		}
	})
}

func TestTableResizeDrag(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeTable(t, svc, groceries...)
		h := start(t, svc, 80, 24)
		border := h.dividerX("Qty") // Store's right border

		// The border follows the mouse, from the header or any row; the
		// width is saved on release.
		h.click(border, 4)
		h.drag(border-4, 4)
		h.drag(border-11, 4)
		h.wantScreen("Bakery on… ┃ 0.5") // lit while dragged
		if got := h.dividerX("Qty"); got != border-11 {
			t.Errorf("the border is at %d during the drag, want %d (under the mouse)", got, border-11)
		}
		if got := h.width(v, "Store"); got != 0 {
			t.Errorf("Store width during the drag = %d, want 0 (not saved yet)", got)
		}
		h.release(border-11, 4)
		if got := h.width(v, "Store"); got != 10 {
			t.Errorf("Store width = %d, want 10", got)
		}
		h.wantScreen("Bakery on… │ 0.5")
		h.wantFilled()

		// Dragging right widens it; it stops at a checkbox's width when
		// narrowed.
		border = h.dividerX("Qty")
		h.click(border, 1)
		h.drag(border+5, 1)
		h.release(border+5, 1)
		if got := h.width(v, "Store"); got != 15 {
			t.Errorf("Store width = %d, want 15", got)
		}
		border = h.dividerX("Qty")
		h.click(border, 1)
		h.drag(0, 1)
		h.release(0, 1)
		if got := h.width(v, "Store"); got != 3 {
			t.Errorf("Store width = %d, want 3", got)
		}

		// A press on a header that isn't a border, then a move, changes
		// nothing.
		qty := h.headerX("Qty")
		h.click(qty, 1)
		h.drag(qty-5, 1)
		h.release(qty-5, 1)
		if got := h.width(v, "Qty"); got != 0 {
			t.Errorf("Qty width = %d, want 0", got)
		}
	})
}

// Double-clicking a border makes its column automatic.
func TestTableResizeDoubleClick(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeTable(t, svc, groceries...)
		h := start(t, svc, 80, 24)
		h.press("right", "right", "<", "<", "<")
		border := h.dividerX("Qty")

		// Two clicks a second apart are two clicks.
		h.click(border, 1)
		h.release(border, 1)
		synctest.Sleep(time.Second)
		h.click(border, 1)
		h.release(border, 1)
		if got := h.width(v, "Store"); got != 18 {
			t.Errorf("Store width after two slow clicks = %d, want 18", got)
		}
		h.click(border, 1)
		h.release(border, 1)
		h.settle()
		if got := h.width(v, "Store"); got != 0 {
			t.Errorf("Store width after a double click = %d, want 0 (automatic)", got)
		}
		h.wantScreen("Bakery on Main Street │ 0.5")
	})
}

// A border lights up under the mouse, and while dragged. The last column
// has none.
func TestTableResizeHover(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeTable(t, svc, groceries...)
		h := start(t, svc, 80, 24)
		border := h.dividerX("Qty")
		hover := func(x, y int) { h.send(tea.MouseMotionMsg{X: x, Y: y}) }
		lit := func() []int { return h.thumbRows(border, "┃") }

		hover(border, 4)
		if got, want := lit(), []int{1, 3, 4, 5}; !reflect.DeepEqual(got, want) {
			t.Errorf("border lit on rows %v, want the header and the rows %v:\n%s", got, want, h.screen())
		}
		if got := h.edge(border, 2); got != "╋" {
			t.Errorf("the line under the header crosses the lit border with %q, want ╋", got)
		}
		hover(border+1, 4)
		if got := lit(); len(got) != 0 {
			t.Errorf("border lit on rows %v off it, want none", got)
		}
		// Below the last row there is no border.
		hover(border, 7)
		if got := lit(); len(got) != 0 {
			t.Errorf("border lit on rows %v below the rows, want none", got)
		}
		hover(border, 1)
		h.click(border, 1)
		hover(border+3, 1) // a move with no button pressed doesn't drag
		h.drag(border+2, 1)
		if got := h.thumbRows(border+2, "┃"); len(got) == 0 {
			t.Errorf("the dragged border isn't lit:\n%s", h.screen())
		}
		h.release(border+2, 1)
	})
}

// Resize mode is unbound by default; bound, it resizes the cursor's
// column with the arrows, moving between columns with tab.
func TestTableResizeMode(t *testing.T) {
	test(t, func(t *testing.T) {
		k, err := keymap.Standard().WithOverrides(map[string][]string{"column.resize": {"R"}})
		if err != nil {
			t.Fatal(err)
		}
		svc := localtest.New(t)
		v := arrangeTable(t, svc, groceries...)
		h := start(t, svc, 80, 24, tui.WithKeymap(k))
		h.press("right", "right", "R")
		h.wantScreen("resizing Store", "left narrow", "right widen", "tab next column")
		if got := h.thumbRows(h.dividerX("Qty"), "┃"); len(got) == 0 {
			t.Errorf("Store's border isn't lit in resize mode:\n%s", h.screen())
		}
		// h and l narrow and widen like left and right.
		h.press("left", "h", "shift+left")
		if got := h.width(v, "Store"); got != 14 {
			t.Errorf("Store width = %d, want 14", got)
		}
		h.press("tab")
		h.wantScreen("resizing Qty")
		h.press("shift+right", "l")
		if got := h.width(v, "Qty"); got != 9 {
			t.Errorf("Qty width = %d, want 9", got)
		}
		// Keys the mode doesn't bind do nothing.
		h.press("a", "m")
		h.noScreen("Add column")
		h.press("shift+tab", "=")
		if got := h.width(v, "Store"); got != 0 {
			t.Errorf("Store width = %d, want 0 (automatic)", got)
		}
		h.press("esc")
		h.noScreen("resizing")
		h.press("<")
		if got := h.width(v, "Store"); got != 20 {
			t.Errorf("Store width = %d after resize mode, want 20", got)
		}
		h.wantRows(v, "Milk|[ ]|Aldi|2|[ ]", "Eggs|[x]||12|[x]", "Bread|[ ]|Bakery on Main Street|0.5|[ ]")
	})
}

// Widths belong to the view: other windows showing it follow, and
// another view of the collection keeps its own.
func TestTableWidthsPerView(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeTable(t, svc, groceries...)
		other := mustSaveView(t, svc, todo.View{Name: "Other", Type: todo.ViewTable, Collection: v.Collection})
		one, two := start(t, svc, 80, 24), start(t, svc, 80, 24)

		one.press("right", "right", "<", "<", "<")
		settleAll(one, two)
		two.wantScreen("Bakery on Main St… │ 0.5")
		if got := one.width(other, "Store"); got != 0 {
			t.Errorf("the other view's Store width = %d, want 0", got)
		}
	})
}

func TestGoldenTableResized(t *testing.T) {
	golden(t, "table-resized", func(t *testing.T, svc todo.Service) { arrangeWide(t, svc) }, func(h *harness) {
		// Title down to 12, Col A down to 8.
		for range 8 {
			h.press("<")
		}
		h.press("right", "<", "<", "<", "<", "<", "<", "<")
	})
}
