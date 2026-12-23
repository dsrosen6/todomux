package tui_test

import (
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/tuitest"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// doubleClick clicks twice on the cell (x, y).
func (h *harness) doubleClick(x, y int) {
	h.t.Helper()
	h.click(x, y)
	h.click(x, y)
}

// rowOf returns the screen row that has text.
func (h *harness) rowOf(text string) int {
	h.t.Helper()
	y := slices.IndexFunc(strings.Split(h.screen(), "\n"), func(l string) bool { return strings.Contains(l, text) })
	if y < 0 {
		h.t.Fatalf("no %q on screen:\n%s", text, h.screen())
	}
	return y
}

// secondRow moves the cursor from the first row of the open list to the
// second, and returns a cell of that row, away from what is at its start (a
// box to tick), with the screen as it then is. The cursor is left on the first.
func (h *harness) secondRow(p listPlace) (x, y int, want string) {
	h.t.Helper()
	if p.top != keymap.CommandPalette { // where home is for the text
		h.press("home")
	}
	first := h.drawn()
	h.press("down")
	want = h.drawn()
	h.press("up")
	if h.drawn() != first {
		h.t.Fatalf("up isn't back on the first row:\n%s", h.screen())
	}
	// The cursor's mark or highlight goes from the one row to the other, the
	// lower of the lines that change. What draws all of the screen in other
	// colors, as a list of themes does, has a mark.
	was, now := strings.Split(tuitest.Plain(first), "\n"), strings.Split(tuitest.Plain(want), "\n")
	differ := func(a, b []string) int {
		for y := listScreen.h - 2; y >= 0; y-- { // above the footer
			if a[y] != b[y] {
				return y
			}
		}
		return -1
	}
	if y = differ(was, now); y >= 0 {
		a, b := []rune(was[y]), []rune(now[y])
		for x < min(len(a), len(b)) && a[x] == b[x] {
			x++
		}
		return x + 8, y, want
	}
	styled, then := strings.Split(first, "\n"), strings.Split(want, "\n")
	if y = differ(styled, then); y < 0 {
		h.t.Fatalf("down moves nothing:\n%s", h.screen())
	}
	a, b := cells(styled[y]), cells(then[y])
	for x < len(a) && a[x] == b[x] {
		x++
	}
	return x + 8, y, want
}

// In every list with a cursor a click on a row moves the cursor there, and
// changes nothing else, and a double click does what enter does on it.
func TestListsTakeClicks(t *testing.T) {
	for _, p := range listPlaces {
		if p.top == keymap.HelpPage || p.top == keymap.ConfigProblems { // no rows to pick
			continue
		}
		if p.top == keymap.AssistantSetup { // taller than this screen: see TestAssistantTakesClicks
			continue
		}
		t.Run(p.name, func(t *testing.T) {
			if p.top != keymap.ThemeList { // it draws in other themes, which all apps of a process share
				t.Parallel()
			}
			var entered, stored string
			test(t, func(t *testing.T) {
				h := openList(t, p)
				before := dump(t, h.svc)
				x, y, want := h.secondRow(p)
				h.click(x, y)
				if h.drawn() != want {
					t.Errorf("a click on row %d shows\n%s\nwant what down does\n%s", y, h.screen(), tuitest.Plain(want))
				}
				synctest.Sleep(widget.DoubleClick + time.Millisecond)
				h.click(x, y)
				if h.drawn() != want {
					t.Errorf("a second click later on shows\n%s\nwant no change from\n%s", h.screen(), tuitest.Plain(want))
				}
				if dump(t, h.svc) != before {
					t.Error("a click changed something")
				}
				h.press("enter")
				if entered, stored = h.drawn(), dump(t, h.svc); entered == want {
					t.Errorf("enter does nothing:\n%s", h.screen())
				}
			})
			test(t, func(t *testing.T) {
				h := openList(t, p)
				x, y, _ := h.secondRow(p)
				synctest.Sleep(widget.DoubleClick + time.Millisecond) // as above, for the same time on what is saved
				h.doubleClick(x, y)
				if h.drawn() != entered || dump(t, h.svc) != stored {
					t.Errorf("a double click shows\n%s\nwant what enter does\n%s", h.screen(), tuitest.Plain(entered))
				}
			})
		})
	}
}

// While a name is typed in a list, or a confirm is open over it, clicks do
// nothing.
func TestListsIgnoreClicksWhileTyping(t *testing.T) {
	for _, p := range listPlaces {
		for _, m := range p.made {
			for what, a := range map[string]keymap.Action{"adding": m.add, "renaming": m.rename, "deleting": m.del} {
				if a == "" {
					continue
				}
				t.Run(p.name+"/"+m.kind+"/"+what, func(t *testing.T) {
					t.Parallel()
					test(t, func(t *testing.T) {
						h := openList(t, p)
						m.to(h)
						if a == m.del {
							h.press("delete")
						} else {
							h.press(keymap.Vim().KeysFor(a, h.m.Stack())[0])
						}
						if !h.m.Stack()[0].IsText() && h.m.Stack()[0] != keymap.Confirm {
							t.Skip("it opens no field and asks nothing")
						}
						want := h.drawn()
						for y := 1; y < listScreen.h-1; y++ {
							h.doubleClick(listScreen.w/2, y)
							if h.drawn() != want {
								t.Fatalf("a double click on row %d shows\n%s\nwant no change from\n%s", y, h.screen(), tuitest.Plain(want))
							}
						}
					})
				})
			}
		}
	}
}

// A click on a row of a list that is scrolled away from its cursor leaves the
// list where it is, so that a second one is on the same row.
func TestClickInScrolledList(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeLists(t, svc)
		h := start(t, svc, listScreen.w, listScreen.h)
		h.press("M")
		for range 9 {
			h.wheel(50, 8, tea.MouseWheelDown)
		}
		at, y := h.positions(), h.rowOf("Collection 12")
		h.click(50, y)
		h.wantScreen("› Collection 12")
		if got := h.positions(); !slices.Equal(got, at) || h.rowOf("Collection 12") != y {
			t.Errorf("the click scrolled the list from %q to %q", at, got)
		}
		h.click(50, y)
		h.wantScreen("Collection 12 · collection settings")
	})
}

// Nor does a page scroll to show the whole of a list open in it, as it does for
// a key.
func TestClickInScrolledOpenList(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeLists(t, svc)
		h := start(t, svc, listScreen.w, listScreen.h)
		h.openOptions("Size")
		for range 4 {
			h.wheel(50, 8, tea.MouseWheelUp)
		}
		at, y := h.positions(), h.rowOf("  Size 02")
		h.click(50, y)
		h.wantScreen("› Size 02")
		if got := h.positions(); !slices.Equal(got, at) {
			t.Errorf("the click scrolled the page from %q to %q:\n%s", at, got, h.screen())
		}
		h.click(50, y)
		if got := h.m.Stack()[0]; got != keymap.Editing {
			t.Errorf("a double click leads to %s, want the option's name open:\n%s", got, h.screen())
		}
	})
}

// A click before a key is no half of a double click after it.
func TestKeyBetweenClicks(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeLists(t, svc)
		h := start(t, svc, 100, 30)
		h.press("M")
		y := h.rowOf("Collection 03")
		h.click(50, y)
		h.press("down")
		h.click(50, y)
		h.wantScreen("› Collection 03")
		h.noScreen("collection settings")
	})
}

// Headings, notes and what is outside the window take no click, and one
// outside doesn't close it.
func TestClicksOffRows(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := pageApp(t)
		h.press("C")
		b := h.box("Work · collection settings")
		want := h.drawn()
		for _, y := range []int{h.rowOf("VIEWS"), h.rowOf("COLUMNS"), h.rowOf("VIEWS") - 1} {
			h.doubleClick(b.x+10, y)
		}
		h.doubleClick(b.x-3, b.y+3)
		h.doubleClick(b.x+10, b.y-1)
		h.doubleClick(b.x+10, b.y+b.h)
		if h.drawn() != want {
			t.Errorf("clicks off the rows show\n%s\nwant no change from\n%s", h.screen(), tuitest.Plain(want))
		}
	})
}

// On the task page every line of a field is its row, and what is under Info
// takes no click.
func TestTaskPageTakesClicks(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangePage(t, svc)
		id := taskTitled(t, svc, v, "Report").ID
		body := "one\ntwo\nthree"
		if _, err := svc.UpdateTask(t.Context(), id, todo.TaskPatch{Body: &body}, todo.QueryOptions{}); err != nil {
			t.Fatal(err)
		}
		h := start(t, svc, 120, 50)
		h.press("o")
		want := h.drawn()
		h.doubleClick(40, h.rowOf("Created:"))
		h.doubleClick(40, h.rowOf("Shown in:"))
		if h.drawn() != want {
			t.Errorf("clicks under Info show\n%s", h.screen())
		}
		h.click(40, h.rowOf("two"))
		h.wantPageText("› Notes")
		h.click(40, h.rowOf("two"))
		if got := h.m.Stack()[0]; got != keymap.EditingLines {
			t.Errorf("a double click on the body's second line leads to %s, want its text open:\n%s", got, h.screen())
		}
	})
}

// Every line of an assistant's part is its row, and a double click copies it.
func TestAssistantTakesClicks(t *testing.T) {
	test(t, func(t *testing.T) {
		h := start(t, localtest.New(t), 80, 50, withAssistant(assistantSetup, nil)...)
		h.openAssistant()
		b := h.box(assistantTitle)
		h.click(b.x+10, h.rowOf("An assistant can"))
		h.wantScreen("› Claude Desktop")
		for h.box(assistantTitle); !strings.Contains(h.screen(), "claude mcp add"); {
			h.wheel(b.x+10, b.y+3, tea.MouseWheelDown)
		}
		y := h.rowOf("claude mcp add")
		h.click(b.x+10, y)
		h.wantScreen("› Claude Code")
		h.click(b.x+10, y)
		h.wantCopied(assistantSetup.Parts[1].Copy, "copied the Claude Code command")
	})
}

// The rows of the palette and the Trash take clicks while they are searched.
func TestClicksWhileSearching(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := checklistApp(t, "Milk", "Eggs", "Ham")
		h.press(":")
		h.typeText("settings")
		h.doubleClick(40, h.rowOf("Collection settings: "))
		h.wantScreen("· collection settings")
		h.press("esc")

		h.press("d", "d", "d")
		h.runEntry("trash")
		h.press("/")
		h.typeText("m")
		h.click(40, h.rowOf("Milk"))
		h.wantScreen("› Milk")
		h.typeText("i")
		h.wantScreen("/ mi")
		h.noScreen("Ham")
		h.doubleClick(40, h.rowOf("Milk"))
		h.wantFooter(`Restored "Milk"`)
	})
}

// What a double click would change is refused while the server can't be
// reached, as enter is, and a click still moves the cursor.
func TestDoubleClickOffline(t *testing.T) {
	test(t, func(t *testing.T) {
		o, _ := onlineChecklist(t, "Milk")
		o.press("C")
		o.drop(errUnreachable)
		y := o.rowOf("Title")
		o.click(40, y)
		o.wantScreen("› Aa  Title")
		o.click(40, y)
		o.wantFooterHas(cantChange)
		if o.m.Stack()[0].IsText() {
			t.Errorf("a field opened that can't be saved:\n%s", o.screen())
		}
	})
}
