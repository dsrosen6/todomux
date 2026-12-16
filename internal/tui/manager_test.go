package tui_test

import (
	"reflect"
	"testing"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
)

// arrangeManaged is arrangeShared plus a view of both collections that no
// widget shows. The manager lists, in order: the views Groceries, Work and
// Everything; the collections Groceries and Work; "+ New collection…".
func arrangeManaged(t *testing.T, svc todo.Service) shared {
	t.Helper()
	s := arrangeShared(t, svc)
	mustSaveView(t, svc, todo.View{Name: "Everything", Type: todo.ViewTable, Sources: []todo.CollectionID{s.groceries.ID, s.work.ID}})
	return s
}

func startManaged(t *testing.T) (*harness, shared) {
	t.Helper()
	svc := localtest.New(t)
	s := arrangeManaged(t, svc)
	h := start(t, svc, 120, 40)
	h.press("ctrl+w", "m")
	return h, s
}

func TestGoldenManager(t *testing.T) {
	golden(t, "manager", func(t *testing.T, svc todo.Service) { arrangeManaged(t, svc) }, func(h *harness) {
		h.press("ctrl+w", "m", "down")
	})
}

func TestManagerLists(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := startManaged(t)
		h.wantScreen("Views and collections",
			"Groceries   Checklist · Groceries · 2 widgets",
			"Work        Checklist · Work · unused",
			"Everything  Table · Groceries, Work · unused",
			"Groceries   1 task",
			"Work        0 tasks",
			"+ New collection…",
			"enter select · r rename · d delete · esc cancel")
		h.press("esc")
		h.noScreen("Views and collections")
	})
}

func TestManagerAssign(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startManaged(t)
		h.press("down", "enter")
		h.noScreen("Views and collections")
		want := todo.Split{Dir: todo.LeftRight, Ratio: 0.5, A: todo.WidgetNode{ViewID: s.workView.ID}, B: todo.WidgetNode{ViewID: s.view.ID}}
		if got := h.root(); !reflect.DeepEqual(got, want) {
			t.Errorf("after assigning Work, canvas = %+v, want %+v", got, want)
		}
		h.wantScreen("Nothing here yet")

		// On a collection, enter opens its settings page.
		h.press("ctrl+w", "m", "end", "up", "enter")
		h.noScreen("Views and collections")
		h.wantScreen("Work · collection settings")
	})
}

func TestManagerAssignWithoutWidget(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeManaged(t, svc)
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Bare"})
		h := start(t, svc, 120, 40, tui.WithCanvas("Bare"))
		h.press("ctrl+w", "m")
		// No widget to fill: no select hint, and enter does nothing.
		h.wantScreen("Views and collections", "r rename · d delete · esc cancel")
		h.noScreen("enter select")
		h.press("enter")
		h.wantScreen("Views and collections")
	})
}

func TestManagerRename(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startManaged(t)
		// The Work view.
		h.press("down", "r", "ctrl+w")
		h.typeText("Office")
		h.press("enter")
		if got := h.view(s.workView.ID).Name; got != "Office" {
			t.Errorf("view name = %q, want Office", got)
		}
		h.wantScreen("Office      Checklist · Work · unused")

		// The Work collection: a taken name keeps the field open.
		h.press("end", "up", "r", "ctrl+w")
		h.typeText("groceries")
		h.press("enter")
		h.wantScreen(`collection "Groceries" already exists`)
		h.press("ctrl+w")
		h.typeText("Job")
		h.press("enter")
		if got := mustList(t, h.svc); got[1].Name != "Job" {
			t.Errorf("collections = %+v, want Work renamed Job", got)
		}
		// The view keeps its name; its sources show the new one.
		h.wantScreen("Job         0 tasks", "Office      Checklist · Job · unused", "Everything  Table · Groceries, Job · unused")

		// esc closes a field without saving.
		h.press("r")
		h.typeText("X")
		h.press("esc")
		h.wantScreen("Job         0 tasks")
	})
}

func TestManagerCreateCollection(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := startManaged(t)
		h.press("end", "enter")
		h.typeText("Home")
		h.press("enter")
		got := mustList(t, h.svc)
		if len(got) != 3 || got[2].Name != "Home" {
			t.Fatalf("collections = %+v, want Home added", got)
		}
		h.wantScreen("Home        0 tasks", "+ New collection…")
	})
}

func TestManagerDeleteView(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startManaged(t)
		h.press("d")
		h.wantConfirm(`Delete view "Groceries"? 2 widgets on 1 canvas will be emptied.`)
		h.press("y")
		if views := mustListViews(t, h.svc); len(views) != 2 {
			t.Errorf("views = %+v, want Groceries gone", views)
		}
		want := todo.Split{Dir: todo.LeftRight, Ratio: 0.5, A: todo.WidgetNode{}, B: todo.WidgetNode{}}
		if got := h.root(); !reflect.DeepEqual(got, want) {
			t.Errorf("canvas = %+v, want both widgets emptied", got)
		}
		// The cursor stays in place, on the next view.
		h.press("d")
		h.wantConfirm(`Delete view "Work"?`)
		h.press("n")
		_ = s
	})
}

func TestManagerDeleteEmptyCollection(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startManaged(t)
		h.press("end", "up", "d")
		h.wantConfirm(`Delete collection "Work"? views deleted: Work · removed from: Everything.`)
		h.press("y")
		if got := mustList(t, h.svc); len(got) != 1 {
			t.Errorf("collections = %+v, want Work gone", got)
		}
		if _, err := h.svc.GetView(t.Context(), s.workView.ID); err == nil {
			t.Error("the Work view still exists")
		}
		h.noScreen("Work")
		h.wantScreen("Everything  Table · Groceries · unused")
	})
}

func TestManagerDeleteCollectionTypedConfirm(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startManaged(t)
		h.press("end", "up", "up", "d")
		h.wantScreen(`Delete collection "Groceries"? 1 task deleted · views`,
			"deleted: Groceries · removed from: Everything · 2 widgets", "emptied.",
			`Type "Groceries" to delete it:`, "enter save · esc cancel")

		// The wrong name does nothing.
		h.typeText("Groc")
		h.press("enter")
		h.wantScreen(`type "Groceries" to delete the collection`)
		if got := mustList(t, h.svc); len(got) != 2 {
			t.Fatalf("collections = %+v, want both", got)
		}

		// esc goes back to the list; d starts over.
		h.press("esc")
		h.wantScreen("Groceries   1 task")
		h.press("d")
		h.typeText(" groceries ")
		h.press("enter")
		if got := mustList(t, h.svc); len(got) != 1 || got[0].ID != s.work.ID {
			t.Fatalf("collections = %+v, want only Work", got)
		}
		want := todo.Split{Dir: todo.LeftRight, Ratio: 0.5, A: todo.WidgetNode{}, B: todo.WidgetNode{}}
		if got := h.root(); !reflect.DeepEqual(got, want) {
			t.Errorf("canvas = %+v, want both widgets emptied", got)
		}
		h.wantScreen("Views and collections", "Work        0 tasks", "Everything  Table · Work · unused")
		h.noScreen("Groceries")
	})
}

// mustList returns svc's collections.
func mustList(t *testing.T, svc todo.Service) []todo.Collection {
	t.Helper()
	got, err := svc.ListCollections(t.Context())
	if err != nil {
		t.Fatalf("ListCollections: %v", err)
	}
	return got
}
