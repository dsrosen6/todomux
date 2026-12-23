package tui_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/datefmt"
)

// The Work Table's View settings rows: Name, Type, one source, then the
// Filter section.
const workFilterRow = 3

func TestFilterAddCondition(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := workApp(t, datefmt.Format{Order: datefmt.ISO, Clock: datefmt.H24}, work...)
		h.wantScreen("Report", "Dishes", "Taxes")
		h.press("v")
		h.wantScreen("Filter", "+ New condition…")
		for range workFilterRow {
			h.press("down")
		}

		// Priority is any of Low, High.
		h.press("enter")
		h.wantScreen("New condition", "Title", "Done", "Due", "Priority · Select", "Tags · Multi-select")
		h.press("down", "down", "down", "down", "enter")
		h.wantScreen("Priority", "is any of", "is none of", "is empty", "is not empty")
		h.press("enter")
		h.wantScreen("[ ] Low", "[ ] Med", "[ ] High")
		h.press("space", "down", "down", "space")
		h.wantScreen("[x] Low", "[x] High")
		h.press("enter")
		h.wantScreen("Priority is any of Low, High", "+ New condition…")
		pri := h.columnID(v, "Priority")
		want := todo.Filter{Conditions: []todo.Condition{{Column: pri, Op: todo.OpAnyOf, Labels: []string{"Low", "High"}}}}
		if got := h.view(v.ID).Filter; !reflect.DeepEqual(got, want) {
			t.Fatalf("filter = %+v, want %+v", got, want)
		}

		// The widget follows at once.
		h.press("esc")
		h.wantScreen("Report", "Dishes")
		h.noScreen("Taxes")

		// Title contains "rep", typed: now both must hold.
		h.press("v")
		for range workFilterRow {
			h.press("down")
		}
		h.press("a", "enter", "down", "down", "enter")
		h.typeText("rep")
		h.press("enter")
		h.wantScreen("Match all conditions (AND)", `Title contains "rep"`)
		h.press("esc")
		h.wantScreen("Report")
		h.noScreen("Dishes", "Taxes")

		// OR shows either.
		h.press("v")
		for range workFilterRow {
			h.press("down")
		}
		h.press("space")
		h.wantScreen("Match any condition (OR)")
		if got := h.view(v.ID).Filter.Join; got != todo.Or {
			t.Errorf("join = %q, want or", got)
		}
		// ← and → switch it too.
		h.press("left")
		h.wantScreen("Match all conditions (AND)")
		h.press("right")
		h.wantScreen("Match any condition (OR)")
		h.press("esc")
		h.wantScreen("Report", "Dishes")
		h.noScreen("Taxes")
	})
}

func TestFilterEditDeleteAndBack(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := workApp(t, datefmt.Format{Order: datefmt.ISO, Clock: datefmt.H24}, work...)
		h.press("v")
		for range workFilterRow {
			h.press("down")
		}

		// esc steps back through the choices, then leaves them.
		h.press("enter", "down", "down", "enter")
		h.wantScreen("is before", "is on or after")
		h.press("esc")
		h.wantScreen("Column", "Priority · Select")
		h.press("esc")
		h.wantScreen("Name        Work", "+ New condition…")

		// Due is on or before 2026-12-15: a typed date.
		h.press("enter", "down", "down", "enter", "down", "down", "down", "enter")
		h.typeText("2026-12-15")
		h.press("enter")
		h.wantScreen("Due is on or before 2026-12-15")
		due := h.columnID(v, "Due")
		want := todo.Filter{Conditions: []todo.Condition{{Column: due, Op: todo.OpOnOrBefore, Date: todo.DateOperand{Day: todo.NewDate(2026, 12, 15)}}}}
		if got := h.view(v.ID).Filter; !reflect.DeepEqual(got, want) {
			t.Fatalf("filter = %+v, want %+v", got, want)
		}

		// enter edits: same column, then "is after", starting from the
		// date already set.
		h.press("enter", "enter", "up", "enter")
		h.wantScreen("Value       2026-12-15")
		h.press("enter")
		h.wantScreen("Due is after 2026-12-15")
		if got := h.view(v.ID).Filter.Conditions[0].Op; got != todo.OpAfter {
			t.Errorf("op = %q, want after", got)
		}

		// A bad date keeps the field open with an error.
		h.press("enter", "enter", "enter")
		h.typeText("x")
		h.press("enter")
		h.wantScreen(`"2026-12-15x"`)
		h.press("ctrl+w", "ctrl+w", "ctrl+w")
		h.typeText("0001-01-01")
		h.press("enter")
		h.wantScreen("0001-01-01 can't be used as a date")
		h.press("esc", "esc", "esc", "esc")
		h.wantScreen("Due is after 2026-12-15")

		// d deletes.
		h.press("d")
		h.noScreen("Due is after")
		if got := h.view(v.ID).Filter; !got.IsZero() {
			t.Errorf("filter = %+v, want none", got)
		}
	})
}

// slowViews is a service whose SaveView takes a second to answer.
type slowViews struct{ todo.Service }

func (s slowViews) SaveView(ctx context.Context, v todo.View) (todo.View, error) {
	time.Sleep(time.Second)
	return s.Service.SaveView(ctx, v)
}

// A condition typed as -0 reads 0, while it is being saved too.
func TestFilterNegativeZero(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		s := arrangeHours(t, svc, todo.NumberSettings{}, nil)
		h := start(t, slowViews{svc}, 80, 24)
		h.press("v", "down", "down", "down", "enter")
		h.wantScreen("New condition", "Est · Number")
		h.press("down", "down", "enter")
		h.wantScreen("New condition: Est", "› Operator    =")
		h.press("enter")
		h.typeText("-0")
		h.press("enter")
		h.wantScreen("Est = 0", "+ New condition…")
		time.Sleep(time.Second)
		h.settle()
		h.wantScreen("Est = 0", "+ New condition…")
		if got := h.view(s.view.ID).Filter.Conditions; len(got) != 1 || got[0].Column != s.est.ID {
			t.Errorf("conditions = %+v, want one on Est", got)
		}
	})
}

func TestGoldenFilteredEmpty(t *testing.T) {
	golden(t, "checklist-filtered-empty", func(t *testing.T, svc todo.Service) {
		v := arrangeChecklist(t, svc, "Milk", "Bread")
		v.Filter = todo.Filter{Conditions: []todo.Condition{{Column: todo.TitleColumnID, Op: todo.OpContains, Text: "eggs"}}}
		mustSaveView(t, svc, v)
	}, nil)
}

func TestFilteredEmptyTable(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := workApp(t, datefmt.Format{Order: datefmt.ISO, Clock: datefmt.H24}, work...)
		v.Filter = todo.Filter{Conditions: []todo.Condition{{Column: doneColumn(t, h.svc, v.Collection).ID, Op: todo.OpChecked}}}
		mustSaveView(t, h.svc, v)
		h.settle()
		h.wantScreen("No tasks match this view's filter")
	})
}

// columnID returns the ID of the view's column with the given name.
func (h *harness) columnID(v todo.View, name string) todo.ColumnID {
	h.t.Helper()
	r, err := h.svc.QueryView(h.t.Context(), v.ID, todo.QueryOptions{})
	if err != nil {
		h.t.Fatal(err)
	}
	for _, c := range r.Columns {
		if c.Name == name {
			return c.ID
		}
	}
	h.t.Fatalf("no column %q", name)
	return 0
}

func TestGoldenViewSettingsFilter(t *testing.T) {
	golden(t, "view-settings-filter", func(t *testing.T, svc todo.Service) {
		v := arrangeWork(t, svc, work...)
		r, err := svc.QueryView(t.Context(), v.ID, todo.QueryOptions{})
		if err != nil {
			t.Fatal(err)
		}
		done, due, pri := r.Columns[0].ID, r.Columns[1].ID, r.Columns[3].ID
		v.Filter = todo.Filter{Join: todo.Or, Conditions: []todo.Condition{
			{Column: done, Op: todo.OpUnchecked},
			{Column: due, Op: todo.OpBefore, Date: todo.DateOperand{Day: todo.NewDate(2026, 12, 15)}},
			{Column: pri, Op: todo.OpNoneOf, Labels: []string{"Low", "Med"}},
		}}
		mustSaveView(t, svc, v)
	}, func(h *harness) {
		h.press("v", "down", "down", "down", "down")
	})
}
