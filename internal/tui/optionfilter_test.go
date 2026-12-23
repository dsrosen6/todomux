package tui_test

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/tuitest"
)

// pickerPlaces are where an option picker opens: each opens the one on
// Report's column named col.
var pickerPlaces = map[string]func(h *harness, v todo.View, col string){
	"table": func(h *harness, v todo.View, col string) { h.openCell(v, col) },
	"browser": func(h *harness, v todo.View, col string) {
		h.press("C", "down", "enter")
		h.openCell(v, col)
	},
	"task page": func(h *harness, v todo.View, col string) {
		h.t.Helper()
		for i, c := range h.columns(v.Collection) {
			if c.Name == col {
				h.openField(i + 1)
				return
			}
		}
		h.t.Fatalf("no column %q", col)
	},
}

// openCell edits the first row's cell of the column named col.
func (h *harness) openCell(v todo.View, col string) {
	h.t.Helper()
	h.press("home")
	for _, c := range h.columns(v.Collection) {
		h.press("right")
		if c.Name == col {
			h.press("enter")
			return
		}
	}
	h.t.Fatalf("no column %q", col)
}

// inPlaces runs fn with a picker open on Report's column named col, in
// each place one opens.
func inPlaces(t *testing.T, col string, fn func(h *harness, v todo.View), opts ...tui.Option) {
	t.Helper()
	for name, open := range pickerPlaces {
		t.Run(name, func(t *testing.T) {
			test(t, func(t *testing.T) {
				svc := localtest.New(t)
				v := arrangePage(t, svc)
				h := start(t, svc, 120, 40, opts...)
				open(h, v, col)
				fn(h, v)
			})
		})
	}
}

// onPicker fails the test unless the screen reads each of want, leaving
// out frames, marks and the cursor, and collapsing spaces.
func (h *harness) onPicker(want ...string) {
	h.t.Helper()
	s := collapse([]string{strings.NewReplacer("│", " ", "›", " ", "✓", " ", "(•)", " ", "( )", " ", "[x]", " ", "[ ]", " ").Replace(h.screen())})
	for _, w := range want {
		if !strings.Contains(s, w) {
			h.t.Errorf("picker does not read %q:\n%s", w, h.screen())
		}
	}
}

// offPicker fails the test if any of unwanted is on screen.
func (h *harness) offPicker(unwanted ...string) {
	h.t.Helper()
	for _, u := range unwanted {
		if strings.Contains(h.screen(), u) {
			h.t.Errorf("screen has %q:\n%s", u, h.screen())
		}
	}
}

func TestOptionFilterSelect(t *testing.T) {
	inPlaces(t, "Priority", func(h *harness, v todo.View) {
		h.wantFooter("enter select · space toggle · esc cancel")
		h.onPicker("type to filter")
		// Letters are text: j and k don't move, q doesn't quit.
		h.typeText("jkq")
		h.onPicker("jkq", `+ New option "jkq"`)
		h.offPicker("Med", "type to filter", "+ New option…")
		h.wantFooter("enter new option · esc clear text")
		// esc clears the text, the cursor back on High; esc again closes.
		h.press("esc")
		h.onPicker("type to filter", "Low", "Med", "+ New option…")
		h.wantFooter("enter select · space toggle · esc cancel")
		h.press("esc")
		h.offPicker("type to filter")
		h.wantPicked(v, "Report", "Priority", "High")

		// enter chooses the match and closes.
		h.press("enter")
		h.typeText("me")
		h.offPicker("Low")
		h.wantFooter("enter select · esc clear text")
		h.press("enter")
		h.offPicker("type to filter", `"me"`)
		h.wantPicked(v, "Report", "Priority", "Med")

		// With nothing typed again, space toggles: it clears the value.
		h.press("enter")
		h.typeText("lo")
		h.press("ctrl+w", "down", "space")
		h.wantPicked(v, "Report", "Priority", "")
		h.offPicker("type to filter")
	})
}

func TestOptionFilterMultiSelect(t *testing.T) {
	inPlaces(t, "Tags", func(h *harness, v todo.View) {
		// Report has work and urgent.
		h.typeText("urg")
		h.wantFooter("enter toggle · esc clear text")
		h.press("enter")
		h.onPicker("type to filter")
		h.wantPicked(v, "Report", "Tags", "work,urgent") // not saved yet
		h.typeText("hom")
		h.press("enter", "enter")
		h.offPicker("type to filter")
		// work was hidden both times, and stays chosen.
		h.wantPicked(v, "Report", "Tags", "home,work")

		// The issue's flow, from nothing chosen.
		h.press("enter", "space", "down", "space", "enter")
		h.wantPicked(v, "Report", "Tags", "")
		h.press("enter")
		h.typeText("urg")
		h.press("enter")
		h.typeText("hom")
		h.press("enter", "enter")
		h.wantPicked(v, "Report", "Tags", "home,urgent")

		// esc clears the text, then closes without saving.
		h.press("enter")
		h.typeText("work")
		h.press("enter")
		h.typeText("x")
		h.press("esc")
		h.onPicker("type to filter")
		h.press("esc")
		h.offPicker("type to filter")
		h.wantPicked(v, "Report", "Tags", "home,urgent")
	})
}

func TestOptionFilterAddsOption(t *testing.T) {
	inPlaces(t, "Tags", func(h *harness, v todo.View) {
		// Typed with a space; the option is added without asking its name.
		h.typeText("follow up")
		h.onPicker("follow up", `+ New option "follow up"`)
		h.press("enter")
		h.onPicker("type to filter", "home work urgent follow up + New option…")
		h.press("enter")
		h.wantPicked(v, "Report", "Tags", "work,urgent,follow up")
		h.wantOptions(v, "Tags", "home", "work", "urgent", "follow up")

		// An existing label, whatever its case and the spaces around it,
		// offers no new one.
		h.press("enter")
		h.typeText("HOME ")
		h.offPicker("New option")
		h.press("ctrl+w")
		// Part of one offers it after the matches, the cursor on the match.
		h.typeText("ho")
		h.onPicker(`ho home + New option "ho"`)
		h.press("enter", "enter")
		h.wantPicked(v, "Report", "Tags", "home,work,urgent,follow up")
		// down goes to it.
		h.press("enter")
		h.typeText("ho")
		h.press("down", "enter", "enter")
		h.wantPicked(v, "Report", "Tags", "home,work,urgent,follow up,ho")
	})
	inPlaces(t, "Priority", func(h *harness, v todo.View) {
		h.typeText("Some day ")
		h.press("enter")
		h.offPicker("type to filter")
		h.wantPicked(v, "Report", "Priority", "Some day")
		h.wantOptions(v, "Priority", "Low", "Med", "High", "Some day")
	})
}

// The cursor goes to the best match, while the options keep their order.
func TestOptionFilterCursor(t *testing.T) {
	tests := []struct {
		typed string
		want  string
	}{
		{"in", "In progress"},        // starts with it; waitINg only holds it
		{"rev", "Needs review"},      // a word starts with it; preview holds it
		{"prv", "Preview"},           // the only one with the letters in order
		{"do", "Do"},                 // the whole label, not Done
		{"don", "Done"},              //
		{"review n", "Needs review"}, // words in any order
		{"i", "In progress"},
	}
	for _, tt := range tests {
		t.Run(tt.typed, func(t *testing.T) {
			test(t, func(t *testing.T) {
				svc := localtest.New(t)
				v := arrangePage(t, svc)
				mustAddColumnWith(t, svc, todo.Column{CollectionID: v.Collection, Name: "State", Type: todo.TypeStatus, Categories: []todo.Category{
					{Name: "Open", Statuses: options("Waiting", "In progress", "Preview", "Needs review")},
					{Name: "Closed", Statuses: options("Done", "Do")},
				}})
				h := start(t, svc, 120, 40)
				pickerPlaces["task page"](h, v, "State")
				h.typeText(tt.typed)
				h.wantPageText("› " + tt.want)
				if tt.typed == "in" {
					h.wantPageText("in Open Waiting › In progress")
				}
				h.press("enter")
				h.wantPageText("State: " + tt.want)
			})
		})
	}
}

func TestOptionFilterStatus(t *testing.T) {
	inPlaces(t, "Stage", func(h *harness, v todo.View) {
		h.onPicker("type to filter Not started")
		// Categories none of whose statuses match go.
		h.typeText("do")
		h.onPicker("do Not started To do In progress Doing Complete Done")
		h.typeText("ne")
		h.onPicker("done Complete Done")
		h.offPicker("Not started", "In progress")
		h.typeText("z")
		h.onPicker("donez No options match")
		h.offPicker("Complete", "New option")
		h.wantFooter("esc clear text")
		h.press("enter") // nothing to choose
		h.onPicker("donez No options match")
		h.press("backspace", "enter")
		h.offPicker("type to filter", "done ")
		h.openedAgain("Done")
	})
}

// openedAgain checks that want is chosen in the column's picker, opened
// again.
func (h *harness) openedAgain(want string) {
	h.t.Helper()
	h.press("enter")
	s := h.screen()
	if !strings.Contains(s, "(•) "+want) && !strings.Contains(s, "✓ "+want) {
		h.t.Errorf("%s isn't chosen:\n%s", want, s)
	}
	h.press("esc")
}

// The picker keeps its height as its list narrows.
func TestOptionFilterKeepsHeight(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := statusApp(t, todo.ViewTable)
		h.press("right", "right", "enter")
		corner := func() string {
			var at []int
			for y, l := range strings.Split(h.screen(), "\n") {
				if strings.Contains(l, "│╰") || strings.Contains(l, " ╰─") || strings.Contains(l, " ╭─") {
					at = append(at, y)
				}
			}
			return fmt.Sprint(at)
		}
		want := corner()
		for _, r := range "donz" {
			h.typeText(string(r))
			if got := corner(); got != want {
				t.Errorf("after %q the picker's corners are on lines %s, want %s:\n%s", r, got, want, h.screen())
			}
		}
	})
	test(t, func(t *testing.T) {
		// What is below it on the task page stays put.
		h, _ := pageApp(t)
		h.openField(5)
		line := func() int {
			for y, l := range strings.Split(h.screen(), "\n") {
				if strings.Contains(l, "Memo:") {
					return y
				}
			}
			return -1
		}
		want := line()
		h.typeText("hom")
		if got := line(); got != want || got < 0 {
			t.Errorf("Memo moved from line %d to %d:\n%s", want, got, h.screen())
		}
	})
}

// On a short page, the text typed and the match both show, and clicks and
// the wheel don't disturb either.
func TestOptionFilterScrolls(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangePage(t, svc)
		labels := make([]string, 30)
		for i := range labels {
			labels[i] = fmt.Sprintf("Room %02d", i)
		}
		mustAddColumnWith(t, svc, todo.Column{CollectionID: v.Collection, Name: "Room", Type: todo.TypeSelect, Options: options(labels...)})
		h := start(t, svc, 80, 16)
		pickerPlaces["task page"](h, v, "Room")
		h.press("end")
		h.wantPageText("› + New option…")
		h.offPicker("type to filter")
		h.typeText("room 2")
		h.wantPageText("room 2 Room 02 Room 12 › Room 20 Room 21")
		h.press("down")
		h.wantPageText("› Room 21")
		for range 40 {
			h.wheel(40, 6, tea.MouseWheelUp)
		}
		h.offPicker("room 2", "Room 21")
		h.typeText("9")
		h.wantPageText("room 29 › Room 29")
		h.click(20, 6)
		h.wantPageText("room 29 › Room 29")
		h.press("enter")
		h.wantPicked(v, "Report", "Room", "Room 29")
	})
}

// A Table's picker longer than its body scrolls in it, under its title and
// filter line, with a scrollbar and position in its own border; the wheel
// and that scrollbar scroll it.
func TestOptionPickerScrollsInTable(t *testing.T) {
	for _, place := range []string{"table", "browser"} {
		t.Run(place, func(t *testing.T) {
			test(t, func(t *testing.T) {
				svc := localtest.New(t)
				v := arrangePage(t, svc)
				labels := make([]string, 30)
				for i := range labels {
					labels[i] = fmt.Sprintf("Room %02d", i)
				}
				mustAddColumnWith(t, svc, todo.Column{CollectionID: v.Collection, Name: "Room", Type: todo.TypeSelect, Options: options(labels...)})
				h := start(t, svc, 80, 20)
				pickerPlaces[place](h, v, "Room")
				// box is how many lines the picker takes, frame included.
				box := func() int {
					top, bottom := -1, -1
					for y, l := range strings.Split(h.screen(), "\n") {
						if i := strings.Index(l, "╭"); i > 0 && strings.Contains(l[i:], "─╮") && y > 0 && top < 0 && strings.Contains(strings.Split(h.screen(), "\n")[y+1], "Room ") {
							top = y
						}
						if top >= 0 && bottom < 0 && y > top && strings.Contains(l, "╰") {
							bottom = y
						}
					}
					if top < 0 || bottom < 0 {
						t.Fatalf("no whole picker on screen:\n%s", h.screen())
					}
					return bottom - top + 1
				}
				tall := box()
				h.onPicker("type to filter", "Room 00", " of 31")
				h.offPicker("Room 29", "New option")

				// The thumb is in the picker's border, and dragging it
				// scrolls the options.
				x, y := -1, -1
				for row, l := range strings.Split(h.screen(), "\n") {
					if i := strings.Index(l, "┃"); i >= 0 && y < 0 {
						x, y = len([]rune(l[:i])), row
					}
				}
				if y < 0 || x >= 78 || h.edge(x, y-3) != "╮" && h.edge(x, y-3) != "│" {
					t.Fatalf("no thumb in the picker's border (at %d,%d):\n%s", x, y, h.screen())
				}
				if s := screenLine(h.screen(), 0); strings.Contains(s, " of ") {
					t.Errorf("the frame shows the picker's position: %q", s)
				}
				h.click(x, y)
				h.drag(x, 19)
				h.release(x, 19)
				h.onPicker("+ New option…", "–31 of 31")
				h.offPicker("Room 00")

				h.press("end")
				h.onPicker("type to filter", "Room 29", "+ New option…", "–31 of 31")
				h.offPicker("Room 00")
				h.press("up")
				h.onPicker("Room 29", "+ New option…")

				for range 40 {
					h.wheel(40, 9, tea.MouseWheelUp)
				}
				h.onPicker("Room 00")
				h.offPicker("Room 29")
				h.press("down") // the list goes back to the cursor
				h.onPicker("+ New option…")

				h.typeText("room 2")
				h.onPicker("room 2", "Room 02", "Room 20")
				h.typeText("9")
				h.onPicker("room 29", "Room 29")
				h.offPicker(" of 31", " of 2 ")
				if got := box(); got != tall {
					t.Errorf("the picker is %d lines narrowed, want %d:\n%s", got, tall, h.screen())
				}
				h.press("enter")
				h.wantPicked(v, "Report", "Room", "Room 29")
			})
		})
	}
}

// A long Status picker shows a category's heading with its first status.
func TestStatusPickerScrollsInTable(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangePage(t, svc)
		var cats []todo.Category
		for i := range 6 {
			c := todo.Category{Name: fmt.Sprintf("Group %d", i)}
			for j := range 4 {
				c.Statuses = append(c.Statuses, todo.Option{Label: fmt.Sprintf("Step %d%d", i, j)})
			}
			cats = append(cats, c)
		}
		mustAddColumnWith(t, svc, todo.Column{CollectionID: v.Collection, Name: "Phase", Type: todo.TypeStatus, Categories: cats})
		h := start(t, svc, 80, 20)
		h.openCell(v, "Phase")
		h.press("end")
		h.onPicker("Step 53", "–30 of 30")
		h.press("home")
		h.onPicker("type to filter", "Group 0", "Step 00")
		h.typeText("zzz")
		h.onPicker("zzz", "No options match")
	})
}

// While the Table's picker is open, clicks work on its entries alone, text
// typed or not: not on the cells beside it, nor on its title, filter line and
// blank lines.
func TestOptionFilterClicks(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := pageApp(t)
		h.openCell(v, "Tags")
		h.typeText("hom")
		want := h.drawn()
		home := h.rowOf("[ ] home")
		for y := 1; y < 20; y++ {
			h.doubleClick(5, y)
			h.doubleClick(115, y)
			if y != home && y != home+1 { // that one adds an option
				h.doubleClick(90, y)
			}
		}
		if h.drawn() != want {
			t.Errorf("clicks off the entries show\n%s", h.screen())
		}
		h.click(90, home+1)
		h.click(90, home)
		h.press("enter", "enter")
		h.wantPicked(v, "Report", "Tags", "home,work,urgent")
	})
}

// Options changing elsewhere keep the text typed and the cursor's option.
func TestOptionFilterFollowsColumn(t *testing.T) {
	inPlaces(t, "Priority", func(h *harness, v todo.View) {
		set := func(fn func(opts []todo.Option) []todo.Option) {
			h.t.Helper()
			for _, c := range h.columns(v.Collection) {
				if c.Name == "Priority" {
					c.Options = fn(c.Options)
					if _, err := h.svc.UpdateColumn(h.t.Context(), c); err != nil {
						h.t.Fatal(err)
					}
				}
			}
			h.settle()
		}
		// A better match arriving first doesn't take the cursor.
		h.typeText("me")
		set(func(o []todo.Option) []todo.Option { return append(options("Me", "Meh"), o...) })
		h.onPicker("me Me Meh Med")
		h.press("enter")
		h.wantPicked(v, "Report", "Priority", "Med")

		// The cursor's option gone, it goes to the best match left.
		h.press("enter")
		h.typeText("hig")
		set(func(o []todo.Option) []todo.Option { return append(options("Highest"), o[:4]...) })
		h.onPicker(`hig Highest + New option "hig"`)
		h.press("enter")
		h.wantPicked(v, "Report", "Priority", "Highest")

		// What would be added arrives: it is there to choose.
		h.press("enter")
		h.typeText("later")
		set(func(o []todo.Option) []todo.Option { return append(o, options("Later")...) })
		h.offPicker("New option")
		h.press("enter")
		h.wantPicked(v, "Report", "Priority", "Later")

		// All of them gone, the text stays.
		h.press("enter")
		h.typeText("me")
		set(func([]todo.Option) []todo.Option { return nil })
		h.onPicker(`me + New option "me"`)
		h.press("enter")
		h.wantPicked(v, "Report", "Priority", "me")
	})
}

// A failed add keeps the text.
func TestOptionFilterAddFails(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v, other := twoWindows(t)
		h.openCell(v, "Priority")
		h.typeText("Someday")
		if err := other.DeleteColumn(t.Context(), h.columnID(v, "Priority")); err != nil {
			t.Fatal(err)
		}
		h.press("enter")
		h.onPicker(`+ New option "Someday"`, `column "Priority" isn't there anymore`)
		h.press("esc")
		h.onPicker("type to filter")
	})
}

// Text typed while an option is being added is kept, and the option
// chosen.
func TestOptionFilterTypesWhileAdding(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := pageApp(t)
		h.openCell(v, "Tags")
		h.typeText("errand")
		for _, k := range []string{"enter", "ctrl+w", "h", "o"} {
			h.handle(tuitest.Key(t, k)) // without waiting for the add
		}
		h.settle()
		h.onPicker("ho home")
		h.press("enter", "enter")
		h.wantPicked(v, "Report", "Tags", "home,work,urgent,errand")
	})
}

func TestOptionFilterPastes(t *testing.T) {
	inPlaces(t, "Priority", func(h *harness, v todo.View) {
		h.send(tea.PasteMsg{Content: " \n"}) // only spaces: nothing typed
		h.onPicker("type to filter")
		h.send(tea.PasteMsg{Content: "lo"})
		h.press("enter")
		h.wantPicked(v, "Report", "Priority", "Low")
	})
}

// Remapped keys work in the picker and show in the footer: the toggle key
// even when it is a letter, while nothing is typed.
func TestOptionFilterRemapped(t *testing.T) {
	k, err := keymap.Standard().WithOverrides(map[string][]string{
		"item.toggle": {"x"}, "list.select": {"ctrl+o", "o", "enter"}, "app.cancel": {"ctrl+g"}, "cursor.down": {"n", "ctrl+n", "down"},
	})
	if err != nil {
		t.Fatal(err)
	}
	inPlaces(t, "Tags", func(h *harness, v todo.View) {
		h.wantFooter("x toggle · ctrl+o save · ctrl+g cancel")
		h.press("x", "ctrl+n", "x") // unticks work, then urgent
		h.typeText("nox")           // all text
		h.onPicker("nox")
		h.wantFooter("ctrl+o new option · ctrl+g clear text")
		h.press("ctrl+g")
		h.typeText("hom")
		h.press("ctrl+o", "ctrl+o")
		h.wantPicked(v, "Report", "Tags", "home")
	}, tui.WithKeymap(k))
}

func TestGoldenOptionFilter(t *testing.T) {
	golden(t, "table-picker-filter", func(t *testing.T, svc todo.Service) {
		arrangeWork(t, svc, work...)
	}, func(h *harness) {
		h.press("right", "right", "right", "right", "right", "enter")
		h.typeText("ho")
	})
	golden(t, "table-status-picker-filter", func(t *testing.T, svc todo.Service) {
		arrangeStatus(t, svc, todo.ViewTable)
	}, func(h *harness) {
		h.press("right", "right", "enter")
		h.typeText("do")
	})
	goldenPage(t, "task-page-picker-filter", func(h *harness) {
		h.openField(7)
		h.typeText("do")
	})
	goldenPage(t, "task-page-picker-new", func(h *harness) {
		h.openField(5)
		h.typeText("follow up")
	})
}
