package tui_test

import (
	"fmt"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/tuitest"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// sizes are the terminal sizes golden snapshots are taken at.
var sizes = []struct{ w, h int }{{80, 24}, {120, 40}}

// golden snapshots the screen of a fresh app at each size, after arrange
// prepares the service and act drives the app.
func golden(t *testing.T, name string, arrange func(t *testing.T, svc todo.Service), act func(h *harness)) {
	t.Helper()
	goldenWith(t, name, nil, arrange, act)
}

// goldenWith is golden for an app started with opts.
func goldenWith(t *testing.T, name string, opts []tui.Option, arrange func(t *testing.T, svc todo.Service), act func(h *harness)) {
	t.Helper()
	for _, size := range sizes {
		t.Run(fmt.Sprintf("%dx%d", size.w, size.h), func(t *testing.T) {
			test(t, func(t *testing.T) {
				svc := localtest.New(t)
				if arrange != nil {
					arrange(t, svc)
				}
				h := start(t, svc, size.w, size.h, append([]tui.Option{tui.WithTableLines(widget.LinesFitted)}, opts...)...)
				if act != nil {
					act(h)
				}
				tuitest.Golden(t, fmt.Sprintf("%s-%dx%d", name, size.w, size.h), h.m.View().Content)
			})
		})
	}
}

func TestGoldenFirstRun(t *testing.T) {
	// An empty Inbox checklist, on the canvas created at first run.
	golden(t, "first-run", nil, nil)
}

// arrangeEmptyWidget saves Main holding one empty widget, so the app
// opens to an empty widget instead of creating the Inbox.
func arrangeEmptyWidget(t *testing.T, svc todo.Service) {
	t.Helper()
	mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{}})
}

func TestGoldenNamingCollection(t *testing.T) {
	golden(t, "naming-collection", arrangeEmptyWidget, func(h *harness) {
		h.press("enter") // + New collection…
		h.typeText("Groceries")
	})
}

func TestGoldenNewViewCollection(t *testing.T) {
	// The collections, each with its view count, then "+ New
	// collection…".
	golden(t, "new-view-collection", func(t *testing.T, svc todo.Service) {
		mustCreateCollection(t, svc, "Home")
		work := mustCreateCollection(t, svc, "Work")
		mustSaveView(t, svc, todo.View{Name: "Work", Type: todo.ViewChecklist, Collection: work.ID})
	}, func(h *harness) {
		h.press("down")
	})
}

func TestGoldenEmptyChecklist(t *testing.T) {
	golden(t, "empty-checklist", arrangeEmptyWidget, func(h *harness) {
		h.press("enter")
		h.typeText("Groceries")
		h.press("enter", "enter")
	})
}

func TestGoldenChecklist(t *testing.T) {
	golden(t, "checklist", func(t *testing.T, svc todo.Service) {
		c := mustCreateCollection(t, svc, "Groceries")
		done := doneColumn(t, svc, c.ID)
		for _, task := range []todo.Task{{Title: "Milk"}, {Title: "Eggs", Values: checked(done)}, {Title: "Bread"}} {
			task.CollectionID = c.ID
			if _, err := svc.CreateTask(t.Context(), task, todo.QueryOptions{}); err != nil {
				t.Fatal(err)
			}
		}
		v := mustSaveView(t, svc, todo.View{Name: "Groceries", Type: todo.ViewChecklist, Collection: c.ID})
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: v.ID}})
	}, nil)
}

func TestGoldenEmptyCanvas(t *testing.T) {
	golden(t, "empty-canvas", func(t *testing.T, svc todo.Service) {
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Main"})
	}, nil)
}

func TestGoldenViewList(t *testing.T) {
	// A collection's views, chosen in an empty widget.
	golden(t, "view-list", func(t *testing.T, svc todo.Service) {
		home := mustCreateCollection(t, svc, "Home")
		mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewChecklist, Collection: home.ID})
		mustSaveView(t, svc, todo.View{Name: "Chores board", Type: todo.ViewTable, Collection: home.ID})
	}, func(h *harness) {
		h.press("enter")
	})
}

func TestFirstRunOpensInbox(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		h := start(t, svc, 80, 24)

		collections := mustListCollections(t, svc)
		if len(collections) != 1 || collections[0].Name != "Inbox" {
			t.Fatalf("after first run, collections = %+v, want only Inbox", collections)
		}
		views := mustListViews(t, svc)
		want := todo.View{ID: views[0].ID, Name: "Inbox", Type: todo.ViewChecklist, Collection: collections[0].ID,
			Check: todo.Check{Column: doneColumn(t, svc, collections[0].ID).ID}}
		if len(views) != 1 || !reflect.DeepEqual(views[0], want) {
			t.Fatalf("after first run, views = %+v, want only %+v", views, want)
		}
		canvases := mustListCanvases(t, svc)
		if len(canvases) != 1 || canvases[0].Name != "Main" || !reflect.DeepEqual(canvases[0].Root, todo.WidgetNode{ViewID: want.ID}) {
			t.Fatalf("after first run, canvases = %+v, want only Main showing Inbox", canvases)
		}
		h.wantScreen("╭─ Inbox ─", "0 tasks", "Nothing here yet", "press a to add your first task", "◆ Main", "a add task", "? help")

		// The user can start typing at once.
		h.press("a")
		h.typeText("Call the plumber")
		h.press("enter")
		h.wantTasks(views[0], "Call the plumber")
	})
}

// TestFirstRunAfterAdd opens the app where `todomux add` made what a first
// launch makes, and added a task.
func TestFirstRunAfterAdd(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		if _, err := todo.CreateFirstCanvas(t.Context(), svc); err != nil {
			t.Fatal(err)
		}
		inbox := mustListCollections(t, svc)[0]
		if _, err := svc.CreateTask(t.Context(), todo.Task{CollectionID: inbox.ID, Title: "Buy milk"}, todo.QueryOptions{}); err != nil {
			t.Fatal(err)
		}
		h := start(t, svc, 80, 24)

		h.wantScreen("╭─ Inbox ─", "Buy milk", "◆ Main")
		if c, v, n := len(mustListCollections(t, svc)), len(mustListViews(t, svc)), len(mustListCanvases(t, svc)); c != 1 || v != 1 || n != 1 {
			t.Errorf("after opening the app there are %d collections, %d views and %d canvases, want one of each", c, v, n)
		}
	})
}

func TestFirstRunOnlyOnAFreshDatabase(t *testing.T) {
	test(t, func(t *testing.T) {
		// A collection made from the CLI, but no canvas yet: Main opens
		// with an empty widget, and no Inbox is made.
		svc := localtest.New(t)
		mustCreateCollection(t, svc, "Work")
		h := start(t, svc, 80, 24)

		if n := len(mustListCollections(t, svc)); n != 1 {
			t.Errorf("%d collections exist, want only Work", n)
		}
		if root := mustListCanvases(t, svc)[0].Root; !reflect.DeepEqual(root, todo.WidgetNode{}) {
			t.Errorf("canvas root = %+v, want an empty widget", root)
		}
		h.wantScreen("Choose a collection", "› Work   0 views")
	})
}

func TestNewCollectionFromEmptyWidget(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeEmptyWidget(t, svc)
		h := start(t, svc, 80, 24)

		// A collection first: a new one asks for its name, then goes
		// straight to its first view's type.
		h.wantScreen("Choose a collection", "› + New collection…", "enter new collection")
		h.press("enter")
		h.wantScreen("New collection", "Name:", "enter save · esc cancel")
		h.typeText("Groceries")
		h.wantScreen("Name: Groceries")
		h.press("enter")
		h.wantScreen("New view of Groceries: choose a type", "› Checklist", "Table", "Number", "enter select · esc back")
		if got := mustListCollections(t, svc); len(got) != 1 || got[0].Name != "Groceries" {
			t.Fatalf("collections = %+v, want Groceries made", got)
		}
		h.press("down", "enter")

		collections := mustListCollections(t, svc)
		if len(collections) != 1 || collections[0].Name != "Groceries" {
			t.Fatalf("collections = %+v, want only Groceries", collections)
		}
		views := mustListViews(t, svc)
		want := todo.View{ID: views[0].ID, Name: "Groceries Table", Type: todo.ViewTable, Collection: collections[0].ID,
			Check: todo.Check{Column: doneColumn(t, svc, collections[0].ID).ID}}
		if len(views) != 1 || !reflect.DeepEqual(views[0], want) {
			t.Fatalf("views = %+v, want only %+v", views, want)
		}
		canvases := mustListCanvases(t, svc)
		if len(canvases) != 1 || !reflect.DeepEqual(canvases[0].Root, todo.WidgetNode{ViewID: want.ID}) {
			t.Fatalf("canvases = %+v, want Main showing view %d", canvases, want.ID)
		}
		h.wantScreen("╭─ Groceries Table ─", "0 tasks")
		h.noScreen("Empty widget")
	})
}

func TestRestartShowsSavedCanvas(t *testing.T) {
	test(t, func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "todomux.db")
		h := start(t, localtest.Open(t, path), 80, 24)
		h.press("a")
		h.typeText("Milk")
		h.press("enter", "esc", "q")
		if !h.quit {
			t.Fatal("q did not quit")
		}
		before := h.screen()

		restarted := start(t, localtest.Open(t, path), 80, 24)
		if got := restarted.screen(); got != before {
			t.Errorf("after restart the screen is\n%s\nwant\n%s", got, before)
		}
		restarted.wantScreen("╭─ Inbox ─", "1 task", "Milk")
		if n := len(mustListCanvases(t, restarted.svc)); n != 1 {
			t.Errorf("after restart, %d canvases exist, want 1", n)
		}
		if n := len(mustListCollections(t, restarted.svc)); n != 1 {
			t.Errorf("after restart, %d collections exist, want only Inbox", n)
		}
	})
}

func TestChecklistListsTasksInCreationOrder(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		c := mustCreateCollection(t, svc, "Groceries")
		v := mustSaveView(t, svc, todo.View{Name: "Groceries", Type: todo.ViewChecklist, Collection: c.ID})
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: v.ID}})
		for _, title := range []string{"Milk", "Eggs"} {
			if _, err := svc.CreateTask(t.Context(), todo.Task{CollectionID: c.ID, Title: title}, todo.QueryOptions{}); err != nil {
				t.Fatal(err)
			}
		}
		h := start(t, svc, 80, 24)
		h.wantScreen("2 tasks", "[ ] Milk\n [ ] Eggs")
	})
}

func TestAssignExistingView(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		home := mustCreateCollection(t, svc, "Home")
		mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewChecklist, Collection: home.ID})
		chores := mustSaveView(t, svc, todo.View{Name: "Chores", Type: todo.ViewChecklist, Collection: home.ID})
		h := start(t, svc, 80, 24)

		h.wantScreen("Choose a collection", "› Home   2 views", "+ New collection…")
		h.press("enter")
		h.wantScreen("Choose a view of Home", "› Home     Checklist", "Chores   Checklist", "+ New view…")
		h.press("down", "enter")
		if root := mustListCanvases(t, svc)[0].Root; !reflect.DeepEqual(root, todo.WidgetNode{ViewID: chores.ID}) {
			t.Errorf("canvas root = %+v, want a widget showing Chores", root)
		}
		h.wantScreen("╭─ Chores ─", "0 tasks")
	})
}

func TestNamingKeys(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeEmptyWidget(t, svc)
		h := start(t, svc, 80, 24)
		h.press("enter")

		// Printable keys are text while naming, even quit and help.
		h.typeText("big shop q?")
		h.wantScreen("Name: big shop q?")
		if h.quit {
			t.Fatal("q quit while typing a name")
		}

		// ctrl+w deletes a word; backspace a character.
		h.press("ctrl+w", "backspace")
		h.wantScreen("Name: big sho")

		// An empty name doesn't save.
		h.press("ctrl+w", "ctrl+w", "enter")
		h.wantScreen("New collection")
		if n := len(mustListCollections(t, svc)); n != 0 {
			t.Errorf("saving an empty name created %d collections", n)
		}

		// esc goes back to the list of collections without creating anything.
		h.typeText("Groceries")
		h.press("esc")
		h.wantScreen("Choose a collection", "› + New collection…")
		if n := len(mustListCollections(t, svc)); n != 0 {
			t.Errorf("esc created %d collections", n)
		}
	})
}

func TestDuplicateCollectionName(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		mustCreateCollection(t, svc, "Groceries")
		h := start(t, svc, 120, 24)
		h.wantScreen("› Groceries   0 views")
		h.press("down", "enter")
		h.typeText("groceries")
		h.press("enter")

		h.wantScreen("already exists", "Name: groceries")
		if n := len(mustListViews(t, svc)); n != 0 {
			t.Errorf("a failed create saved %d views", n)
		}
		// The next key clears the message.
		h.press("backspace")
		h.noScreen("already exists")
	})
}

func TestViewNameTakenGetsSuffix(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		home := mustCreateCollection(t, svc, "Home")
		mustSaveView(t, svc, todo.View{Name: "Work", Type: todo.ViewChecklist, Collection: home.ID})
		h := start(t, svc, 80, 24)
		h.press("end", "enter")
		h.typeText("Work")
		h.press("enter", "enter")

		views := mustListViews(t, svc)
		if len(views) != 2 || views[1].Name != "Work 2" {
			t.Fatalf("views = %+v, want a new view named Work 2", views)
		}
		h.wantScreen("╭─ Work 2 ─", "0 tasks")
	})
}

func TestQuit(t *testing.T) {
	for _, key := range []string{"q", "ctrl+c"} {
		t.Run(key, func(t *testing.T) {
			test(t, func(t *testing.T) {
				h := start(t, localtest.New(t), 80, 24)
				h.press(key)
				if !h.quit {
					t.Errorf("%s did not quit", key)
				}
			})
		})
	}
	t.Run("ctrl+c while typing", func(t *testing.T) {
		test(t, func(t *testing.T) {
			h := start(t, localtest.New(t), 80, 24)
			h.press("a")
			h.typeText("Milk")
			h.press("ctrl+c")
			if h.quit {
				t.Fatal("ctrl+c quit while typing a task")
			}
			h.wantScreen("Nothing here yet")
		})
	})
}

func TestEscNeverQuits(t *testing.T) {
	test(t, func(t *testing.T) {
		h := start(t, localtest.New(t), 80, 24)
		h.press("esc", "esc")
		if h.quit {
			t.Error("esc quit")
		}
		h.wantScreen("Nothing here yet")
	})
}

func TestPendingPrefix(t *testing.T) {
	test(t, func(t *testing.T) {
		h := start(t, localtest.New(t), 80, 24)
		h.press("ctrl+w")
		h.wantScreen("ctrl+w …")

		// esc clears the pending prefix, and the key after it is dropped
		// rather than acted on.
		h.press("esc")
		h.noScreen("ctrl+w …")
		h.press("ctrl+w", "q")
		if h.quit {
			t.Error("q after the prefix quit")
		}
		h.noScreen("ctrl+w …")
	})
}

func mustCreateCollection(t *testing.T, svc todo.Service, name string) todo.Collection {
	t.Helper()
	c, err := svc.CreateCollection(t.Context(), name)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// doneColumn returns the Done column a new collection starts with.
func doneColumn(t *testing.T, svc todo.Service, id todo.CollectionID) todo.Column {
	t.Helper()
	cols, err := svc.ListColumns(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cols {
		if c.Name == todo.DoneColumn {
			return c
		}
	}
	t.Fatalf("collection %d has no Done column", id)
	return todo.Column{}
}

// checked returns the values of a task checked in column c.
func checked(c todo.Column) map[todo.ColumnID]todo.Value {
	return map[todo.ColumnID]todo.Value{c.ID: todo.Checkbox(true)}
}

func mustSaveView(t *testing.T, svc todo.Service, v todo.View) todo.View {
	t.Helper()
	saved, err := svc.SaveView(t.Context(), v)
	if err != nil {
		t.Fatal(err)
	}
	return saved
}

func mustSaveCanvas(t *testing.T, svc todo.Service, c todo.Canvas) todo.Canvas {
	t.Helper()
	saved, err := svc.SaveCanvas(t.Context(), c)
	if err != nil {
		t.Fatal(err)
	}
	return saved
}

func mustListCollections(t *testing.T, svc todo.Service) []todo.Collection {
	t.Helper()
	cs, err := svc.ListCollections(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return cs
}

func mustListViews(t *testing.T, svc todo.Service) []todo.View {
	t.Helper()
	vs, err := svc.ListViews(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return vs
}

func mustListCanvases(t *testing.T, svc todo.Service) []todo.Canvas {
	t.Helper()
	cs, err := svc.ListCanvases(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return cs
}

func TestEmptyWidgetCollectionThenView(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		home := mustCreateCollection(t, svc, "Home")
		mustCreateCollection(t, svc, "Spare")
		work := mustCreateCollection(t, svc, "Work")
		mustSaveView(t, svc, todo.View{Name: "Work board", Type: todo.ViewTable, Collection: work.ID})
		mustSaveView(t, svc, todo.View{Name: "Chores", Type: todo.ViewChecklist, Collection: home.ID})
		mustSaveView(t, svc, todo.View{Name: "Errands", Type: todo.ViewNumber, Collection: home.ID})
		h := start(t, svc, 80, 24)

		// Every collection, in the collections' order, with its view
		// count; one with no views too.
		for y, want := range []string{
			"Choose a collection",
			"",
			"› Home    2 views",
			"  Spare   0 views",
			"  Work    1 view",
			"  + New collection…",
		} {
			h.wantLine(y+1, want)
		}

		// Then the chosen collection's views, with their types.
		h.press("enter")
		for y, want := range []string{
			"Choose a view of Home",
			"",
			"› Chores    Checklist",
			"  Errands   Number",
			"  + New view…",
		} {
			h.wantLine(y+1, want)
		}
		h.noScreen("Work board")

		// esc goes back to the collections, the cursor where it was.
		h.press("esc", "end", "up")
		h.wantScreen("› Work ")
		h.press("enter")
		h.wantScreen("Choose a view of Work", "› Work board   Table")
		h.press("home", "up")
		h.wantScreen("› Work board")
	})
}

func TestClickEmptyWidgetMenu(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		home := mustCreateCollection(t, svc, "Home")
		mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewChecklist, Collection: home.ID})
		chores := mustSaveView(t, svc, todo.View{Name: "Chores", Type: todo.ViewChecklist, Collection: home.ID})
		h := start(t, svc, 80, 24)

		// Screen rows: the title bar, the heading, a blank line, then the
		// list. A click moves the cursor; a click below the list does
		// nothing.
		h.click(5, 4)
		h.wantScreen("› + New collection…")
		h.click(5, 9)
		h.wantScreen("› + New collection…")
		h.click(5, 3)
		h.wantScreen("› Home ")
		h.press("enter")
		// The views: Home, Chores, + New view….
		h.click(5, 4)
		h.wantScreen("› Chores")
		h.press("enter")
		if root := mustListCanvases(t, svc)[0].Root; !reflect.DeepEqual(root, todo.WidgetNode{ViewID: chores.ID}) {
			t.Errorf("canvas root = %+v, want a widget showing Chores", root)
		}
	})
}
