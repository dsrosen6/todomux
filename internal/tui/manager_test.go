package tui_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
)

// arrangeManaged is arrangeShared plus a table of Work that no widget
// shows. The manager lists, in order: Groceries (1 task, the view
// Groceries), Work (no tasks, the views Work and Everything), "+ New
// collection…".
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

func TestManagerLists(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := startManaged(t)
		h.wantScreen("─ Collections ─",
			"│ › Groceries   1 task · 1 view ",
			"│   Work        0 tasks · 2 views ",
			"│   + New collection… ",
			"│   Trash       empty ",
			"enter settings · r rename · d delete · a add · / search · shift+up move · esc cancel")
		h.press("end")
		h.wantScreen("enter open · / search · esc cancel")
		h.press("up")
		h.wantScreen("enter new collection · / search · esc cancel")
		h.press("esc")
		h.noScreen("─ Collections ─")
	})
}

func TestManagerOpensCollectionSettings(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := startManaged(t)
		// enter opens the collection's settings over the manager, and esc
		// comes back to it, the cursor where it was.
		h.press("down", "enter")
		h.noScreen("─ Collections ─")
		h.wantScreen("Work · collection settings", "Everything", "+ New view…")
		h.press("esc")
		h.wantScreen("─ Collections ─", "› Work ")
		h.press("esc")
		h.noScreen("─ Collections ─")
	})
}

func TestManagerRename(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := startManaged(t)
		// A taken name keeps the field open.
		h.press("down", "r", "ctrl+w")
		h.typeText("groceries")
		h.press("enter")
		h.wantScreen(`collection "Groceries" already exists`)
		h.press("ctrl+w")
		h.typeText("Job")
		h.press("enter")
		if got := mustList(t, h.svc); got[1].Name != "Job" {
			t.Errorf("collections = %+v, want Work renamed Job", got)
		}
		h.wantList("Groceries 1 task · 1 view › Job 0 tasks · 2 views + New collection… Trash empty")

		// esc closes a field without saving.
		h.press("r")
		h.typeText("X")
		h.press("esc")
		h.wantScreen("› Job ")
	})
}

func TestManagerCreateCollection(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := startManaged(t)
		h.press("end", "up", "enter")
		h.typeText("Home")
		h.press("enter")
		got := mustList(t, h.svc)
		if len(got) != 3 || got[2].Name != "Home" {
			t.Fatalf("collections = %+v, want Home added", got)
		}
		h.wantList("Groceries 1 task · 1 view Work 0 tasks · 2 views Home 0 tasks · 0 views › + New collection… Trash empty")
	})
}

// a names a new collection from any row.
func TestManagerAddKey(t *testing.T) {
	for _, row := range []string{"home", "end"} {
		test(t, func(t *testing.T) {
			h, _ := startManaged(t)
			h.press(row, "a")
			h.typeText("Home")
			h.press("enter")
			h.wantList("Groceries 1 task · 1 view Work 0 tasks · 2 views Home 0 tasks · 0 views › + New collection… Trash empty")
		})
	}
}

func TestManagerDeletesCollection(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startManaged(t)
		h.press("down", "d")
		h.wantConfirm(`Delete collection "Work"? It goes to the Trash with its 2 views.`)
		h.press("y")
		if got := mustList(t, h.svc); len(got) != 1 {
			t.Errorf("collections = %+v, want Work gone", got)
		}
		if _, err := h.svc.GetView(t.Context(), s.workView.ID); err == nil {
			t.Error("the Work view still exists")
		}
		h.wantList("Groceries 1 task · 1 view › + New collection… Trash 1 thing")

		// A collection with tasks asks no more than that. n keeps it.
		h.press("up", "d")
		h.wantConfirm(`Delete collection "Groceries"? It goes to the Trash with its 1 task and 1 view, emptying 2 widgets.`)
		h.press("n")
		h.wantList("› Groceries 1 task · 1 view + New collection… Trash 1 thing")
		h.press("d", "y")
		if got := mustList(t, h.svc); len(got) != 0 {
			t.Fatalf("collections = %+v, want none", got)
		}
		empty := todo.WidgetNode{Trashed: s.view.ID}
		want := todo.Split{Dir: todo.LeftRight, Ratio: 0.5, A: empty, B: empty}
		if got := h.root(); !reflect.DeepEqual(got, want) {
			t.Errorf("canvas = %+v, want both widgets emptied", got)
		}
		h.wantList("› + New collection… Trash 2 things")

		// Undo brings each back with all it had, its widgets filled.
		h.press("u")
		h.wantList("Groceries 1 task · 1 view › + New collection… Trash 1 thing")
		h.press("u", "esc")
		if got := mustList(t, h.svc); len(got) != 2 {
			t.Errorf("collections = %+v, want both back", got)
		}
		if n := strings.Count(h.screen(), "[ ] "); n != 2 {
			t.Errorf("%d widgets show the task, want 2:\n%s", n, h.screen())
		}
	})
}

// wantList fails the test unless the manager reads want, its words
// separated by single spaces.
func (h *harness) wantList(want string) {
	h.t.Helper()
	if got := h.modal("Collections"); got != want {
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
		h.wantScreen("│ Collections ", "rename", "delete")
		h.noScreen("filter", "fold")
	})
}

// The views of a collection are listed in its settings, opened from the
// manager or with C: shown in the widget it was opened from, renamed,
// deleted and made there.

func TestCollectionSettingsViewsAssign(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startManaged(t)
		// Work's settings, then the view Everything, which no widget
		// shows.
		h.press("down", "enter")
		h.wantScreen("Work                        Checklist  unused",
			"Everything                  Table      unused")
		h.press("down", "down", "down", "down")
		h.wantScreen("enter show · r rename · d delete · a new view · / search · shift+up move · esc close")
		// enter shows it in the focused widget and closes the page and
		// the manager under it.
		h.press("enter")
		h.noScreen("collection settings")
		h.noScreen("─ Collections ─")
		everything := mustListViews(t, h.svc)[2]
		want := todo.Split{Dir: todo.LeftRight, Ratio: 0.5, A: todo.WidgetNode{ViewID: everything.ID}, B: todo.WidgetNode{ViewID: s.view.ID}}
		if got := h.root(); !reflect.DeepEqual(got, want) {
			t.Errorf("after showing Everything, canvas = %+v, want %+v", got, want)
		}

		// Opened with C, the page fills the widget it was opened from
		// too; the view no longer says unused.
		h.press("C")
		h.wantScreen("Work · collection settings", "Everything                  Table      Main")
		h.press("down", "down", "down", "enter")
		want.A = todo.WidgetNode{ViewID: s.workView.ID}
		if got := h.root(); !reflect.DeepEqual(got, want) {
			t.Errorf("after showing Work, canvas = %+v, want %+v", got, want)
		}
	})
}

func TestCollectionSettingsViewsWithoutWidget(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeManaged(t, svc)
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Bare"})
		h := start(t, svc, 120, 40, tui.WithCanvas("Bare"))
		h.press("M", "enter", "down", "down", "down")
		// No widget to fill: no show hint on a view, and enter does
		// nothing.
		h.wantScreen("Groceries · collection settings", "r rename · d delete · a new view · / search · shift+up move · esc close")
		h.noScreen("enter show")
		h.press("enter")
		h.wantScreen("Groceries · collection settings")
	})
}

func TestCollectionSettingsViewsRenameDelete(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startManaged(t)
		h.press("down", "enter", "down", "down", "down", "r", "ctrl+w")
		h.typeText("Office")
		// Only the view's own row is a field.
		h.wantScreen("› Office", "Everything                  Table      unused")
		h.press("enter")
		if got := h.view(s.workView.ID).Name; got != "Office" {
			t.Errorf("view name = %q, want Office", got)
		}
		h.wantScreen("› Office ")

		// esc closes the field without saving.
		h.press("r")
		h.typeText("X")
		h.press("esc")
		h.wantScreen("› Office ")

		h.press("d")
		h.wantScreen(`Deleted "Office" · u to undo`)
		if views := mustListViews(t, h.svc); len(views) != 2 {
			t.Errorf("views = %+v, want Office gone", views)
		}
		// The cursor stays in place, on the next row.
		h.wantScreen("› Everything ")
		h.press("esc", "up", "enter")
		h.noScreen("Office")

		// A view on a canvas leaves its widgets empty.
		h.press("down", "down", "down", "d")
		empty := todo.WidgetNode{Trashed: s.view.ID}
		want := todo.Split{Dir: todo.LeftRight, Ratio: 0.5, A: empty, B: empty}
		if got := h.root(); !reflect.DeepEqual(got, want) {
			t.Errorf("canvas = %+v, want both widgets emptied", got)
		}
		h.wantScreen("› + New view…")
	})
}

func TestCollectionSettingsNewView(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startManaged(t)
		h.press("down", "enter", "down", "down", "down", "down", "down")
		h.wantScreen("› + New view…", "enter new view · / search · esc close")
		// It asks for the type only; esc closes the list.
		h.press("enter")
		h.wantScreen("› Checklist", "Table", "Number", "enter choose · esc back")
		h.press("esc")
		h.noScreen("› Checklist")
		h.press("enter", "down", "enter")
		views := mustListViews(t, h.svc)
		if len(views) != 4 {
			t.Fatalf("views = %+v, want a new one", views)
		}
		want := todo.View{ID: views[3].ID, Name: "Work Table", Type: todo.ViewTable, Collection: s.work.ID}
		if got := views[3]; got.Name != want.Name || got.Type != want.Type || got.Collection != want.Collection {
			t.Errorf("new view = %+v, want %+v", got, want)
		}
		// The cursor is on it, unused; the canvas is unchanged.
		h.wantScreen("› Work Table                  Table      unused")
		if got := h.root(); !reflect.DeepEqual(got, todo.Split{Dir: todo.LeftRight, Ratio: 0.5, A: todo.WidgetNode{ViewID: s.view.ID}, B: todo.WidgetNode{ViewID: s.view.ID}}) {
			t.Errorf("canvas = %+v, want it unchanged", got)
		}

		// A taken name gets a number.
		h.press("down", "enter", "down", "enter")
		if views := mustListViews(t, h.svc); views[len(views)-1].Name != "Work Table 2" {
			t.Errorf("views = %+v, want Work Table 2", views)
		}
	})
}

// In Collection settings a adds a view among the views, and a column anywhere
// else.
func TestCollectionSettingsAddsBySection(t *testing.T) {
	for _, tt := range []struct {
		row  string
		view bool
	}{
		{"Name", false}, {"Tasks", false}, {"Done when", false},
		{"Everything", true}, {"+ New view…", true},
		{"Aa Title", false}, {"☑ Done", false}, {"+ New column…", false}, {"Aa Notes", false},
	} {
		test(t, func(t *testing.T) {
			h, s := startManaged(t)
			h.press("down", "enter")
			for range 30 {
				if strings.Contains(h.modal("Work · collection settings"), "› "+tt.row) {
					break
				}
				h.press("down")
			}
			views, columns := len(mustListViews(t, h.svc)), len(h.columns(s.work.ID))
			h.press("a")
			if tt.view {
				h.wantScreen("› Checklist", "enter choose · esc back")
				h.press("down", "enter")
				h.wantScreen("› Work Table ")
				views++
			} else {
				h.typeText("Size")
				h.press("enter", "enter")
				h.wantScreen("› Aa  Size ")
				columns++
			}
			if v, c := len(mustListViews(t, h.svc)), len(h.columns(s.work.ID)); v != views || c != columns {
				t.Errorf("a on %s: %d views and %d columns, want %d and %d", tt.row, v, c, views, columns)
			}
		})
	}
}

// startFour opens the manager on four collections, One to Four.
func startFour(t *testing.T, svc todo.Service) *harness {
	t.Helper()
	for _, name := range []string{"One", "Two", "Three", "Four"} {
		mustCreateCollection(t, svc, name)
	}
	h := start(t, svc, 120, 24)
	h.press("M")
	return h
}

// wantOrder checks the order the manager shows, the cursor's row marked, less
// the counts and the rows below the collections.
func (h *harness) wantOrder(want string) {
	h.t.Helper()
	got, _, _ := strings.Cut(strings.ReplaceAll(h.modal("Collections"), " 0 tasks · 0 views", ""), " + New")
	if got = strings.TrimSuffix(got, " ›"); got != want {
		h.t.Errorf("manager has %q, want %q:\n%s", got, want, h.screen())
	}
}

func wantSavedOrder(t *testing.T, svc todo.Service, want string) {
	t.Helper()
	var names []string
	for _, c := range mustList(t, svc) {
		names = append(names, c.Name)
	}
	if got := strings.Join(names, " "); got != want {
		t.Errorf("saved order = %q, want %q", got, want)
	}
}

func TestManagerMovesCollections(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		h := startFour(t, svc)
		h.wantScreen("a add · / search · shift+up move · esc cancel")

		// The cursor goes with the collection, and at either end nothing
		// happens.
		h.press("down", "shift+up")
		h.wantOrder("› Two One Three Four")
		h.press("shift+up")
		h.wantOrder("› Two One Three Four")
		wantSavedOrder(t, svc, "Two One Three Four")
		h.press("shift+down", "shift+down", "shift+down")
		h.wantOrder("One Three Four › Two")
		h.press("shift+down")
		h.wantOrder("One Three Four › Two")
		wantSavedOrder(t, svc, "One Three Four Two")

		// The rows below the collections stay where they are.
		h.press("down", "shift+up", "shift+down", "down", "shift+up")
		h.wantOrder("One Three Four Two")
		wantSavedOrder(t, svc, "One Three Four Two")

		// While a search hides some, a collection moves past the next that
		// shows, and at the last of those stays.
		h.press("/")
		h.typeText("o")
		h.press("enter", "home", "shift+down")
		h.wantOrder("/ o Four › One Two")
		wantSavedOrder(t, svc, "Three Four One Two")
		h.press("shift+down", "shift+down")
		wantSavedOrder(t, svc, "Three Four Two One")
		h.press("shift+up", "shift+up", "shift+up")
		h.wantOrder("/ o › One Four Two")
		wantSavedOrder(t, svc, "Three One Four Two")
	})
}

// Every list of collections has their order, and follows a move made
// elsewhere, the cursor staying on its row.
func TestCollectionsMovedElsewhere(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		h := startFour(t, svc)
		cs := mustList(t, svc)
		move := func(id, before todo.CollectionID) {
			t.Helper()
			if err := svc.MoveCollection(t.Context(), id, before); err != nil {
				t.Fatal(err)
			}
			h.settle()
		}
		h.press("down")
		move(cs[3].ID, cs[0].ID)
		h.wantOrder("Four One › Two Three")
		move(cs[1].ID, cs[3].ID)
		h.wantOrder("› Two Four One Three")

		// The empty widget, on Two: the third row, and then the first.
		h.press("esc", "end", "up", "up")
		h.wantScreen("› One ")
		move(cs[0].ID, cs[1].ID)
		h.wantInOrder("› One ", "Two ", "Four ", "Three ", "+ New collection…")
		// Going back from the chosen one's views finds it where it is now.
		h.press("enter")
		h.wantScreen("Choose a view of One")
		move(cs[0].ID, 0)
		h.press("esc")
		h.wantInOrder("Two ", "Four ", "Three ", "› One ", "+ New collection…")

		h.press(":")
		h.typeText("collection settings")
		h.wantInOrder("Collection settings: Two", "Collection settings: Four")
		move(cs[0].ID, cs[1].ID)
		h.wantInOrder("Collection settings: One", "Collection settings: Two")
	})
}

// View settings lists the collections in their order, and follows a change made
// elsewhere while the list is open, the cursor staying on its row.
func TestViewSettingsCollectionsInOrder(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		s := arrangeShared(t, svc)
		zoo := mustCreateCollection(t, svc, "Zoo")
		if err := svc.MoveCollection(t.Context(), zoo.ID, s.view.Collection); err != nil {
			t.Fatal(err)
		}
		h := start(t, svc, 120, 40)
		h.press("v")
		h.toRow("Collection")
		h.press("enter")
		h.wantInOrder("Zoo ", "› Groceries ", "Work ")

		h.press("end")
		h.wantInOrder("Zoo ", "Groceries ", "› Work ")
		if err := svc.MoveCollection(t.Context(), zoo.ID, 0); err != nil {
			t.Fatal(err)
		}
		h.settle()
		h.wantInOrder("Groceries ", "› Work ", "Zoo ")
		attic := mustCreateCollection(t, svc, "Attic")
		if err := svc.MoveCollection(t.Context(), attic.ID, s.view.Collection); err != nil {
			t.Fatal(err)
		}
		h.settle()
		h.wantInOrder("Attic ", "Groceries ", "› Work ", "Zoo ")

		// What is chosen is what is under the cursor now, also in a search.
		h.press("/")
		h.typeText("zoo")
		h.press("enter")
		h.wantScreen("› Zoo ")
		if err := svc.MoveCollection(t.Context(), zoo.ID, attic.ID); err != nil {
			t.Fatal(err)
		}
		h.settle()
		h.wantScreen("/ zoo", "› Zoo ")
		h.press("enter")
		h.wantScreen("› Collection  Zoo")
	})
}

// wantInOrder checks that the open window, or the canvas, has lines with each
// of want, in that order.
func (h *harness) wantInOrder(want ...string) {
	h.t.Helper()
	rest := h.screen()
	for _, w := range want {
		_, after, ok := strings.Cut(rest, w)
		if !ok {
			h.t.Errorf("no %q in its place, want in order %q:\n%s", w, want, h.screen())
			return
		}
		rest = after
	}
}

// heldCollectionMoves is heldMoves for collections.
type heldCollectionMoves struct {
	todo.Service
	release chan error
}

func (s *heldCollectionMoves) MoveCollection(ctx context.Context, id, before todo.CollectionID) error {
	select {
	case err := <-s.release:
		if err != nil {
			return err
		}
	case <-ctx.Done():
		return ctx.Err()
	}
	return s.Service.MoveCollection(ctx, id, before)
}

// Moves show at once, whatever is read meanwhile, and are saved in turn.
func TestCollectionMovesFasterThanTheyAreSaved(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := &heldCollectionMoves{Service: localtest.New(t), release: make(chan error)}
		h := startFour(t, svc)
		release := func(err error) {
			t.Helper()
			svc.release <- err
			h.settle()
		}
		h.press("shift+down", "shift+down", "shift+down")
		h.wantOrder("Two Three Four › One")
		mustCreateCollection(t, svc, "Five") // the list is read again
		h.settle()
		h.wantOrder("Two Three Four › One")
		release(nil)
		h.wantOrder("Two Three Four › One")
		release(nil)
		h.wantOrder("Two Three Four Five › One")
		wantSavedOrder(t, svc, "Two Three Four Five One")

		// One that can't be saved takes those after it back too.
		h.press("shift+up", "shift+up")
		h.wantOrder("Two Three › One Four Five")
		release(errors.New("no more room"))
		h.wantScreen("moving collection: no more room")
		h.wantOrder("Two Three Four Five › One")

		// Those waiting are saved with the manager covered, and it is as it
		// should be when it comes back.
		h.press("shift+up", "shift+up", "enter")
		h.wantScreen("One · collection settings")
		release(nil)
		release(nil)
		wantSavedOrder(t, svc, "Two Three One Four Five")
		h.press("esc")
		h.wantOrder("Two Three › One Four Five")

		// It comes back while they are being saved, too.
		h.press("shift+up", "shift+up", "enter", "esc")
		h.wantOrder("› One Two Three Four Five")
		mustCreateCollection(t, svc, "Six")
		release(nil)
		release(nil)
		h.wantOrder("› One Two Three Four Five Six")

		// And with it closed, where a failure still shows.
		h.press("shift+down", "shift+down", "esc")
		release(nil)
		release(nil)
		wantSavedOrder(t, svc, "Two Three One Four Five Six")
		h.press("M", "shift+down", "esc")
		release(errors.New("no more room"))
		h.wantScreen("moving collection: no more room")
	})
}

// A move that can't be saved for want of the server goes back.
func TestCollectionMoveWithoutServer(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		for _, name := range []string{"One", "Two"} {
			mustCreateCollection(t, svc, name)
		}
		r := newRemote(svc)
		h := start(t, r, 120, 24)
		h.press("M")
		r.cutNext(cutBefore)
		h.press("shift+down")
		h.wantOrder("› One Two")
		wantSavedOrder(t, svc, "One Two")
	})
}

// A collection deleted while moves wait to be saved is left out of them: what was to
// go before it goes before the next one, and a move of its own isn't saved.
func TestCollectionDeletedWhileMovesWait(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := &heldCollectionMoves{Service: localtest.New(t), release: make(chan error)}
		h := startFour(t, svc)
		release := func() {
			t.Helper()
			svc.release <- nil
			h.settle()
		}
		h.press("shift+down", "shift+down") // before Three, and then before Four
		h.press("down", "d", "y")
		h.wantOrder("Two Three One")
		release()
		release()
		h.wantOrder("Two Three One")
		wantSavedOrder(t, svc, "Two Three One")

		h.press("up", "up", "shift+up")               // Three
		h.press("down", "down", "shift+up", "d", "y") // One, before Two
		h.wantOrder("Three › Two")
		release()
		h.wantOrder("Three › Two")
		wantSavedOrder(t, svc, "Three Two")
		h.noScreen("moving collection", "in the Trash and")
	})
}
