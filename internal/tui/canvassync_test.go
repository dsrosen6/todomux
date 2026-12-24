package tui_test

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
)

// startTwo starts two apps over one service on the three-widget canvas,
// as two terminals open on the same canvas would be.
func startTwo(t *testing.T, opts ...tui.Option) (one, two *harness, v threeViews) {
	t.Helper()
	svc := localtest.New(t)
	v = arrangeThreeViews(t, svc)
	mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: v.threeWidgets()})
	return start(t, svc, 80, 24, opts...), start(t, svc, 80, 24, opts...), v
}

// settleAll lets every app catch up with the others' changes.
func settleAll(hs ...*harness) {
	for range 2 {
		for _, h := range hs {
			h.settle()
		}
	}
}

// frame returns the screen without the footer and with cursor markers
// blanked: the layout as drawn, whichever widget has focus.
func (h *harness) frame() string {
	lines := strings.Split(strings.TrimRight(h.screen(), "\n"), "\n")
	return strings.ReplaceAll(strings.Join(lines[:len(lines)-1], "\n"), "›", " ")
}

// wantSameLayout fails the test unless both apps draw the same layout.
func wantSameLayout(t *testing.T, one, two *harness) {
	t.Helper()
	if a, b := one.frame(), two.frame(); a != b {
		t.Errorf("layouts differ:\n%s\n\nand:\n%s", a, b)
	}
}

func TestLayoutChangesFollowOtherWindows(t *testing.T) {
	test(t, func(t *testing.T) {
		one, two, v := startTwo(t)

		steps := []struct {
			name string
			keys []string
		}{
			{"split", []string{"ctrl+w", "|"}},
			{"view change", []string{"down", "down", "enter", "enter"}}, // the new widget shows C
			{"resize", []string{"ctrl+w", "shift+left"}},
			{"even out", []string{"ctrl+w", "="}},
			{"close", []string{"ctrl+w", "x", "y"}},
		}
		for _, s := range steps {
			one.press(s.keys...)
			settleAll(one, two)
			wantSameLayout(t, one, two)
			if t.Failed() {
				t.Fatalf("after %s", s.name)
			}
		}

		// Two still saves its own changes, from the layout it follows.
		two.press("ctrl+w", "shift+right")
		settleAll(one, two)
		wantSameLayout(t, one, two)
		want := todo.Node(todo.Split{Dir: todo.LeftRight, Ratio: 0.55, A: todo.WidgetNode{ViewID: v.a.ID},
			B: todo.Split{Dir: todo.TopBottom, Ratio: 0.5, A: todo.WidgetNode{ViewID: v.b.ID}, B: todo.WidgetNode{ViewID: v.c.ID}}})
		if got := two.root(); !reflect.DeepEqual(got, want) {
			t.Errorf("root = %+v, want %+v", got, want)
		}
	})
}

func TestFollowingKeepsFocusAndCursor(t *testing.T) {
	test(t, func(t *testing.T) {
		one, two, v := startTwo(t)
		if _, err := one.svc.CreateTask(t.Context(), todo.Task{CollectionID: v.c.Collection, Title: "Task C2"}, todo.QueryOptions{}); err != nil {
			t.Fatal(err)
		}
		settleAll(one, two)

		// Two focuses C, on its second task, zoomed.
		two.press("tab", "tab", "down", "z")

		// One splits A: C moves nowhere, but the tree changes shape.
		one.press("ctrl+w", "-", "esc")
		// One resizes; then splits C itself, which moves C down a level.
		one.press("tab", "tab", "tab", "ctrl+w", "shift+up", "ctrl+w", "|", "esc")
		settleAll(one, two)

		two.wantScreen("zoom")
		two.press("z")
		wantSameLayout(t, one, two)
		two.wantFocus("Task C2")
	})
}

func TestFocusMovesWhenFocusedWidgetCloses(t *testing.T) {
	test(t, func(t *testing.T) {
		one, two, _ := startTwo(t)
		two.press("tab", "tab") // C
		// One closes C: two's focus goes to the first widget.
		one.press("tab", "tab", "ctrl+w", "x", "y")
		settleAll(one, two)
		wantSameLayout(t, one, two)
		two.wantFocus("Task A")
	})
	test(t, func(t *testing.T) {
		one, two, v := startTwo(t)
		two.press("tab") // B
		// One closes B, splits C and shows C in the new widget, so that
		// B's place now shows C: two's focus stays there.
		one.press("tab", "ctrl+w", "x", "y", "ctrl+w", "-")
		one.press("down", "down", "enter", "enter")
		settleAll(one, two)
		want := todo.Node(todo.Split{Dir: todo.LeftRight, Ratio: 0.5, A: todo.WidgetNode{ViewID: v.a.ID},
			B: todo.Split{Dir: todo.TopBottom, Ratio: 0.5, A: todo.WidgetNode{ViewID: v.c.ID}, B: todo.WidgetNode{ViewID: v.c.ID}}})
		if got := one.root(); !reflect.DeepEqual(got, want) {
			t.Fatalf("root = %+v, want %+v", got, want)
		}
		wantSameLayout(t, one, two)
		two.wantFocus("Task C")
	})
}

// An app doesn't reload from its own saves: a widget in the middle of an
// edit keeps it.
func TestOwnSavesDoNotReload(t *testing.T) {
	test(t, func(t *testing.T) {
		one, two, _ := startTwo(t)
		one.press("tab", "ctrl+w", "shift+left")
		one.press("e")
		one.typeText(" edited")
		settleAll(one, two)
		one.wantScreen("Task B edited")
		one.press("enter")
		one.wantFocus("Task B edited")
	})
}

func TestDragIsNotInterrupted(t *testing.T) {
	test(t, func(t *testing.T) {
		one, two, _ := startTwo(t)
		// Two grabs the outer divider at column 40; one splits A meanwhile.
		two.click(40, 5)
		two.send(tea.MouseMotionMsg{X: 50, Y: 5, Button: tea.MouseLeft})
		one.press("ctrl+w", "-", "esc")
		settleAll(one, two)
		two.noScreen("Empty widget")
		if line := []rune(screenLine(two.screen(), 5)); string(line[49:51]) != "││" {
			t.Errorf("the drag was interrupted:\n%s", two.screen())
		}

		// The drag's save, when it ends, wins.
		two.send(tea.MouseReleaseMsg{X: 50, Y: 5, Button: tea.MouseLeft})
		settleAll(one, two)
		wantSameLayout(t, one, two)
		one.noScreen("Empty widget")
	})
}

func TestCanvasRenameFollowsOtherWindows(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		twoCanvases(t, svc)
		var r remembered
		one := start(t, svc, 80, 24)
		two := start(t, svc, 80, 24, r.option())

		one.press("ctrl+w", "r", "ctrl+w")
		one.typeText("Home")
		one.press("enter")
		settleAll(one, two)
		two.wantTabs("◆ Home  Work")
		if got := r.last(); got != "Home" {
			t.Errorf("remembered %q, want Home", got)
		}
	})
}

func TestCanvasCreateAndDeleteFollowOtherWindows(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		twoCanvases(t, svc)
		var r remembered
		one := start(t, svc, 80, 24)
		two := start(t, svc, 80, 24, tui.WithCanvas("Work"), r.option())

		one.press("ctrl+w", "c")
		one.typeText("Later")
		one.press("enter")
		settleAll(one, two)
		two.wantTabs("Main  ◆ Work  Later")

		// One (now on Later) deletes Work, which two has open: Later takes
		// its place.
		one.press("ctrl+w", "s", "k", "d", "esc")
		settleAll(one, two)
		two.wantTabs("Main  ◆ Later")
		two.wantScreen(`Canvas "Work" was deleted elsewhere`)
		if got := r.last(); got != "Later" {
			t.Errorf("remembered %q, want Later", got)
		}
	})
}

// Another process's canvas changes arrive through the data-version poller
// as a Resync.
func TestCanvasChangesFromOtherProcess(t *testing.T) {
	test(t, func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "todomux.db")
		svc := localtest.Open(t, path)
		v := arrangeThreeViews(t, svc)
		main := mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: v.a.ID}})
		h := start(t, svc, 80, 24)
		h.noScreen("Task B")

		other := localtest.Open(t, path)
		main.Name = "Home"
		main.Root = todo.Split{Dir: todo.LeftRight, Ratio: 0.5, A: todo.WidgetNode{ViewID: v.a.ID}, B: todo.WidgetNode{ViewID: v.b.ID}}
		mustSaveCanvas(t, other, main)
		synctest.Sleep(time.Second)
		h.settle()
		h.wantScreen("Task A", "Task B")
		h.wantTabs("◆ Home")
		h.wantFocus("Task A")

		if err := other.DeleteCanvas(t.Context(), main.ID); err != nil {
			t.Fatal(err)
		}
		synctest.Sleep(time.Second)
		h.settle()
		h.wantTabs("◆ Main")
		h.wantScreen(`Canvas "Home" was deleted elsewhere`)
	})
}
