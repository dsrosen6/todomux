package tui_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
)

// defaults returns the collection's defaults as the service has them.
func (h *harness) defaults(id todo.CollectionID) map[todo.ColumnID]todo.Default {
	h.t.Helper()
	cs, err := h.svc.ListCollections(h.t.Context())
	if err != nil {
		h.t.Fatalf("ListCollections: %v", err)
	}
	for _, c := range cs {
		if c.ID == id {
			return c.Defaults
		}
	}
	h.t.Fatalf("collection %d not listed", id)
	return nil
}

// taskNamed returns the task of view v with the given title.
func (h *harness) taskNamed(v todo.ViewID, title string) todo.Task {
	h.t.Helper()
	r, err := h.svc.QueryView(h.t.Context(), v, todo.QueryOptions{})
	if err != nil {
		h.t.Fatalf("QueryView: %v", err)
	}
	for _, t := range r.Tasks {
		if t.Title == title {
			return t
		}
	}
	h.t.Fatalf("no task %q in %+v", title, r.Tasks)
	return todo.Task{}
}

func TestCollectionSettingsSetsDefaults(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startStocked(t)
		// The defaults come last: Done, Store, Qty, then the body's.
		h.press("end", "up", "up", "up", "enter") // Done: toggled at once
		h.press("down", "enter")
		h.typeText("Lidl")
		h.press("enter", "down", "enter")
		h.typeText("lots")
		h.press("enter")
		h.wantScreen(`"lots" isn't a number`)
		h.press("ctrl+w")
		h.typeText("3")
		h.press("enter")
		want := map[todo.ColumnID]todo.Default{
			s.done.ID:  {Value: todo.Checkbox(true)},
			s.store.ID: {Value: todo.Text("Lidl")},
			s.qty.ID:   {Value: todo.Number(3)},
		}
		if got := h.defaults(s.groceries.ID); !reflect.DeepEqual(got, want) {
			t.Errorf("defaults = %+v, want %+v", got, want)
		}
		if got := h.modal("Groceries · collection settings"); !strings.Contains(got, "NEW TASKS START WITH ☑ Done [x] Aa Store Lidl › # Qty 3 ") ||
			!strings.Contains(h.footer(), "enter set · d clear · / search · esc close") {
			t.Errorf("page reads %q, want the defaults and their hints", got)
		}
		// d clears one.
		h.press("d")
		delete(want, s.qty.ID)
		if got := h.defaults(s.groceries.ID); !reflect.DeepEqual(got, want) {
			t.Errorf("after d, defaults = %+v, want %+v", got, want)
		}

		// A task added in the checklist starts with them.
		h.press("esc", "a")
		h.typeText("Eggs")
		h.press("enter", "esc")
		eggs := h.taskNamed(s.view.ID, "Eggs")
		if wantValues := map[todo.ColumnID]todo.Value{s.done.ID: todo.Checkbox(true), s.store.ID: todo.Text("Lidl")}; !reflect.DeepEqual(eggs.Values, wantValues) {
			t.Errorf("Eggs values = %v, want %v", eggs.Values, wantValues)
		}
	})
}

func TestCollectionSettingsDateAndSelectDefaults(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		s := arrangeStocked(t, svc)
		due := mustAddColumn(t, svc, s.groceries.ID, "Due", todo.TypeDate)
		aisle := mustAddColumnWith(t, svc, todo.Column{CollectionID: s.groceries.ID, Name: "Aisle", Type: todo.TypeSelect,
			Options: []todo.Option{{Label: "Dairy"}, {Label: "Bakery"}}})
		h := start(t, svc, 120, 40)
		h.press("C", "end", "up", "up", "enter")
		h.wantScreen("Words like today or fri follow each new task's day")
		h.typeText("fri 2pm")
		h.press("enter")
		h.wantScreen("a default like today can't have a time: type the day alone, or a fixed date like 2026-12-15 14:30")
		h.press("ctrl+w", "ctrl+w")
		h.typeText("Tomorrow")
		h.press("enter")

		// Aisle: choose Bakery.
		h.press("down", "enter")
		h.wantModal("Groceries · collection settings", "Dairy", "Bakery")
		h.press("down", "enter")

		want := map[todo.ColumnID]todo.Default{
			due.ID:   {Day: "tomorrow"},
			aisle.ID: {Value: todo.Select(aisle.Options[1].ID)},
		}
		if got := h.defaults(s.groceries.ID); !reflect.DeepEqual(got, want) {
			t.Errorf("defaults = %+v, want %+v", got, want)
		}
		if got := h.modal("Groceries · collection settings"); !strings.Contains(got, "◷ Due tomorrow › ▾ Aisle Bakery") {
			t.Errorf("page reads %q, want Due tomorrow and Aisle Bakery", got)
		}
		// Choosing the chosen option again clears it.
		h.press("enter", "enter")
		if got := h.defaults(s.groceries.ID); !reflect.DeepEqual(got, map[todo.ColumnID]todo.Default{due.ID: {Day: "tomorrow"}}) {
			t.Errorf("defaults = %+v, want Aisle cleared", got)
		}
	})
}

func TestCollectionSettingsBodyDefault(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startStocked(t)
		// The body's default comes last, and edits in a text area:
		// enter breaks the line, esc saves.
		h.press("end")
		if got := h.modal("Groceries · collection settings"); !strings.Contains(got, "› Aa Notes empty") ||
			!strings.Contains(h.footer(), "enter edit · d clear · / search · esc close") {
			t.Errorf("on the body's default, page reads %q", got)
		}
		h.press("enter")
		h.wantScreen("editing below")
		h.typeText("Where:")
		h.press("enter")
		h.typeText("Why:")
		h.press("enter", "esc")
		if got := mustListCollections(t, h.svc)[0].BodyDefault; got != "Where:\nWhy:" {
			t.Errorf("BodyDefault = %q, want two lines", got)
		}
		if got := h.modal("Groceries · collection settings"); !strings.Contains(got, "› Aa Notes Where: …") {
			t.Errorf("page reads %q, want the default's first line", got)
		}

		// A task added in the checklist starts with it.
		h.press("esc", "a")
		h.typeText("Eggs")
		h.press("enter", "esc")
		if got := h.taskNamed(s.view.ID, "Eggs").Body; got != "Where:\nWhy:" {
			t.Errorf("Eggs body = %q, want the default", got)
		}

		// d clears it.
		h.press("C", "end", "d")
		if got := mustListCollections(t, h.svc)[0].BodyDefault; got != "" {
			t.Errorf("after d, BodyDefault = %q, want none", got)
		}
	})
}

func TestTableDraftStartsWithDefaults(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		s := arrangeStocked(t, svc)
		if _, err := svc.SetDefault(t.Context(), s.store.ID, todo.Default{Value: todo.Text("Lidl")}); err != nil {
			t.Fatal(err)
		}
		shopping := mustSaveView(t, svc, todo.View{Name: "Shop", Type: todo.ViewTable, Collection: s.groceries.ID})
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Shop", Root: todo.WidgetNode{ViewID: shopping.ID}})
		h := start(t, svc, 120, 40)
		h.press("]", "]")
		h.wantScreen("╭─ Shop ─")

		// The draft shows the default, and keeps it.
		h.press("a")
		h.wantScreen("Lidl")
		h.typeText("Eggs")
		h.press("enter")
		// The next draft: clearing the default leaves the cell empty.
		h.typeText("Bread")
		h.press("tab", "ctrl+w", "enter")
		h.press("esc")
		if got := h.taskNamed(shopping.ID, "Eggs").Values; !reflect.DeepEqual(got, map[todo.ColumnID]todo.Value{s.store.ID: todo.Text("Lidl")}) {
			t.Errorf("Eggs values = %v, want Store Lidl", got)
		}
		if got := h.taskNamed(shopping.ID, "Bread").Values; got != nil {
			t.Errorf("Bread values = %v, want none (the default was cleared)", got)
		}
	})
}

// A column without options says which key adds some, as the keymap has it.
func TestDefaultWithoutOptions(t *testing.T) {
	for _, tt := range []struct {
		keys keymap.Keymap
		want string
	}{{keymap.Standard(), "with o on its column"}, {keymap.Vim(), "with go on its column"}} {
		test(t, func(t *testing.T) {
			svc := localtest.New(t)
			c := mustCreateCollection(t, svc, "Work")
			mustAddColumn(t, svc, c.ID, "Size", todo.TypeSelect)
			v := mustSaveView(t, svc, todo.View{Name: "Work", Type: todo.ViewTable, Collection: c.ID})
			mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: v.ID}})
			h := start(t, svc, 120, 40, tui.WithKeymap(tt.keys))
			h.press("C", "end", "up", "enter") // above Notes, the last
			h.wantFooter("Size has no options yet: add some " + tt.want)
		})
	}
}
