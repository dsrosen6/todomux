package tui_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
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
