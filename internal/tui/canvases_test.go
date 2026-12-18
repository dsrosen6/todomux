package tui_test

import (
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
)

// remembered records the names the app asks to remember for the next
// launch.
type remembered struct {
	mu    sync.Mutex
	names []string
	err   error
}

func (r *remembered) option() tui.Option {
	return tui.WithCanvasOpened(func(name string) error {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.names = append(r.names, name)
		return r.err
	})
}

// last returns the name remembered last.
func (r *remembered) last() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.names) == 0 {
		return ""
	}
	return r.names[len(r.names)-1]
}

// twoCanvases arranges Main, holding views A, B and C, and Work, holding
// view A alone.
func twoCanvases(t *testing.T, svc todo.Service) (main, work todo.Canvas) {
	t.Helper()
	v := arrangeThreeViews(t, svc)
	main = mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: v.threeWidgets()})
	work = mustSaveCanvas(t, svc, todo.Canvas{Name: "Work", Root: todo.WidgetNode{ViewID: v.a.ID}})
	return main, work
}

// canvasNames lists the saved canvases' names.
func canvasNames(t *testing.T, svc todo.Service) []string {
	t.Helper()
	var names []string
	for _, c := range mustListCanvases(t, svc) {
		names = append(names, c.Name)
	}
	return names
}

// wantTabs fails the test unless the footer's tabs read want.
func (h *harness) wantTabs(want string) {
	h.t.Helper()
	lines := strings.Split(strings.TrimRight(h.screen(), "\n"), "\n")
	line := lines[len(lines)-1]
	if !strings.HasPrefix(line, " "+want+" ") && line != " "+want {
		h.t.Errorf("footer = %q, want tabs %q", line, want)
	}
}

func TestNewCanvas(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		var r remembered
		h := start(t, svc, 80, 24, r.option())
		h.wantTabs("◆ Main")

		h.press("ctrl+w", "c")
		h.wantScreen("New canvas")
		h.typeText("Work")
		h.press("enter")

		h.noScreen("New canvas")
		h.wantTabs("Main  ◆ Work")
		h.wantScreen("Choose a collection", "› Inbox   1 view", "+ New collection…")
		cs := mustListCanvases(t, svc)
		if len(cs) != 2 || cs[1].Name != "Work" || !reflect.DeepEqual(cs[1].Root, todo.WidgetNode{}) {
			t.Errorf("canvases = %+v, want Main and Work with one empty widget", cs)
		}
		if got := r.last(); got != "Work" {
			t.Errorf("remembered %q, want Work", got)
		}
	})
}

func TestNewCanvasPrompt(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		h := start(t, svc, 80, 24)

		// A blank name keeps the prompt open.
		h.press("ctrl+w", "c")
		h.typeText("  ")
		h.press("enter")
		h.wantScreen("New canvas")

		// A taken name, ignoring case, is refused and the prompt stays.
		h.typeText("main")
		h.press("enter")
		h.wantScreen(`canvas "main" already exists`, "New canvas")

		// esc cancels; nothing is created.
		h.press("esc")
		h.noScreen("New canvas")
		if got := canvasNames(t, svc); !reflect.DeepEqual(got, []string{"Main"}) {
			t.Errorf("canvases = %v, want only Main", got)
		}

		// Keys typed in the prompt don't reach the widget behind it.
		h.press("ctrl+w", "c")
		h.typeText("q")
		h.wantScreen("New canvas")
		if h.quit {
			t.Fatal("typing q in the prompt quit")
		}
	})
}

func TestSwitchCanvases(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		twoCanvases(t, svc)
		var r remembered
		h := start(t, svc, 80, 24, r.option())
		h.wantTabs("◆ Main  Work")
		h.wantScreen(" B ", " C ")

		h.press("]")
		h.wantTabs("Main  ◆ Work")
		h.noScreen(" B ", " C ")
		if got := r.last(); got != "Work" {
			t.Errorf("remembered %q, want Work", got)
		}

		// Next wraps around, and previous goes back.
		h.press("]")
		h.wantTabs("◆ Main  Work")
		h.wantScreen(" B ", " C ")
		h.press("[")
		h.wantTabs("Main  ◆ Work")
		h.press("[")
		h.wantTabs("◆ Main  Work")
	})
}

func TestSwitchKeepsLayoutChanges(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		twoCanvases(t, svc)
		h := start(t, svc, 80, 24)

		// Split Work, then switch away and back at once: the split is
		// saved before Work is read again.
		h.press("]", "ctrl+w", "|", "[", "]")
		h.wantTabs("Main  ◆ Work")
		h.wantScreen("Choose a collection")
		root := mustListCanvases(t, svc)[1].Root
		if _, ok := root.(todo.Split); !ok {
			t.Errorf("Work's saved layout = %+v, want a split", root)
		}
	})
}

func TestClickTab(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		twoCanvases(t, svc)
		h := start(t, svc, 80, 24)

		// " ◆ Main  Work": "Work" starts at column 9.
		h.click(10, 23)
		h.wantTabs("Main  ◆ Work")
		// " Main  ◆ Work": "Main" is columns 1 to 4.
		h.click(2, 23)
		h.wantTabs("◆ Main  Work")
		// Past the tabs, a click does nothing.
		h.click(40, 23)
		h.wantTabs("◆ Main  Work")
	})
}

func TestRenameCanvas(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		twoCanvases(t, svc)
		var r remembered
		h := start(t, svc, 80, 24, r.option())

		h.press("ctrl+w", "r")
		h.wantScreen("Rename canvas", "Main")

		// Another canvas's name is refused.
		h.press("ctrl+w")
		h.typeText("WORK")
		h.press("enter")
		h.wantScreen(`canvas "WORK" already exists`, "Rename canvas")

		h.press("ctrl+w")
		h.typeText("Home")
		h.press("enter")
		h.noScreen("Rename canvas")
		h.wantTabs("◆ Home  Work")
		if got := canvasNames(t, svc); !reflect.DeepEqual(got, []string{"Home", "Work"}) {
			t.Errorf("canvases = %v, want Home and Work", got)
		}
		if got := r.last(); got != "Home" {
			t.Errorf("remembered %q, want Home", got)
		}
		// The layout is kept.
		if _, ok := mustListCanvases(t, svc)[0].Root.(todo.Split); !ok {
			t.Error("renaming lost the layout")
		}
	})
}

func TestCanvasPicker(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		twoCanvases(t, svc)
		h := start(t, svc, 80, 24)

		h.press("ctrl+w", "s")
		h.wantScreen("Canvases", "◆ Main", "  Work")
		// esc closes it.
		h.press("esc")
		h.noScreen("Canvases")

		// enter opens the canvas under the cursor and closes the picker.
		h.press("ctrl+w", "s", "j", "enter")
		h.noScreen("Canvases")
		h.wantTabs("Main  ◆ Work")

		// While it is open, keys don't reach the canvas: tab doesn't
		// move focus, d doesn't delete a task.
		h.press("ctrl+w", "s", "tab", "esc", "d")
		h.wantScreen(`Delete task "Task A"?`)
	})
}

func TestPickerDeletesCanvas(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		twoCanvases(t, svc)
		views := mustListViews(t, svc)
		var r remembered
		h := start(t, svc, 80, 24, r.option())

		// Deleting another canvas keeps the open one.
		h.press("ctrl+w", "s", "j", "d")
		h.wantConfirm(`Delete canvas "Work"? Views are kept.`)
		h.press("y")
		h.wantScreen("Canvases", "◆ Main")
		h.noScreen("Work")
		h.wantTabs("◆ Main")
		if got := canvasNames(t, svc); !reflect.DeepEqual(got, []string{"Main"}) {
			t.Errorf("canvases = %v, want only Main", got)
		}
		if got := mustListViews(t, svc); !reflect.DeepEqual(got, views) {
			t.Errorf("views = %+v, want them kept: %+v", got, views)
		}

		// n declines.
		h.press("d", "n")
		h.wantTabs("◆ Main")
		h.wantScreen("Canvases", "◆ Main")
		if got := canvasNames(t, svc); !reflect.DeepEqual(got, []string{"Main"}) {
			t.Errorf("canvases = %v, want Main kept", got)
		}

		// Deleting the last canvas leaves a fresh, empty Main.
		h.press("d", "y")
		h.wantTabs("◆ Main")
		h.wantScreen("Canvases", "Choose a collection")
		cs := mustListCanvases(t, svc)
		if len(cs) != 1 || cs[0].Name != "Main" || !reflect.DeepEqual(cs[0].Root, todo.WidgetNode{}) {
			t.Errorf("canvases = %+v, want a fresh Main with one empty widget", cs)
		}
		if got := mustListViews(t, svc); !reflect.DeepEqual(got, views) {
			t.Errorf("views = %+v, want them kept: %+v", got, views)
		}
		if got := r.last(); got != "Main" {
			t.Errorf("remembered %q, want Main", got)
		}
	})
}

func TestPickerDeletesOpenCanvas(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeThreeViews(t, svc)
		for _, name := range []string{"One", "Two", "Three"} {
			mustSaveCanvas(t, svc, todo.Canvas{Name: name, Root: todo.WidgetNode{ViewID: v.a.ID}})
		}
		h := start(t, svc, 80, 24, tui.WithCanvas("two"))
		h.wantTabs("One  ◆ Two  Three")

		// The canvas after it in the list takes its place.
		h.press("ctrl+w", "s", "d", "y")
		h.wantTabs("One  ◆ Three")
		h.wantScreen("Canvases")

		// Deleting the last in the list opens the one before.
		h.press("d", "y")
		h.wantTabs("◆ One")
	})
}

func TestOpensNamedCanvasAtLaunch(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		twoCanvases(t, svc)
		var r remembered
		h := start(t, svc, 80, 24, tui.WithCanvas("WORK"), r.option())
		h.wantTabs("Main  ◆ Work")
		if got := r.last(); got != "Work" {
			t.Errorf("remembered %q, want Work", got)
		}
	})
	test(t, func(t *testing.T) {
		// A canvas that no longer exists opens the first.
		svc := localtest.New(t)
		twoCanvases(t, svc)
		h := start(t, svc, 80, 24, tui.WithCanvas("Gone"))
		h.wantTabs("◆ Main  Work")
	})
}

func TestRememberErrorShows(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		r := remembered{err: errors.New("disk full")}
		h := start(t, svc, 80, 24, r.option())
		h.wantScreen("saving state: disk full")
	})
}

func TestTabsFollowOtherClients(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		h := start(t, svc, 80, 24)
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Elsewhere"})
		h.settle()
		h.wantTabs("◆ Main  Elsewhere")
	})
}

func TestGoldenCanvasPicker(t *testing.T) {
	golden(t, "canvas-picker", func(t *testing.T, svc todo.Service) {
		twoCanvases(t, svc)
	}, func(h *harness) {
		h.press("ctrl+w", "s", "j")
	})
}

func TestGoldenNewCanvas(t *testing.T) {
	golden(t, "new-canvas", nil, func(h *harness) {
		h.press("ctrl+w", "c")
		h.typeText("Work")
	})
}
