package tui_test

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
)

// trashed returns the names of what is in svc's Trash.
func trashed(t *testing.T, svc todo.Service) []string {
	t.Helper()
	entries, err := svc.ListTrash(t.Context())
	if err != nil {
		t.Fatalf("ListTrash: %v", err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name)
	}
	return names
}

func TestUndoGoesBackThroughDeletes(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := checklistApp(t, "Milk", "Eggs", "Bread")
		h.press("d", "d")
		h.wantTasks(v, "Bread")
		h.wantFooter(`Deleted "Eggs" · u to undo`)

		// It works once the message has gone, the last delete first.
		h.press("down")
		h.noScreen("to undo")
		h.press("u")
		h.wantFooter(`Restored "Eggs"`)
		h.wantTasks(v, "Eggs", "Bread")
		h.press("u")
		h.wantTasks(v, "Milk", "Eggs", "Bread")
		h.wantScreen(" [ ] Milk\n [ ] Eggs\n", "[ ] Bread")
		h.press("u")
		h.wantFooter("Nothing to undo")

		// In the palette too, and typing a u is only text.
		h.press("d", ":")
		h.typeText("undo del")
		h.press("enter")
		h.wantTasks(v, "Milk", "Eggs", "Bread")
	})
}

// Undo is about what this window deleted: what another did is only in the
// Trash.
func TestUndoIsPerWindow(t *testing.T) {
	test(t, func(t *testing.T) {
		one, two, v := startTwo(t)
		one.press("d")
		settleAll(one, two)
		two.noScreen("Task A")
		two.press("u")
		two.wantFooter("Nothing to undo")
		one.wantTasks(v.a)
		one.press("u")
		settleAll(one, two)
		two.wantScreen("Task A")
	})
}

// What has left the Trash since it was deleted can't be undone any more:
// the footer says so, and the next undo is of the one before.
func TestUndoOfWhatHasLeftTheTrash(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := checklistApp(t, "Milk", "Eggs", "Bread")
		h.press("d", "d", "d")
		entries, err := h.svc.ListTrash(t.Context())
		if err != nil || len(entries) != 3 {
			t.Fatalf("ListTrash = %+v, %v", entries, err)
		}
		for _, e := range entries {
			switch e.Name {
			case "Bread":
				err = h.svc.DeleteForGood(t.Context(), e.TrashRef)
			case "Eggs":
				_, err = h.svc.Restore(t.Context(), e.TrashRef)
			}
			if err != nil {
				t.Fatal(err)
			}
		}
		h.press("u")
		h.wantFooter(`"Bread" isn't in the Trash anymore`)
		h.press("u")
		h.wantFooter(`"Eggs" isn't in the Trash anymore`)
		h.press("u")
		h.wantFooter(`Restored "Milk"`)
		h.wantTasks(v, "Milk", "Eggs")
	})
}

// slowDeletes takes a second to delete a task, as a far server may.
type slowDeletes struct{ todo.Service }

func (s slowDeletes) DeleteTask(ctx context.Context, id todo.TaskID) error {
	time.Sleep(time.Second)
	return s.Service.DeleteTask(ctx, id)
}

// Undo pressed before the delete has finished is of that delete, not of the
// one before it.
func TestUndoWaitsForTheDelete(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := slowDeletes{localtest.New(t)}
		v := arrangeChecklist(t, svc, "Milk", "Eggs", "Bread")
		h := start(t, svc, 80, 24)
		h.press("d")
		h.noScreen("Milk") // at once
		time.Sleep(time.Second)
		h.settle()
		h.press("d", "u")
		h.wantTasks(v, "Eggs", "Bread")
		time.Sleep(time.Second)
		h.settle()
		h.wantTasks(v, "Eggs", "Bread")
		h.wantFooter(`Restored "Eggs"`)
		h.press("u")
		h.wantTasks(v, "Milk", "Eggs", "Bread")
	})
}

// A widget whose view went to the Trash stays empty through changes to the
// canvas in any window that had it open, and shows the view again when it
// is restored, unless it was filled meanwhile.
func TestRestoredViewFillsItsWidgets(t *testing.T) {
	test(t, func(t *testing.T) {
		one, two, v := startTwo(t)
		one.press("v", "end", "enter") // View settings' Delete view
		one.wantFooter(`Deleted "A" · u to undo`)
		settleAll(one, two)
		two.noScreen("Task A")
		two.wantScreen("Empty widget")

		// Unrelated changes save the canvas, with the widget empty.
		two.press("ctrl+w", "shift+right", "ctrl+w", "r")
		two.typeText(" two")
		two.press("enter", "tab", "ctrl+w", "-")
		settleAll(one, two)
		one.press("ctrl+w", "shift+left")
		settleAll(one, two)
		one.noScreen("Task A")

		one.press("u")
		settleAll(one, two)
		for _, h := range []*harness{one, two} {
			h.wantScreen("Task A", "Task B", "Task C")
		}
		wantSameLayout(t, one, two)

		// Filled with another view, it stays that.
		one.press("v", "end", "enter")
		settleAll(one, two)
		two.press("shift+left", ":")
		two.typeText("show view: C")
		two.press("enter")
		settleAll(one, two)
		one.press("u")
		settleAll(one, two)
		one.wantFooter(`Restored "A"`)
		one.noScreen("Task A")
		if n := strings.Count(one.screen(), "Task C"); n != 2 {
			t.Errorf("%d widgets show C, want 2:\n%s", n, one.screen())
		}
		if got, err := one.svc.GetView(t.Context(), v.a.ID); err != nil || got.Name != "A" {
			t.Errorf("GetView(A) = %+v, %v", got, err)
		}
	})
}

// Undoing a canvas delete goes back to that canvas.
func TestUndoCanvasDelete(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		twoCanvases(t, svc)
		h := start(t, svc, 80, 24)
		h.press("ctrl+w", "s", "d", "esc")
		h.wantTabs("◆ Work")
		h.press("u")
		h.wantTabs("◆ Main  Work")
		h.wantFooter(`Restored "Main"`)
		h.wantScreen("Task A", "Task B", "Task C")

		// One that wasn't open comes back to the list alone.
		h.press("ctrl+w", "s", "end", "up", "d", "u", "esc")
		h.wantTabs("◆ Main  Work")
	})
}

// Deleting the last canvas leaves a fresh Main, which undoing it takes away
// again, unless it has been used.
func TestUndoLastCanvasDelete(t *testing.T) {
	for _, used := range []bool{false, true} {
		test(t, func(t *testing.T) {
			svc := localtest.New(t)
			v := arrangeThreeViews(t, svc)
			mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: v.threeWidgets()})
			h := start(t, svc, 80, 24)
			h.press("ctrl+w", "s", "d", "esc")
			h.wantTabs("◆ Main")
			h.wantScreen("Choose a collection")
			tabs, left := "◆ Main", []string(nil)
			if used {
				h.press("ctrl+w", "|")
				tabs = "◆ Main 2  Main"
			}
			h.press("u")
			h.wantScreen("Task A", "Task B", "Task C")
			h.wantTabs(tabs)
			if got := trashed(t, svc); !reflect.DeepEqual(got, left) {
				t.Errorf("used %v: the Trash has %q, want nothing", used, got)
			}
		})
	}
}

// An undo the connection was lost under can be tried again.
func TestUndoLost(t *testing.T) {
	test(t, func(t *testing.T) {
		o, v := onlineChecklist(t, "Milk", "Eggs")
		o.press("d")
		o.r.cutNext(cutBefore)
		o.press("u")
		o.wantFooterHas(notSaved)
		o.restore()
		o.press("u")
		o.wantFooterHas(`Restored "Milk"`)
		o.wantTasks(v, "Milk", "Eggs")

		// So does a delete: the task is back, and there is nothing to undo.
		o.r.cutNext(cutBefore)
		o.press("d")
		o.wantFooterHas(notSaved)
		o.wantScreen("Milk")
		o.restore()
		o.press("u")
		o.wantFooterHas("Nothing to undo")
	})
}

// arrangeTrash deletes one thing of each kind, a minute apart.
func arrangeTrash(t *testing.T, svc todo.Service) stocked {
	t.Helper()
	s := arrangeStocked(t, svc)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Minute)
	}
	hobbies := mustCreateCollection(t, svc, "Hobbies")
	mustSaveView(t, svc, todo.View{Name: "Hobbies", Type: todo.ViewChecklist, Collection: hobbies.ID})
	for _, title := range []string{"Knit", "Paint"} {
		_, err := svc.CreateTask(t.Context(), todo.Task{CollectionID: hobbies.ID, Title: title}, todo.QueryOptions{})
		must(err)
	}
	extra := mustSaveView(t, svc, todo.View{Name: "Cheap", Type: todo.ViewTable, Collection: s.groceries.ID})
	old := mustSaveCanvas(t, svc, todo.Canvas{Name: "Old", Root: todo.WidgetNode{ViewID: extra.ID}})
	tea, err := svc.CreateTask(t.Context(), todo.Task{CollectionID: s.groceries.ID, Title: "Tea"}, todo.QueryOptions{})
	must(err)
	must(svc.DeleteTask(t.Context(), tea.ID))
	time.Sleep(3 * 24 * time.Hour)
	must(svc.DeleteCollection(t.Context(), hobbies.ID))
	must(svc.DeleteView(t.Context(), extra.ID))
	must(svc.DeleteCanvas(t.Context(), old.ID))
	must(svc.DeleteColumn(t.Context(), s.store.ID))
	return s
}

func TestGoldenTrash(t *testing.T) {
	golden(t, "trash", func(t *testing.T, svc todo.Service) { arrangeTrash(t, svc) }, func(h *harness) {
		h.press("M", "end", "enter", "down")
	})
}

func TestTrash(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		s := arrangeTrash(t, svc)
		h := start(t, svc, 80, 24)
		h.press(":")
		h.typeText("trash")
		h.press("enter")
		h.wantScreen("─ Trash ─", "› Store", "column · Groceries", "30 days left", "Tea", "task · Groceries", "27 days left",
			"enter restore · d delete for good · E empty · / search · ? help")

		// Searching goes by name, kind and collection.
		h.press("/")
		h.typeText("u task")
		h.wantScreen("Nothing in the Trash matches")
		h.press("ctrl+w", "ctrl+w")
		h.typeText("groc task")
		h.wantScreen("› Tea")
		h.noScreen("Hobbies", "Old")
		h.press("enter", "enter")
		h.wantFooter(`Restored "Tea"`)
		h.wantTasks(s.view, "Milk", "Tea")
		h.press("esc", "home")
		h.wantScreen("› Store", "Hobbies")

		// Deleting for good asks, with what goes with it.
		h.press("d")
		h.wantConfirm(`Delete column "Store" for good, with its value in 1 task? This can't be undone.`)
		h.press("n", "down", "down", "down", "d")
		h.wantConfirm(`Delete collection "Hobbies" for good, with its 2 tasks and 1 view? This can't be undone.`)
		h.press("y")
		h.wantFooter(`Deleted "Hobbies" for good`)
		if got := trashed(t, svc); !reflect.DeepEqual(got, []string{"Store", "Old", "Cheap"}) {
			t.Errorf("the Trash has %q", got)
		}

		h.press("E")
		h.wantConfirm("Empty the Trash? This deletes 1 view, 1 canvas and 1 column for good, and can't be undone.")
		h.press("y")
		h.wantFooter("Emptied the Trash")
		h.wantScreen("The Trash is empty")
		h.press("d", "enter", "E") // act on nothing
		h.noScreen("Confirm")
		h.press("esc")
		h.noScreen("─ Trash ─")
	})
}

// What is restored or deleted for good in the Trash isn't left for Undo,
// and the Trash follows what happens elsewhere.
func TestTrashAndUndo(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeChecklist(t, svc, "Milk", "Eggs", "Bread")
		h := start(t, svc, 80, 24)
		h.press("d", "d", "M", "end", "enter")
		h.wantScreen("Milk", "Eggs")
		h.press("/")
		h.typeText("milk")
		h.press("enter", "r") // r only ever renames
		h.wantTasks(v, "Bread")
		h.press("enter", "esc")
		h.wantTasks(v, "Milk", "Bread")

		// Undo works here too, and skips Milk.
		h.press("u")
		h.wantFooter(`Restored "Eggs"`)
		h.wantScreen("The Trash is empty")
		h.press("u")
		h.wantFooter("Nothing to undo")

		id := h.query(v).Tasks[0].ID
		if err := svc.DeleteTask(t.Context(), id); err != nil {
			t.Fatal(err)
		}
		h.settle()
		h.wantScreen("› Milk")
		if err := svc.DeleteForGood(t.Context(), todo.InTrash(id)); err != nil {
			t.Fatal(err)
		}
		h.settle()
		h.wantScreen("The Trash is empty")

		// The manager it was opened from counts what is in it now.
		h.press("esc")
		h.wantScreen("› Trash")
		h.wantList("Groceries 2 tasks · 1 view + New collection… › Trash empty")
	})
}
