package tui_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
)

// stocked is a Groceries collection with its Checkbox column Done, a
// Text column Store and a Number column Qty, and one task, Milk (Store "Aldi", Qty 2). It is
// shown by the checklist Groceries and the tables Shopping and
// Everything. Main shows Groceries beside Everything; the
// canvas Work shows Everything; Shopping is on no canvas.
type stocked struct {
	groceries, work  todo.Collection
	done, store, qty todo.Column
	milk             todo.Task
	view             todo.View
}

func arrangeStocked(t *testing.T, svc todo.Service) stocked {
	t.Helper()
	var s stocked
	s.groceries = mustCreateCollection(t, svc, "Groceries")
	s.work = mustCreateCollection(t, svc, "Work")
	s.done = doneColumn(t, svc, s.groceries.ID)
	s.store = mustAddColumn(t, svc, s.groceries.ID, "Store", todo.TypeText)
	s.qty = mustAddColumn(t, svc, s.groceries.ID, "Qty", todo.TypeNumber)
	milk, err := svc.CreateTask(t.Context(), todo.Task{CollectionID: s.groceries.ID, Title: "Milk", Values: map[todo.ColumnID]todo.Value{
		s.store.ID: todo.Text("Aldi"), s.qty.ID: todo.Number(2),
	}}, todo.QueryOptions{})
	if err != nil {
		t.Fatal(err)
	}
	s.milk = milk
	s.view = mustSaveView(t, svc, todo.View{Name: "Groceries", Type: todo.ViewChecklist, Collection: s.groceries.ID})
	mustSaveView(t, svc, todo.View{Name: "Shopping", Type: todo.ViewTable, Collection: s.groceries.ID})
	everything := mustSaveView(t, svc, todo.View{Name: "Everything", Type: todo.ViewTable, Collection: s.groceries.ID})
	mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.Split{
		Dir: todo.LeftRight, Ratio: 0.5, A: todo.WidgetNode{ViewID: s.view.ID}, B: todo.WidgetNode{ViewID: everything.ID},
	}})
	mustSaveCanvas(t, svc, todo.Canvas{Name: "Work", Root: todo.WidgetNode{ViewID: everything.ID}})
	return s
}

// startStocked starts the app over arrangeStocked and opens the
// Groceries collection's settings with C.
func startStocked(t *testing.T) (*harness, stocked) {
	t.Helper()
	svc := localtest.New(t)
	s := arrangeStocked(t, svc)
	h := start(t, svc, 120, 40)
	h.press("C")
	return h, s
}

// columns returns the collection's columns as the service has them.
func (h *harness) columns(id todo.CollectionID) []todo.Column {
	h.t.Helper()
	cols, err := h.svc.ListColumns(h.t.Context(), id)
	if err != nil {
		h.t.Fatalf("ListColumns: %v", err)
	}
	return cols
}

// wantPage fails the test unless the settings page titled title (the
// collection's name) reads want, whitespace collapsed: all of it,
// scrolled through.
func (h *harness) wantPage(name, want string) {
	h.t.Helper()
	if got := h.modalAll(name + " · collection settings"); got != want {
		h.t.Errorf("collection settings read\n%q\nwant\n%q\n%s", got, want, h.screen())
	}
}

func TestGoldenCollectionSettings(t *testing.T) {
	golden(t, "collection-settings", func(t *testing.T, svc todo.Service) { arrangeStocked(t, svc) }, func(h *harness) {
		h.press("C", "down")
	})
}

func TestCollectionSettingsShowsCollection(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := startStocked(t)
		h.wantPage("Groceries", "› Name Groceries Tasks Browse tasks › Done when Done "+
			"VIEWS Groceries Checklist Main Shopping Table unused Everything Table Main, Work + New view… "+
			"COLUMNS Aa Title built-in ◷ Created built-in ◷ Updated built-in Aa Notes built-in ☑ Done Checkbox Aa Store Text # Qty Number + New column… "+
			"NEW TASKS START WITH ☑ Done [ ] Aa Store empty # Qty empty Aa Notes empty")
		// The hints are in the footer, as every overlay's are.
		h.wantFooter("enter rename · / search · esc close · ? help")
		h.press("esc")
		h.noScreen("collection settings")
	})
}

func TestCollectionSettingsBuiltInsOnlyRename(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startStocked(t)
		// Down from Name is "Browse tasks", then "Done when", the views and
		// "+ New view…", then Title, which can only be renamed.
		h.press("down")
		if got := h.modal("Groceries · collection settings"); !strings.Contains(got, "› Tasks Browse tasks ›") || !strings.Contains(h.footer(), "enter browse · / search · esc close") {
			t.Errorf("on Browse tasks, page reads %q", got)
		}
		h.press("down", "down", "down", "down", "down", "down")
		if got := h.modal("Groceries · collection settings"); !strings.Contains(got, "› Aa Title built-in") || !strings.Contains(h.footer(), "enter rename · a new column · / search · esc close") {
			t.Errorf("on Title, page reads %q", got)
		}
		h.press("t", "d")
		h.noScreen("Confirm", "Multi-select")
		if got := h.columns(s.groceries.ID); !reflect.DeepEqual(got, []todo.Column{s.done, s.store, s.qty}) {
			t.Errorf("columns = %+v, want them unchanged", got)
		}

		h.press("enter", "ctrl+w")
		h.typeText("Item")
		h.press("enter")
		h.wantScreen("Aa  Item")
		if got := mustListCollections(t, h.svc)[0].TitleName; got != "Item" {
			t.Errorf("TitleName = %q, want Item", got)
		}
		// Taken names are refused, and the field stays open.
		h.press("enter", "ctrl+w")
		h.typeText("store")
		h.press("enter")
		h.wantScreen("already exists")
		h.press("esc")

		// Created and Updated, below it, can only be renamed too.
		h.press("down")
		if got := h.modal("Groceries · collection settings"); !strings.Contains(got, "› ◷ Created built-in") || !strings.Contains(h.footer(), "enter rename · a new column · / search · esc close") {
			t.Errorf("on Created, page reads %q", got)
		}
		h.press("t", "d")
		h.noScreen("Confirm", "Multi-select")
		h.press("enter", "ctrl+w")
		h.typeText("Added")
		h.press("enter")
		h.wantScreen("◷   Added")
		if got := mustListCollections(t, h.svc)[0].CreatedName; got != "Added" {
			t.Errorf("CreatedName = %q, want Added", got)
		}
		h.press("down")
		h.wantScreen("› ◷   Updated")

		// So can the body, Notes, below them.
		h.press("down")
		if got := h.modal("Groceries · collection settings"); !strings.Contains(got, "› Aa Notes built-in") || !strings.Contains(h.footer(), "enter rename · a new column · / search · esc close") {
			t.Errorf("on Notes, page reads %q", got)
		}
		h.press("t", "d")
		h.noScreen("Confirm", "Multi-select")
		h.press("enter", "ctrl+w")
		h.typeText("Details")
		h.press("enter")
		h.wantScreen("Aa  Details")
		if got := mustListCollections(t, h.svc)[0].BodyName; got != "Details" {
			t.Errorf("BodyName = %q, want Details", got)
		}

		// Done is an ordinary column: it has a type and can be deleted.
		h.press("down")
		if got := h.modal("Groceries · collection settings"); !strings.Contains(h.footer(), "enter rename · t type · d delete · a new column · / search · esc close") {
			t.Errorf("on Done, hints read %q", got)
		}
		h.press("d")
		h.wantConfirm(`Delete column "Done"? It goes to the Trash. No task in Groceries has a value in it.`)
		h.press("y")
		if got := h.columns(s.groceries.ID); !reflect.DeepEqual(got, []todo.Column{s.store, s.qty}) {
			t.Errorf("columns = %+v, want Store and Qty", got)
		}
	})
}

func TestCollectionSettingsRenameCollection(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startStocked(t)
		h.press("enter", "ctrl+w")
		h.typeText("Food")
		h.press("enter")
		h.wantScreen("Food · collection settings")
		if got := mustListCollections(t, h.svc)[0].Name; got != "Food" {
			t.Errorf("collection named %q, want Food", got)
		}
		// Views keep their names.
		if got := h.view(s.view.ID).Name; got != "Groceries" {
			t.Errorf("view renamed to %q", got)
		}
	})
}

func TestCollectionSettingsRenameColumn(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startStocked(t)
		h.press("down", "down", "down", "down", "down", "down", "down", "down", "down", "down", "down", "down", "enter", "ctrl+w")
		h.typeText("Shop")
		h.press("enter")
		want := s.store
		want.Name = "Shop"
		if got := h.columns(s.groceries.ID); !reflect.DeepEqual(got, []todo.Column{s.done, want, s.qty}) {
			t.Errorf("columns = %+v", got)
		}
		h.wantScreen("Aa  Shop")
	})
}

func TestCollectionSettingsAddColumn(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startStocked(t)
		h.press("a")
		h.typeText("Due")
		h.press("enter")
		// The types, then for a Date whether it has a time.
		h.wantModal("Groceries · collection settings", "Aa  Text", "#   Number", "◷   Date", "☑   Checkbox", "▾   Select", "≡   Multi-select")
		h.press("down", "down", "enter")
		h.wantScreen("Date only", "Date and time")
		h.press("down", "enter")
		cols := h.columns(s.groceries.ID)
		if len(cols) != 4 || cols[3].Name != "Due" || cols[3].Type != todo.TypeDate || !cols[3].HasTime {
			t.Fatalf("columns = %+v, want a Date column Due with a time", cols)
		}
		h.wantScreen("◷   Due", "Date · with time")
		// The cursor is on the new column.
		if got := h.modal("Groceries · collection settings"); !strings.Contains(got, "› ◷ Due") {
			t.Errorf("page reads %q, want the cursor on Due", got)
		}
	})
}

func TestCollectionSettingsAddSelectColumn(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startStocked(t)
		h.press("a")
		h.typeText("Aisle")
		h.press("enter", "end", "up", "up", "enter")
		// A Select asks for its options at once.
		h.wantScreen("+ New option…")
		h.press("a")
		h.typeText("Dairy")
		h.press("enter", "a")
		h.typeText("Bakery")
		h.press("enter")
		h.press("shift+up", "esc")
		h.noScreen("+ New option…")
		cols := h.columns(s.groceries.ID)
		if len(cols) != 4 {
			t.Fatalf("columns = %+v, want 4", cols)
		}
		want := todo.Column{ID: cols[3].ID, CollectionID: s.groceries.ID, Name: "Aisle", Type: todo.TypeSelect,
			Options: []todo.Option{{ID: 2, Label: "Bakery", Color: todo.ColorGreen}, {ID: 1, Label: "Dairy", Color: todo.ColorBlue}}}
		if !reflect.DeepEqual(cols[3], want) {
			t.Errorf("new column = %+v, want %+v", cols[3], want)
		}
		h.wantScreen("▾   Aisle", "Select · 2 options")

		// o opens the options again; d deletes one after a confirm.
		h.press("o", "d")
		h.wantConfirm(`Delete option "Bakery"? No task has it.`)
		h.press("y")
		if got := h.columns(s.groceries.ID)[3].Options; !reflect.DeepEqual(got, []todo.Option{{ID: 1, Label: "Dairy", Color: todo.ColorBlue}}) {
			t.Errorf("options = %+v, want Dairy", got)
		}
	})
}

func TestCollectionSettingsChangeType(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startStocked(t)
		// Qty: Number to Text, after a warning.
		h.press("down", "down", "down", "down", "down", "down", "down", "down", "down", "down", "down", "down", "down", "t", "up", "enter")
		h.wantConfirm(`Change "Qty" from Number to Text? This deletes its value from 1 task, and filters and sorts on it are removed.`)
		h.press("n")
		if got := h.columns(s.groceries.ID)[2].Type; got != todo.TypeNumber {
			t.Fatalf("after no, Qty is %s", got)
		}
		h.press("t", "up", "enter", "y")
		want := s.qty
		want.Type = todo.TypeText
		if got := h.columns(s.groceries.ID); !reflect.DeepEqual(got, []todo.Column{s.done, s.store, want}) {
			t.Errorf("columns = %+v", got)
		}
		r := h.query(s.view)
		if want := map[todo.ColumnID]todo.Value{s.store.ID: todo.Text("Aldi")}; !reflect.DeepEqual(r.Tasks[0].Values, want) {
			t.Errorf("Milk's values = %v, want %v", r.Tasks[0].Values, want)
		}
		h.wantScreen("Aa  Qty")

		// Choosing the type it has changes nothing.
		h.press("t", "enter")
		h.noScreen("Confirm")
	})
}

// The warnings count the collection's tasks that lose something, and
// say so plainly when none does.
func TestCollectionSettingsLossCounts(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		s := arrangeStocked(t, svc)
		at := mustAddColumnWith(t, svc, todo.Column{CollectionID: s.groceries.ID, Name: "At", Type: todo.TypeDate, HasTime: true})
		mustAddColumnWith(t, svc, todo.Column{CollectionID: s.groceries.ID, Name: "Remind", Type: todo.TypeDate, HasTime: true})
		timed := todo.Date{Time: time.Date(2026, 12, 15, 14, 30, 0, 0, time.UTC), HasTime: true}
		for _, v := range []todo.Value{timed, timed, todo.Date{Time: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)}} {
			if _, err := svc.CreateTask(t.Context(), todo.Task{CollectionID: s.groceries.ID, Title: "Errand", Values: map[todo.ColumnID]todo.Value{at.ID: v}}, todo.QueryOptions{}); err != nil {
				t.Fatal(err)
			}
		}
		h := start(t, svc, 120, 40)
		h.press("C")

		// Done: no task has a value in it.
		h.press("down", "down", "down", "down", "down", "down", "down", "down", "down", "down", "down", "t", "up", "up", "up", "enter")
		h.wantConfirm(`Change "Done" from Checkbox to Text? No task has a value in it, and filters and sorts on it are removed.`)
		h.press("n")

		// At: two of its three dates have a time.
		h.press("down", "down", "down", "t", "enter", "up", "enter")
		h.wantConfirm(`Turn off the time of day in "At"? 2 tasks' dates in it lose their time.`)
		h.press("n", "d")
		h.wantConfirm(`Delete column "At"? It goes to the Trash with its values in 3 tasks in Groceries.`)
		h.press("n")

		// Remind: no task's date in it has a time, so nothing is lost
		// and nothing is asked.
		h.press("down", "t", "enter", "up", "enter")
		h.noScreen("Confirm")
		if got := h.columns(s.groceries.ID)[4].HasTime; got {
			t.Errorf("Remind still has a time of day")
		}
	})
}

func TestCollectionSettingsDeleteColumn(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startStocked(t)
		h.press("down", "down", "down", "down", "down", "down", "down", "down", "down", "down", "down", "down", "d")
		h.wantConfirm(`Delete column "Store"? It goes to the Trash with its value in 1 task in Groceries.`)
		h.press("y")
		if got := h.columns(s.groceries.ID); !reflect.DeepEqual(got, []todo.Column{s.done, s.qty}) {
			t.Errorf("columns = %+v, want Qty only", got)
		}
		h.wantScreen("Groceries · collection settings", `Deleted "Store" · u to undo`)
		h.press("home") // clears the footer
		h.noScreen("Store")
	})
}

func TestCollectionSettingsOfFocusedView(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		s := arrangeStocked(t, svc)
		work := mustSaveView(t, svc, todo.View{Name: "Office", Type: todo.ViewTable, Collection: s.work.ID})
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Office", Root: todo.WidgetNode{ViewID: work.ID}})
		h := start(t, svc, 120, 40)
		h.press("C")
		h.wantScreen("Groceries · collection settings")
		h.press("esc", "]") // next canvas: Work, then Office
		h.press("]")
		h.wantScreen("╭─ Office ─")
		h.press("C")
		h.wantPage("Work", "› Name Work Tasks Browse tasks › Done when Done "+
			"VIEWS Office Table Office + New view… "+
			"COLUMNS Aa Title built-in ◷ Created built-in ◷ Updated built-in Aa Notes built-in ☑ Done Checkbox + New column… "+
			"NEW TASKS START WITH ☑ Done [ ] Aa Notes empty")
	})
}

func TestCollectionSettingsRebindable(t *testing.T) {
	test(t, func(t *testing.T) {
		k, err := keymap.Standard().WithOverrides(map[string][]string{"collection.settings": {"g"}})
		if err != nil {
			t.Fatal(err)
		}
		svc := localtest.New(t)
		arrangeStocked(t, svc)
		h := start(t, svc, 120, 40, tui.WithKeymap(k))
		h.press("C")
		h.noScreen("collection settings")
		h.press("g")
		h.wantScreen("Groceries · collection settings")
	})
}

func TestCollectionSettingsFollowsChanges(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startStocked(t)
		// A column added elsewhere shows up; deleting the collection
		// closes the page.
		mustAddColumn(t, h.svc, s.groceries.ID, "Price", todo.TypeNumber)
		h.settle()
		h.wantModal("Groceries · collection settings", "#   Price")
		if err := h.svc.DeleteCollection(t.Context(), s.groceries.ID); err != nil {
			t.Fatal(err)
		}
		h.settle()
		h.noScreen("collection settings")
	})
}

// startFourViews opens the settings of the collection Home on its views One to
// Four, the cursor on the first. They are on no canvas, and the views of another
// collection were made among them.
func startFourViews(t *testing.T, svc todo.Service) (*harness, []todo.View) {
	t.Helper()
	home, work := mustCreateCollection(t, svc, "Home"), mustCreateCollection(t, svc, "Work")
	var views []todo.View
	for _, name := range []string{"One", "Two", "Three", "Four"} {
		views = append(views, mustSaveView(t, svc, todo.View{Name: name, Type: todo.ViewTable, Collection: home.ID}))
		mustSaveView(t, svc, todo.View{Name: "Work " + name, Type: todo.ViewTable, Collection: work.ID})
	}
	h := start(t, svc, 120, 24)
	h.press("M", "enter")
	h.toRow("One")
	return h, views
}

// wantViews checks the order of the views that the page shows, the cursor's row
// marked.
func (h *harness) wantViews(want string) {
	h.t.Helper()
	_, got, _ := strings.Cut(h.modal("Home · collection settings"), "VIEWS ")
	got, _, _ = strings.Cut(got, "+ New view…")
	got = strings.TrimSuffix(strings.TrimSpace(strings.ReplaceAll(got, " Table unused", "")), " ›")
	if got != want {
		h.t.Errorf("the page has the views %q, want %q:\n%s", got, want, h.screen())
	}
}

// wantSavedViews checks the saved order of Home's views, and that Work's have
// kept theirs.
func wantSavedViews(t *testing.T, svc todo.Service, want string) {
	t.Helper()
	var home, work []string
	for _, v := range mustListViews(t, svc) {
		if name, ok := strings.CutPrefix(v.Name, "Work "); ok {
			work = append(work, name)
		} else {
			home = append(home, v.Name)
		}
	}
	if got := strings.Join(home, " "); got != want {
		t.Errorf("saved order = %q, want %q", got, want)
	}
	if got := strings.Join(work, " "); got != "One Two Three Four" {
		t.Errorf("Work's views are in the order %q, want it unchanged", got)
	}
}

func TestCollectionSettingsMovesViews(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		h, views := startFourViews(t, svc)
		h.wantScreen("a new view · / search · shift+up move · esc close")

		// The cursor goes with the view, which never leaves its section.
		h.press("down", "shift+up")
		h.wantViews("› Two One Three Four")
		h.press("shift+up")
		h.wantViews("› Two One Three Four")
		wantSavedViews(t, svc, "Two One Three Four")
		h.press("shift+down", "shift+down", "shift+down", "shift+down")
		h.wantViews("One Three Four › Two")
		wantSavedViews(t, svc, "One Three Four Two")

		// The rows around the views stay where they are.
		h.press("down", "shift+up", "down", "shift+up")
		h.press("home", "down", "down", "shift+down")
		h.wantViews("One Three Four Two")
		wantSavedViews(t, svc, "One Three Four Two")

		// While a search hides some, a view moves past the next that shows,
		// and at the last of those stays.
		h.press("/")
		h.typeText("o")
		h.press("enter", "home")
		h.toRow("One")
		h.press("shift+down")
		h.wantViews("Four › One Two")
		wantSavedViews(t, svc, "Three Four One Two")
		h.press("shift+down", "shift+down")
		h.wantViews("Four Two › One")
		wantSavedViews(t, svc, "Three Four Two One")
		h.press("shift+up", "shift+up", "shift+up")
		h.wantViews("› One Four Two")
		wantSavedViews(t, svc, "Three One Four Two")
		h.press("esc")
		h.wantViews("Three › One Four Two")

		// A locked view moves like any other.
		if err := svc.LockView(t.Context(), views[0].ID, true); err != nil {
			t.Fatal(err)
		}
		h.settle()
		h.wantScreen("shift+up move")
		h.press("shift+up")
		wantSavedViews(t, svc, "One Three Four Two")
	})
}

// Every list of a collection's views has their order, and follows a move made
// elsewhere, the cursor staying on its row.
func TestViewsMovedElsewhere(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		h, views := startFourViews(t, svc)
		move := func(v, before int) {
			t.Helper()
			if err := svc.MoveView(t.Context(), views[v].ID, views[before].ID); err != nil {
				t.Fatal(err)
			}
			h.settle()
		}
		h.press("down")
		move(3, 0)
		h.wantViews("Four One › Two Three")
		move(1, 3)
		h.wantViews("› Two Four One Three")

		// The empty widget.
		h.press("esc", "esc", "home", "enter")
		h.wantScreen("Choose a view of Home")
		h.wantInOrder("› Two ", "Four ", "One ", "Three ", "+ New view…")
		move(0, 1)
		h.wantInOrder("One ", "› Two ", "Four ", "Three ", "+ New view…")

		h.press(":")
		h.typeText("show view")
		h.wantInOrder("Show view: One", "Show view: Two", "Show view: Four", "Show view: Three")
		move(2, 0)
		h.wantInOrder("Show view: Three", "Show view: One", "Show view: Two", "Show view: Four")
	})
}

// heldViewMoves is heldMoves for views.
type heldViewMoves struct {
	todo.Service
	release chan error
}

func (s *heldViewMoves) MoveView(ctx context.Context, id, before todo.ViewID) error {
	select {
	case err := <-s.release:
		if err != nil {
			return err
		}
	case <-ctx.Done():
		return ctx.Err()
	}
	return s.Service.MoveView(ctx, id, before)
}

// Moves show at once, whatever is read meanwhile, and are saved in turn, with
// the page closed too.
func TestViewMovesFasterThanTheyAreSaved(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := &heldViewMoves{Service: localtest.New(t), release: make(chan error)}
		h, views := startFourViews(t, svc)
		release := func(err error) {
			t.Helper()
			svc.release <- err
			h.settle()
		}
		h.press("shift+down", "shift+down", "shift+down")
		h.wantViews("Two Three Four › One")
		mustSaveView(t, svc, todo.View{Name: "Five", Type: todo.ViewTable, Collection: views[0].Collection}) // the page is read again
		h.settle()
		h.wantViews("Two Three Four › One")
		release(nil)
		h.wantViews("Two Three Four › One")
		release(nil)
		h.wantViews("Two Three Four Five › One")
		wantSavedViews(t, svc, "Two Three Four Five One")

		// One that can't be saved takes those after it back too.
		h.press("shift+up", "shift+up")
		h.wantViews("Two Three › One Four Five")
		release(errors.New("no more room"))
		h.wantScreen("moving view: no more room")
		h.wantViews("Two Three Four Five › One")

		h.press("shift+up", "shift+up", "esc")
		h.wantScreen("─ Collections ─")
		release(nil)
		release(nil)
		wantSavedViews(t, svc, "Two Three One Four Five")
		h.press("enter", "home")
		h.toRow("One")
		h.press("shift+up", "esc", "esc")
		release(errors.New("no more room"))
		h.wantScreen("moving view: no more room")
	})
}

// A move that can't be saved for want of the server goes back.
func TestViewMoveWithoutServer(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		r := newRemote(svc)
		h, _ := startFourViews(t, r)
		r.cutNext(cutBefore)
		h.press("shift+down")
		h.wantViews("› One Two Three Four")
		wantSavedViews(t, svc, "One Two Three Four")
	})
}

// A view deleted while moves wait to be saved is left out of them: what was to
// go before it goes before the next one, and a move of its own isn't saved.
func TestViewDeletedWhileMovesWait(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := &heldViewMoves{Service: localtest.New(t), release: make(chan error)}
		h, _ := startFourViews(t, svc)
		release := func() {
			t.Helper()
			svc.release <- nil
			h.settle()
		}
		h.press("shift+down", "shift+down") // before Three, and then before Four
		h.press("down", "d")
		h.wantViews("Two Three One")
		release()
		release()
		h.wantViews("Two Three One")
		wantSavedViews(t, svc, "Two Three One")

		h.press("up", "up", "shift+up")          // Three
		h.press("down", "down", "shift+up", "d") // One, before Two
		h.wantViews("Three › Two")
		release()
		h.wantViews("Three › Two")
		wantSavedViews(t, svc, "Three Two")
		h.noScreen("moving view", "in the Trash and")
	})
}
