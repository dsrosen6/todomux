package tui_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
)

// withVim starts the app with the vim keymap.
func withVim() tui.Option { return tui.WithKeymap(keymap.Vim()) }

func vimChecklist(t *testing.T, titles ...string) (*harness, todo.View) {
	t.Helper()
	svc := localtest.New(t)
	v := arrangeChecklist(t, svc, titles...)
	return startVim(t, svc, 80, 24), v
}

func vimTable(t *testing.T, rows ...tableRow) (*harness, todo.View) {
	t.Helper()
	svc := localtest.New(t)
	v := arrangeTable(t, svc, rows...)
	return startVim(t, svc, 80, 24), v
}

// startVim is start with the vim keymap.
func startVim(t *testing.T, svc todo.Service, width, height int) *harness {
	t.Helper()
	h := start(t, svc, width, height, withVim())
	h.vim = true
	return h
}

// keys presses s key by key, as typing it does.
func (h *harness) keys(s string) {
	h.t.Helper()
	h.typeText(s)
}

func TestVimMovesOverRows(t *testing.T) {
	test(t, func(t *testing.T) {
		h := longChecklist(t, withVim())
		h.vim = true
		at := func(want string) {
			t.Helper()
			h.wantCursor(want)
		}
		h.keys("G")
		at("Task 30")
		h.keys("gg")
		at("Task 1")
		h.keys("5G")
		at("Task 5")
		h.keys("12gg")
		at("Task 12")
		h.keys("10k")
		at("Task 2")
		h.keys("20j")
		at("Task 22")
		h.keys("99G")
		at("Task 30")
		h.keys("gg")
		h.press("ctrl+d") // 21 rows show
		at("Task 11")
		h.press("ctrl+u")
		at("Task 1")
		h.press("ctrl+f")
		at("Task 21")
		h.press("ctrl+b")
		at("Task 1")
		h.keys("2")
		h.press("ctrl+d")
		at("Task 21")
	})
}

// With the standard keymap a count before end is ignored, as before.
func TestStandardIgnoresCounts(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := checklistApp(t, "Milk", "Eggs", "Bread", "Jam")
		h.press("2", "end")
		h.wantCursor("Jam")
		h.press("home", "3", "d")
		h.wantTasks(v, "Eggs", "Bread", "Jam")
		h.press("2", "a")
		h.press("esc", "q")
		if !h.quit {
			t.Error("q didn't quit")
		}
	})
}

func TestVimColumns(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := vimTable(t, groceries...)
		h.keys("$")
		h.wantCell("Milk", "Urgent")
		h.keys("0")
		h.wantCell("Milk", "Title")
		h.keys("2l")
		h.wantCell("Milk", "Store")
		h.keys("10j") // 0 goes on with the count
		h.wantCell("Bread", "Store")
		h.keys("0")
		h.wantCell("Bread", "Title")
	})
}

func TestVimEditsATask(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := vimChecklist(t, "Milk", "Eggs")
		h.keys("iOat ")
		h.press("esc", "esc")
		h.wantTasks(v, "Oat Milk", "Eggs")
		h.keys("a, 2")
		h.press("enter")
		h.wantTasks(v, "Oat Milk, 2", "Eggs")
		h.keys("ccJam")
		h.press("esc", "esc")
		h.wantTasks(v, "Jam", "Eggs")

		// ctrl+c drops what was typed, and doesn't quit.
		h.keys("aaa")
		h.press("ctrl+c")
		h.noScreen("Jamaa")
		if h.quit {
			t.Fatal("ctrl+c quit the app")
		}
		// A title can't be blank: esc leaves the one there was.
		h.keys("cc")
		h.press("esc", "esc")
		h.wantTasks(v, "Jam", "Eggs")
		h.keys("j")
		h.wantCursor("Eggs")

		h.press("ctrl+c")
		if !h.quit {
			t.Error("ctrl+c on the rows didn't quit")
		}
	})
}

func TestVimAddsTasks(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := vimChecklist(t, "Milk")
		h.keys("o")
		h.wantFooter("enter save & next · esc normal mode · ctrl+c stop adding  INSERT")
		h.typeText("Eggs")
		h.press("enter")
		h.typeText("Bread")
		h.press("esc", "esc") // saves, and opens no other
		h.wantTasks(v, "Milk", "Eggs", "Bread")
		h.keys("kk")
		h.wantCursor("Milk")

		// An empty one isn't added, nor one dropped with ctrl+c.
		h.keys("o")
		h.press("esc", "esc")
		h.keys("oJam")
		h.press("ctrl+c")
		h.wantTasks(v, "Milk", "Eggs", "Bread")
	})
	test(t, func(t *testing.T) {
		h, v := vimTable(t, groceries[0])
		h.keys("oEggs")
		h.press("tab")
		h.typeText("Coop")
		h.press("esc", "esc")
		h.wantRows(v, "Milk|[ ]|Aldi|2|[ ]", "Eggs|[ ]|Coop||[ ]")
		h.keys("o")
		h.press("esc", "esc")
		h.wantRows(v, "Milk|[ ]|Aldi|2|[ ]", "Eggs|[ ]|Coop||[ ]")
		h.wantScreen("2 tasks")
	})
}

func TestVimEditsCells(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := vimTable(t, groceries[0])
		h.keys("2liThe ")
		h.press("esc", "esc")
		h.wantRows(v, "Milk|[ ]|The Aldi|2|[ ]")
		h.keys("ccCoop")
		h.press("esc", "esc")
		h.keys("lcc3")
		h.press("ctrl+c")
		h.wantRows(v, "Milk|[ ]|Coop|2|[ ]")
		// What doesn't read stays open, with the error, until it is dropped.
		h.keys("ccfour")
		h.press("esc", "esc")
		h.wantScreen("four", "number")
		h.press("ctrl+c")
		h.noScreen("four")
		// A cell may be left empty, but not a title.
		h.keys("cc")
		h.press("esc", "esc")
		h.keys("0cc")
		h.press("esc", "esc")
		h.wantRows(v, "Milk|[ ]|Coop||[ ]")
		// Keys that edit toggle a checkbox.
		h.keys("$i")
		h.wantRows(v, "Milk|[ ]|Coop||[x]")
		h.press("space")
		h.wantRows(v, "Milk|[ ]|Coop||[ ]")
	})
}

func TestVimOpensAndCopies(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := vimChecklist(t, "Milk", "Eggs")
		h.keys("yy")
		h.wantCopied("Milk", "Copied Title")
		h.keys("2yy")
		h.wantCopied("Milk\nEggs", "Copied 2 tasks")
		h.press("enter")
		h.wantScreen("· task ─")
		h.keys("iOat ")
		h.press("esc", "esc")
		h.wantTasks(v, "Oat Milk", "Eggs")
		h.keys("yy")
		h.wantCopied("Oat Milk", "Copied Title")
		h.keys("cc")
		h.press("esc", "esc", "esc")
		h.noScreen("· task ─")
		h.wantTasks(v, "Oat Milk", "Eggs")
	})
}

func TestVimDeletesSeveralAsOne(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := vimChecklist(t, "Milk", "Eggs", "Bread", "Jam")
		h.press("d")
		h.wantScreen("d …  d delete task · j delete down")
		h.press("l") // a single d never deletes, nor does a key that is no motion
		h.wantTasks(v, "Milk", "Eggs", "Bread", "Jam")
		h.wantCursor("Milk")

		h.keys("j3dd")
		h.wantFooter("Deleted 3 tasks · u to undo")
		h.wantTasks(v, "Milk")
		h.keys("u")
		h.wantFooter("Restored 3 tasks")
		h.wantTasks(v, "Milk", "Eggs", "Bread", "Jam")
		h.keys("u")
		h.wantFooter("Nothing to undo")

		// Past the end deletes those there are.
		h.keys("gg3j9dd")
		h.wantFooter(`Deleted "Jam" · u to undo`)
		h.keys("kk5dd")
		h.wantTasks(v)
		h.keys("uu")
		h.wantTasks(v, "Milk", "Eggs", "Bread", "Jam")
	})
	test(t, func(t *testing.T) {
		h, v := vimTable(t, groceries...)
		h.keys("2dd")
		h.wantRows(v, "Bread|[ ]|Bakery on Main Street|0.5|[ ]")
		h.keys("u")
		h.wantScreen("3 tasks", "Milk", "Eggs")
	})
}

// Undo brings back what it can of several tasks: not those that have left
// the Trash since.
func TestUndoOfSomeOfSeveral(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := vimChecklist(t, "Milk", "Eggs", "Bread")
		gone := func(names ...string) {
			t.Helper()
			entries, err := h.svc.ListTrash(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range entries {
				for _, n := range names {
					if e.Name == n {
						if err := h.svc.DeleteForGood(t.Context(), e.TrashRef); err != nil {
							t.Fatal(err)
						}
					}
				}
			}
			h.settle()
		}
		h.keys("3dd")
		gone("Eggs")
		h.keys("u")
		h.wantFooter("Restored 2 tasks")
		h.wantTasks(v, "Milk", "Bread")
		h.keys("gg2dd")
		gone("Milk", "Bread")
		h.keys("u")
		h.wantFooter("2 tasks aren't in the Trash anymore")
	})
}

// failingDelete can't delete the task it names.
type failingDelete struct {
	todo.Service
	id todo.TaskID
}

func (f *failingDelete) DeleteTask(ctx context.Context, id todo.TaskID) error {
	if id == f.id {
		return errors.New("the disk is full")
	}
	return f.Service.DeleteTask(ctx, id)
}

// When one of several can't be deleted, the rest comes back on screen and
// what was deleted can be undone.
func TestVimDeleteOfSeveralFailing(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := &failingDelete{Service: localtest.New(t)}
		v := arrangeChecklist(t, svc, "Milk", "Eggs", "Bread")
		svc.id = taskTitled(t, svc, v, "Eggs").ID
		h := startVim(t, svc, 80, 24)
		h.keys("3dd")
		h.wantFooter("the disk is full")
		h.wantTasks(v, "Eggs", "Bread")
		h.wantScreen("[ ] Eggs", "[ ] Bread")
		h.keys("u")
		h.wantTasks(v, "Milk", "Eggs", "Bread")
	})
}

// An undo of several cut short goes on with the rest the next time.
func TestUndoOfSeveralOffline(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeChecklist(t, svc, "Milk", "Eggs", "Bread")
		o := startOnline(t, svc, 80, 24, withVim())
		o.keys("3dd")
		o.r.cutNext(cutBefore)
		o.keys("u")
		o.wantTasks(v)
		o.restore()
		o.keys("u")
		o.wantTasks(v, "Milk", "Eggs", "Bread")
	})
}

func TestVimLists(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		twoCanvases(t, svc)
		h := startVim(t, svc, 80, 24)
		h.press("ctrl+w", "t")
		h.keys("Gkd")
		h.press("esc") // ends the sequence
		h.wantTabs("◆ Main  Work")
		h.keys("dd")
		h.wantTabs("◆ Main")
		h.wantScreen(`Deleted "Work" · u to undo`)
		h.press("esc")
		h.keys("u")
		h.wantTabs("◆ Main  Work")
	})
	test(t, func(t *testing.T) {
		h, _ := vimTable(t, groceries...)
		// The column menu: the cursor skips what can't be chosen, such as
		// hiding the Title column.
		h.keys("lmG")
		h.wantOn("Hide column")
		h.keys("1G")
		h.wantOn("Add column")
		h.press("esc")
		h.keys("0m12G")
		h.wantOn("Wrap: off")
		h.press("ctrl+u") // half of the six that can be chosen
		h.wantOn("Sort ascending")
	})
}

// wantOn fails the test unless the row or menu entry showing name is
// highlighted: where the cursor is, with nothing pressed to find out.
func (h *harness) wantOn(name string) {
	h.t.Helper()
	for y, l := range strings.Split(h.screen(), "\n") {
		before, _, ok := strings.Cut(l, name)
		if !ok {
			continue
		}
		from := len([]rune(before))
		// Letters a search matched have a background of their own.
		if !slices.ContainsFunc(cells(h.rawLine(y))[from:from+len([]rune(name))], hasSelectionBg) {
			h.t.Errorf("%q isn't highlighted:\n%s", name, h.screen())
		}
		return
	}
	h.t.Errorf("screen does not contain %q:\n%s", name, h.screen())
}

func TestVimCanvasKeys(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeThreeViews(t, svc)
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: v.threeWidgets()})
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Work", Root: todo.WidgetNode{}})
		h := startVim(t, svc, 120, 40)
		w := func(keys ...string) {
			t.Helper()
			h.press("ctrl+w")
			h.press(keys...)
		}
		// A is left of B, which is above C.
		w("l")
		h.wantFocus("Task B")
		w("j")
		h.wantFocus("Task C")
		w("k")
		h.wantFocus("Task B")
		w("h")
		h.wantFocus("Task A")
		h.keys("L")
		h.wantFocus("Task B")
		h.keys("H")

		width := func(title string) int { t.Helper(); return h.box(title).w }
		height := func(title string) int { t.Helper(); return h.box(title).h }
		// The focused widget's own size changes, whichever side it is on.
		a := width("A")
		w(">")
		if got := width("A"); got <= a {
			t.Errorf("A is %d wide after >, was %d", got, a)
		}
		w("l")
		b := width("B")
		h.keys("3")
		w(">")
		if got := width("B"); got < b+15 { // three steps of a twentieth of 120
			t.Errorf("B is %d wide after 3 ctrl+w >, was %d", got, b)
		}
		w("<")
		w("j")
		c := height("C")
		w("+")
		if got := height("C"); got <= c {
			t.Errorf("C is %d tall after +, was %d", got, c)
		}
		w("-")
		if got := height("C"); got != c {
			t.Errorf("C is %d tall after -, want %d again", got, c)
		}
		w("shift+up")
		if got := height("C"); got <= c {
			t.Errorf("C is %d tall after shift+up, was %d", got, c)
		}

		w("o")
		h.noScreen("─ A ─")
		h.keys("z")
		h.wantScreen("─ A ─")

		h.keys("gt")
		h.wantTabs("Main  ◆ Work")
		h.keys("gT")
		h.wantTabs("◆ Main  Work")
		h.keys("][")
		h.wantTabs("◆ Main  Work")
		// With a count, gt goes to that canvas and gT that many back.
		h.keys("2gt")
		h.wantTabs("Main  ◆ Work")
		h.keys("2gt")
		h.wantTabs("Main  ◆ Work")
		h.keys("9gt")
		h.wantTabs("Main  ◆ Work")
		h.keys("3gT")
		h.wantTabs("◆ Main  Work")

		w("v")
		h.wantScreen("─ Empty widget ─")
		w("c")
		h.wantConfirm("Close the empty widget?")
		h.keys("y")
		w("s")
		h.wantScreen("─ Empty widget ─")
		w("q")
		h.keys("y")
		h.noScreen("Empty widget")

		w("t")
		h.wantScreen("─ Canvases ─")
		h.press("esc")
		w("T")
		h.typeText("New")
		h.press("esc") // asks for a name, so it cancels
		h.wantTabs("◆ Main  Work")
		w("T")
		h.typeText("New")
		h.press("ctrl+c")
		h.wantTabs("◆ Main  Work")
		w("T")
		h.typeText("New")
		h.press("enter")
		h.wantTabs("Main  Work  ◆ New")
		if h.quit {
			t.Error("the app quit")
		}
	})
}

func TestVimSearch(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := vimChecklist(t, chores...)
		h.keys("j")
		h.keys("/the")
		// Every task stays, and the cursor is on the first match from where
		// it was.
		h.wantScreen(" / the\n [ ] Call the dentist\n [ ] Buy milk\n [ ] Prefix the notes\n", "3 matches in 5 tasks")
		h.wantOn("Prefix the notes")
		h.wantFooter("enter keep search · esc cancel search")
		h.typeText(" tap")
		h.wantOn("Fix the tap")
		h.press("ctrl+w", "ctrl+w") // nothing typed: back where it was
		h.wantOn("Buy milk")
		h.typeText("dent")
		h.wantOn("Dentist appointment")
		h.press("esc")
		h.wantCursor("Buy milk")
		h.noSearch()
		h.wantScreen("─ 5 tasks ─╮")

		h.keys("/dent")
		h.press("enter")
		h.wantCursor("Dentist appointment")
		h.wantFooter("space toggle Done · o add task · n next · esc clear search · ? help")
		h.keys("n") // round the end
		h.wantCursor("Call the dentist")
		h.keys("n")
		h.wantCursor("Dentist appointment")
		h.keys("NN")
		h.wantCursor("Dentist appointment")
		h.keys("3n")
		h.wantCursor("Call the dentist")
		h.keys("j")
		h.press("esc")
		h.noSearch()
		h.wantCursor("Buy milk")
		h.keys("n")
		h.wantFooter("There is no search to go on with: / starts one")

		// Nothing is hidden, so adding and deleting keep the search.
		h.keys("/fix")
		h.press("enter")
		h.wantCursor("Prefix the notes")
		h.keys("oFix the car")
		h.press("esc", "esc")
		h.wantScreen(" / fix\n", "3 matches in 6 tasks")
		h.keys("ggn2dd")
		h.wantTasks(v, "Call the dentist", "Buy milk", "Fix the tap", "Fix the car")
	})
}

// Opening the search again starts a new one, as in Vim, and cancelling that
// goes back to the one before.
func TestVimSearchAgain(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := vimChecklist(t, chores...)
		h.keys("/milk")
		h.press("enter")
		h.keys("/")
		h.wantScreen(" /\n")
		h.typeText("tap")
		h.wantOn("Fix the tap")
		h.press("esc")
		h.wantCursor("Buy milk")
		h.wantScreen(" / milk\n", "1 match in 5 tasks")
		h.keys("/dent")
		h.press("enter")
		h.wantCursor("Dentist appointment")
		h.keys("/")
		h.press("enter") // goes on with the one before
		h.wantCursor("Call the dentist")
		h.wantScreen(" / dent\n")

		h.keys("/zzz")
		h.wantOn("Call the dentist")
		h.press("enter")
		h.keys("n")
		h.wantFooter("No tasks match your search")
		h.wantScreen("0 matches in 5 tasks", "Buy milk")
	})
}

func TestVimTableSearch(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := vimTable(t, groceries...)
		h.keys("j$/bakery")
		h.wantScreen("Milk", "Eggs", "Bread")
		h.press("enter")
		h.wantCell("Bread", "Store")
		h.press("esc")
		h.wantCell("Bread", "Store")
		h.keys("gg$/aldi")
		h.press("esc")
		h.wantCell("Milk", "Urgent")
		h.keys("/i")
		h.press("enter")
		h.wantCell("Milk", "Title")
		h.keys("n")
		h.wantCell("Bread", "Store")
		h.keys("$n")
		h.wantCell("Milk", "Title")
	})
}

// The match under the cursor looks different from the others.
func TestVimSearchHighlights(t *testing.T) {
	current := sgr(defaultTheme.Selection)
	lit := func(t *testing.T, h *harness, text, want string, color string) {
		t.Helper()
		for y, l := range strings.Split(h.screen(), "\n") {
			if !strings.Contains(l, text) {
				continue
			}
			got := ""
			for _, c := range cells(h.rawLine(y)) {
				if c.fg == color && strings.TrimSpace(c.text) != "" && !strings.Contains("│┃╭╮╰╯─", c.text) {
					got += c.text
				}
			}
			if got != want {
				t.Errorf("on the line showing %q, %q is in that color, want %q", text, got, want)
			}
			return
		}
		t.Errorf("no line shows %q:\n%s", text, h.screen())
	}
	test(t, func(t *testing.T) {
		h, _ := vimChecklist(t, chores...)
		h.keys("/fix")
		lit(t, h, "Prefix", "fix", current)
		lit(t, h, "Fix the tap", "", current)
		lit(t, h, "Fix the tap", "Fix", accentFg)
		h.press("enter")
		h.keys("n")
		lit(t, h, "Prefix", "fix", accentFg)
		lit(t, h, "Fix the tap", "Fix", current)
	})
	test(t, func(t *testing.T) {
		h, _ := vimTable(t, groceries...)
		h.keys("/br")
		h.press("enter")
		lit(t, h, "Bread", "Br", current)
		h.keys("gg")
		lit(t, h, "Bread", "BrBr", accentFg) // and Bakery's B and r
	})
}

// As in Vim, :q closes the widget and quits only from the last one, and :qa
// always quits.
func TestVimQuitClosesWidgets(t *testing.T) {
	two := func(t *testing.T) (*harness, func(string)) {
		h, _ := vimChecklist(t, "Milk")
		h.press("ctrl+w", "v")
		h.wantScreen("─ Empty widget ─")
		return h, func(cmd string) {
			h.keys(":" + cmd)
			h.press("enter")
		}
	}
	for _, cmd := range []string{"q", "wq", "x"} {
		test(t, func(t *testing.T) {
			h, run := two(t)
			run(cmd)
			h.wantConfirm("Close the empty widget?")
			h.keys("n")
			h.wantScreen("─ Empty widget ─")
			run(cmd)
			h.keys("y")
			h.noScreen("Empty widget")
			if h.quit {
				t.Fatalf(":%s quit with a widget left", cmd)
			}
			run(cmd)
			if !h.quit {
				t.Errorf(":%s didn't quit from the last widget", cmd)
			}
		})
		test(t, func(t *testing.T) {
			h, run := two(t)
			run(cmd + "!")
			h.noScreen("Empty widget", "─ Confirm ─")
			if h.quit {
				t.Errorf(":%s! quit with a widget left", cmd)
			}
		})
	}
	for _, cmd := range []string{"qa", "wqa", "xa", "qa!"} {
		test(t, func(t *testing.T) {
			h, run := two(t)
			run(cmd)
			if !h.quit {
				t.Errorf(":%s didn't quit", cmd)
			}
		})
	}
}

// ctrl+w q never quits: pressed again it answers its own question, and no
// other one, and in a window it does nothing.
func TestVimCloseKeysNeverQuit(t *testing.T) {
	for _, key := range []string{"q", "c", "x"} {
		test(t, func(t *testing.T) {
			h, v := vimChecklist(t, "Milk")
			h.press("ctrl+w", "v", "ctrl+w", key)
			h.wantConfirm("Close the empty widget?")
			h.press("ctrl+w", key)
			h.noScreen("Empty widget", "─ Confirm ─")
			h.wantTasks(v, "Milk")

			h.press("?", "ctrl+w", key)
			h.wantScreen("─ Help ─")
			h.press("esc", "C", "ctrl+w", key)
			h.wantScreen("collection settings ─")
			if h.quit {
				t.Errorf("ctrl+w %s quit", key)
			}
		})
	}
	test(t, func(t *testing.T) {
		h, _ := vimChecklist(t, "Milk")
		h.keys("dd")
		h.keys(":trash") // where deleting asks
		h.press("enter")
		h.wantScreen("─ Trash ─")
		h.keys("dd")
		h.wantScreen("─ Confirm ─")
		h.press("ctrl+w", "q")
		h.wantScreen("─ Confirm ─")
		if h.quit {
			t.Error("ctrl+w q quit")
		}
	})
}

func TestVimPaletteCommands(t *testing.T) {
	for _, cmd := range []string{"q", "q!", "wq", "wq!", "x", "x!", "qa", "qa!", "wqa", "wqa!", "xa", "xa!"} {
		test(t, func(t *testing.T) {
			h, _ := vimChecklist(t, "Milk")
			h.keys(":" + cmd)
			h.press("enter")
			if !h.quit {
				t.Errorf(":%s didn't quit:\n%s", cmd, h.screen())
			}
		})
	}
	test(t, func(t *testing.T) {
		h := longChecklist(t, withVim())
		h.vim = true
		run := func(cmd string) {
			t.Helper()
			h.keys(":" + cmd)
			h.press("enter")
		}
		run("w")
		h.wantFooter("Everything is already saved")
		h.noScreen("Confirm")
		run("17")
		h.wantCursor("Task 17")
		run("0")
		h.wantCursor("Task 1")
		run("99999999999999999999")
		h.wantCursor("Task 30")
		h.keys("/task 2")
		h.press("enter")
		run("noh")
		h.noScreen(" / task 2", "matches in")
		h.wantCursor("Task 2")
		run("h")
		h.wantScreen("─ Help ─")
		h.press("esc")
		run("vs")
		h.wantScreen("─ Empty widget ─")
		a := h.box("Empty widget")
		run("sp")
		if b := h.box("Empty widget"); a.x == 0 || b.x != a.x {
			t.Errorf("after :vs the widget is at %+v, and after :sp the first is at %+v", a, b)
		}
		// Anything else searches as ever.
		run("settings")
		h.wantScreen("settings")
	})
	// The standard keymap has none.
	test(t, func(t *testing.T) {
		h, _ := checklistApp(t, "Milk")
		h.press(":")
		h.typeText("w")
		h.noScreen("already saved")
		h.press("esc", ":")
		h.typeText("1")
		h.noScreen("Go to row")
	})
}

func TestVimSearchesStillNarrow(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := vimChecklist(t, chores...)
		h.send(tea.WindowSizeMsg{Width: 120, Height: 50})
		h.keys("?/half")
		h.wantModal("Help", "ctrl+d half a page down")
		if got := h.modal("Help"); strings.Contains(got, "add task") {
			t.Errorf("help isn't narrowed: %s", got)
		}
		h.press("ctrl+c") // clears it, rather than quitting
		h.wantModal("Help", "add task")
		if h.quit {
			t.Error("ctrl+c quit the app")
		}
	})
}

func TestVimHelp(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeTable(t, svc, groceries...)
		h := startVim(t, svc, 160, 60)
		h.keys("?")
		h.wantHelpEntry("gg, home", "top")
		h.wantHelpEntry("G, end", "bottom")
		h.wantHelpEntry("dd, delete", "delete task")
		h.wantHelpEntry("dj, dk, dgg, dG", "delete up to there")
		h.wantHelpEntry("yj, yk, ygg, yG", "copy up to there")
		h.wantHelpEntry("p", "put tasks below")
		h.wantHelpEntry("ctrl+r", "redo")
		h.wantHelpEntry("cc", "clear and edit")
		h.wantHelpEntry("], gt", "next canvas")
		h.wantHelpEntry("v, |", "split right")
		h.wantHelpEntry("<", "narrower")
	})
	goldenWith(t, "vim-help", []tui.Option{withVim()}, func(t *testing.T, svc todo.Service) {
		arrangeTable(t, svc, groceries...)
	}, func(h *harness) { h.press("?") })
}

// The hints are the keymap's, the keys that go on from a first one too.
func TestVimHints(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := vimChecklist(t, "Milk")
		h.wantFooter("space toggle Done · o add task · / search · dd delete task · ? help")
		h.press("ctrl+w")
		h.wantScreen("ctrl+w …  v split right · s split below · c close widget · t canvases")
		h.press("esc")
		h.press("g")
		h.wantScreen("g top", "t next canvas", "T previous canvas")
	})
}

// Everything that follows from the keymap changes with it, live: the keys,
// what a search already typed does, and the palette's commands.
func TestKeymapChangedElsewhere(t *testing.T) {
	test(t, func(t *testing.T) {
		f := newFakeSettings()
		h := startTrips(t, f)
		use := func(k keymap.Keymap) {
			t.Helper()
			f.keymap, h.vim = &k, k.LikeVim()
			f.tell(nil)
			h.later()
		}
		h.press("end")
		h.search("flight")
		h.press("enter")
		h.wantScreen("1 of 3 tasks")
		h.noScreen("Train")

		use(keymap.Vim())
		h.wantScreen(" / flight", "Train", "Boat", "1 match in 3 tasks", "n next ·")
		h.keys("G")
		h.wantCursor("Boat")
		h.keys("n")
		h.wantCursor("Flight")
		h.keys(":w")
		h.wantScreen("Everything is already saved")
		h.press("esc")

		use(keymap.Standard())
		h.wantScreen("1 of 3 tasks")
		h.noScreen("Train")
		h.press("esc")

		// One being typed is left alone until it is done.
		h.press("/")
		h.typeText("bo")
		use(keymap.Vim())
		h.noScreen("Train")
		h.typeText("a")
		h.press("enter")
		h.wantScreen(" / boa", "Train", "1 match in 3 tasks")
		h.wantCursor("Boat")
	})
}

// So too from the Settings menu.
func TestKeymapChangedInTheMenu(t *testing.T) {
	test(t, func(t *testing.T) {
		f := newFakeSettings()
		f.list = append([]tui.Setting{{Key: "keymap", Label: "Keymap", Value: "standard", Values: keymap.Presets()}}, f.list...)
		h := startTrips(t, f)
		h.search("flight")
		h.press("enter")
		h.noScreen("Train")
		h.openSettings(f, "keymap")
		f.keymap = new(keymap.Vim())
		h.press("enter")
		h.keys("Gdgg") // in the menu too
		h.press("esc")
		h.wantScreen(" / flight", "Train", "1 match in 3 tasks")
		h.keys("Gdd")
		h.wantScreen(`Deleted "Boat"`)
	})
}

// With the server out of reach, what would change something is refused, and
// esc keeps the field open with what was typed.
func TestVimOffline(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeChecklist(t, svc, "Milk", "Eggs")
		o := startOnline(t, svc, 80, 24, withVim())
		o.keys("a!")
		o.drop(errUnreachable)
		o.press("esc", "esc")
		o.wantScreen("Milk!")
		o.restore()
		o.press("esc")
		o.wantTasks(v, "Milk!", "Eggs")
		o.drop(errUnreachable)
		for _, keys := range []string{"i", "cc", "dd", "o"} {
			o.keys(keys)
		}
		o.press("ctrl+w", ">")
		o.restore()
		o.wantTasks(v, "Milk!", "Eggs")
	})
}

// A count goes first, and half a page and a row number work over text that
// only scrolls.
func TestVimScrollsHelp(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := vimChecklist(t, "Milk")
		h.send(tea.WindowSizeMsg{Width: 60, Height: 14})
		h.keys("?")
		top := h.modal("Help")
		h.press("ctrl+d")
		if h.modal("Help") == top {
			t.Error("ctrl+d didn't scroll help")
		}
		h.press("ctrl+u")
		if got := h.modal("Help"); got != top {
			t.Errorf("after ctrl+u help reads %s, want %s", got, top)
		}
		h.wait(time.Second)
	})
}

// Wherever a field holds something's name or value, esc saves it and ctrl+c
// drops what was typed, and a blank one leaves what there was; a field that
// names something new is cancelled by either.
func TestVimFieldsInDialogs(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeTable(t, svc, groceries...)
		h := startVim(t, svc, 100, 40)
		collection := func(want string) {
			t.Helper()
			if got := mustList(t, svc)[0].Name; got != want {
				t.Errorf("the collection is called %q, want %q", got, want)
			}
		}
		fields := func(open func(), name func(want string), was string) {
			t.Helper()
			open()
			h.typeText("X")
			h.press("ctrl+c")
			name(was)
			open()
			h.press("ctrl+w")
			h.press("esc", "esc")
			name(was)
			open()
			h.typeText("Y")
			h.press("esc", "esc")
			name(was + "Y")
			if h.quit {
				t.Fatal("the app quit")
			}
		}

		// The collection's name, in the manager.
		h.keys("M")
		fields(func() { h.keys("r") }, collection, "Groceries")
		// A new collection's.
		h.keys("jccNew")
		h.press("enter")
		h.typeText("New")
		h.press("esc")
		h.press("enter")
		h.typeText("New")
		h.press("ctrl+c")
		if got := len(mustList(t, svc)); got != 1 {
			t.Errorf("there are %d collections, want 1", got)
		}
		h.wantScreen("─ Collections ─")
		h.press("esc")

		// The canvas's.
		fields(func() { h.press("ctrl+w"); h.keys("r") }, func(want string) {
			t.Helper()
			h.noScreen("Rename canvas")
			h.wantScreen("◆ " + want + " ")
		}, "Main")

		// In Collection settings, and a new column's.
		h.keys("C")
		fields(func() { h.press("enter") }, collection, "GroceriesY")
		h.keys("o")
		h.typeText("New")
		h.press("esc")
		h.wantScreen("enter new column")
		h.press("esc")

		// The view's, in View settings.
		h.keys("v")
		fields(func() { h.keys("2G"); h.press("enter") }, func(want string) {
			t.Helper()
			if got := h.view(v.ID).Name; got != want {
				t.Errorf("the view is called %q, want %q", got, want)
			}
		}, "Groceries")
		h.press("esc")

		// A column's, in its menu, which closes.
		h.keys("2lmj")
		h.press("enter", "ctrl+w")
		h.typeText("Shop")
		h.press("esc", "esc")
		h.wantScreen("│ Shop ")
		h.noScreen("Add column", "Store")
	})
}

// A single d never deletes anything in a dialog either.
func TestVimDeletesInDialogs(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := vimTable(t, groceries...)
		h.keys("dd")
		h.press("M", "G", "enter")
		h.wantScreen("─ Trash ", "Milk")
		h.keys("d")
		h.press("down")
		h.noScreen("Confirm")
		h.keys("dd")
		h.wantConfirm(`"Milk"`)
		h.keys("y")
		h.wantScreen("Deleted \"Milk\" for good")
		h.press("esc")
		h.keys("ggd")
		h.press("down", "up")
		h.noScreen("Confirm")
		h.keys("dd")
		h.wantConfirm("Groceries")
	})
}

// Wherever text is typed that isn't a value on one line, ctrl+c does what esc
// does, and never quits.
func TestVimCtrlCCancels(t *testing.T) {
	stays := func(h *harness) {
		h.t.Helper()
		h.press("ctrl+c")
		if h.quit {
			h.t.Fatal("ctrl+c quit the app")
		}
	}
	t.Run("search", func(t *testing.T) {
		test(t, func(t *testing.T) {
			h, _ := vimChecklist(t, chores...)
			h.keys("j/dent")
			h.wantOn("Dentist appointment")
			stays(h)
			h.noSearch()
			h.wantCursor("Buy milk")
		})
	})
	t.Run("palette", func(t *testing.T) {
		test(t, func(t *testing.T) {
			h, _ := vimChecklist(t, "Milk")
			h.keys(":abc")
			h.wantScreen("─ Command palette ─")
			stays(h)
			h.noScreen("─ Command palette ─")
			h.wantCursor("Milk")
		})
	})
	t.Run("trash search", func(t *testing.T) {
		test(t, func(t *testing.T) {
			h, _ := vimChecklist(t, "Milk", "Eggs")
			h.keys("dddd")
			h.press("M", "G", "enter")
			h.keys("/milk")
			h.noScreen("Eggs")
			stays(h)
			h.wantScreen("─ Trash ", "Milk", "Eggs")
		})
	})
	t.Run("option picker", func(t *testing.T) {
		// Priority and Tags, in a Table and on the task page.
		for _, onPage := range []bool{false, true} {
			for _, col := range []struct{ name, new, was string }{{"Priority", "low", "High"}, {"Tags", "hom", "work,urgent"}} {
				test(t, func(t *testing.T) {
					svc := localtest.New(t)
					v := arrangePage(t, svc)
					h := startVim(t, svc, 120, 40)
					if onPage {
						h.press("enter")
					}
					for _, c := range h.columns(v.Collection) {
						if onPage {
							h.press("down")
						} else {
							h.press("right")
						}
						if c.Name == col.name {
							break
						}
					}
					h.press("e")
					h.onPicker("type to filter")
					h.typeText(col.new)
					stays(h) // clears the text first, as esc does
					h.onPicker("type to filter")
					h.press("down")
					stays(h)
					h.offPicker("type to filter")
					h.wantPicked(v, "Report", col.name, col.was)
				})
			}
		}
	})
	t.Run("server connection", func(t *testing.T) {
		test(t, func(t *testing.T) {
			m := startMachine(t, withVim())
			m.open()
			m.paste(nasCode)
			m.wantScreen(connectTitle)
			stays(m.harness)
			m.noScreen(connectTitle)
			m.wantCode("")
		})
		test(t, func(t *testing.T) {
			m := startConnected(t, withVim())
			m.open()
			m.press("enter") // Change the address
			m.typeText("9")
			stays(m.harness) // back to the menu
			m.wantScreen(serverTitle, "› Change the address")
			stays(m.harness) // and then to the canvas
			m.noScreen(serverTitle)
		})
	})
}

// In a text of several lines esc saves, and ctrl+c leaves the text as it was
// before it was opened.
func TestVimCtrlCDropsLines(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangePage(t, svc)
		h := startVim(t, svc, 120, 40)
		h.press("enter")
		h.keys("G")
		for _, open := range []string{"a", "i", "c c"} {
			h.press(strings.Fields(open)...)
			h.wantFooter("ctrl+s save · esc normal mode · ctrl+c cancel edit  INSERT")
			h.typeText("Dropped")
			h.press("enter")
			h.typeText("too")
			h.press("ctrl+c")
			if h.quit {
				t.Fatal("ctrl+c quit the app")
			}
			h.noScreen("Dropped")
			h.wantPageText("The draft is in the shared folder.", "Ask Lee about the appendix.")
			h.wantScreen("─ Work · task ")
			if got := taskTitled(t, svc, v, "Report").Body; got != body {
				t.Errorf("after %s, Notes = %q, want them as they were", open, got)
			}
		}
		h.press("a")
		h.typeText(" Kept")
		h.press("esc", "esc")
		if got := taskTitled(t, svc, v, "Report").Body; got != body+" Kept" {
			t.Errorf("Notes = %q, want what esc saved", got)
		}
	})
	// The Notes new tasks start with.
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeTable(t, svc, groceries...)
		if _, err := svc.SetBodyDefault(t.Context(), v.Collection, "Where:"); err != nil {
			t.Fatal(err)
		}
		h := startVim(t, svc, 120, 40)
		h.keys("CG")
		h.press("enter")
		h.wantFooter("ctrl+s save · esc normal mode · ctrl+c cancel  INSERT")
		h.typeText("Dropped")
		h.press("ctrl+c")
		if h.quit {
			t.Fatal("ctrl+c quit the app")
		}
		h.noScreen("Dropped")
		h.wantScreen("collection settings", "Where:")
		if got := mustList(t, svc)[0].BodyDefault; got != "Where:" {
			t.Errorf("new tasks' Notes = %q, want them as they were", got)
		}
	})
}

// With the server out of reach a text can't be saved, so ctrl+c is the way out.
func TestVimCtrlCDropsLinesOffline(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangePage(t, svc)
		o := startOnline(t, svc, 120, 40, withVim())
		o.press("enter", "G", "enter")
		o.typeText("Dropped")
		o.drop(errUnreachable)
		o.press("esc", "esc")
		o.wantFooterHas(cantSave)
		o.press("ctrl+c")
		o.noScreen("Dropped")
		o.wantScreen("─ Work · task ")
		o.restore()
		if got := taskTitled(t, svc, v, "Report").Body; got != body {
			t.Errorf("Notes = %q, want them as they were", got)
		}
	})
}
