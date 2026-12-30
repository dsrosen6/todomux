package tui_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/tuitest"
)

// runEntry runs the command palette's entry named label.
func (h *harness) runEntry(label string) {
	h.t.Helper()
	h.press(":")
	h.typeText(label)
	h.press("enter")
}

// atBase reports whether nothing is open over the canvas.
func (h *harness) atBase() bool { return slices.Contains(h.m.Stack(), keymap.Base) }

// A quitPlace is somewhere the keys that quit from the canvas don't.
type quitPlace struct {
	name string
	// top is the context in front there.
	top  keymap.Context
	open func(h *harness)
}

// quitPlaces are every window, widget menu and text field, opened from the
// Table of arrangePage in either keymap.
var quitPlaces = []quitPlace{
	{"palette", keymap.CommandPalette, func(h *harness) { h.press(":"); h.typeText("abc") }},
	{"help", keymap.HelpPage, func(h *harness) { h.press("?") }},
	{"help, searched", keymap.HelpPage, func(h *harness) { h.press("?", "/"); h.typeText("canvas"); h.press("enter") }},
	{"help's search", keymap.Searching, func(h *harness) { h.press("?", "/"); h.typeText("canvas") }},
	{"help over a window", keymap.HelpPage, func(h *harness) { h.press("M", "?") }},
	{"question", keymap.Confirm, func(h *harness) { h.runEntry("split right"); h.runEntry("close widget") }},
	{"question over a window", keymap.Confirm, func(h *harness) { h.press("M"); h.delete() }},
	{"settings", keymap.SettingsMenu, func(h *harness) { h.press(",") }},
	{"themes", keymap.ThemeList, func(h *harness) {
		h.press(",")
		h.press(slices.Repeat([]string{"down"}, 6)...)
		h.press("enter", "down")
	}},
	{"collections", keymap.ManagerList, func(h *harness) { h.press("M") }},
	{"collections, searched", keymap.ManagerList, func(h *harness) { h.press("M", "/"); h.typeText("wo"); h.press("enter") }},
	{"collections' search", keymap.Searching, func(h *harness) { h.press("M", "/"); h.typeText("wo") }},
	{"collection's name", keymap.Editing, func(h *harness) { h.press("M", "r"); h.typeText("X") }},
	{"canvases", keymap.CanvasList, func(h *harness) { h.runEntry("canvases") }},
	{"canvas's name", keymap.Editing, func(h *harness) { h.runEntry("canvases"); h.press("r"); h.typeText("X") }},
	{"new canvas in the picker", keymap.Prompt, func(h *harness) { h.runEntry("canvases"); h.press("end", "enter"); h.typeText("X") }},
	{"new canvas", keymap.Prompt, func(h *harness) { h.runEntry("new canvas"); h.typeText("X") }},
	{"trash", keymap.TrashList, func(h *harness) { h.runEntry("trash") }},
	{"trash, searched", keymap.TrashList, func(h *harness) {
		h.delete()
		h.runEntry("trash")
		h.press("/")
		h.typeText("rep")
		h.press("enter")
	}},
	{"trash's search", keymap.Searching, func(h *harness) { h.delete(); h.runEntry("trash"); h.press("/"); h.typeText("rep") }},
	{"view settings", keymap.ViewForm, func(h *harness) { h.press("v") }},
	{"view settings' columns to sort by", keymap.Choosing, func(h *harness) {
		h.press("v")
		h.toRow("Sort")
		h.press("enter", "/")
		h.typeText("stage")
		h.press("enter")
	}},
	{"a condition's columns", keymap.Choosing, func(h *harness) {
		h.press("v")
		h.toRow("Filter")
		h.press("enter", "/")
		h.typeText("stage")
		h.press("enter")
	}},
	{"collection settings", keymap.CollectionForm, func(h *harness) { h.press("C") }},
	{"collection settings, searched", keymap.CollectionForm, func(h *harness) { h.press("C", "/"); h.typeText("stage"); h.press("enter") }},
	{"options", keymap.OptionEditor, func(h *harness) { h.openOptions("Priority") }},
	{"option colors", keymap.Choosing, func(h *harness) { h.openOptions("Priority"); h.press("c") }},
	{"statuses", keymap.OptionEditor, func(h *harness) { h.openOptions("Stage") }},
	{"new tasks' notes", keymap.EditingLines, func(h *harness) { h.press("C", "end", "enter"); h.typeText("X") }},
	{"browser", keymap.Browser, func(h *harness) { h.press("C", "down", "enter") }},
	{"browser, searched", keymap.Browser, func(h *harness) {
		h.press("C", "down", "enter", "/")
		h.typeText("rep")
		h.press("enter")
	}},
	{"browser's column menu", keymap.Choosing, func(h *harness) { h.press("C", "down", "enter", "m") }},
	{"task page", keymap.TaskPage, func(h *harness) { h.runEntry("open task") }},
	{"task page over the browser", keymap.TaskPage, func(h *harness) {
		h.press("C", "down", "enter")
		if h.vim {
			h.press("enter")
		} else {
			h.press("o")
		}
	}},
	{"task page's options", keymap.Picker, func(h *harness) { h.runEntry("open task"); h.press("down", "down", "down", "down", "enter") }},
	{"notes", keymap.EditingLines, func(h *harness) { h.runEntry("open task"); h.press("end", "enter"); h.typeText("X") }},
	{"column menu", keymap.Choosing, func(h *harness) { h.press("m") }},
	{"column menu's options", keymap.OptionEditor, func(h *harness) {
		h.press("right", "right", "right", "right", "m", "down", "down", "enter")
	}},
	{"column menu's name", keymap.Editing, func(h *harness) { h.press("right", "m", "down", "enter"); h.typeText("X") }},
	{"option picker", keymap.Picker, func(h *harness) { h.press("right", "right", "right", "right", "e") }},
	{"option picker, filtered", keymap.OptionFilter, func(h *harness) { h.press("right", "right", "right", "right", "e"); h.typeText("lo") }},
	{"title", keymap.Editing, func(h *harness) { h.press("e"); h.typeText("X") }},
	{"search", keymap.Searching, func(h *harness) { h.press("/"); h.typeText("rep") }},
	{"assistant", keymap.AssistantSetup, (*harness).openAssistant},
	{"about", keymap.List, (*harness).openAbout},
	{"versions to update to", keymap.Choosing, (*harness).update},
	{"config problems", keymap.ConfigProblems, nil},
	{"server connection", keymap.List, func(h *harness) { h.press("ctrl+w", "S") }},
	{"server connection's address", keymap.ServerForm, func(h *harness) { h.press("ctrl+w", "S", "enter"); h.typeText("9") }},
}

// delete presses the keymap's key for deleting the row.
func (h *harness) delete() {
	h.t.Helper()
	if h.vim {
		h.press("d", "d")
	} else {
		h.press("d")
	}
}

// quitKeymaps are the keymaps with a key for resizing columns.
func quitKeymaps(t *testing.T) []keymap.Keymap {
	t.Helper()
	var out []keymap.Keymap
	for _, k := range []keymap.Keymap{keymap.Standard(), keymap.Vim()} {
		k, err := k.WithOverrides(map[string][]string{"column.resize": {"R"}})
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, k)
	}
	return out
}

// openPlace starts the app with k and opens p.
func openPlace(t *testing.T, k keymap.Keymap, p quitPlace) *harness {
	t.Helper()
	svc := localtest.New(t)
	arrangePage(t, svc)
	f := newFakeSettings()
	if p.open == nil {
		f = withProblems(badStyle)
	}
	c := newFakeConnections(t, svc)
	if p.top == keymap.ServerForm || p.name == "server connection" {
		c.serve("nas", nasAddress, newRemote(svc))
		c.connected("nas")
	}
	opts := append(withAssistant(assistantSetup, nil), tui.WithKeymap(k), tui.WithSettings(f), tui.WithConnections(c), tui.WithAbout(c.about))
	if p.name == "versions to update to" {
		opts = append(opts, tui.WithUpdater(newChoice()))
	}
	h := start(t, svc, 120, 40, opts...)
	h.vim = k.LikeVim()
	if p.open != nil {
		p.open(h)
	}
	if got := h.m.Stack()[0]; got != p.top {
		t.Fatalf("%s is in the context %s, want %s:\n%s", p.name, got, p.top, h.screen())
	}
	if h.atBase() && !p.top.IsText() {
		t.Fatalf("%s isn't open:\n%s", p.name, h.screen())
	}
	return h
}

// In every window, widget menu and text field, the keys that quit from the
// canvas do what esc does instead, all the way back to the canvas, and quit
// there. A character is text in a field, and in one that keeps what it holds
// on esc, ctrl+c drops it.
func TestQuitKeysGoBack(t *testing.T) {
	for _, k := range quitKeymaps(t) {
		for _, p := range quitPlaces {
			t.Run(k.Name()+"/"+p.name, func(t *testing.T) {
				t.Parallel()
				back := func(t *testing.T, key string) (screens []string) {
					h := openPlace(t, k, p)
					for len(screens) < 6 {
						stack, press := h.m.Stack(), key
						switch typing := slices.ContainsFunc(stack, keymap.Context.IsText); {
						case typing && key == "q", stack[0] == keymap.Editing, stack[0] == keymap.EditingLines:
							press = "ctrl+c"
						case !typing && h.atBase():
							h.press(key)
							if h.quit != (key != "esc") {
								t.Errorf("on the canvas, %s quit = %v", key, h.quit)
							}
							return screens
						}
						h.press(press)
						if h.quit {
							t.Fatalf("%s quit from %s", press, stack[0])
						}
						screens = append(screens, h.screen())
					}
					t.Fatalf("%s didn't go back to the canvas:\n%s", key, h.screen())
					return nil
				}
				var want []string
				test(t, func(t *testing.T) { want = back(t, "esc") })
				for _, key := range []string{"q", "ctrl+c"} {
					test(t, func(t *testing.T) {
						got := back(t, key)
						if len(got) != len(want) {
							t.Fatalf("%s took %d presses back to the canvas, esc %d", key, len(got), len(want))
						}
						for i := range got {
							if got[i] != want[i] {
								t.Errorf("press %d of %s shows\n%s\nwant what esc does\n%s", i+1, key, got[i], want[i])
							}
						}
					})
				}
			})
		}
	}
}

// TestQuitPlacesAreAll shows that quitPlaces has every context that isn't the
// canvas's own (resizing columns and selecting tasks are modes of a widget, not windows), so that a new window is tried too.
func TestQuitPlacesAreAll(t *testing.T) {
	canvas := []keymap.Context{
		keymap.Selecting, keymap.Checklist, keymap.Table, keymap.Number, keymap.ColumnResizing, keymap.Searchable, keymap.List, keymap.Widget, keymap.Canvas, keymap.Base, keymap.Global,
		keymap.OptionColor, // never in front
	}
	for c := range tui.ContextTitles {
		if !slices.Contains(canvas, c) && !slices.ContainsFunc(quitPlaces, func(p quitPlace) bool { return p.top == c }) {
			t.Errorf("quitPlaces has nothing in the context %s", c)
		}
	}
}

// A resize mode on the canvas is no window.
func TestQuitFromTheCanvas(t *testing.T) {
	for _, k := range quitKeymaps(t) {
		for _, key := range []string{"q", "ctrl+c"} {
			for name, open := range map[string][]string{"rows": nil, "resize mode": {"R"}} {
				t.Run(k.Name()+"/"+name+"/"+key, func(t *testing.T) {
					test(t, func(t *testing.T) {
						svc := localtest.New(t)
						arrangePage(t, svc)
						h := start(t, svc, 120, 40, tui.WithKeymap(k))
						h.press(open...)
						h.press(key)
						if !h.quit {
							t.Errorf("%s didn't quit", key)
						}
					})
				})
			}
		}
	}
}

// The keys of app.quit quit from the canvas only, and those of app.cancel go
// back.
func TestQuitKeysOfOnesOwn(t *testing.T) {
	test(t, func(t *testing.T) {
		k, err := keymap.Standard().WithOverrides(map[string][]string{"app.quit": {"Q"}})
		if err != nil {
			t.Fatal(err)
		}
		svc := localtest.New(t)
		arrangePage(t, svc)
		h := start(t, svc, 120, 40, tui.WithKeymap(k))
		for _, open := range []string{"M", "?", "m"} { // a window, help and a widget's menu
			h.press(open, "Q")
			if h.quit || h.atBase() {
				t.Fatalf("after %s, Q quit = %v or closed it, want nothing", open, h.quit)
			}
			h.press("q")
			if h.quit || !h.atBase() {
				t.Fatalf("after %s, q quit = %v or didn't close it", open, h.quit)
			}
		}
		h.press("q", "ctrl+c")
		if h.quit {
			t.Fatal("a key taken from app.quit quit")
		}
		h.press("Q")
		if !h.quit {
			t.Error("Q didn't quit from the canvas")
		}
	})
}

// Quit in the command palette quits whatever it was opened over.
func TestPaletteQuits(t *testing.T) {
	for _, k := range quitKeymaps(t) {
		for _, open := range [][]string{nil, {"m"}} { // the column menu leaves : to the canvas
			test(t, func(t *testing.T) {
				svc := localtest.New(t)
				arrangePage(t, svc)
				h := start(t, svc, 120, 40, tui.WithKeymap(k))
				h.press(open...)
				h.press(":")
				h.typeText("quit")
				h.wantModal("Command palette", "› Quit")
				h.press("enter")
				if !h.quit {
					t.Errorf("%s: Quit in the palette didn't quit after %v", k.Name(), open)
				}
			})
		}
	}
}

// At launch the Server connection dialog has no canvas to go back to: esc
// stays, and the keys that quit do so once there is nothing to go back from.
func TestQuitAtLaunchGoesBackFirst(t *testing.T) {
	for _, key := range []string{"q", "ctrl+c"} {
		test(t, func(t *testing.T) { // an attempt is stopped
			m := startBroken(t, errNoAnswer)
			m.c.delay = time.Minute
			m.press("enter")
			m.wantScreen("Connecting")
			m.press(key)
			m.noScreen("Connecting")
			m.wantScreen(serverTitle)
			m.press("?", key) // and help closed
			m.noScreen("─ Help ─")
			if m.quit {
				t.Fatalf("%s quit with something to go back from", key)
			}
			m.press(key)
			if !m.quit || !errors.Is(m.m.Err(), errNoAnswer) {
				t.Errorf("%s: quit = %v with error %v, want %v", key, m.quit, m.m.Err(), errNoAnswer)
			}
		})
	}
}

// In the standard keymap esc saves a task's Notes and ctrl+c leaves them as
// they were, as in the vim one (see [TestVimCtrlCDropsLines]).
func TestCtrlCDropsLines(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := pageApp(t)
		h.press("o", "end", "enter")
		h.wantFooter("ctrl+s save · ctrl+c cancel edit")
		h.typeText("Dropped")
		h.press("enter")
		h.typeText("too")
		h.press("ctrl+c")
		if h.quit {
			t.Fatal("ctrl+c quit the app")
		}
		h.noScreen("Dropped")
		h.wantScreen("─ Work · task ")
		if got := taskTitled(t, h.svc, v, "Report").Body; got != body {
			t.Errorf("Notes = %q, want them as they were", got)
		}
		h.press("enter")
		h.typeText(" Kept")
		h.press("esc")
		if got := taskTitled(t, h.svc, v, "Report").Body; got != body+" Kept" {
			t.Errorf("Notes = %q, want what esc saved", got)
		}
	})
}

// slowSaves is a service that takes a while over each change to a task, a view
// or a canvas, and can't give a task the title "Bad".
type slowSaves struct{ slowAdds }

func (s slowSaves) UpdateTask(ctx context.Context, id todo.TaskID, p todo.TaskPatch, opts todo.QueryOptions) (todo.Task, error) {
	time.Sleep(time.Second)
	if p.Title != nil && *p.Title == "Bad" {
		return todo.Task{}, errors.New("disk full")
	}
	return s.Service.UpdateTask(ctx, id, p, opts)
}

func (s slowSaves) DeleteTask(ctx context.Context, id todo.TaskID) error {
	time.Sleep(time.Second)
	return s.Service.DeleteTask(ctx, id)
}

func (s slowSaves) Restore(ctx context.Context, ref todo.TrashRef) (todo.TrashEntry, error) {
	time.Sleep(time.Second)
	return s.Service.Restore(ctx, ref)
}

func (s slowSaves) CopyTasks(ctx context.Context, ids []todo.TaskID, before todo.TaskID, opts todo.QueryOptions) ([]todo.Task, error) {
	time.Sleep(time.Second)
	return s.Service.CopyTasks(ctx, ids, before, opts)
}

func (s slowSaves) SaveView(ctx context.Context, v todo.View) (todo.View, error) {
	time.Sleep(time.Second)
	return s.Service.SaveView(ctx, v)
}

func (s slowSaves) SaveCanvas(ctx context.Context, c todo.Canvas) (todo.Canvas, error) {
	time.Sleep(time.Second)
	return s.Service.SaveCanvas(ctx, c)
}

// inBothSlowly runs fn in a Checklist and in a Table of Milk and Oats, over
// slowSaves.
func inBothSlowly(t *testing.T, fn func(t *testing.T, h *harness, v todo.View), opts ...tui.Option) {
	t.Helper()
	for _, typ := range []todo.ViewType{todo.ViewChecklist, todo.ViewTable} {
		t.Run(string(typ), func(t *testing.T) {
			test(t, func(t *testing.T) {
				svc := localtest.New(t)
				v := arrangeChecklist(t, svc, "Milk", "Oats")
				v.Type = typ
				v = mustSaveView(t, svc, v)
				h := start(t, slowSaves{slowAdds{svc}}, 80, 24, opts...)
				h.svc = svc // what the test does itself takes no time
				fn(t, h, v)
			})
		})
	}
}

const quitting = "Quitting once everything is saved · q to quit now"

// wantQuitOnceSaved quits, and fails the test unless the app waits and then
// ends without an error.
func (h *harness) wantQuitOnceSaved() {
	h.t.Helper()
	h.press("q")
	h.wantFooter(quitting)
	if h.quit {
		h.t.Error("it quit before everything was saved")
	}
	wait(h, 10*time.Second)
	if !h.quit || h.m.Err() != nil {
		h.t.Errorf("quit = %v, error %v; want it to have quit without one", h.quit, h.m.Err())
	}
}

// Quitting waits for what was done during a paste, which itself waits for that.
func TestQuitWaitsForWhatFollowsAPaste(t *testing.T) {
	pasted := []string{"Eggs", "Jam"}
	for _, tc := range []struct {
		name string
		do   func(h *harness)
		want []string
	}{
		{"tick", func(h *harness) { h.press("home", "space") }, append([]string{"x Milk", "Oats"}, pasted...)},
		{"title", func(h *harness) { h.press("home", "e"); h.typeText("!"); h.press("enter") }, append([]string{"Milk!", "Oats"}, pasted...)},
		{"delete", func(h *harness) { h.press("home", "d") }, append([]string{"Oats"}, pasted...)},
		{"undo", func(h *harness) { h.press("u") }, []string{"Milk", "Oats"}},
		{"undo and redo", func(h *harness) { h.press("u", "ctrl+r") }, append([]string{"Milk", "Oats"}, pasted...)},
		{"undo of a tick and the paste", func(h *harness) { h.press("home", "space", "u", "u") }, []string{"Milk", "Oats"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inBothSlowly(t, func(t *testing.T, h *harness, v todo.View) {
				h.press("a")
				h.pasteText("Eggs\nJam")
				tc.do(h)
				h.wantQuitOnceSaved()
				h.wantTasks(v, tc.want...)
			})
		})
	}
}

// Quitting waits for every other change too.
func TestQuitWaitsForChanges(t *testing.T) {
	for _, tc := range []struct {
		name string
		do   func(h *harness)
		want []string
	}{
		{"tick", func(h *harness) { h.press("space") }, []string{"x Milk", "Oats"}},
		{"title", func(h *harness) { h.press("e"); h.typeText("!"); h.press("enter") }, []string{"Milk!", "Oats"}},
		{"ticking several", func(h *harness) { h.press("s", "down", "space", "esc") }, []string{"x Milk", "x Oats"}},
		{"delete", func(h *harness) { h.press("d") }, []string{"Oats"}},
		{"undo of a delete", func(h *harness) { h.press("d"); wait(h, 2*time.Second); h.press("u") }, []string{"Milk", "Oats"}},
		{"redo of a tick", func(h *harness) {
			h.press("space", "u")
			wait(h, 3*time.Second)
			h.press("ctrl+r")
		}, []string{"x Milk", "Oats"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inBothSlowly(t, func(t *testing.T, h *harness, v todo.View) {
				tc.do(h)
				h.wantQuitOnceSaved()
				h.wantTasks(v, tc.want...)
			})
		})
	}
	t.Run("layout", func(t *testing.T) {
		inBothSlowly(t, func(t *testing.T, h *harness, v todo.View) {
			h.press("ctrl+w", "|", "ctrl+w", "-") // the second waits for the first
			h.wantQuitOnceSaved()
			canvases, err := h.svc.ListCanvases(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			s, ok := canvases[0].Root.(todo.Split)
			if !ok {
				t.Fatalf("the canvas is %+v, want it split", canvases[0].Root)
			}
			if _, ok := s.B.(todo.Split); !ok {
				t.Errorf("the canvas is %+v, want its right split too", s)
			}
		})
	})
}

// A change counts from the key on, before anything has begun to save it.
func TestQuitRightAfterAChange(t *testing.T) {
	inBothSlowly(t, func(t *testing.T, h *harness, v todo.View) {
		for _, k := range []string{"space", "q"} {
			h.handle(tuitest.Key(t, k))
		}
		h.settle()
		if h.quit {
			t.Error("it quit before the tick was saved")
		}
		wait(h, 3*time.Second)
		if !h.quit || h.m.Err() != nil {
			t.Errorf("quit = %v, error %v; want it to have quit without one", h.quit, h.m.Err())
		}
		h.wantTasks(v, "x Milk", "Oats")
	})
}

// A change that fails keeps the app open to say so, and it can then be quit.
func TestQuitStaysWhenAChangeFails(t *testing.T) {
	inBothSlowly(t, func(t *testing.T, h *harness, v todo.View) {
		h.press("a")
		h.pasteText("Eggs\nJam")
		h.press("home", "e", "ctrl+u")
		h.typeText("Bad")
		h.press("enter", "q")
		h.wantFooter(quitting)
		wait(h, 5*time.Second)
		if h.quit {
			t.Error("it quit although the title wasn't saved")
		}
		h.wantFooter("disk full")
		h.wantTasks(v, "Milk", "Oats", "Eggs", "Jam")
		h.press("q")
		if !h.quit || h.m.Err() != nil {
			t.Errorf("quit = %v, error %v; want it to quit now", h.quit, h.m.Err())
		}
	})
}

// A single typed task that can't be added keeps the app open too, but its title
// goes, as it does without quitting.
func TestQuitStaysWhenATaskCantBeAdded(t *testing.T) {
	test(t, func(t *testing.T) {
		svc, bad := localtest.New(t), "Bread"
		v := arrangeChecklist(t, svc, "Milk")
		h := start(t, slowAdds{fullDisk{svc, &bad}}, 80, 24)
		h.press("a")
		h.typeText("Bread")
		h.press("enter", "esc", "q")
		wait(h, 2*time.Second)
		if h.quit {
			t.Error("it quit although the task wasn't added")
		}
		h.wantFooter("disk full")
		h.noScreen("Bread")
		h.wantTasks(v, "Milk")
	})
}

// A setting being written to the config file is waited for as well.
func TestQuitWaitsForASetting(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeChecklist(t, svc, "Milk")
		s := &slowSettings{fakeSettings: newFakeSettings()}
		h := start(t, svc, 80, 24, tui.WithSettings(s))
		h.press(",", "right", "esc")
		h.wantQuitOnceSaved()
		if len(s.saved) != 1 {
			t.Errorf("saved %q, want one setting", s.saved)
		}
	})
}

// slowSettings take a while to save.
type slowSettings struct{ *fakeSettings }

func (s *slowSettings) Set(key, value string) error {
	time.Sleep(time.Second)
	return s.fakeSettings.Set(key, value)
}

// A refusal that a change deals with itself is no failure.
func TestQuitAfterARefusalDealtWith(t *testing.T) {
	for _, tc := range []struct {
		name string
		do   func(t *testing.T, h *harness, v todo.View)
		want []string
	}{
		{"a view's name that is taken", func(t *testing.T, h *harness, v todo.View) {
			h.press("ctrl+w", "|")
			wait(h, 2*time.Second)
			h.press("enter")
			h.toRow("+ New view")
			h.press("enter")
			h.toRow("Checklist")
			h.press("enter")
		}, []string{"Milk", "Oats"}},
		{"deleting several", func(t *testing.T, h *harness, v todo.View) {
			h.press("s", "down", "d")
			if err := h.svc.DeleteTask(t.Context(), taskTitled(t, h.svc, v, "Oats").ID); err != nil {
				t.Fatal(err)
			}
		}, nil},
		{"ticking several", func(t *testing.T, h *harness, v todo.View) {
			h.press("s", "down", "space", "esc")
			if err := h.svc.DeleteTask(t.Context(), taskTitled(t, h.svc, v, "Oats").ID); err != nil {
				t.Fatal(err)
			}
		}, []string{"x Milk"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inBothSlowly(t, func(t *testing.T, h *harness, v todo.View) {
				views := len(viewNames(t, h.svc))
				tc.do(t, h, v)
				h.wantQuitOnceSaved()
				h.wantTasks(v, tc.want...)
				if strings.HasPrefix(tc.name, "a view") && len(viewNames(t, h.svc)) != views+1 {
					t.Errorf("the views are %q, want a new one", viewNames(t, h.svc))
				}
			})
		})
	}
}

// Of the tasks copied, one may have been deleted before they are put.
func TestQuitAfterPuttingWhatIsLeft(t *testing.T) {
	inBothSlowly(t, func(t *testing.T, h *harness, v todo.View) {
		h.vim = true
		h.press("V", "j", "y", "p")
		if err := h.svc.DeleteTask(t.Context(), taskTitled(t, h.svc, v, "Oats").ID); err != nil {
			t.Fatal(err)
		}
		h.wantQuitOnceSaved()
		h.wantTasks(v, "Milk", "Milk")
	}, withVim())
}

func viewNames(t *testing.T, svc todo.Service) []string {
	t.Helper()
	views, err := svc.ListViews(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, v := range views {
		names = append(names, v.Name)
	}
	return names
}

// A change that failed before quitting was asked for has been told of, and
// doesn't keep the app open for another that is made.
func TestQuitAfterAnotherChangeFailed(t *testing.T) {
	inBothSlowly(t, func(t *testing.T, h *harness, v todo.View) {
		h.press("e", "ctrl+u")
		h.typeText("Bad")
		h.press("enter", "esc")
		wait(h, 500*time.Millisecond)
		h.press("down", "space")
		wait(h, 700*time.Millisecond)
		h.wantFooter("disk full")
		h.wantQuitOnceSaved()
		h.wantTasks(v, "Milk", "x Oats")
	})
}

// The footer says why the app stays open even when what asked for the change
// has closed.
func TestQuitSaysWhyOnceTheWindowHasClosed(t *testing.T) {
	inBothSlowly(t, func(t *testing.T, h *harness, v todo.View) {
		mustSaveView(t, h.svc, todo.View{Name: "Taken", Type: todo.ViewTable, Collection: v.Collection})
		h.settle()
		h.press("v")
		h.toRow("Name")
		h.press("enter", "ctrl+u")
		h.typeText("Taken")
		h.press("enter", "esc", "q")
		h.wantFooter(quitting)
		wait(h, 3*time.Second)
		if h.quit {
			t.Error("it quit although the name wasn't saved")
		}
		if !strings.Contains(h.footer(), "Taken") {
			t.Errorf("footer = %q, want it to say why", h.footer())
		}
	})
}

// What finishes after the change that failed doesn't replace the reason.
func TestQuitKeepsSayingWhy(t *testing.T) {
	for _, tc := range []struct {
		name    string
		arrange func(h *harness)
		do      func(h *harness)
		opts    []tui.Option
		want    []string
	}{
		{"tick", nil, func(h *harness) { h.press("space") }, nil, []string{"x Milk", "Oats"}},
		{"delete", nil, func(h *harness) { h.press("d") }, nil, []string{"Oats"}},
		{"undo", func(h *harness) { h.press("space") }, func(h *harness) { h.press("u") }, nil, []string{"Milk", "Oats"}},
		// Of two tasks, as it has to start before the other change and end after it.
		{"redo", func(h *harness) {
			h.press("s", "down", "space", "esc")
			wait(h, 3*time.Second)
			h.press("u")
		}, func(h *harness) { h.press("ctrl+r") }, nil, []string{"x Milk", "x Oats"}},
		{"put", func(h *harness) { h.press("y", "y") }, func(h *harness) { h.press("p") },
			[]tui.Option{withVim()}, []string{"Milk", "Milk", "Oats"}},
		{"nothing more to undo", func(h *harness) { h.press("space") }, func(h *harness) { h.press("u", "u") }, nil, []string{"Milk", "Oats"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inBothSlowly(t, func(t *testing.T, h *harness, v todo.View) {
				mustSaveView(t, h.svc, todo.View{Name: "Taken", Type: todo.ViewTable, Collection: v.Collection})
				if tc.arrange != nil {
					tc.arrange(h)
					wait(h, 3*time.Second)
				}
				rename := func(h *harness) { // which fails after a second
					h.press("v")
					h.toRow("Name")
					h.press("enter", "ctrl+u")
					h.typeText("Taken")
					h.press("enter", "esc", "esc")
				}
				first, second := rename, tc.do
				if tc.name == "redo" { // changing the name leaves nothing to redo
					first, second = tc.do, rename
				}
				first(h)
				wait(h, 500*time.Millisecond)
				second(h)
				h.press("q")
				h.wantFooter(quitting)
				for range 12 {
					if wait(h, 100*time.Millisecond); !strings.Contains(h.footer(), quitting) {
						break
					}
				}
				why := h.footer()
				if !strings.Contains(why, "Taken") || !h.m.Unfinished() {
					t.Fatalf("footer = %q, want it to say why while the other change is being saved", why)
				}
				wait(h, 3*time.Second)
				if got := h.footer(); h.quit || got != why {
					t.Errorf("quit = %v, footer = %q, want it open with %q", h.quit, got, why)
				}
				h.wantTasks(v, tc.want...)
				h.press("down")
				if got := h.footer(); strings.Contains(got, "Taken") {
					t.Errorf("footer = %q, want the reason gone with the next key", got)
				}
			}, tc.opts...)
		})
	}
	t.Run("a title, then a delete", func(t *testing.T) {
		inBothSlowly(t, func(t *testing.T, h *harness, v todo.View) {
			h.press("e", "ctrl+u")
			h.typeText("Bad")
			h.press("enter", "esc")
			wait(h, 300*time.Millisecond)
			h.press("end", "d", "q")
			h.wantFooter(quitting)
			wait(h, 5*time.Second)
			if h.quit {
				t.Error("it quit although the title wasn't saved")
			}
			h.wantFooter("disk full")
			h.wantTasks(v, "Milk")
		})
	})
}

// failedRestores is a service that can't restore anything.
type failedRestores struct{ slowSaves }

func (s failedRestores) Restore(context.Context, todo.TrashRef) (todo.TrashEntry, error) {
	time.Sleep(time.Second)
	return todo.TrashEntry{}, errors.New("disk full")
}

// Neither does an undo that waited for the one that failed.
func TestQuitKeepsSayingWhyAnUndoFailed(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeChecklist(t, svc, "Milk", "Oats")
		h := start(t, failedRestores{slowSaves{slowAdds{svc}}}, 80, 24)
		h.press("d")
		wait(h, 2*time.Second)
		h.press("u", "u", "q")
		wait(h, 3*time.Second)
		if h.quit {
			t.Error("it quit although the undo failed")
		}
		h.wantFooter(`restoring "Milk": disk full`)
	})
}

// slowCounts is a service that takes a while to count what a change would lose.
type slowCounts struct {
	todo.Service
	slow *bool
}

func (s slowCounts) QueryCollection(ctx context.Context, id todo.CollectionID, opts todo.QueryOptions) (todo.ViewResult, error) {
	if *s.slow {
		time.Sleep(time.Second)
	}
	return s.Service.QueryCollection(ctx, id, opts)
}

func (s slowCounts) ListCollections(ctx context.Context) ([]todo.Collection, error) {
	if *s.slow {
		time.Sleep(time.Second)
	}
	return s.Service.ListCollections(ctx)
}

// A question that is still being prepared is asked before the app quits, even if
// the window it is from has been closed, and answering it does what it says.
func TestQuitWaitsForAQuestion(t *testing.T) {
	column := func(h *harness, v todo.View, name string) *todo.Column {
		for _, c := range h.columns(v.Collection) {
			if c.Name == name {
				return &c
			}
		}
		return nil
	}
	for _, tc := range []struct {
		name string
		open func(h *harness)
		do   func(h *harness)
		asks string
		// done reports whether it has been done.
		done func(h *harness, v todo.View) bool
	}{
		{"delete a column", func(h *harness) { h.press("right", "right", "right", "right", "m", "down", "down", "down") },
			func(h *harness) { h.press("enter") }, `Delete column "Priority"?`,
			func(h *harness, v todo.View) bool { return column(h, v, "Priority") == nil }},
		{"delete a column in Collection settings", func(h *harness) { h.press("C"); h.toColumn("Priority") },
			func(h *harness) { h.press("d") }, `Delete column "Priority"?`,
			func(h *harness, v todo.View) bool { return column(h, v, "Priority") == nil }},
		{"delete an option", func(h *harness) { h.press("right", "right", "right", "right", "m", "down", "down", "enter") },
			func(h *harness) { h.press("d") }, `Delete option "Low"?`,
			func(h *harness, v todo.View) bool { return len(column(h, v, "Priority").Options) == 2 }},
		{"delete an option in Collection settings", func(h *harness) { h.openOptions("Priority") },
			func(h *harness) { h.press("d") }, `Delete option "Low"?`,
			func(h *harness, v todo.View) bool { return len(column(h, v, "Priority").Options) == 2 }},
		{"delete a status", func(h *harness) { h.openOptions("Stage"); h.toRow("  Doing") },
			func(h *harness) { h.press("d") }, `Delete status "Doing"?`,
			func(h *harness, v todo.View) bool { return len(column(h, v, "Stage").Statuses()) == 3 }},
		{"merge a category", func(h *harness) { h.openOptions("Stage"); h.toRow("Complete"); h.press("d") },
			func(h *harness) { h.press("enter") }, `Delete category "Complete" and move`,
			func(h *harness, v todo.View) bool { return len(column(h, v, "Stage").Categories) == 2 }},
		{"change a column's type", func(h *harness) { h.press("C"); h.toColumn("Memo"); h.press("t", "down") },
			func(h *harness) { h.press("enter") }, `Change "Memo" from Text to `,
			func(h *harness, v todo.View) bool { return column(h, v, "Memo").Type != todo.TypeText }},
	} {
		for _, answer := range []string{"y", "n"} {
			t.Run(tc.name+", "+answer, func(t *testing.T) {
				test(t, func(t *testing.T) {
					svc, slow := localtest.New(t), false
					v := arrangePage(t, svc)
					for _, c := range mustColumns(t, svc, v.Collection) {
						if c.Name == "Stage" { // merging asks only when a Done when goes
							v.Check = todo.Check{Column: c.ID, Category: c.Categories[2].ID}
						}
					}
					v = mustSaveView(t, svc, v)
					h := start(t, slowCounts{svc, &slow}, 120, 40)
					h.svc = svc
					tc.open(h)
					slow = true
					tc.do(h)
					for range 5 { // the first ones may close a window or a menu
						if h.press("q"); strings.Contains(h.footer(), quitting) {
							break
						}
					}
					h.wantFooter(quitting)
					wait(h, 5*time.Second)
					if h.quit {
						t.Fatal("it quit without asking")
					}
					h.wantConfirm(tc.asks)
					if strings.Contains(h.footer(), "Quitting") {
						t.Errorf("footer = %q, want it not to say that it quits", h.footer())
					}
					h.press(answer)
					wait(h, 5*time.Second)
					if got := tc.done(h, v); got != (answer == "y") {
						t.Errorf("after %s, done = %v", answer, got)
					}
					if h.quit {
						t.Error("it quit once the question was answered")
					}
				})
			})
		}
	}
}
