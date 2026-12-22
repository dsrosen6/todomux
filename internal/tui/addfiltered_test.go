package tui_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
)

// Tasks added in a view whose filter would leave a bare one out.

// leftOut is what the footer says when it still does.
const leftOut = "not shown: this view's filter leaves it out"

// filtered arranges a collection with a Status column, Stage, and a view of
// it of type typ, whose filter is Stage is Doing and Done is unchecked. Its
// tasks would start as To do and done by its defaults, and with a Store.
func filtered(t *testing.T, svc todo.Service, typ todo.ViewType) (v todo.View, stage, store todo.Column) {
	t.Helper()
	c := mustCreateCollection(t, svc, "Work")
	done := doneColumn(t, svc, c.ID)
	stage = mustAddColumnWith(t, svc, todo.Column{CollectionID: c.ID, Name: "Stage", Type: todo.TypeStatus, Categories: todo.DefaultCategories()})
	store = mustAddColumn(t, svc, c.ID, "Store", todo.TypeText)
	for id, d := range map[todo.ColumnID]todo.Default{
		done.ID:  {Value: todo.Checkbox(true)},
		stage.ID: {Value: todo.Status(stage.Categories[0].Statuses[0].ID)},
		store.ID: {Value: todo.Text("Lidl")},
	} {
		if _, err := svc.SetDefault(t.Context(), id, d); err != nil {
			t.Fatal(err)
		}
	}
	v = mustSaveView(t, svc, todo.View{Name: "Doing now", Type: typ, Collection: c.ID, Filter: todo.Filter{Conditions: []todo.Condition{
		{Column: stage.ID, Op: todo.OpAnyOf, Labels: []string{"Doing"}},
		{Column: done.ID, Op: todo.OpUnchecked},
	}}})
	mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: v.ID}})
	return v, stage, store
}

func TestAddedTaskStartsWithFilterValues(t *testing.T) {
	for _, typ := range []todo.ViewType{todo.ViewChecklist, todo.ViewTable} {
		for _, keys := range []keymap.Keymap{keymap.Standard(), keymap.Vim()} {
			t.Run(string(typ)+" "+keys.Name(), func(t *testing.T) {
				test(t, func(t *testing.T) {
					svc := localtest.New(t)
					v, stage, store := filtered(t, svc, typ)
					h := start(t, svc, 120, 24, tui.WithKeymap(keys))
					add := "a"
					if keys.LikeVim() {
						add = "o"
					}
					h.press(add)
					if typ == todo.ViewTable {
						h.wantScreen("Doing", "Lidl") // the draft shows them
					}
					h.typeText("Report")
					h.press("enter")
					h.noScreen("not shown")
					h.press("esc")
					h.wantScreen("Report")
					want := map[todo.ColumnID]todo.Value{
						stage.ID: todo.Status(stage.Categories[1].Statuses[0].ID), store.ID: todo.Text("Lidl"),
					}
					if got := h.taskNamed(v.ID, "Report").Values; !reflect.DeepEqual(got, want) {
						t.Errorf("Report has %v, want %v", got, want)
					}
				})
			})
		}
	}
}

// A filled cell cleared in a Table's draft stays empty, whether or not the
// column has a default, and the footer says that the task isn't shown.
func TestTableDraftFilterValueCleared(t *testing.T) {
	for _, withDefault := range []bool{false, true} {
		test(t, func(t *testing.T) {
			svc := localtest.New(t)
			s := arrangeStocked(t, svc)
			if withDefault {
				if _, err := svc.SetDefault(t.Context(), s.store.ID, todo.Default{Value: todo.Text("Lidl")}); err != nil {
					t.Fatal(err)
				}
			}
			v := mustSaveView(t, svc, todo.View{Name: "Aldi", Type: todo.ViewTable, Collection: s.groceries.ID,
				Filter: todo.Filter{Conditions: []todo.Condition{{Column: s.store.ID, Op: todo.OpIs, Text: "Aldi"}}}})
			mustSaveCanvas(t, svc, todo.Canvas{Name: "Aldi", Root: todo.WidgetNode{ViewID: v.ID}})
			h := start(t, svc, 120, 24)
			h.press("]", "]")
			h.wantScreen("╭─ Aldi ─")

			h.press("a")
			h.typeText("Eggs")
			h.press("tab", "ctrl+w", "enter")
			h.wantFooter(`Added "Eggs" · ` + leftOut)
			h.press("esc")
			h.noScreen("Eggs")
			if got := h.taskNamed(s.view.ID, "Eggs").Values; got != nil {
				t.Errorf("Eggs has %v, want nothing", got)
			}
		})
	}
}

func TestAddedTaskLeftOutSaysSo(t *testing.T) {
	const long = "Ask everyone who came last year about the tent"
	for _, typ := range []todo.ViewType{todo.ViewChecklist, todo.ViewTable} {
		t.Run(string(typ), func(t *testing.T) {
			test(t, func(t *testing.T) {
				svc := localtest.New(t)
				v := arrangeChecklist(t, svc, "Buy milk")
				v.Type = typ
				v.Filter = todo.Filter{Conditions: []todo.Condition{{Column: todo.TitleColumnID, Op: todo.OpContains, Text: "buy"}}}
				mustSaveView(t, svc, v)
				h := start(t, svc, 80, 24)

				h.press("a")
				h.typeText("Buy eggs")
				h.press("enter")
				h.noScreen("not shown")
				h.typeText("Call Sam")
				h.press("enter")
				h.wantFooter(`Added "Call Sam" · ` + leftOut)
				// A long title is cut short, so that all of it fits.
				h.typeText(long)
				h.press("enter")
				h.wantFooter(`Added "Ask everyone who ca…" · ` + leftOut)
				h.press("esc")
				h.noScreen("Call Sam", "not shown")
				h.wantTasks(v, "Buy milk", "Buy eggs")
			})
		})
	}
}

// slowCreate is a service whose CreateTask takes a second to answer.
type slowCreate struct{ todo.Service }

func (s slowCreate) CreateTask(ctx context.Context, t todo.Task, opts todo.QueryOptions) (todo.Task, error) {
	time.Sleep(time.Second)
	return s.Service.CreateTask(ctx, t, opts)
}

// A search started while the task was being saved hides it; the filter
// doesn't, so nothing is said.
func TestAddedTaskHiddenBySearchSaysNothing(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeChecklist(t, svc, "Buy milk")
		v.Filter = todo.Filter{Conditions: []todo.Condition{{Column: todo.TitleColumnID, Op: todo.OpContains, Text: "buy"}}}
		mustSaveView(t, svc, v)
		h := start(t, slowCreate{svc}, 80, 24)
		h.press("a")
		h.typeText("Buy eggs")
		h.press("enter", "esc")
		h.search("milk")
		h.wait(2 * time.Second)
		h.wantTasks(v, "Buy milk", "Buy eggs")
		h.wantScreen("1 of 2 tasks")
		h.noScreen("Buy eggs", "not shown")
	})
}

// In the demo, a task added in Due this week is due today and stays there.
func TestDemoAddDueThisWeek(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := seeded(t)
		h := start(t, svc, 160, 50)
		var week todo.View
		for _, v := range mustListViews(t, svc) {
			if v.Name == "Due this week" {
				week = v
			}
		}
		b := h.box("Due this week")
		h.click(b.x+3, b.y+2)
		h.press("a")
		h.typeText("Water the plants")
		h.press("enter")
		h.noScreen("not shown")
		h.press("esc")
		h.wantScreen("Water the plants")
		due := h.columnID(week, "Due")
		if got, want := h.taskNamed(week.ID, "Water the plants").Values[due], todo.Value(todo.DateOf(time.Now(), false)); got != want {
			t.Errorf("it is due %v, want today, %v", got, want)
		}
	})
}
