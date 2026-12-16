package tui_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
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

func TestTableResizeKeys(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeTable(t, svc, groceries...)
		h := start(t, svc, 80, 24)
		// Store is as wide as its widest value.
		h.press("right", "right")
		h.wantScreen("Bakery on Main Street 0.5")

		h.press("<", "<", "<")
		h.wantScreen("Bakery on Main St… 0.5")
		if got := h.width(v, "Store"); got != 18 {
			t.Errorf("Store width = %d, want 18", got)
		}
		h.press(">", ">", ">", ">", ">")
		h.wantScreen("Bakery on Main Street   0.5")
		if got := h.width(v, "Store"); got != 23 {
			t.Errorf("Store width = %d, want 23", got)
		}

		// No narrower than a checkbox.
		for range 30 {
			h.press("<")
		}
		h.wantScreen("Ba… 0.5")
		if got := h.width(v, "Store"); got != 3 {
			t.Errorf("Store width = %d, want 3", got)
		}

		// The width survives a restart.
		again := start(t, svc, 80, 24)
		again.wantScreen("Ba… 0.5")

		// = makes it automatic again.
		h.press("=")
		h.wantScreen("Bakery on Main Street 0.5")
		if got := h.width(v, "Store"); got != 0 {
			t.Errorf("Store width = %d, want 0 (automatic)", got)
		}
	})
}

// Title takes any spare space; its width set by hand is the least it
// takes.
func TestTableResizeTitle(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeWide(t, svc)
		h := start(t, svc, 80, 24)
		h.wantScreen("Col C", "+3›")
		h.noScreen("Col D")

		// Widening Title pushes a column out of view, and it fills
		// what that leaves.
		h.press(">")
		h.wantScreen("Col B", "+4›")
		h.noScreen("Col C")
		h.wantFilled()
		before := h.width(v, "Title")

		// Narrowing it lets columns back in; it still fills the pane.
		for range before - 7 {
			h.press("<")
		}
		h.wantScreen("Col D", "+2›")
		h.wantFilled()
		if got := h.width(v, "Title"); got != 7 {
			t.Errorf("Title width = %d, want 7", got)
		}
		h.press("=")
		h.wantScreen("Col C", "+3›")
		h.noScreen("Col D")
	})
}

// wantFilled fails unless the table's header reaches the right edge of
// the pane: the last thing in it ends where the widget's border starts.
func (h *harness) wantFilled() {
	h.t.Helper()
	line := []rune(screenLine(h.screen(), 1))
	if n := len(line); n < 3 || line[n-3] == ' ' {
		h.t.Errorf("the table doesn't fill the pane:\n%s", h.screen())
	}
}

func TestTableResizeDrag(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeTable(t, svc, groceries...)
		h := start(t, svc, 80, 24)
		// The border after Store is the gap before Qty, which is
		// right-aligned in 3 cells.
		border := func() int { return h.headerX("Qty") - 1 }

		// The column follows the mouse; the width is saved on release.
		// Title takes the space Store gives up.
		h.click(border(), 1)
		h.send(tea.MouseMotionMsg{X: border() - 4, Y: 1, Button: tea.MouseLeft})
		h.send(tea.MouseMotionMsg{X: border() - 11, Y: 1, Button: tea.MouseLeft})
		h.wantScreen("Bakery on… 0.5")
		h.wantFilled()
		if got := h.width(v, "Store"); got != 0 {
			t.Errorf("Store width during the drag = %d, want 0 (not saved yet)", got)
		}
		h.send(tea.MouseReleaseMsg{X: border() - 11, Y: 1, Button: tea.MouseLeft})
		if got := h.width(v, "Store"); got != 10 {
			t.Errorf("Store width = %d, want 10", got)
		}
		h.wantScreen("Bakery on… 0.5")

		// Dragging right widens it; it stops at a checkbox's width when
		// narrowed.
		h.click(border(), 1)
		h.send(tea.MouseMotionMsg{X: border() + 5, Y: 1, Button: tea.MouseLeft})
		h.send(tea.MouseReleaseMsg{X: border() + 5, Y: 1, Button: tea.MouseLeft})
		if got := h.width(v, "Store"); got != 15 {
			t.Errorf("Store width = %d, want 15", got)
		}
		h.click(border(), 1)
		h.send(tea.MouseMotionMsg{X: 0, Y: 1, Button: tea.MouseLeft})
		h.send(tea.MouseReleaseMsg{X: 0, Y: 1, Button: tea.MouseLeft})
		if got := h.width(v, "Store"); got != 3 {
			t.Errorf("Store width = %d, want 3", got)
		}

		// A press on a header that isn't a border, then a move, changes
		// nothing.
		qty := h.headerX("Qty")
		h.click(qty, 1)
		h.send(tea.MouseMotionMsg{X: qty - 5, Y: 1, Button: tea.MouseLeft})
		h.send(tea.MouseReleaseMsg{X: qty - 5, Y: 1, Button: tea.MouseLeft})
		if got := h.width(v, "Qty"); got != 0 {
			t.Errorf("Qty width = %d, want 0", got)
		}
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
		two.wantScreen("Bakery on Main St… 0.5")
		if got := one.width(other, "Store"); got != 0 {
			t.Errorf("the other view's Store width = %d, want 0", got)
		}
	})
}

func TestGoldenTableResized(t *testing.T) {
	golden(t, "table-resized", func(t *testing.T, svc todo.Service) { arrangeWide(t, svc) }, func(h *harness) {
		// Title down to 12 at least, Col A down to 8.
		for range 8 {
			h.press("<")
		}
		h.press("right", "<", "<", "<", "<", "<", "<", "<")
	})
}
