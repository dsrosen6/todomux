package tui_test

import (
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
)

// threeViews are three single-task Checklist views, A, B and C, each over
// its own collection, holding the tasks "Task A", "Task B" and "Task C".
type threeViews struct {
	a, b, c todo.View
}

func arrangeThreeViews(t *testing.T, svc todo.Service) threeViews {
	t.Helper()
	var vs [3]todo.View
	for i, name := range []string{"A", "B", "C"} {
		c := mustCreateCollection(t, svc, name)
		if _, err := svc.CreateTask(t.Context(), todo.Task{CollectionID: c.ID, Title: "Task " + name}, todo.QueryOptions{}); err != nil {
			t.Fatal(err)
		}
		vs[i] = mustSaveView(t, svc, todo.View{Name: name, Type: todo.ViewChecklist, Collection: c.ID})
	}
	return threeViews{vs[0], vs[1], vs[2]}
}

// threeWidgets is A on the left, with B above C on the right.
func (v threeViews) threeWidgets() todo.Node {
	return todo.Split{Dir: todo.LeftRight, Ratio: 0.5, A: todo.WidgetNode{ViewID: v.a.ID},
		B: todo.Split{Dir: todo.TopBottom, Ratio: 0.5, A: todo.WidgetNode{ViewID: v.b.ID}, B: todo.WidgetNode{ViewID: v.c.ID}}}
}

// startThree starts the app on the three-widget canvas, with A focused.
func startThree(t *testing.T, w, h int) (*harness, threeViews) {
	t.Helper()
	svc := localtest.New(t)
	v := arrangeThreeViews(t, svc)
	mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: v.threeWidgets()})
	return start(t, svc, w, h), v
}

// wantFocus fails the test unless the focused widget's cursor is on the
// task named title.
func (h *harness) wantFocus(title string) {
	h.t.Helper()
	h.wantCursor(title)
}

// root returns the saved layout of the first canvas.
func (h *harness) root() todo.Node {
	h.t.Helper()
	return mustListCanvases(h.t, h.svc)[0].Root
}

func TestGoldenThreeWidgets(t *testing.T) {
	// A is focused; B and C show their unfocused cursor markers.
	golden(t, "three-widgets", func(t *testing.T, svc todo.Service) {
		v := arrangeThreeViews(t, svc)
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: v.threeWidgets()})
	}, nil)
}

func TestGoldenZoom(t *testing.T) {
	golden(t, "zoom", func(t *testing.T, svc todo.Service) {
		v := arrangeThreeViews(t, svc)
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: v.threeWidgets()})
	}, func(h *harness) {
		h.press("tab", "z")
	})
}

func TestSameViewInTwoWidgetsStaysInSync(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		c := mustCreateCollection(t, svc, "Groceries")
		if _, err := svc.CreateTask(t.Context(), todo.Task{CollectionID: c.ID, Title: "Milk"}, todo.QueryOptions{}); err != nil {
			t.Fatal(err)
		}
		v := mustSaveView(t, svc, todo.View{Name: "Groceries", Type: todo.ViewChecklist, Collection: c.ID})
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.Split{
			Dir: todo.LeftRight, Ratio: 0.5, A: todo.WidgetNode{ViewID: v.ID}, B: todo.WidgetNode{ViewID: v.ID},
		}})
		h := start(t, svc, 80, 24)
		h.wantScreen(" [ ] Milk", "›[ ] Milk")

		// Toggling in the focused (left) widget updates the right one.
		h.press("space")
		h.wantScreen(" [x] Milk", "›[x] Milk")
		h.noScreen("[ ] Milk")

		// A change from outside the TUI shows in both.
		if _, err := svc.CreateTask(t.Context(), todo.Task{CollectionID: c.ID, Title: "Eggs"}, todo.QueryOptions{}); err != nil {
			t.Fatal(err)
		}
		h.settle()
		for _, want := range []string{"2 tasks", "[ ] Eggs"} {
			if got := strings.Count(h.screen(), want); got != 2 {
				t.Errorf("%q shows in %d widgets, want 2:\n%s", want, got, h.screen())
			}
		}
	})
}

func TestUnrelatedChangeLeavesWidgetAlone(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := startThree(t, 80, 24)
		// A change in B's collection doesn't touch A: A keeps a title it
		// is editing.
		h.press("e")
		h.typeText(" edited")
		if _, err := h.svc.CreateTask(t.Context(), todo.Task{CollectionID: v.b.Collection, Title: "Task B2"}, todo.QueryOptions{}); err != nil {
			t.Fatal(err)
		}
		h.settle()
		h.wantScreen("Task A edited", "Task B2")
	})
}

func TestSplit(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeThreeViews(t, svc)
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: v.a.ID}})
		h := start(t, svc, 120, 40)

		// Splitting right adds a focused empty widget, saved at once.
		h.press("ctrl+w", "|")
		want := todo.Node(todo.Split{Dir: todo.LeftRight, Ratio: 0.5, A: todo.WidgetNode{ViewID: v.a.ID}, B: todo.WidgetNode{}})
		if got := h.root(); !reflect.DeepEqual(got, want) {
			t.Fatalf("after split right, root = %+v, want %+v", got, want)
		}
		h.wantScreen("Empty widget", "Choose a collection", "› A   1 view", "B   1 view", "+ New collection…")

		// A collection, then the view under the cursor, which enter
		// assigns to the new widget.
		h.press("down", "enter")
		h.wantScreen("Choose a view of B", "› B   Checklist", "+ New view…")
		h.press("enter")
		want = todo.Split{Dir: todo.LeftRight, Ratio: 0.5, A: todo.WidgetNode{ViewID: v.a.ID}, B: todo.WidgetNode{ViewID: v.b.ID}}
		if got := h.root(); !reflect.DeepEqual(got, want) {
			t.Fatalf("after assigning, root = %+v, want %+v", got, want)
		}

		// Splitting below nests a split; esc leaves the new widget empty.
		h.press("ctrl+w", "-", "esc")
		want = todo.Split{Dir: todo.LeftRight, Ratio: 0.5, A: todo.WidgetNode{ViewID: v.a.ID},
			B: todo.Split{Dir: todo.TopBottom, Ratio: 0.5, A: todo.WidgetNode{ViewID: v.b.ID}, B: todo.WidgetNode{}}}
		if got := h.root(); !reflect.DeepEqual(got, want) {
			t.Fatalf("after split below, root = %+v, want %+v", got, want)
		}
		h.wantScreen("Empty widget")

		// The empty widget survives a restart.
		restarted := start(t, svc, 120, 40)
		restarted.wantScreen("Empty widget", " A ", " B ")
	})
}

func TestFocusDirections(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := startThree(t, 80, 24)
		h.wantFocus("Task A")
		h.press("shift+right")
		h.wantFocus("Task B") // the top of the two on the right
		h.press("shift+down")
		h.wantFocus("Task C")
		h.press("shift+down") // nothing below: focus stays
		h.wantFocus("Task C")
		h.press("shift+left")
		h.wantFocus("Task A")
		h.press("shift+up")
		h.wantFocus("Task A")
	})
}

func TestFocusCycle(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := startThree(t, 80, 24)
		for _, want := range []string{"Task B", "Task C", "Task A"} {
			h.press("tab")
			h.wantFocus(want)
		}
		h.press("shift+tab")
		h.wantFocus("Task C")
	})
}

func TestClickFocuses(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := startThree(t, 80, 24)
		h.click(60, 18) // inside C
		h.wantFocus("Task C")
	})
}

func TestResizeKeys(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := startThree(t, 80, 24)
		ratios := func() (outer, inner float64) {
			s := h.root().(todo.Split)
			return s.Ratio, s.B.(todo.Split).Ratio
		}

		// From A, left-right resizes move the outer divider by 5%.
		h.press("ctrl+w", "shift+right", "ctrl+w", "shift+right")
		if outer, inner := ratios(); outer != 0.6 || inner != 0.5 {
			t.Errorf("after two resizes right, ratios = %v, %v; want 0.6, 0.5", outer, inner)
		}
		// A has no top-bottom split above it.
		h.press("ctrl+w", "shift+down")
		if outer, inner := ratios(); outer != 0.6 || inner != 0.5 {
			t.Errorf("after resize down from A, ratios = %v, %v; want unchanged", outer, inner)
		}
		// From B, up-down resizes move the inner divider.
		h.press("tab", "ctrl+w", "shift+up")
		if outer, inner := ratios(); outer != 0.6 || inner != 0.45 {
			t.Errorf("after resize up from B, ratios = %v, %v; want 0.6, 0.45", outer, inner)
		}
		// Resizing doesn't change what the widgets show.
		if got := h.root().(todo.Split).A; !reflect.DeepEqual(got, todo.WidgetNode{ViewID: v.a.ID}) {
			t.Errorf("after resizing, A is %+v", got)
		}
	})
}

// ctrl+w = divides every split evenly, in both keymaps and from the palette.
// A zoomed widget stays zoomed meanwhile.
func TestEvenOut(t *testing.T) {
	for _, name := range keymap.Presets() {
		for how, evenOut := range map[string]func(h *harness){
			"key":     func(h *harness) { h.press("ctrl+w", "=") },
			"palette": func(h *harness) { h.palette("even out widgets") },
			"zoomed": func(h *harness) {
				h.press("z", "ctrl+w", "=")
				h.wantScreen("╭─ A ", "zoomed")
				h.noScreen("╭─ B ", "╭─ C ")
				h.press("z")
			},
		} {
			t.Run(name+" "+how, func(t *testing.T) {
				test(t, func(t *testing.T) {
					k, err := keymap.Preset(name)
					if err != nil {
						t.Fatal(err)
					}
					svc := localtest.New(t)
					v := arrangeThreeViews(t, svc)
					even := v.threeWidgets()
					uneven := even.(todo.Split)
					right := uneven.B.(todo.Split)
					uneven.Ratio, right.Ratio = 0.8, 0.25
					uneven.B = right
					mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: uneven})
					h := start(t, svc, 80, 24, tui.WithKeymap(k))

					evenOut(h)
					if got := h.root(); !reflect.DeepEqual(got, even) {
						t.Errorf("root = %+v, want %+v", got, even)
					}
					if line := []rune(screenLine(h.screen(), 5)); len(line) <= 40 || string(line[39:41]) != "││" {
						t.Errorf("the borders don't meet at column 40:\n%s", h.screen())
					}
				})
			})
		}
	}
}

// A canvas with one widget, or none, has nothing to even out.
func TestEvenOutWithoutSplits(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeThreeViews(t, svc)
		one := todo.Node(todo.WidgetNode{ViewID: v.a.ID})
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: one})
		h := start(t, svc, 80, 24)
		for _, want := range []todo.Node{one, nil} {
			before := h.screen()
			h.press("ctrl+w", "=")
			if got := h.root(); !reflect.DeepEqual(got, want) {
				t.Errorf("root = %+v, want %+v", got, want)
			}
			if got := h.screen(); got != before {
				t.Errorf("the screen changed:\n%s", got)
			}
			h.press("ctrl+w", "x", "y")
		}
	})
}

func TestDragDivider(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := startThree(t, 80, 24)
		// The canvas is 80 × 23; the outer split falls at column 40, where
		// B's left border is.
		h.click(40, 5)
		h.send(tea.MouseMotionMsg{X: 50, Y: 5, Button: tea.MouseLeft})
		h.send(tea.MouseMotionMsg{X: 60, Y: 7, Button: tea.MouseLeft})
		h.send(tea.MouseReleaseMsg{X: 60, Y: 7, Button: tea.MouseLeft})

		if got, want := h.root().(todo.Split).Ratio, 60.0/80; got != want {
			t.Errorf("after the drag the ratio is %v, want %v", got, want)
		}
		if line := []rune(screenLine(h.screen(), 5)); len(line) <= 60 || string(line[59:61]) != "││" {
			t.Errorf("the borders don't meet at column 60:\n%s", h.screen())
		}
		// Grabbing the divider didn't move focus.
		h.wantFocus("Task A")
	})
}

func TestDragDividerByEitherBorder(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := startThree(t, 80, 24)
		// A's right border (column 39) grabs the outer split too, without
		// moving it by a cell.
		h.click(39, 5)
		h.send(tea.MouseMotionMsg{X: 39, Y: 5, Button: tea.MouseLeft})
		if got := h.root().(todo.Split).Ratio; got != 0.5 {
			t.Errorf("grabbing A's border moved the split to %v", got)
		}
		h.send(tea.MouseMotionMsg{X: 49, Y: 5, Button: tea.MouseLeft})
		h.send(tea.MouseReleaseMsg{X: 49, Y: 5, Button: tea.MouseLeft})
		if got, want := h.root().(todo.Split).Ratio, 50.0/80; got != want {
			t.Errorf("after the drag the ratio is %v, want %v", got, want)
		}
	})
}

func TestDragTopBottomDivider(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := startThree(t, 80, 24)
		// B is rows 0 to 11 on the right, so its bottom border is row 11.
		h.click(60, 11)
		h.send(tea.MouseMotionMsg{X: 60, Y: 15, Button: tea.MouseLeft})
		h.send(tea.MouseReleaseMsg{X: 60, Y: 15, Button: tea.MouseLeft})
		right := h.root().(todo.Split).B.(todo.Split)
		if got, want := right.Ratio, 16.0/23; got != want {
			t.Errorf("after the drag the ratio is %v, want %v", got, want)
		}
		if line := []rune(screenLine(h.screen(), 15)); len(line) <= 60 || line[60] != '─' {
			t.Errorf("B's bottom border isn't on row 15:\n%s", h.screen())
		}
		h.wantFocus("Task A")

		// C's top border holds its title: a click there focuses C.
		h.click(60, 16)
		h.wantFocus("Task C")
	})
}

func TestWheelScrollsWidgetUnderMouse(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeThreeViews(t, svc)
		if _, err := svc.CreateTask(t.Context(), todo.Task{CollectionID: v.c.Collection, Title: "Task C2"}, todo.QueryOptions{}); err != nil {
			t.Fatal(err)
		}
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: v.threeWidgets()})
		h := start(t, svc, 80, 7)

		// C has room for one row at 80×7: the wheel scrolls it, and
		// leaves its cursor and the focus where they were.
		c := 4 // C's body row
		h.wantLine(c, "Task C ")
		h.send(tea.MouseWheelMsg{X: 60, Y: c, Button: tea.MouseWheelDown})
		h.wantLine(c, "Task C2")
		h.wantFocus("Task A") // the wheel doesn't focus
		h.press("shift+right", "shift+down")
		h.wantFocus("Task C") // nor move the cursor
		h.send(tea.MouseWheelMsg{X: 60, Y: c, Button: tea.MouseWheelDown})
		h.send(tea.MouseWheelMsg{X: 60, Y: c, Button: tea.MouseWheelUp})
		h.wantLine(c, "Task C ")
	})
}

func TestZoom(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := startThree(t, 80, 24)
		h.press("z")
		h.wantScreen("╭─ A ", "zoomed")
		h.noScreen("╭─ B ", "╭─ C ")

		// The zoomed widget fills the canvas for the mouse too.
		h.click(70, 18)
		h.wantFocus("Task A")

		h.press("z")
		h.wantScreen("╭─ A ", "╭─ B ", "╭─ C ")
		h.noScreen("zoomed")

		// Moving focus ends a zoom.
		h.press("z", "tab")
		h.noScreen("zoomed")
		h.wantFocus("Task B")
	})
}

func TestCloseWidget(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := startThree(t, 80, 24)
		h.press("tab", "ctrl+w", "x")
		h.wantConfirm(`Close widget "B" (the view is kept)?`)
		h.press("n")
		if _, ok := h.root().(todo.Split).B.(todo.Split); !ok {
			t.Fatal("answering no closed the widget")
		}

		h.press("ctrl+w", "x", "y")
		want := todo.Node(todo.Split{Dir: todo.LeftRight, Ratio: 0.5, A: todo.WidgetNode{ViewID: v.a.ID}, B: todo.WidgetNode{ViewID: v.c.ID}})
		if got := h.root(); !reflect.DeepEqual(got, want) {
			t.Fatalf("after closing B, root = %+v, want %+v", got, want)
		}
		if n := len(mustListViews(t, h.svc)); n != 3 {
			t.Errorf("after closing a widget %d views exist, want 3", n)
		}
		// C took B's place and has focus.
		h.wantFocus("Task C")

		// Closing the rest leaves an empty canvas.
		h.press("ctrl+w", "x", "y", "ctrl+w", "x", "y")
		if got := h.root(); got != nil {
			t.Fatalf("after closing every widget, root = %+v, want nil", got)
		}
		h.wantScreen("Empty canvas", "ctrl+w | to add a widget")

		// ...and splitting there adds a widget again.
		h.press("ctrl+w", "|")
		if got := h.root(); !reflect.DeepEqual(got, todo.Node(todo.WidgetNode{})) {
			t.Fatalf("after splitting an empty canvas, root = %+v, want one empty widget", got)
		}
		h.wantScreen("Empty widget")
	})
}

func TestCloseEmptyWidget(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeEmptyWidget(t, svc)
		h := start(t, svc, 80, 24)
		h.press("ctrl+w", "x")
		h.wantConfirm("Close the empty widget?")
	})
}

func TestNewView(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		mustCreateCollection(t, svc, "Home")
		work := mustCreateCollection(t, svc, "Work")
		h := start(t, svc, 80, 24)

		// Collections with no views are listed too.
		h.wantScreen("Choose a collection", "› Home   0 views", "Work   0 views", "+ New collection…")
		h.press("down", "enter")
		h.wantScreen("Choose a view of Work", "› + New view…", "enter new view · / search · esc back")
		h.press("enter")
		h.wantScreen("New view of Work: choose a type", "› Checklist", "Table", "Number")

		// esc goes back a step at a time.
		h.press("esc")
		h.wantScreen("Choose a view of Work", "› + New view…")
		h.press("esc")
		h.wantScreen("Choose a collection", "› Work")
		h.press("esc")
		h.wantScreen("Choose a collection", "› Work")
		h.press("enter", "enter", "down", "enter")

		views := mustListViews(t, svc)
		want := todo.View{Name: "Work Table", Type: todo.ViewTable, Collection: work.ID,
			Check: todo.Check{Column: doneColumn(t, svc, work.ID).ID}}
		if len(views) != 1 {
			t.Fatalf("views = %+v, want one", views)
		}
		want.ID = views[0].ID
		if !reflect.DeepEqual(views[0], want) {
			t.Errorf("new view = %+v, want %+v", views[0], want)
		}
		if got := h.root(); !reflect.DeepEqual(got, todo.Node(todo.WidgetNode{ViewID: want.ID})) {
			t.Errorf("root = %+v, want the widget showing the new view", got)
		}
		h.wantScreen(" Work Table", "Title", "Done", "No tasks yet")
	})
}

func TestNewViewNameTaken(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		mustCreateCollection(t, svc, "Home")
		work := mustCreateCollection(t, svc, "Work")
		mustSaveView(t, svc, todo.View{Name: "Work", Type: todo.ViewChecklist, Collection: work.ID})
		h := start(t, svc, 80, 24)

		// A Checklist of Work: named Work, which is taken.
		h.press("down", "enter", "down", "enter", "enter")
		views := mustListViews(t, svc)
		if len(views) != 2 || views[1].Name != "Work 2" || views[1].Collection != work.ID {
			t.Fatalf("views = %+v, want a new view Work 2 of Work", views)
		}
		h.wantScreen("╭─ Work 2 ─", "0 tasks")
	})
}

func TestEmptyWidgetListsNewViews(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeEmptyWidget(t, svc)
		h := start(t, svc, 80, 24)
		h.wantScreen("Choose a collection", "› + New collection…")

		// A collection and view made elsewhere show up in the lists.
		c := mustCreateCollection(t, svc, "Home")
		h.settle()
		h.wantScreen("› Home   0 views", "+ New collection…")
		h.press("enter")
		h.wantScreen("Choose a view of Home", "› + New view…")
		mustSaveView(t, svc, todo.View{Name: "Chores", Type: todo.ViewChecklist, Collection: c.ID})
		h.settle()
		h.wantScreen("› Chores   Checklist", "+ New view…")

		// The chosen collection deleted elsewhere goes back to the list
		// of collections.
		if err := svc.DeleteCollection(t.Context(), c.ID); err != nil {
			t.Fatal(err)
		}
		h.settle()
		h.wantScreen("Choose a collection", "› + New collection…")
		h.noScreen("Home")
	})
}

// wantLine fails the test unless row y of the screen contains want.
func (h *harness) wantLine(y int, want string) {
	h.t.Helper()
	if got := screenLine(h.screen(), y); !strings.Contains(got, want) {
		h.t.Errorf("screen row %d is %q, want it to contain %q:\n%s", y, got, want, h.screen())
	}
}

// screenLine returns row y of a plain screen.
func screenLine(screen string, y int) string {
	lines := strings.Split(screen, "\n")
	if y >= len(lines) {
		return ""
	}
	return lines[y]
}

func TestNarrowTitleBar(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := startThree(t, 24, 12)
		// No room for the count beside the name.
		h.wantScreen("╭─ A ─", "╭─ B ─")
		h.noScreen("1 task")

		// Zoomed, the count shows, the flag too.
		h.press("z")
		h.wantScreen("╭─ A  1 task · zoomed ─╮")
	})
}

// fourTypes saves views of every type over one collection and a canvas
// "Main" laying them out two by two: the Checklist above the empty widget
// on the left, the Table above the Number on the right, and a second
// canvas "Work".
func fourTypes(t *testing.T, svc todo.Service) {
	t.Helper()
	c := mustCreateCollection(t, svc, "Home")
	if _, err := svc.CreateTask(t.Context(), todo.Task{CollectionID: c.ID, Title: "Milk"}, todo.QueryOptions{}); err != nil {
		t.Fatal(err)
	}
	list := mustSaveView(t, svc, todo.View{Name: "List", Type: todo.ViewChecklist, Collection: c.ID})
	grid := mustSaveView(t, svc, todo.View{Name: "Grid", Type: todo.ViewTable, Collection: c.ID})
	count := mustSaveView(t, svc, todo.View{Name: "Count", Type: todo.ViewNumber, Collection: c.ID})
	mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.Split{Dir: todo.LeftRight, Ratio: 0.5,
		A: todo.Split{Dir: todo.TopBottom, Ratio: 0.5, A: todo.WidgetNode{ViewID: list.ID}, B: todo.WidgetNode{}},
		B: todo.Split{Dir: todo.TopBottom, Ratio: 0.5, A: todo.WidgetNode{ViewID: grid.ID}, B: todo.WidgetNode{ViewID: count.ID}},
	}})
	mustSaveCanvas(t, svc, todo.Canvas{Name: "Work", Root: todo.WidgetNode{ViewID: list.ID}})
}

// wantZoomable fails the test unless z zooms the focused widget, titled
// name, and z again ends the zoom.
func (h *harness) wantZoomable(name string) {
	h.t.Helper()
	h.press("z")
	h.wantScreen("╭─ "+name+" ", "zoomed")
	h.press("z")
	h.noScreen("zoomed")
}

// TestSingleKeysFromEveryWidget presses the single canvas keys from each
// kind of widget: the focus moves with shift+arrows and H, J, K, L, and
// z, [, ], M and , work from all of them.
func TestSingleKeysFromEveryWidget(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		fourTypes(t, svc)
		h := start(t, svc, 100, 30, tui.WithSettings(newFakeSettings()))

		// The focus moves a widget at a time, and z, M and , work from
		// every widget it lands on.
		steps := []struct{ key, focused string }{
			{"", "List"},
			{"J", "Empty widget"},
			{"shift+right", "Count"},
			{"K", "Grid"},
			{"H", "List"},
			{"L", "Grid"},
			{"shift+down", "Count"},
			{"shift+left", "Empty widget"},
			{"shift+up", "List"},
		}
		for _, s := range steps {
			if s.key != "" {
				h.press(s.key)
			}
			h.wantZoomable(s.focused)
			h.press("M")
			h.wantScreen("─ Collections ─")
			h.press("esc", ",")
			h.wantScreen("─ Settings ")
			h.press("esc")
			h.noScreen("─ Settings ")
		}

		// ] and [ switch canvases from every widget; coming back
		// focuses the first.
		for _, path := range [][]string{nil, {"J"}, {"L"}, {"L", "J"}} {
			h.press(path...)
			h.press("]")
			h.wantTabs("Main  ◆ Work")
			h.press("[")
			h.wantTabs("◆ Main  Work")
		}
	})
}

// TestSingleKeysAreTextInFields types the single canvas keys into a
// Checklist's new task and a Table's cell: they stay letters.
func TestSingleKeysAreTextInFields(t *testing.T) {
	keys := []string{"z", "[", "]", "M", ",", "H", "J", "K", "L"}
	test(t, func(t *testing.T) {
		h, v := checklistApp(t, "Milk")
		h.press("a")
		h.press(keys...)
		h.press("enter", "esc")
		h.wantTasks(v, "Milk", "z[]M,HJKL")
		h.wantTabs("◆ Main")
		h.noScreen("zoomed", "Settings", "─ Collections ─")
	})
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		c := mustCreateCollection(t, svc, "Home")
		v := mustSaveView(t, svc, todo.View{Name: "Grid", Type: todo.ViewTable, Collection: c.ID})
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: v.ID}})
		h := start(t, svc, 80, 24)
		h.press("a")
		h.press(keys...)
		h.press("enter", "esc")
		h.wantTasks(v, "z[]M,HJKL")
		h.noScreen("zoomed", "─ Collections ─")
	})
}

// TestSplitRefusesTooSmall makes no widget that there is no room to draw:
// the split is refused with what to do about it.
func TestSplitRefusesTooSmall(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeChecklist(t, svc, "Milk")
		h := start(t, svc, 80, 24)
		widgets := func() int {
			n := 0
			todo.MapWidgets(h.root(), func(w todo.WidgetNode) todo.WidgetNode { n++; return w })
			return n
		}
		for range 10 {
			h.press("ctrl+w", "|")
		}
		across := widgets()
		if across > 5 {
			t.Errorf("%d widgets side by side in 80 columns, want those that can be drawn:\n%s", across, h.screen())
		}
		h.wantFooter("No room to split this widget: close one, or make it or the window larger")
		for range 10 {
			h.press("ctrl+w", "-")
		}
		if got := widgets() - across; got > 3 {
			t.Errorf("%d more widgets below in 24 rows, want those that can be drawn:\n%s", got, h.screen())
		}
		h.wantFooter("No room to split this widget: close one, or make it or the window larger")
	})
}
