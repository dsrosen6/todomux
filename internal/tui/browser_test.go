package tui_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
)

// hidden is arrangeStocked with Qty hidden in every view and a second
// task, Bread, that every view's filter leaves out.
type hidden struct {
	stocked
	bread todo.Task
	views []todo.View
}

func arrangeHidden(t *testing.T, svc todo.Service) hidden {
	t.Helper()
	h := hidden{stocked: arrangeStocked(t, svc)}
	h.bread = mustCreateTask(t, svc, h.groceries.ID, "Bread")
	views, err := svc.ListViews(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range views {
		v.Columns = []todo.ColumnEntry{{Column: h.qty.ID, Hidden: true}}
		v.Filter = todo.Filter{Conditions: []todo.Condition{{Column: todo.TitleColumnID, Op: todo.OpIsNot, Text: "Bread"}}}
		h.views = append(h.views, mustSaveView(t, svc, v))
	}
	return h
}

// startBrowser starts the app at 120×40 over arrangeHidden and opens
// Groceries' browser from its Collection settings.
func startBrowser(t *testing.T) (*harness, hidden) {
	t.Helper()
	svc := localtest.New(t)
	s := arrangeHidden(t, svc)
	h := start(t, svc, 120, 40)
	h.press("C", "down", "enter")
	return h, s
}

// browser returns the browser's text, as [harness.modal] reads it.
func (h *harness) browser() string {
	return h.modal("Groceries · all tasks")
}

func TestGoldenCollectionBrowser(t *testing.T) {
	golden(t, "collection-browser", func(t *testing.T, svc todo.Service) { arrangeHidden(t, svc) }, func(h *harness) {
		h.press("C", "down", "enter")
	})
}

func TestCollectionBrowserShowsEveryTask(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := startBrowser(t)
		// Bread, which no view shows, and Qty, which every view hides;
		// Created and Updated, but not Notes.
		h.wantScreen("╭─ Groceries · all tasks ", " 2 tasks ─╮",
			"│  Title                │ Done │ Store │ Qty │ Created          │ Updated ",
			"│  Milk                 │ [ ]  │ Aldi  │   2 │ ",
			"│  Bread                │ [ ]  │       │     │ ",
			"esc back")
		h.noScreen("Notes")

		// esc goes back to Collection settings, and esc again closes it.
		h.press("esc")
		if h.browser() != "" {
			t.Error("esc left the browser open")
		}
		h.wantScreen("Groceries · collection settings", "› Tasks       Browse tasks")
		h.press("esc")
		h.noScreen("collection settings")
	})
}

func TestCollectionBrowserLayoutIsFixed(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startBrowser(t)
		for _, key := range []string{">", "<", "=", "v"} {
			h.press(key)
			h.wantScreen("the collection browser's layout is fixed")
			h.wantScreen("╭─ Groceries · all tasks ")
		}
		// The column menu keeps only the collection's items.
		h.press("right", "right", "m")
		h.wantScreen("Add column", "Rename column", "Delete column")
		h.noScreen("Sort ascending", "Pin up to here", "Move left", "Hide column", "Wrap")
		h.press("esc")
		for i, v := range s.views {
			if got := h.query(v).View; got.Pin != 0 || len(got.Sorts) != 0 || len(got.Columns) != 1 {
				t.Errorf("view %d is now %+v, want it unchanged", i, got)
			}
		}
	})
}

func TestCollectionBrowserEditsTasks(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startBrowser(t)
		// space toggles the Done cell.
		h.press("right", "space")
		if got := h.value(s.view, "Milk", "Done"); got != todo.Checkbox(true) {
			t.Errorf("Done = %v, want checked", got)
		}
		// A task added here is the collection's.
		h.press("a")
		h.typeText("Eggs")
		h.press("enter", "esc")
		h.wantScreen(" 3 tasks ─╮")
		taskTitled(t, h.svc, s.view, "Eggs")

		// Delete it again. Undo brings it back, here too.
		h.press("d")
		h.wantScreen(" 2 tasks ─╮", `Deleted "Eggs" · u to undo`)
		h.press("u")
		h.wantScreen(" 3 tasks ─╮", `Restored "Eggs"`)
		h.press("end", "d", "home") // a key clears the footer
		h.wantScreen(" 2 tasks ─╮")
		h.noScreen("Eggs")

		// A column added from the menu goes to the collection, and shows.
		h.press("m", "enter")
		h.typeText("Aisle")
		h.press("enter", "enter")
		if cols := h.columns(s.groceries.ID); len(cols) != 4 || cols[3].Name != "Aisle" {
			t.Errorf("columns = %+v, want Aisle added", cols)
		}
		h.wantScreen("│ Aisle │")

		// A change made elsewhere shows at once.
		mustCreateTask(t, h.svc, s.groceries.ID, "Butter")
		h.settle()
		h.wantScreen("Butter", " 3 tasks ─╮")
	})
}

func TestCollectionBrowserOpensTaskPage(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := startBrowser(t)
		h.press("end", "o")
		if got := h.modal("Groceries · task"); !strings.Contains(got, "Bread") || !strings.Contains(got, "Shown in: no view") {
			t.Errorf("task page reads %q, want Bread in no view:\n%s", got, h.screen())
		}
		// The browser stays in view behind the page.
		h.wantScreen("╭─ Groceries · all tasks ", "│  Bread│")
		// esc goes back to the browser, then to Collection settings.
		h.press("esc")
		h.wantScreen("╭─ Groceries · all tasks ")
		h.press("esc")
		h.wantScreen("Groceries · collection settings")
	})
}

func TestGoldenTaskPageOverBrowser(t *testing.T) {
	// Opened from the browser, the task page draws over it, the browser
	// still showing (dimmed) behind.
	golden(t, "task-page-over-browser", func(t *testing.T, svc todo.Service) { arrangeHidden(t, svc) }, func(h *harness) {
		h.press("C", "down", "enter", "o")
	})
}

func TestHelpInBrowserListsSize(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := startBrowser(t)
		h.press("?")
		h.wantScreen("Collection browser", "change size")
	})
}

func TestCollectionBrowserSizes(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := startBrowser(t)
		// Large: the canvas less 2 cells each side and a line above and
		// below.
		if got, want := h.box("Groceries · all tasks"), (rect{2, 1, 116, 37}); got != want {
			t.Errorf("large browser at %+v, want %+v", got, want)
		}
		// z makes it full screen, and z again large.
		h.press("z")
		if got, want := h.box("Groceries · all tasks"), (rect{0, 0, 120, 39}); got != want {
			t.Errorf("full-screen browser at %+v, want %+v", got, want)
		}
		// The size holds for the session: the next browser opens full
		// screen too.
		h.press("esc", "esc", "C", "down", "enter")
		if got, want := h.box("Groceries · all tasks"), (rect{0, 0, 120, 39}); got != want {
			t.Errorf("reopened browser at %+v, want %+v", got, want)
		}
		h.press("z")
		if got, want := h.box("Groceries · all tasks"), (rect{2, 1, 116, 37}); got != want {
			t.Errorf("browser at %+v after z again, want %+v", got, want)
		}
	})
	test(t, func(t *testing.T) {
		// browser_size full opens it full screen.
		svc := localtest.New(t)
		arrangeHidden(t, svc)
		h := start(t, svc, 120, 40, tui.WithBrowserSize(tui.BrowserFull))
		h.press("C", "down", "enter")
		if got, want := h.box("Groceries · all tasks"), (rect{0, 0, 120, 39}); got != want {
			t.Errorf("browser at %+v, want %+v", got, want)
		}
	})
}

func TestCollectionBrowserClosesWithCollection(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startBrowser(t)
		if err := h.svc.DeleteCollection(t.Context(), s.groceries.ID); err != nil {
			t.Fatal(err)
		}
		h.settle()
		h.noScreen("all tasks", "collection settings")
	})
}

func TestCollectionBrowserMouse(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startBrowser(t)
		y := lineIndex(h, "Bread")
		line := []rune(strings.Split(h.screen(), "\n")[y])
		col := func(s string) int { return strings.Index(string(line), s) }
		x := len([]rune(string(line)[:col("Bread")]))
		box := len([]rune(string(line)[:col("[ ]")]))
		// Clicking Bread's Done box toggles it.
		h.click(box+1, y)
		task, err := h.svc.GetTask(t.Context(), s.bread.ID, todo.QueryOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if task.Values[s.done.ID] != todo.Checkbox(true) {
			t.Errorf("Bread's Done = %v, want checked by the click", task.Values[s.done.ID])
		}
		// A double click on its title opens its task page.
		h.click(x, y)
		h.click(x, y)
		h.wantScreen("╭─ Groceries · task ")
		h.press("esc")
		h.wantScreen("╭─ Groceries · all tasks ")
	})
	test(t, func(t *testing.T) {
		// Narrow, the table scrolls sideways with the wheel.
		svc := localtest.New(t)
		arrangeHidden(t, svc)
		h := start(t, svc, 60, 20)
		h.press("C", "down", "enter")
		h.noScreen("‹1")
		h.wheel(30, 8, tea.MouseWheelRight)
		h.wantScreen("‹1")
	})
}

// lineIndex returns the index of the first screen line containing s.
func lineIndex(h *harness, s string) int {
	h.t.Helper()
	for i, l := range strings.Split(h.screen(), "\n") {
		if strings.Contains(l, s) {
			return i
		}
	}
	h.t.Fatalf("no line contains %q:\n%s", s, h.screen())
	return 0
}

func TestTaskPageShownIn(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		s := arrangeStocked(t, svc)
		// A Number view counts Milk but never shows it.
		mustSaveView(t, svc, todo.View{Name: "Count", Type: todo.ViewNumber, Collection: s.groceries.ID})
		h := start(t, svc, 120, 40)
		h.press("o")
		h.wantScreen("Shown in:  Groceries, Shopping (not on a canvas), Everything")
		h.noScreen("Count")

		// An edit made elsewhere that moves Milk out of a filter shows.
		views, err := svc.ListViews(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		shopping := views[1]
		shopping.Filter = todo.Filter{Conditions: []todo.Condition{{Column: s.store.ID, Op: todo.OpIs, Text: "Aldi"}}}
		shopping = mustSaveView(t, svc, shopping)
		h.settle()
		h.wantScreen("Shown in:  Groceries, Shopping (not on a canvas), Everything")
		if _, err := svc.UpdateTask(t.Context(), s.milk.ID, todo.TaskPatch{Set: map[todo.ColumnID]todo.Value{s.store.ID: todo.Text("Lidl")}}, todo.QueryOptions{}); err != nil {
			t.Fatal(err)
		}
		h.settle()
		h.wantScreen("Shown in:  Groceries, Everything")

		// Putting Shopping on a canvas drops the mark.
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Errands", Root: todo.WidgetNode{ViewID: shopping.ID}})
		shopping.Filter = todo.Filter{}
		mustSaveView(t, svc, shopping)
		h.settle()
		h.wantScreen("Shown in:  Groceries, Shopping, Everything")
	})
}

func TestTaskPageShownInWraps(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		s := arrangeStocked(t, svc)
		for _, name := range []string{"Longer view name", "Another long view", "Yet one more view"} {
			mustSaveView(t, svc, todo.View{Name: name, Type: todo.ViewTable, Collection: s.groceries.ID})
		}
		h := start(t, svc, 80, 30)
		h.press("o")
		// Lines break only between views, under the first.
		h.wantScreen("Shown in:  Groceries, Shopping (not on a canvas), Everything,  ",
			"           Longer view name (not on a canvas),  ",
			"           Another long view (not on a canvas),  ",
			"           Yet one more view (not on a canvas)  ")
	})
}

func mustCreateTask(t *testing.T, svc todo.Service, id todo.CollectionID, title string) todo.Task {
	t.Helper()
	task, err := svc.CreateTask(t.Context(), todo.Task{CollectionID: id, Title: title}, todo.QueryOptions{})
	if err != nil {
		t.Fatalf("CreateTask(%q): %v", title, err)
	}
	return task
}

func TestCollectionBrowserFromPalette(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeHidden(t, svc)
		h := start(t, svc, 120, 40)
		h.press(":")
		h.typeText("browse groc")
		h.wantScreen("Browse tasks: Groceries")
		h.press("enter")
		h.noScreen("Command palette")
		h.wantScreen("╭─ Groceries · all tasks ", "Bread", "esc close")
		// esc closes it straight to the canvas.
		h.press("esc")
		h.noScreen("all tasks", "collection settings")
	})
}
