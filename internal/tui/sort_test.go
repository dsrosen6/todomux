package tui_test

import (
	"reflect"
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
)

// wantSorts checks the view's sorts as the service has them.
func (h *harness) wantSorts(v todo.View, want ...todo.Sort) {
	h.t.Helper()
	if got := h.view(v.ID).Sorts; len(got) != len(want) || len(got) > 0 && !reflect.DeepEqual(got, want) {
		h.t.Errorf("sorts = %+v, want %+v", got, want)
	}
}

// query returns the view's result as the service computes it.
func (h *harness) query(v todo.View) todo.ViewResult {
	h.t.Helper()
	r, err := h.svc.QueryView(h.t.Context(), v.ID, todo.QueryOptions{})
	if err != nil {
		h.t.Fatal(err)
	}
	return r
}

func TestViewSettingsSorts(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := tableApp(t, groceries...)
		mustAddColumn(t, h.svc, v.Collection, "Tags", todo.TypeMultiSelect)
		h.settle()
		cols := h.query(v).Columns
		qty := cols[2].ID

		// Name, Type, one source, the Filter's add row, then "+ New sort…".
		h.press("v", "down", "down", "down", "down")
		h.wantScreen("Sort        + New sort…")
		h.press("enter")
		// Multi-select can't be sorted by.
		h.wantScreen("Sort by", "Title", "Done", "Store", "Qty", "Urgent")
		h.noScreen("│   Tags") // the table header has it
		h.press("esc")
		h.wantScreen("Sort        + New sort…")
		h.wantSorts(v)

		h.press("enter", "down", "down", "down", "enter")
		h.wantScreen("Sort        Qty · ascending", "+ New sort…")
		h.wantSorts(v, todo.Sort{Column: qty})
		h.wantRows(v, "Bread|[ ]|Bakery on Main Street|0.5|[ ]|", "Milk|[ ]|Aldi|2|[ ]|", "Eggs|[x]||12|[x]|")

		// enter or space flips the direction.
		h.press("space")
		h.wantScreen("Sort        Qty · descending")
		h.wantSorts(v, todo.Sort{Column: qty, Desc: true})

		// a adds a sort after the one under the cursor; Qty is taken.
		h.press("a")
		h.wantScreen("Sort by", "Title")
		h.noScreen("│   Qty")
		h.press("enter")
		h.wantSorts(v, todo.Sort{Column: qty, Desc: true}, todo.Sort{Column: todo.TitleColumnID})
		// The cursor is on the new sort: move it to first priority.
		h.press("shift+up")
		h.wantSorts(v, todo.Sort{Column: todo.TitleColumnID}, todo.Sort{Column: qty, Desc: true})
		h.wantRows(v, "Bread|[ ]|Bakery on Main Street|0.5|[ ]|", "Eggs|[x]||12|[x]|", "Milk|[ ]|Aldi|2|[ ]|")
		// Moving past the top does nothing.
		h.press("shift+up")
		h.press("shift+down")
		h.wantSorts(v, todo.Sort{Column: qty, Desc: true}, todo.Sort{Column: todo.TitleColumnID})

		// d deletes the sort under the cursor (Title, moved down).
		h.press("d")
		h.wantSorts(v, todo.Sort{Column: qty, Desc: true})
		h.noScreen("Title ·")
	})
}

func TestTableColumnMenuSort(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := tableApp(t, groceries...)
		qty := h.query(v).Columns[2].ID

		// On Qty: Add, Rename, Delete, Sort ascending, Sort descending,
		// then Pin up to here, Move left, Move right and Hide column.
		h.press("right", "right", "right", "m")
		h.wantScreen("Sort ascending", "Sort descending")
		h.press("end", "up", "up", "up", "up", "enter")
		h.noScreen("Sort descending")
		h.wantSorts(v, todo.Sort{Column: qty, Desc: true})
		h.wantRows(v, "Eggs|[x]||12|[x]", "Milk|[ ]|Aldi|2|[ ]", "Bread|[ ]|Bakery on Main Street|0.5|[ ]")
		// The cursor stays on its task, wherever the sort moved it.
		h.wantCell("Milk", "Qty")

		// A sort from the menu becomes the first key; others stay after
		// it to break ties. (On Title, Wrap comes after Pin.)
		h.press("left", "left", "left", "m", "end", "up", "up", "up", "enter")
		h.wantSorts(v, todo.Sort{Column: todo.TitleColumnID}, todo.Sort{Column: qty, Desc: true})
		h.wantRows(v, "Bread|[ ]|Bakery on Main Street|0.5|[ ]", "Eggs|[x]||12|[x]", "Milk|[ ]|Aldi|2|[ ]")

		// Sorting by a column already sorted by replaces that sort.
		h.press("right", "right", "right", "m", "end", "up", "up", "up", "up", "up", "enter")
		h.wantSorts(v, todo.Sort{Column: qty}, todo.Sort{Column: todo.TitleColumnID})
	})
}

func TestTableColumnMenuNoSortForMultiSelect(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := tableApp(t, groceries[:1]...)
		mustAddColumn(t, h.svc, v.Collection, "Tags", todo.TypeMultiSelect)
		h.settle()
		h.press("right", "right", "right", "right", "right", "m")
		h.wantScreen("Edit options…")
		h.noScreen("Sort ascending")
	})
}
