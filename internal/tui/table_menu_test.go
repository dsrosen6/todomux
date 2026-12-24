package tui_test

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
)

// arrangeMenus creates a Table of one task with a Select column, Size, of 30
// options and a Status column, Stage, of 3 categories with 10 statuses each.
func arrangeMenus(t *testing.T, svc todo.Service) todo.View {
	t.Helper()
	c := mustCreateCollection(t, svc, "Work")
	labels := make([]string, 30)
	for i := range labels {
		labels[i] = fmt.Sprintf("Size %02d", i)
	}
	mustAddColumnWith(t, svc, todo.Column{CollectionID: c.ID, Name: "Size", Type: todo.TypeSelect, Options: options(labels...)})
	var cats []todo.Category
	for i := range 3 {
		k := todo.Category{Name: fmt.Sprintf("Group %d", i)}
		for j := range 10 {
			k.Statuses = append(k.Statuses, todo.Option{Label: fmt.Sprintf("Stage %d%d", i, j)})
		}
		cats = append(cats, k)
	}
	mustAddColumnWith(t, svc, todo.Column{CollectionID: c.ID, Name: "Stage", Type: todo.TypeStatus, Categories: cats})
	if _, err := svc.CreateTask(t.Context(), todo.Task{CollectionID: c.ID, Title: "Report"}, todo.QueryOptions{}); err != nil {
		t.Fatal(err)
	}
	v := mustSaveView(t, svc, todo.View{Name: "Work", Type: todo.ViewTable, Collection: c.ID})
	mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: v.ID}})
	return v
}

// menuBox returns the lines inside the column menu's box, title first, and
// the screen cell of the first of them. It fails the test unless the box is
// whole.
func (h *harness) menuBox() (lines []string, x, y int) {
	h.t.Helper()
	top := -1
	for i, l := range strings.Split(h.screen(), "\n") {
		cells := []rune(l)
		if top < 0 {
			if at := strings.LastIndex(l, "╭"); i > 0 && at >= 0 {
				top, x = i, len([]rune(l[:at]))
			}
			continue
		}
		if x >= len(cells) || cells[x] == '╰' {
			if len(lines) < 2 {
				break
			}
			return lines, x + 2, top + 1
		}
		if cells[x] != '│' {
			break
		}
		end := x + 1
		for end < len(cells) && cells[end] != '│' && cells[end] != '┃' {
			end++
		}
		lines = append(lines, strings.TrimSpace(strings.TrimLeft(string(cells[x+1:end]), " ›")))
	}
	h.t.Fatalf("no whole menu on screen:\n%s", h.screen())
	return nil, 0, 0
}

// Every list of the column menu keeps to the room a short widget has: the
// box is whole, the list scrolls after the cursor, with the wheel and with
// clicks landing on what is drawn.
func TestColumnMenuScrolls(t *testing.T) {
	size := []string{"right", "right", "m"}
	stage := append([]string{"right"}, size...)
	for name, tt := range map[string]struct {
		open        []string
		title       string
		first, last string
	}{
		"menu":     {size, "Size", "Add column", "Hide column"},
		"types":    {append(size, "enter", "X", "enter"), `Type of "X"`, "Text", "Status"},
		"wrap":     {[]string{"m", "end", "enter"}, `Wrap "Title"`, "Off", "Up to N lines…"},
		"options":  {append(size, "down", "down", "enter"), `Options of "Size"`, "Size 00", "+ New option…"},
		"statuses": {append(stage, "down", "down", "enter"), `Statuses of "Stage"`, "Group 0", "+ New category…"},
		"choice":   {append(stage, "down", "down", "enter", "d"), `Statuses of "Stage"`, `Delete "Group 0":`, "Delete its 10 statu"},
	} {
		t.Run(name, func(t *testing.T) {
			test(t, func(t *testing.T) {
				svc := localtest.New(t)
				arrangeMenus(t, svc)
				height, top := 10, 1 // a list of 2 lines
				if name == "options" || name == "statuses" {
					height, top = 11, 2 // under the search line
				}
				h := start(t, svc, 80, height)
				h.press(tt.open...)
				has := func(when, want string, at int) {
					t.Helper()
					lines, _, _ := h.menuBox()
					if !strings.HasPrefix(tt.title, lines[0]) {
						t.Errorf("%s, the title is %q, want %q", when, lines[0], tt.title)
					}
					if at < 0 {
						at += len(lines)
					}
					if !strings.HasPrefix(lines[at], want) {
						t.Errorf("%s, line %d is %q, want %q:\n%s", when, at, lines[at], want, h.screen())
					}
				}
				h.press("home")
				has("at the top", tt.first, top)
				h.press("end")
				has("at the bottom", tt.last, -1)
				for range 40 {
					h.press("up")
				}
				has("back at the top", tt.first, top)
				if !strings.Contains(screenLine(h.screen(), 3), " of ") && !strings.Contains(h.screen(), "┃") {
					t.Errorf("no scrollbar:\n%s", h.screen())
				}
				_, x, y := h.menuBox()
				for range 40 {
					h.wheel(x, y+1, tea.MouseWheelDown)
				}
				has("after the wheel", tt.last, -1)
				if name == "choice" {
					return
				}
				// A click goes to the entry drawn there, not to the one there
				// before scrolling: a key up from it is the one above.
				h.click(x, y+top+1)
				has("after a click", tt.last, -1)
				h.press("up", "down")
				has("on the clicked entry", tt.last, -1)
				for range 40 {
					h.wheel(x, y+1, tea.MouseWheelUp)
				}
				has("after the wheel up", tt.first, top)
			})
		})
	}
}

// A click puts the cursor on an entry, and enter then acts on that one.
func TestColumnMenuClick(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeMenus(t, svc)
		h := start(t, svc, 80, 10)
		h.press("right", "right", "m")
		_, x, y := h.menuBox()
		for range 20 {
			h.wheel(x, y+1, tea.MouseWheelDown)
		}
		h.click(x, y+2)
		h.press("enter")
		h.noScreen("Size")
	})
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeMenus(t, svc)
		h := start(t, svc, 80, 11)
		h.press("right", "right", "right", "m", "down", "down", "enter")
		_, x, y := h.menuBox()
		for range 3 {
			h.wheel(x, y+1, tea.MouseWheelDown)
		}
		h.click(x, y+2) // under the search line
		h.press("enter")
		// The field is where the status was, the menu still whole.
		h.typeText("!")
		h.press("enter")
		h.wantScreen("Stage 02!")
		h.press("end", "enter")
		h.typeText("Later")
		h.press("enter", "a")
		h.typeText("Someday")
		h.wantScreen("Someday")
		h.press("enter")
		if lines, _, _ := h.menuBox(); lines[len(lines)-1] != "Someday" && lines[len(lines)-2] != "Someday" {
			t.Errorf("the new status isn't shown: %q", lines)
		}
	})
}

// The least a menu takes is drawn whole even where only a line is left under
// the header, a name's field too.
func TestColumnMenuInATinyTable(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeMenus(t, svc)
		h := start(t, svc, 80, 7)
		h.press("right", "right", "m", "end")
		if lines, _, _ := h.menuBox(); len(lines) != 2 || lines[1] != "Hide column" {
			t.Errorf("menu = %q, want its title and Hide column", lines)
		}
		h.press("home", "enter")
		h.typeText("Name")
		if lines, _, _ := h.menuBox(); len(lines) != 2 || lines[1] != "Name" {
			t.Errorf("field = %q, want its title and Name", lines)
		}
	})
}

// Keys that go several entries at once skip what can't be chosen.
func TestColumnMenuPages(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeMenus(t, svc)
		h := start(t, svc, 80, 24)
		h.press("right", "right", "m", "down", "down", "enter", "pgdown", "pgdown")
		h.wantScreen("Size 16")
		h.noScreen("Size 00")
		h.press("pgup", "pgup")
		h.wantScreen("Size 00")
	})
}

// Title can't be moved or hidden, so its cursor stops at Wrap: the entries
// after it show with it all the same, as far as there is room.
func TestColumnMenuShowsWhatCantBeChosen(t *testing.T) {
	for height, want := range map[int]string{14: "Hide column", 10: "Move left"} {
		test(t, func(t *testing.T) {
			svc := localtest.New(t)
			arrangeMenus(t, svc)
			h := start(t, svc, 80, height)
			h.press("m", "end")
			lines, _, _ := h.menuBox()
			if got := lines[len(lines)-1]; got != want {
				t.Errorf("in %d lines, the last entry shown is %q, want %q", height, got, want)
			}
			h.wantScreen("Wrap: off")
			h.press("home")
			h.wantScreen("Add column")
		})
	}
}

func TestGoldenColumnMenuScrolled(t *testing.T) {
	golden(t, "table-column-menu-scrolled", func(t *testing.T, svc todo.Service) {
		arrangeMenus(t, svc)
	}, func(h *harness) {
		h.press("right", "right", "right", "m", "down", "down", "enter", "end")
	})
}
