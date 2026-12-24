package tui_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
)

// wantMode fails the test unless the footer names the mode mode at its right
// end, or none if it is "", and the cursor is a bar in insert mode alone.
func (h *harness) wantMode(mode string) {
	h.t.Helper()
	got := ""
	for _, m := range []string{"INSERT", "NORMAL", "VISUAL", "V-LINE"} {
		if strings.HasSuffix(strings.TrimSpace(h.footer()), "  "+m) {
			got = m
		}
	}
	if got != mode {
		h.t.Errorf("the footer names the mode %q, want %q: %q", got, mode, h.footer())
	}
	c := h.m.View().Cursor
	if bar := c != nil && c.Shape == tea.CursorBar; bar != (mode == "INSERT") {
		h.t.Errorf("in mode %q, whether the cursor is a bar is %v:\n%s", mode, bar, h.screen())
	}
}

// Every field that holds a value has the modes, and esc twice leaves it. What
// asks for something new, or searches, has none.
func TestVimModesInEveryField(t *testing.T) {
	for _, tt := range []struct {
		field string
		open  func(h *harness)
		modes bool
	}{
		{"checklist's title", func(h *harness) { h.runEntry("show view: checks"); h.press("a") }, true},
		{"checklist's new task", func(h *harness) { h.runEntry("show view: checks"); h.press("o") }, true},
		{"cell", func(h *harness) { h.press("a") }, true},
		{"browser's cell", func(h *harness) { h.press("C", "down", "enter", "a") }, true},
		{"task page's title", func(h *harness) { h.press("enter", "a") }, true},
		{"body", func(h *harness) { h.press("enter", "end", "a") }, true},
		{"body's default", func(h *harness) { h.press("C", "end", "enter") }, true},
		{"collection", func(h *harness) { h.press("C", "enter") }, true},
		{"view", func(h *harness) { h.press("C"); h.toRow("Checks"); h.press("r") }, true},
		{"option", func(h *harness) { h.openOptions("Size"); h.press("enter") }, true},
		{"status", func(h *harness) { h.openOptions("Stage"); h.press("down", "enter") }, true},
		{"column menu's column", func(h *harness) { h.press("m", "down", "enter") }, true},
		{"column menu's option", func(h *harness) { h.press("right", "right", "m", "down", "down", "enter", "enter") }, true},
		{"manager's collection", func(h *harness) { h.press("M", "r") }, true},
		{"canvas", func(h *harness) { h.runEntry("rename canvas") }, true},
		{"canvas in the picker", func(h *harness) { h.press("ctrl+w", "t", "r") }, true},
		{"view settings", func(h *harness) { h.press("v"); h.toRow("Name"); h.press("enter") }, true},
		{"filter's value", func(h *harness) {
			h.press("v")
			h.toRow("Filter")
			h.press("enter", "enter", "enter")
		}, true},

		{"new canvas", func(h *harness) { h.runEntry("new canvas") }, false},
		{"new column", func(h *harness) { h.press("C", "o") }, false},
		{"new option", func(h *harness) { h.openOptions("Size"); h.press("o") }, false},
		{"new collection", func(h *harness) { h.press("M"); h.toRow("+ New collection"); h.press("enter") }, false},
		{"option picker", func(h *harness) { h.press("right", "right", "e"); h.typeText("s") }, false},
		{"search", func(h *harness) { h.press("/") }, false},
		{"manager's search", func(h *harness) { h.press("M", "/") }, false},
		{"palette", func(h *harness) { h.press(":") }, false},
	} {
		t.Run(tt.field, func(t *testing.T) {
			t.Parallel()
			test(t, func(t *testing.T) {
				h := fieldsApp(t)
				tt.open(h)
				typing := func() bool { return h.m.Stack()[0].IsText() }
				if !typing() {
					t.Fatalf("no field is open:\n%s", h.screen())
				}
				if !tt.modes {
					h.wantMode("")
					h.press("esc")
					if h.m.Stack()[0] == keymap.Prompt {
						t.Errorf("esc leaves the prompt open:\n%s", h.screen())
					}
					return
				}
				h.wantMode("INSERT")
				h.typeText("a day")
				h.press("esc")
				h.wantMode("NORMAL")
				h.typeText("v")
				h.wantMode("VISUAL")
				h.typeText("V")
				h.wantMode("V-LINE")
				h.press("esc")
				h.wantMode("NORMAL")
				h.typeText("ciw1")
				h.press("esc")
				h.wantMode("NORMAL")
				h.wantScreen("a 1")
				h.press("esc")
				h.wantMode("")
				if typing() {
					t.Errorf("esc in normal mode leaves the field open:\n%s", h.screen())
				}
			})
		})
	}
}

func TestVimModesSave(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := vimChecklist(t, "Buy milk", "Eggs")
		h.keys("a today!!")
		h.press("esc")
		h.wantFooter("enter save · esc save and stop · ctrl+c cancel edit  NORMAL")
		h.wantTasks(v, "Buy milk", "Eggs") // not yet
		h.keys("2bd$")
		h.keys("2")
		h.wantFooter("2 …  NORMAL")
		h.press("esc") // ends the command, not the field
		h.wantMode("NORMAL")
		h.press("enter") // saves from normal mode too
		h.wantTasks(v, "Buy milk", "Eggs")

		// ctrl+c drops it from any mode.
		for _, keys := range []string{"X", "\x1b", "\x1bv"} {
			h.keys("ccJam")
			for _, k := range strings.SplitAfter(keys, "\x1b") {
				if rest, ok := strings.CutSuffix(k, "\x1b"); ok {
					h.keys(rest)
					h.press("esc")
				} else {
					h.keys(k)
				}
			}
			h.press("ctrl+c")
			h.wantMode("")
			h.noScreen("Jam")
		}
		// The keys that delete text while typing do nothing in normal mode.
		h.keys("a")
		h.press("esc", "ctrl+w", "ctrl+u")
		h.wantScreen("Buy milk")
		h.press("ctrl+c")
	})
}

// What is yanked goes on the clipboard, and can be put in another field.
func TestVimYanksBetweenFields(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := vimChecklist(t, "Buy milk", "Eggs")
		h.keys("i")
		h.press("esc")
		h.keys("yiw")
		h.wantFooter("Copied  NORMAL")
		if h.clipboard != "Buy" {
			t.Errorf("the clipboard holds %q, want Buy", h.clipboard)
		}
		h.press("esc")
		h.keys("ji")
		h.press("esc")
		h.keys("P")
		h.press("esc")
		h.wantTasks(v, "Buy milk", "BuyEggs")
		h.wantMode("")
	})
}

func TestVimModesInABody(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangePage(t, svc)
		h := startVim(t, svc, 120, 40)
		h.press("enter", "end", "enter")
		h.wantMode("NORMAL")
		h.keys("cwOne") // the first line's first word
		h.press("enter")
		h.keys("two")
		h.press("esc")
		h.wantMode("NORMAL")
		h.keys("k")
		h.press("enter") // is no command, nor does it save
		h.wantMode("NORMAL")
		h.keys("yyPJ")
		h.press("esc")
		h.wantMode("")
		_, rest, _ := strings.Cut(body, " ")
		if got, want := taskTitled(t, svc, v, "Report").Body, "One One\ntwo "+rest; got != want {
			t.Errorf("the body is %q, want %q", got, want)
		}
	})
}

// With the setting off, and in the standard keymap, fields are as they were.
func TestVimModesOff(t *testing.T) {
	for name, opts := range map[string][]tui.Option{
		"off":      {withVim(), tui.WithVimModes(false)},
		"standard": {tui.WithVimModes(true)},
	} {
		t.Run(name, func(t *testing.T) {
			test(t, func(t *testing.T) {
				svc := localtest.New(t)
				v := arrangeChecklist(t, svc, "Milk")
				h := start(t, svc, 120, 40, opts...)
				h.press("?")
				h.noScreen("normal mode")
				h.press("esc", "e")
				h.wantMode("")
				h.typeText("!")
				h.press("esc")
				h.wantMode("")
				want := "Milk"
				if name == "off" {
					want = "Milk!"
				}
				h.wantTasks(v, want)
				if s := h.m.Stack()[0]; s.IsText() {
					t.Errorf("esc leaves the field open")
				}
			})
		})
	}
}

// The setting applies at once in an open app.
func TestVimModesSetting(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeChecklist(t, svc, "Milk")
		f := newFakeSettings()
		vim := keymap.Vim()
		f.keymap = &vim
		h := start(t, svc, 80, 40, withVim(), tui.WithSettings(f))
		h.keys("e")
		h.wantMode("NORMAL")
		h.press("ctrl+c")
		h.openSettings(f, "vim_modes")
		h.press("enter")
		if got := f.value("vim_modes"); got != "false" {
			t.Fatalf("vim_modes = %s, want false", got)
		}
		h.press("esc")
		h.keys("e")
		h.wantMode("")
		h.typeText("!") // at the end, as ever
		h.wantScreen("Milk!")
	})
}

// The bar is drawn where the text cursor is.
func TestVimCursorPlace(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := vimChecklist(t, "Milk", "Eggs")
		h.keys("ja")
		c := h.m.View().Cursor
		if c == nil {
			t.Fatal("there is no cursor")
		}
		line := []rune(strings.Split(h.screen(), "\n")[c.Y])
		if got := strings.TrimSpace(string(line[:c.X])); !strings.HasSuffix(got, "Eggs") {
			t.Errorf("the cursor is after %q, want Eggs", got)
		}
	})
}

// j and k in normal mode of a one-line field save it and go on to another row.
func TestVimModesUpAndDown(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := vimChecklist(t, "Milk", "Eggs", "Bread", "Tea")
		h.keys("a!")
		h.press("esc")
		h.keys("j")
		h.wantMode("")
		h.wantCursor("Eggs")
		h.wantTasks(v, "Milk!", "Eggs", "Bread", "Tea")

		// With a count, the arrow keys and up.
		h.keys("i")
		h.press("esc")
		h.keys("2j")
		h.wantCursor("Tea")
		h.keys("i")
		h.press("esc", "up")
		h.wantCursor("Bread")
		h.keys("a?")
		h.press("esc")
		h.keys("k")
		h.wantMode("")
		h.wantCursor("Eggs")
		h.wantTasks(v, "Milk!", "Eggs", "Bread?", "Tea")

		// In visual mode, after an operator, and while typing they don't.
		h.keys("i")
		h.press("esc")
		h.keys("vjk")
		h.wantMode("VISUAL")
		h.press("esc")
		h.keys("djdk")
		h.wantMode("NORMAL")
		h.keys("A")
		h.press("down")
		h.wantMode("INSERT")
		h.press("ctrl+c")

		// A new task is added, and the cursor goes to it as it does on esc.
		h.keys("oJam")
		h.press("esc")
		h.keys("j")
		h.wantMode("")
		h.wantTasks(v, "Milk!", "Eggs", "Bread?", "Tea", "Jam")
		h.wantCursor("Jam")
	})
}

// It is so in every list with fields. Text of several lines, and a name asked
// for with no list around it, have no row to go to and stay open.
func TestVimModesUpAndDownInLists(t *testing.T) {
	for _, tt := range []struct {
		field string
		open  func(h *harness)
		stays bool
	}{
		{"cell", func(h *harness) { h.press("a") }, false},
		{"browser's cell", func(h *harness) { h.press("C", "down", "enter", "a") }, false},
		{"task page's title", func(h *harness) { h.press("enter", "a") }, false},
		{"collection", func(h *harness) { h.press("C", "enter") }, false},
		{"option", func(h *harness) { h.openOptions("Size"); h.press("enter") }, false},
		{"column menu's column", func(h *harness) { h.press("m", "down", "enter") }, false},
		{"manager's collection", func(h *harness) { h.press("M", "r") }, false},
		{"canvas in the picker", func(h *harness) { h.press("ctrl+w", "t", "r") }, false},
		{"view settings", func(h *harness) { h.press("v"); h.toRow("Name"); h.press("enter") }, false},
		{"body", func(h *harness) { h.press("enter", "end", "a") }, true},
		{"canvas", func(h *harness) { h.runEntry("rename canvas") }, true},
	} {
		t.Run(tt.field, func(t *testing.T) {
			t.Parallel()
			test(t, func(t *testing.T) {
				h := fieldsApp(t)
				tt.open(h)
				h.press("esc")
				h.wantMode("NORMAL")
				h.press("j")
				want := ""
				if tt.stays {
					want = "NORMAL"
				}
				h.wantMode(want)
			})
		})
	}
}

// In a Table j stays in its column, and a value that isn't valid keeps the
// field open.
func TestVimModesUpAndDownInATable(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		c := mustCreateCollection(t, svc, "Work")
		n := mustAddColumn(t, svc, c.ID, "Hours", todo.TypeNumber)
		for _, title := range []string{"Report", "Shop"} {
			mustCreateTask(t, svc, c.ID, title)
		}
		v := mustSaveView(t, svc, todo.View{Name: "Work", Type: todo.ViewTable, Collection: c.ID})
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: v.ID}})
		h := startVim(t, svc, 100, 30)
		h.press("right", "right")
		h.keys("ax")
		h.press("esc")
		h.keys("j")
		h.wantMode("NORMAL")
		h.keys("cc4")
		h.press("esc")
		h.keys("j")
		h.wantMode("")
		h.wantCell("Shop", "Hours")
		if got := taskTitled(t, svc, v, "Report").Values[n.ID]; got != todo.Number(4) {
			t.Errorf("Hours is %v, want 4", got)
		}
	})
}

// e, and enter on the task page, open text that is there in normal mode at its
// start, and what is blank in insert mode, as i and a open both.
func TestVimModesOnEditing(t *testing.T) {
	for _, tt := range []struct {
		field, mode string
		open        func(h *harness)
	}{
		{"checklist's title", "NORMAL", func(h *harness) { h.runEntry("show view: checks"); h.press("e") }},
		{"cell", "NORMAL", func(h *harness) { h.press("e") }},
		{"browser's cell", "NORMAL", func(h *harness) { h.press("C", "down", "enter", "e") }},
		{"task page's title", "NORMAL", func(h *harness) { h.press("enter", "enter") }},
		{"task page's title with e", "NORMAL", func(h *harness) { h.press("enter", "e") }},
		{"blank body", "INSERT", func(h *harness) { h.press("enter", "end", "enter") }},
		{"at the start", "INSERT", func(h *harness) { h.press("i") }},
		{"at the end", "INSERT", func(h *harness) { h.press("a") }},
		{"cleared", "INSERT", func(h *harness) { h.press("c", "c") }},
		{"new task", "INSERT", func(h *harness) { h.press("o") }},
	} {
		t.Run(tt.field, func(t *testing.T) {
			t.Parallel()
			test(t, func(t *testing.T) {
				h := fieldsApp(t)
				tt.open(h)
				h.wantMode(tt.mode)
				if tt.mode == "NORMAL" {
					h.keys("x") // the first character
					h.wantScreen("eport")
					h.noScreen("Report")
					h.press("esc")
					h.wantMode("")
				}
			})
		})
	}
}
