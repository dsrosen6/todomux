package tui_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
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

// ctrl+w [ and ] move the canvas on screen among the tabs, in both keymaps, and
// at either end do nothing.
func TestMoveCanvas(t *testing.T) {
	for _, name := range keymap.Presets() {
		t.Run(name, func(t *testing.T) {
			km, err := keymap.Preset(name)
			if err != nil {
				t.Fatal(err)
			}
			test(t, func(t *testing.T) {
				svc := localtest.New(t)
				twoCanvases(t, svc)
				mustSaveCanvas(t, svc, todo.Canvas{Name: "Home", Root: todo.WidgetNode{}})
				h := start(t, svc, 80, 24, tui.WithKeymap(km))
				h.wantTabs("◆ Main  Work  Home")
				saved := func(want ...string) {
					t.Helper()
					if got := canvasNames(t, svc); !slices.Equal(got, want) {
						t.Errorf("saved order = %q, want %q", got, want)
					}
				}

				h.press("ctrl+w", "[")
				h.wantTabs("◆ Main  Work  Home")
				h.press("ctrl+w", "]")
				h.wantTabs("Work  ◆ Main  Home")
				saved("Work", "Main", "Home")
				h.press("ctrl+w", "]", "ctrl+w", "]")
				h.wantTabs("Work  Home  ◆ Main")
				saved("Work", "Home", "Main")

				// What goes by the order follows: next goes round to the first,
				// and a split saved meanwhile leaves the canvas where it is.
				h.press("ctrl+w", "|")
				saved("Work", "Home", "Main")
				h.press("]")
				h.wantTabs("◆ Work  Home  Main")
				if km.LikeVim() {
					h.press("2", "g", "t")
					h.wantTabs("Work  ◆ Home  Main")
				}
			})
		})
	}
}

// Both moves are in the command palette and in help.
func TestMoveCanvasIsListed(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		twoCanvases(t, svc)
		h := start(t, svc, 120, 60)
		h.press("?")
		h.wantScreen("move canvas left", "move canvas right")
		h.press("esc", ":")
		h.typeText("move canvas right")
		h.press("enter")
		h.wantTabs("Work  ◆ Main")
	})
}

func TestPickerMovesCanvases(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		for _, name := range []string{"One", "Two", "Three", "Four"} {
			mustSaveCanvas(t, svc, todo.Canvas{Name: name, Root: todo.WidgetNode{}})
		}
		h := start(t, svc, 120, 24)
		want := func(tabs, row string) {
			t.Helper()
			h.wantTabs(tabs)
			h.wantModal("Canvases", row)
		}
		h.press("ctrl+w", "s", "down")

		// The cursor goes with the canvas, and the open one stays open.
		h.press("shift+up")
		want("Two  ◆ One  Three  Four", "›   Two")
		h.press("shift+up")
		want("Two  ◆ One  Three  Four", "›   Two")
		h.press("shift+down", "shift+down", "shift+down")
		want("◆ One  Three  Four  Two", "›   Two")
		h.press("shift+down")
		want("◆ One  Three  Four  Two", "›   Two")
		if got := canvasNames(t, svc); !slices.Equal(got, []string{"One", "Three", "Four", "Two"}) {
			t.Errorf("saved order = %q", got)
		}

		// The last row is no canvas.
		h.press("down", "shift+up")
		want("◆ One  Three  Four  Two", "› + New canvas…")

		// While a search hides some, a canvas moves past the next that shows.
		h.press("/")
		h.typeText("o")
		h.press("enter", "home", "shift+down")
		want("Three  Four  ◆ One  Two", "› ◆ One")

		// A canvas moved elsewhere takes the cursor along too.
		canvases := mustListCanvases(t, svc)
		if err := svc.MoveCanvas(t.Context(), canvases[2].ID, canvases[0].ID); err != nil {
			t.Fatal(err)
		}
		h.settle()
		want("◆ One  Three  Four  Two", "› ◆ One")
	})
}

// A move made elsewhere shows in an open app, which stays on its canvas.
func TestMovedElsewhere(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		main, work := twoCanvases(t, svc)
		h := start(t, svc, 80, 24)
		if err := svc.MoveCanvas(t.Context(), work.ID, main.ID); err != nil {
			t.Fatal(err)
		}
		h.settle()
		h.wantTabs("Work  ◆ Main")
		h.wantScreen(" B ", " C ")
	})
}

// heldMoves holds back every move until something is sent on release, or fails
// it with what that is.
type heldMoves struct {
	todo.Service
	release chan error
}

func (s *heldMoves) MoveCanvas(ctx context.Context, id, before todo.CanvasID) error {
	select {
	case err := <-s.release:
		if err != nil {
			return err
		}
	case <-ctx.Done():
		return ctx.Err()
	}
	return s.Service.MoveCanvas(ctx, id, before)
}

// Moves show at once, whatever is read meanwhile, and are saved in turn.
func TestMovesFasterThanTheyAreSaved(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := &heldMoves{Service: localtest.New(t), release: make(chan error)}
		for _, name := range []string{"One", "Two", "Three", "Four"} {
			mustSaveCanvas(t, svc, todo.Canvas{Name: name, Root: todo.WidgetNode{}})
		}
		h := start(t, svc, 120, 24)
		h.press("ctrl+w", "]", "ctrl+w", "]", "ctrl+w", "]")
		h.wantTabs("Two  Three  Four  ◆ One")
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Five"}) // the list is read again
		h.settle()
		h.wantTabs("Two  Three  Four  ◆ One")

		svc.release <- nil
		h.settle()
		h.wantTabs("Two  Three  Four  ◆ One")
		svc.release <- nil
		h.settle()
		h.wantTabs("Two  Three  Four  Five  ◆ One")
		if got := canvasNames(t, svc); !slices.Equal(got, []string{"Two", "Three", "Four", "Five", "One"}) {
			t.Errorf("saved order = %q", got)
		}

		// One that can't be saved takes those after it back too.
		h.press("ctrl+w", "[", "ctrl+w", "[")
		h.wantTabs("Two  Three  ◆ One  Four  Five")
		svc.release <- errors.New("no more room")
		h.settle()
		h.wantScreen("moving canvas: no more room")
		if got := canvasNames(t, svc); !slices.Equal(got, []string{"Two", "Three", "Four", "Five", "One"}) {
			t.Errorf("saved order = %q", got)
		}
		h.press("esc")
		h.wantTabs("Two  Three  Four  Five  ◆ One")
	})
}
