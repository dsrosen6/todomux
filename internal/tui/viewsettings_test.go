package tui_test

import (
	"context"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
)

// shared is a Groceries Checklist shown in two widgets side by side, plus
// a Work collection and its own view.
type shared struct {
	groceries, work todo.Collection
	view, workView  todo.View
}

func arrangeShared(t *testing.T, svc todo.Service) shared {
	t.Helper()
	var s shared
	s.groceries = mustCreateCollection(t, svc, "Groceries")
	s.work = mustCreateCollection(t, svc, "Work")
	if _, err := svc.CreateTask(t.Context(), todo.Task{CollectionID: s.groceries.ID, Title: "Milk"}, todo.QueryOptions{}); err != nil {
		t.Fatal(err)
	}
	s.view = mustSaveView(t, svc, todo.View{Name: "Groceries", Type: todo.ViewChecklist, Collection: s.groceries.ID})
	s.workView = mustSaveView(t, svc, todo.View{Name: "Work", Type: todo.ViewChecklist, Collection: s.work.ID})
	mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.Split{
		Dir: todo.LeftRight, Ratio: 0.5, A: todo.WidgetNode{ViewID: s.view.ID}, B: todo.WidgetNode{ViewID: s.view.ID},
	}})
	return s
}

func startShared(t *testing.T) (*harness, shared) {
	t.Helper()
	svc := localtest.New(t)
	s := arrangeShared(t, svc)
	// Wide enough for the delete confirm.
	return start(t, svc, 120, 40), s
}

// view returns the view as the service has it.
func (h *harness) view(id todo.ViewID) todo.View {
	h.t.Helper()
	v, err := h.svc.GetView(h.t.Context(), id)
	if err != nil {
		h.t.Fatalf("GetView: %v", err)
	}
	return v
}

// slowReloads has the event for a copy come before the copy itself, and is slow
// to read the original from then on.
type slowReloads struct {
	todo.Service
	original    todo.ViewID
	duplicating atomic.Bool
}

func (s *slowReloads) DuplicateView(ctx context.Context, id todo.ViewID) (todo.View, error) {
	s.duplicating.Store(true)
	v, err := s.Service.DuplicateView(ctx, id)
	time.Sleep(time.Millisecond)
	return v, err
}

func (s *slowReloads) QueryView(ctx context.Context, id todo.ViewID, opts todo.QueryOptions) (todo.ViewResult, error) {
	r, err := s.Service.QueryView(ctx, id, opts)
	if id == s.original && s.duplicating.Load() {
		time.Sleep(time.Second)
	}
	return r, err
}

// TestDuplicateViewIgnoresLateReload reloads the original for the event that
// the copy was made, which ends once the form shows the copy: the form goes on
// with the copy, or its changes would be made to the original.
func TestDuplicateViewIgnoresLateReload(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		s := arrangeShared(t, svc)
		h := start(t, &slowReloads{Service: svc, original: s.view.ID}, 120, 40)
		h.press("v", "end", "up", "enter")
		synctest.Sleep(time.Millisecond)
		h.settle()
		h.wantModal("View settings", "Name Groceries copy")
		synctest.Sleep(2 * time.Second)
		h.settle()
		h.wantModal("View settings", "Name Groceries copy")
	})
}

func TestGoldenViewSettings(t *testing.T) {
	golden(t, "view-settings", func(t *testing.T, svc todo.Service) { arrangeShared(t, svc) }, func(h *harness) {
		h.press("v")
	})
}

func TestViewSettingsOpensAndCloses(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := startShared(t)
		h.press("v")
		h.wantScreen("View settings", "› Show as     ● Checklist  Table  Number", "Name        Groceries", "Collection  Groceries",
			"Duplicate view", "Delete view", "esc cancel")

		// Widget keys don't reach the widget while it is open.
		h.press("down", "space")
		h.wantScreen("[ ] Milk")
		h.press("esc")
		h.noScreen("View settings")

		// An empty widget has no view to set.
		h.press("ctrl+w", "|", "v")
		h.noScreen("View settings")
	})
}

func TestViewSettingsRename(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startShared(t)
		h.press("v", "down", "enter", "ctrl+w")
		h.typeText("Shopping")
		h.press("enter")
		if got := h.view(s.view.ID).Name; got != "Shopping" {
			t.Fatalf("after rename, view name = %q, want Shopping", got)
		}
		// Both widgets follow, and the form shows the new name.
		if n := strings.Count(h.screen(), "Shopping"); n != 3 {
			t.Errorf("Shopping shows %d times, want 3 (two title bars and the form):\n%s", n, h.screen())
		}

		// A name taken by another view, in any case, is refused.
		h.press("enter", "ctrl+w")
		h.typeText("WORK")
		h.press("enter")
		h.wantScreen(`view "Work" already exists`, "Name        Shopping")
		if got := h.view(s.view.ID).Name; got != "Shopping" {
			t.Errorf("after a refused rename, view name = %q, want Shopping", got)
		}

		// esc cancels typing, and a second esc closes the form.
		h.press("enter")
		h.typeText("x")
		h.press("esc")
		h.wantScreen("View settings", "Name        Shopping")
		h.press("esc")
		h.noScreen("View settings")
	})
}

func TestViewSettingsShowAs(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startShared(t)
		// Show as is the first row, where the form opens.
		h.press("v")
		h.wantScreen("› Show as     ● Checklist  Table  Number", "space toggle · esc cancel")
		h.press("space")
		if got := h.view(s.view.ID).Type; got != todo.ViewTable {
			t.Fatalf("after switching, view type = %q, want table", got)
		}
		h.wantScreen("Show as     Checklist  ● Table  Number")
		h.press("esc")
		// Both widgets are rebuilt as Tables.
		if n := strings.Count(h.screen(), "Title"); n != 2 {
			t.Errorf("%d widgets show a Table, want 2:\n%s", n, h.screen())
		}
		// View settings opens from a Table too, and switches on.
		h.press("v", "enter")
		if got := h.view(s.view.ID).Type; got != todo.ViewNumber {
			t.Fatalf("view type = %q, want number", got)
		}
		h.press("esc", "v")
		h.wantScreen("View settings", "Show as     Checklist  Table  ● Number")
	})
}

// Show as steps along its line with ← and → (h and l), going round at
// the ends.
func TestViewSettingsShowAsArrows(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startShared(t)
		h.press("v", "right")
		h.wantScreen("Show as     Checklist  ● Table  Number")
		h.press("l")
		h.wantScreen("Show as     Checklist  Table  ● Number")
		h.press("right")
		h.wantScreen("Show as     ● Checklist  Table  Number")
		h.press("left")
		h.wantScreen("Show as     Checklist  Table  ● Number")
		h.press("h")
		h.wantScreen("Show as     Checklist  ● Table  Number")
		if got := h.view(s.view.ID).Type; got != todo.ViewTable {
			t.Errorf("view type = %q, want table", got)
		}
	})
}

func TestShowAsKeepsTheView(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		s := arrangeShared(t, svc)
		v := s.view
		v.Filter = todo.Filter{Join: todo.Or, Conditions: []todo.Condition{{Column: todo.TitleColumnID, Op: todo.OpContains, Text: "i"}}}
		v.Sorts = []todo.Sort{{Column: todo.TitleColumnID, Desc: true}}
		v = mustSaveView(t, svc, v)
		h := start(t, svc, 120, 40)

		// Checklist → Table → Number: collection, filter and sorts stay,
		// and the Number counts the tasks.
		h.press("v", "space", "space")
		got := h.view(v.ID)
		if got.Type != todo.ViewNumber {
			t.Fatalf("view type = %q, want number", got.Type)
		}
		want := v
		want.Type = todo.ViewNumber
		if !reflect.DeepEqual(got, want) {
			t.Errorf("after switching to Number, view = %+v, want %+v", got, want)
		}
		// The sorts are kept, though a Number view has no row for them.
		h.wantScreen("Aggregate   Count")
		h.noScreen("Sort", "Title · descending")
		h.press("esc")
		h.wantScreen("Count")
		h.noScreen("Milk")
		h.press("v", "space")
		h.wantScreen("Sort        Title · descending")
	})
}

func TestTitleClickOnlyFocuses(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := startShared(t)
		// The right widget's top edge, at 120 wide, names only its view:
		// a click past the name, where the type used to be, only focuses
		// the widget.
		line := screenLine(h.screen(), 0)
		x := len([]rune(line[:strings.LastIndex(line, "Groceries")])) // in cells
		h.wantLine(0, "Groceries ───")
		h.click(x+len("Groceries")+3, 0)
		h.noScreen("View settings", "checklist")
		h.press("v")
		h.wantScreen("View settings", "› Show as     ● Checklist")
	})
}

func TestViewSettingsCollection(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startShared(t)
		// A view with nothing that refers to Groceries' columns moves at
		// once.
		h.press("v", "down", "down")
		h.wantScreen("› Collection  Groceries")
		h.press("enter")
		h.wantScreen("Collection", "› Groceries", "Work")
		h.press("down", "enter")
		if got := h.view(s.view.ID).Collection; got != s.work.ID {
			t.Fatalf("after choosing Work, collection = %d, want %d", got, s.work.ID)
		}
		h.wantScreen("› Collection  Work")
		h.press("esc")
		h.noScreen("Milk")
	})
}

func TestViewSettingsCollectionWarns(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		s := arrangeShared(t, svc)
		store := mustAddColumn(t, svc, s.groceries.ID, "Store", todo.TypeText)
		v := s.view
		v.Sorts = []todo.Sort{{Column: store.ID}, {Column: todo.TitleColumnID}}
		v = mustSaveView(t, svc, v)
		paid := mustAddColumn(t, svc, s.work.ID, "Paid", todo.TypeCheckbox)
		if _, err := svc.SetCheck(t.Context(), s.work.ID, todo.Check{Column: paid.ID}); err != nil {
			t.Fatal(err)
		}
		h := start(t, svc, 120, 40)

		h.press("v", "down", "down", "enter", "down", "enter")
		h.wantConfirm(`Switch this view to "Work"? Its filters, sorts and column settings on "Groceries"'s columns go.`)
		h.press("n")
		if got := h.view(v.ID); !reflect.DeepEqual(got, v) {
			t.Fatalf("after declining, view = %+v, want %+v", got, v)
		}

		h.press("enter", "down", "enter")
		h.press("y")
		want := v
		want.Collection = s.work.ID
		want.Sorts = []todo.Sort{{Column: todo.TitleColumnID}}
		// The check becomes Work's own.
		want.Check = todo.Check{Column: paid.ID}
		if got := h.view(v.ID); !reflect.DeepEqual(got, want) {
			t.Errorf("after confirming, view = %+v, want %+v", got, want)
		}
	})
}

func TestViewSettingsDuplicate(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startShared(t)
		h.press("v", "end", "up", "enter")

		views := mustListViews(t, h.svc)
		if len(views) != 3 || views[1].Name != "Groceries copy" {
			t.Fatalf("after Duplicate view, views = %+v, want Groceries copy after Groceries", views)
		}
		dup := views[1]
		// The focused widget shows the copy, the other keeps the
		// original, and the form now edits the copy.
		want := todo.Node(todo.Split{Dir: todo.LeftRight, Ratio: 0.5, A: todo.WidgetNode{ViewID: dup.ID}, B: todo.WidgetNode{ViewID: s.view.ID}})
		if got := h.root(); !reflect.DeepEqual(got, want) {
			t.Errorf("after Duplicate view, root = %+v, want %+v", got, want)
		}
		h.wantScreen("Name        Groceries copy")

		h.press("home", "down", "enter", "ctrl+w", "ctrl+w")
		h.typeText("Mine")
		h.press("enter")
		if got := h.view(s.view.ID).Name; got != "Groceries" {
			t.Errorf("after renaming the copy, the original is named %q", got)
		}
		if got := h.view(dup.ID).Name; got != "Mine" {
			t.Errorf("after renaming the copy, it is named %q, want Mine", got)
		}
	})
}

func TestViewSettingsDelete(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startShared(t)
		h.press("v", "end", "enter")
		h.noScreen("View settings", "Milk")
		h.wantScreen(`Deleted "Groceries" · u to undo`)
		if got := mustListViews(t, h.svc); len(got) != 1 || got[0].ID != s.workView.ID {
			t.Fatalf("after Delete view, views = %+v, want only Work", got)
		}
		empty := todo.WidgetNode{Trashed: s.view.ID}
		want := todo.Node(todo.Split{Dir: todo.LeftRight, Ratio: 0.5, A: empty, B: empty})
		if got := h.root(); !reflect.DeepEqual(got, want) {
			t.Errorf("after Delete view, root = %+v, want %+v", got, want)
		}
		if n := strings.Count(h.screen(), "Empty widget"); n != 2 {
			t.Errorf("%d empty widgets show, want 2:\n%s", n, h.screen())
		}
	})
}

func TestViewDeletedElsewhere(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startShared(t)
		h.press("v")
		if err := h.svc.DeleteView(t.Context(), s.view.ID); err != nil {
			t.Fatal(err)
		}
		h.settle()
		// The form closes and both widgets empty.
		h.noScreen("View settings", "Milk")
		if n := strings.Count(h.screen(), "Empty widget"); n != 2 {
			t.Errorf("%d empty widgets show, want 2:\n%s", n, h.screen())
		}
	})
}

func TestViewSettingsFollowsOtherChanges(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startShared(t)
		h.press("v")
		v := s.view
		v.Name = "Food"
		mustSaveView(t, h.svc, v)
		mustSaveCanvas(t, h.svc, todo.Canvas{Name: "Other", Root: todo.WidgetNode{ViewID: s.view.ID}})
		if _, err := h.svc.RenameCollection(t.Context(), s.groceries.ID, "Pantry"); err != nil {
			t.Fatal(err)
		}
		h.settle()
		h.wantScreen("Name        Food", "Collection  Pantry")
	})
}
