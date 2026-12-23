package tui_test

import (
	"reflect"
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
)

// uncheck saves v with no check column.
func (h *harness) uncheck(v todo.View) todo.View {
	h.t.Helper()
	v.Check = todo.Check{}
	v = mustSaveView(h.t, h.svc, v)
	h.settle()
	return v
}

func TestChecklistWithoutCheck(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := checklistApp(t, "Milk", "x Eggs")
		h.wantScreen(" [ ] Milk\n [x] Eggs")
		v = h.uncheck(v)

		// No boxes, and no toggle hint.
		h.wantScreen(" Milk\n Eggs")
		h.noScreen("[ ]", "[x]", "toggle")

		// space says how to choose a check column, and changes nothing.
		h.press("space")
		h.wantScreen(`nothing marks tasks done: choose "Done when" in View settings (v)`)
		done := doneColumn(t, h.svc, v.Collection)
		r := h.query(v)
		if got := r.Tasks[0].Values; got != nil {
			t.Errorf("Milk's values = %v, want none", got)
		}
		if got := r.Tasks[1].Values; !reflect.DeepEqual(got, checked(done)) {
			t.Errorf("Eggs's values = %v, want Done checked", got)
		}
	})
}

func TestTableWithoutCheck(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := tableApp(t, groceries[:2]...)
		h.uncheck(v)

		// space on Title does nothing …
		h.press("space")
		h.wantRows(v, "Milk|[ ]|Aldi|2|[ ]", "Eggs|[x]||12|[x]")
		// … but still toggles a Checkbox cell.
		h.press("right", "space")
		h.wantRows(v, "Milk|[x]|Aldi|2|[ ]", "Eggs|[x]||12|[x]")
	})
}

func TestViewSettingsCheckWith(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := checklistApp(t, "Milk")
		bought := mustAddColumn(t, h.svc, v.Collection, "Bought", todo.TypeCheckbox)
		mustAddColumn(t, h.svc, v.Collection, "Store", todo.TypeText)
		h.settle()

		// Show as, Name, Collection, Filter, Sort, then Done when.
		h.press("v")
		h.wantScreen("Done when   Done")
		h.press("down", "down", "down", "down", "down", "enter")
		// Only Checkbox columns are offered.
		h.wantScreen("None", "Done", "Bought")
		h.noScreen("Store")
		h.press("down", "enter")
		h.wantScreen("Done when   Bought")
		if got := h.view(v.ID).Check; got != (todo.Check{Column: bought.ID}) {
			t.Errorf("check = %+v, want Bought", got)
		}

		// space now toggles Bought.
		h.press("esc")
		h.wantFooter("space toggle Bought · a add task · / search · d delete task · ? help")
		h.press("space")
		if got := h.query(v).Tasks[0].Values; !reflect.DeepEqual(got, checked(bought)) {
			t.Errorf("Milk's values = %v, want Bought checked", got)
		}
		h.wantScreen(" [x] Milk")

		// None takes the boxes away.
		h.press("v", "down", "down", "down", "down", "down", "enter", "up", "up", "enter")
		h.wantScreen("Done when   None")
		if got := h.view(v.ID).Check; !got.IsZero() {
			t.Errorf("check = %+v, want none", got)
		}
		h.press("esc")
		h.noScreen("[x]")
	})
}

func TestViewSettingsCheckWithOnlyChecklistsAndTables(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := checklistApp(t, "Milk")
		v.Type = todo.ViewNumber
		mustSaveView(t, h.svc, v)
		h.settle()
		h.press("v")
		h.wantScreen("View settings")
		h.noScreen("Done when")
	})
}

func TestDeletingCheckColumnClearsCheck(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := checklistApp(t, "Milk")
		if err := h.svc.DeleteColumn(t.Context(), doneColumn(t, h.svc, v.Collection).ID); err != nil {
			t.Fatal(err)
		}
		h.settle()
		h.noScreen("[ ]")
		if got := h.view(v.ID).Check; !got.IsZero() {
			t.Errorf("check = %+v, want none", got)
		}
	})
}

// TestCollectionSettingsDoneWhen sets what marks a collection's tasks done:
// the same choices as in View settings, for new views only.
func TestCollectionSettingsDoneWhen(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := statusApp(t, todo.ViewTable)
		status := h.statusColumn(v)
		done := doneColumn(t, h.svc, v.Collection)
		check := func() todo.Check { return mustListCollections(t, h.svc)[0].Check }
		h.press("C", "down", "down")
		h.wantScreen("› Done when   Done", "enter choose · / search · esc close")

		h.press("enter")
		h.wantModal("Work · collection settings", "Done when", "None", "› Done", "Status is in Not started", "Status is in Complete", "Status is To do", "Status is Cancelled")
		h.wantFooter("enter choose · / search · esc back · ? help")
		h.press("down", "down", "down", "enter")
		h.wantScreen("› Done when   Status is in Complete")
		complete := todo.Check{Column: status.ID, Category: status.Categories[2].ID}
		if got := check(); got != complete {
			t.Errorf("check = %+v, want Complete", got)
		}
		if got := h.view(v.ID).Check; got != (todo.Check{Column: done.ID}) {
			t.Errorf("the view's check = %+v, want it left alone", got)
		}

		// esc closes only the list, without saving.
		h.press("enter", "down", "esc")
		h.wantScreen("› Done when   Status is in Complete")
		// A view made here starts with it.
		h.press("down", "down", "enter", "enter")
		views := mustListViews(t, h.svc)
		if got := views[len(views)-1]; len(views) != 2 || got.Check != complete {
			t.Errorf("new view = %+v, want it to check with Complete", got)
		}

		// It follows changes made elsewhere.
		if err := h.svc.DeleteColumn(t.Context(), status.ID); err != nil {
			t.Fatal(err)
		}
		h.settle()
		h.press("home", "down", "down")
		h.wantScreen("› Done when   None")
		// None chosen over none: the column doesn't bring its own back.
		h.press("enter", "enter")
		if _, err := h.svc.Restore(t.Context(), todo.InTrash(status.ID)); err != nil {
			t.Fatal(err)
		}
		h.settle()
		h.wantScreen("› Done when   None")
		if got := check(); !got.IsZero() {
			t.Errorf("check = %+v, want none", got)
		}
	})
}

func TestGoldenCollectionDoneWhen(t *testing.T) {
	golden(t, "collection-done-when", func(t *testing.T, svc todo.Service) { arrangeStatus(t, svc, todo.ViewTable) }, func(h *harness) {
		h.press("C", "down", "down", "enter", "down")
	})
}
