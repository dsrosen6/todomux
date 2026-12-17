package tui_test

import (
	"reflect"
	"testing"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
)

// arrangeManaged is arrangeShared plus a table of Work that no widget
// shows. The manager's tree lists, in order: the collection Groceries and
// its view Groceries; the collection Work and its views Work and
// Everything; "+ New collection…".
func arrangeManaged(t *testing.T, svc todo.Service) shared {
	t.Helper()
	s := arrangeShared(t, svc)
	mustSaveView(t, svc, todo.View{Name: "Everything", Type: todo.ViewTable, Collection: s.work.ID})
	return s
}

func startManaged(t *testing.T) (*harness, shared) {
	t.Helper()
	svc := localtest.New(t)
	s := arrangeManaged(t, svc)
	h := start(t, svc, 120, 40)
	h.press("M")
	return h, s
}

func TestGoldenManager(t *testing.T) {
	golden(t, "manager", func(t *testing.T, svc todo.Service) { arrangeManaged(t, svc) }, func(h *harness) {
		h.press("M", "down")
	})
}

func TestGoldenManagerFiltered(t *testing.T) {
	golden(t, "manager-filtered", func(t *testing.T, svc todo.Service) { arrangeManaged(t, svc) }, func(h *harness) {
		h.press("M", "down", "down", "left", "/")
		h.typeText("e")
	})
}

func TestManagerLists(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := startManaged(t)
		h.wantScreen("Views and collections",
			"│ › ▾ Groceries     1 task ",
			"│       Groceries   Checklist ",
			"│   ▾ Work          0 tasks ",
			"│       Work        Checklist  unused ",
			"│       Everything  Table      unused ",
			"│     + New collection… ",
			"enter select · space toggle · r rename · d delete · / filter · esc cancel")
		h.press("down")
		h.wantScreen("enter select · r rename · d delete · / filter · esc cancel")
		h.press("esc")
		h.noScreen("Views and collections")
	})
}

func TestManagerAssign(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startManaged(t)
		h.press("down", "down", "down", "enter")
		h.noScreen("Views and collections")
		want := todo.Split{Dir: todo.LeftRight, Ratio: 0.5, A: todo.WidgetNode{ViewID: s.workView.ID}, B: todo.WidgetNode{ViewID: s.view.ID}}
		if got := h.root(); !reflect.DeepEqual(got, want) {
			t.Errorf("after assigning Work, canvas = %+v, want %+v", got, want)
		}
		h.wantScreen("Nothing here yet")

		// On a collection, enter opens its settings page, and esc comes
		// back to the manager, the cursor where it was.
		h.press("M", "down", "down", "enter")
		h.noScreen("Views and collections")
		h.wantScreen("Work · collection settings")
		h.press("esc")
		h.wantScreen("Views and collections", "› ▾ Work")
		h.press("esc")
		h.noScreen("Views and collections")
	})
}

func TestManagerAssignWithoutWidget(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeManaged(t, svc)
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Bare"})
		h := start(t, svc, 120, 40, tui.WithCanvas("Bare"))
		h.press("M", "down")
		// No widget to fill: no select hint on a view, and enter does
		// nothing.
		h.wantScreen("Views and collections", "r rename · d delete · / filter · esc cancel")
		h.noScreen("enter select")
		h.press("enter")
		h.wantScreen("Views and collections")
	})
}

func TestManagerRename(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startManaged(t)
		// The Work view.
		h.press("down", "down", "down", "r", "ctrl+w")
		h.typeText("Office")
		h.press("enter")
		if got := h.view(s.workView.ID).Name; got != "Office" {
			t.Errorf("view name = %q, want Office", got)
		}
		h.wantTree("▾ Groceries 1 task Groceries Checklist ▾ Work 0 tasks › Office Checklist unused Everything Table unused + New collection…")

		// The Work collection: a taken name keeps the field open.
		h.press("left", "r", "ctrl+w")
		h.typeText("groceries")
		h.press("enter")
		h.wantScreen(`collection "Groceries" already exists`)
		h.press("ctrl+w")
		h.typeText("Job")
		h.press("enter")
		if got := mustList(t, h.svc); got[1].Name != "Job" {
			t.Errorf("collections = %+v, want Work renamed Job", got)
		}
		// The views keep their names, under the renamed collection.
		h.wantTree("▾ Groceries 1 task Groceries Checklist › ▾ Job 0 tasks Office Checklist unused Everything Table unused + New collection…")

		// esc closes a field without saving.
		h.press("r")
		h.typeText("X")
		h.press("esc")
		h.wantScreen("› ▾ Job ")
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
		h.wantTree("▾ Groceries 1 task Groceries Checklist ▾ Work 0 tasks Work Checklist unused Everything Table unused ▾ Home 0 tasks › + New collection…")
	})
}

func TestManagerDeleteView(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startManaged(t)
		h.press("down", "d")
		h.wantConfirm(`Delete view "Groceries"? 2 widgets on 1 canvas will be emptied.`)
		h.press("y")
		if views := mustListViews(t, h.svc); len(views) != 2 {
			t.Errorf("views = %+v, want Groceries gone", views)
		}
		want := todo.Split{Dir: todo.LeftRight, Ratio: 0.5, A: todo.WidgetNode{}, B: todo.WidgetNode{}}
		if got := h.root(); !reflect.DeepEqual(got, want) {
			t.Errorf("canvas = %+v, want both widgets emptied", got)
		}
		// Groceries is left with no views; the cursor stays in place, on
		// the next row.
		h.wantTree("▾ Groceries 1 task › ▾ Work 0 tasks Work Checklist unused Everything Table unused + New collection…")
		h.press("d")
		h.wantConfirm(`Delete collection "Work"? views deleted: Work, Everything.`)
		h.press("n")
		_ = s
	})
}

func TestManagerDeleteEmptyCollection(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startManaged(t)
		h.press("down", "down", "d")
		h.wantConfirm(`Delete collection "Work"? views deleted: Work, Everything.`)
		h.press("y")
		if got := mustList(t, h.svc); len(got) != 1 {
			t.Errorf("collections = %+v, want Work gone", got)
		}
		if _, err := h.svc.GetView(t.Context(), s.workView.ID); err == nil {
			t.Error("the Work view still exists")
		}
		h.noScreen("Work")
		h.noScreen("Everything")
	})
}

func TestManagerDeleteCollectionTypedConfirm(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startManaged(t)
		h.press("d")
		h.wantScreen(`Delete collection "Groceries"? 1 task deleted · views`,
			"deleted: Groceries · 2 widgets emptied.",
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
		h.wantScreen("› ▾ Groceries     1 task")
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
		h.wantTree("› ▾ Work 0 tasks Work Checklist unused Everything Table unused + New collection…")
		h.noScreen("Groceries")
	})
}

func TestManagerFold(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := startManaged(t)
		// space folds and unfolds the collection under the cursor.
		h.press("space")
		h.wantTree("› ▸ Groceries 1 task · 1 view ▾ Work 0 tasks Work Checklist unused Everything Table unused + New collection…")
		h.press("space")
		h.wantTree("› ▾ Groceries 1 task Groceries Checklist ▾ Work 0 tasks Work Checklist unused Everything Table unused + New collection…")

		// left on a view goes to its heading, and left there folds it;
		// right unfolds it.
		h.press("down", "down", "down", "down", "left")
		h.wantScreen("› ▾ Work ")
		h.press("left")
		h.wantTree("▾ Groceries 1 task Groceries Checklist › ▸ Work 0 tasks · 2 views + New collection…")
		h.press("left") // folded already
		h.wantScreen("› ▸ Work ")

		// Folds last the session: the next manager opens with Work
		// folded, and right unfolds it.
		h.press("esc", "M")
		h.wantTree("› ▾ Groceries 1 task Groceries Checklist ▸ Work 0 tasks · 2 views + New collection…")
		h.press("down", "down", "right")
		h.wantTree("▾ Groceries 1 task Groceries Checklist › ▾ Work 0 tasks Work Checklist unused Everything Table unused + New collection…")
	})
}

func TestManagerFilter(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := startManaged(t)
		h.press("down", "down", "space") // Work folded
		h.press("/")
		h.wantScreen("enter keep filter · esc clear filter")

		// Views whose names contain the text, ignoring case, under their
		// collections, unfolded; no "+ New collection…". The cursor goes
		// to the first match, shown once the filter is kept.
		h.typeText("THING")
		h.wantTree("/ THING ▾ Work 0 tasks Everything Table unused")
		h.press("enter")
		h.wantTree("/ THING ▾ Work 0 tasks › Everything Table unused")
		h.wantScreen("esc clear filter")

		// space does nothing while filtering.
		h.press("up", "space")
		h.wantTree("/ THING › ▾ Work 0 tasks Everything Table unused")

		// A collection whose name matches shows with all its views.
		h.press("/", "ctrl+w")
		h.typeText("groc")
		h.wantTree("/ groc ▾ Groceries 1 task Groceries Checklist")

		// Nothing matching.
		h.typeText("x")
		h.wantTree("/ grocx No views or collections match")

		// esc while typing clears it: the tree is back, Work still folded.
		h.press("esc")
		h.wantTree("› ▾ Groceries 1 task Groceries Checklist ▸ Work 0 tasks · 2 views + New collection…")

		// space, which folds in the tree, is text in the field.
		h.press("/")
		h.typeText("e w")
		h.wantTree("/ e w No views or collections match")
		h.press("esc")

		// With a kept filter, esc clears it first, then closes.
		h.press("/")
		h.typeText("work")
		h.press("enter", "esc")
		h.wantTree("▾ Groceries 1 task Groceries Checklist › ▸ Work 0 tasks · 2 views + New collection…")
		h.press("esc")
		h.noScreen("Views and collections")
	})
}

// wantTree fails the test unless the manager reads want, its words
// separated by single spaces.
func (h *harness) wantTree(want string) {
	h.t.Helper()
	if got := h.modal("Views and collections"); got != want {
		h.t.Errorf("manager reads\n%q\nwant\n%q\n%s", got, want, h.screen())
	}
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

func TestManagerHelp(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := startManaged(t)
		h.press("?")
		h.wantScreen("│ Views and collections ", "│   space  toggle ", "│   left   fold ", "│   right  unfold ", "│   /      filter ")
	})
}
