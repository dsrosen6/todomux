package tui_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"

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

		// A blank name is refused and the prompt stays.
		h.press("ctrl+w", "c")
		h.typeText("  ")
		h.press("enter")
		h.wantScreen("New canvas", "the name can't be empty")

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
		h.press("ctrl+w", "s", "tab", "d", "esc")
		h.wantFocus("Task A")
	})
}

func TestPickerRenamesCanvas(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		twoCanvases(t, svc)
		var r remembered
		h := start(t, svc, 80, 24, r.option())

		// One that isn't open is renamed where it is, and the picker stays.
		h.press("ctrl+w", "s", "down")
		h.wantFooter("enter open · r rename · d delete · a add · / search · ? help")
		h.press("r")
		h.wantFooter("enter save · esc cancel edit")
		h.press("ctrl+w")
		h.press("enter")
		h.wantScreen("the name can't be empty")
		h.typeText("MAIN")
		h.press("enter")
		h.wantScreen(`canvas "MAIN" already exists`, "─ Canvases ")
		h.press("ctrl+w")
		h.typeText("Job")
		h.press("enter")
		if got := h.modal("Canvases"); got != "◆ Main › Job + New canvas…" {
			t.Errorf("the picker reads %q", got)
		}
		h.wantTabs("◆ Main  Job")
		h.wantFooter("enter open · r rename · d delete · a add · / search · ? help")
		if got := r.last(); got != "Main" {
			t.Errorf("remembered %q, want the open canvas, Main", got)
		}

		// esc leaves the name there was.
		h.press("r")
		h.typeText("X")
		h.press("esc")
		h.wantTabs("◆ Main  Job")

		// The open one is remembered by its new name, with its layout kept.
		h.press("home", "r")
		h.send(tea.PasteMsg{Content: " two"})
		h.press("enter")
		h.wantTabs("◆ Main two  Job")
		if got := r.last(); got != "Main two" {
			t.Errorf("remembered %q, want Main two", got)
		}
		cs := mustListCanvases(t, svc)
		if cs[0].Name != "Main two" || cs[1].Name != "Job" {
			t.Errorf("canvases = %+v, want both renamed", cs)
		}
		if _, ok := cs[0].Root.(todo.Split); !ok {
			t.Error("renaming the open canvas lost its layout")
		}
		if n, ok := cs[1].Root.(todo.WidgetNode); !ok || n.ViewID == 0 {
			t.Error("renaming the other canvas lost its layout")
		}
	})
}

// A canvas renamed right after a change to its layout keeps that change.
func TestPickerRenameKeepsLayoutChanges(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		twoCanvases(t, svc)
		h := start(t, svc, 80, 24)
		h.press("]", "ctrl+w", "|", "[", "ctrl+w", "s", "down", "r")
		h.typeText(" two")
		h.press("enter")
		work := mustListCanvases(t, svc)[1]
		if _, ok := work.Root.(todo.Split); !ok || work.Name != "Work two" {
			t.Errorf("Work = %+v, want it split and renamed", work)
		}
	})
}

// A canvas deleted elsewhere while it is being renamed closes its field, and
// the keys don't go to another canvas's name.
func TestPickerRenamesOneThatGoes(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		_, work := twoCanvases(t, svc)
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Third"})
		h := start(t, svc, 80, 24)
		h.press("ctrl+w", "s", "down", "r")
		if err := svc.DeleteCanvas(t.Context(), work.ID); err != nil {
			t.Fatal(err)
		}
		h.settle()
		if got := h.modal("Canvases"); got != "› ◆ Main Third + New canvas…" {
			t.Errorf("the picker reads %q", got)
		}
		h.wantFooter("enter open · r rename · d delete · a add · / search · ? help")
	})
}

// a and "+ New canvas…" name a canvas in the picker and open it, as the new
// canvas prompt does.
func TestPickerNewCanvas(t *testing.T) {
	for _, keys := range [][]string{{"a"}, {"end", "enter"}} {
		test(t, func(t *testing.T) {
			svc := localtest.New(t)
			twoCanvases(t, svc)
			h := start(t, svc, 80, 24)
			h.press("ctrl+w", "s", "end")
			h.wantFooter("enter new canvas · / search · esc cancel · ? help")
			h.press("home")
			h.press(keys...)
			h.typeText("work")
			h.press("enter")
			h.wantScreen(`canvas "work" already exists`, "─ Canvases ")
			h.press("esc")
			h.wantScreen("+ New canvas…")
			h.press("enter")
			h.typeText("Home")
			h.press("enter")
			h.noScreen("─ Canvases ")
			h.wantTabs("Main  Work  ◆ Home")
			h.wantScreen("Choose a collection")
			if got := canvasNames(t, svc); !reflect.DeepEqual(got, []string{"Main", "Work", "Home"}) {
				t.Errorf("canvases = %v, want Home added", got)
			}
		})
	}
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
		h.wantScreen("Canvases", "◆ Main", `Deleted "Work" · u to undo`)
		h.press("home") // clears the footer
		h.noScreen("Work")
		h.wantTabs("◆ Main")
		if got := canvasNames(t, svc); !reflect.DeepEqual(got, []string{"Main"}) {
			t.Errorf("canvases = %v, want only Main", got)
		}
		if got := mustListViews(t, svc); !reflect.DeepEqual(got, views) {
			t.Errorf("views = %+v, want them kept: %+v", got, views)
		}

		// Deleting the last canvas leaves a fresh, empty Main.
		h.press("d")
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
		h.press("ctrl+w", "s", "d")
		h.wantTabs("One  ◆ Three")
		h.wantScreen("Canvases")

		// Deleting the last in the list opens the one before.
		h.press("d")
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

// heldSaves holds back every save of a canvas called name until release is
// closed.
type heldSaves struct {
	todo.Service
	name    string
	release chan struct{}
}

func (s *heldSaves) SaveCanvas(ctx context.Context, c todo.Canvas) (todo.Canvas, error) {
	if c.Name == s.name {
		select {
		case <-s.release:
		case <-ctx.Done():
			return todo.Canvas{}, ctx.Err()
		}
	}
	return s.Service.SaveCanvas(ctx, c)
}

// A rename that ends late closes only what names that canvas, never a prompt
// opened since for another.
func TestLateRenameLeavesOtherPrompts(t *testing.T) {
	for _, tt := range []struct{ name, key, title string }{
		{"new", "c", "New canvas"},
		{"rename", "r", "Rename canvas"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			test(t, func(t *testing.T) {
				local := localtest.New(t)
				twoCanvases(t, local)
				svc := &heldSaves{Service: local, name: "Workshop", release: make(chan struct{})}
				h := start(t, svc, 80, 24)
				h.press("ctrl+w", "s", "j", "r")
				h.typeText("shop")
				h.press("enter", "esc", "esc")
				h.noScreen("Canvases")
				h.press("ctrl+w", tt.key)
				h.typeText("Half")
				h.wantScreen(tt.title, "Half")

				close(svc.release)
				h.settle()
				h.wantTabs("◆ Main  Workshop")
				h.wantScreen(tt.title, "Half")
			})
		})
	}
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
