package tui_test

import (
	"time"

	"cmp"
	"fmt"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
)

// numbered returns n task titles: "Task 1" to "Task n".
func numbered(n int) []string {
	titles := make([]string, n)
	for i := range titles {
		titles[i] = fmt.Sprintf("Task %d", i+1)
	}
	return titles
}

// longChecklist starts the app at 80×24 on a Checklist of 30 tasks: 21
// rows fit, so it overflows.
func longChecklist(t *testing.T, opts ...tui.Option) *harness {
	t.Helper()
	svc := localtest.New(t)
	arrangeChecklist(t, svc, numbered(30)...)
	return start(t, svc, 80, 24, opts...)
}

// edge returns the cell at column x of screen row y.
func (h *harness) edge(x, y int) string {
	r := []rune(screenLine(h.screen(), y))
	if x >= len(r) {
		return ""
	}
	return string(r[x])
}

// thumbRows returns the screen rows whose cell in column x is the thumb
// glyph.
func (h *harness) thumbRows(x int, glyph string) []int {
	var rows []int
	for y := range strings.Count(h.screen(), "\n") + 1 {
		if h.edge(x, y) == glyph {
			rows = append(rows, y)
		}
	}
	return rows
}

// span returns the rows from to to, inclusive.
func span(from, to int) []int {
	var rows []int
	for y := from; y <= to; y++ {
		rows = append(rows, y)
	}
	return rows
}

// wheel sends a wheel event a moment after the last, as a person
// scrolling would: a Table steps sideways at most one column per 80ms
// (time is fake inside [test]).
func (h *harness) wheel(x, y int, b tea.MouseButton) {
	h.t.Helper()
	h.wheelMod(x, y, b, 0)
}

func (h *harness) wheelMod(x, y int, b tea.MouseButton, mod tea.KeyMod) {
	h.t.Helper()
	time.Sleep(100 * time.Millisecond)
	h.send(tea.MouseWheelMsg{X: x, Y: y, Button: b, Mod: mod})
}

func (h *harness) drag(x, y int) {
	h.t.Helper()
	h.send(tea.MouseMotionMsg{X: x, Y: y, Button: tea.MouseLeft})
}

func (h *harness) release(x, y int) {
	h.t.Helper()
	h.send(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
}

func TestScrollIndicatorsOnlyWhenOverflowing(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := checklistApp(t, "Milk", "Eggs")
		h.noScreen(" of 2", "┃")
	})
	test(t, func(t *testing.T) {
		h := longChecklist(t)
		// The position at the right of the top edge; the thumb in the
		// right edge, its size the share shown: 21 of 30 rows in a
		// 21-row track.
		h.wantScreen("30 tasks · 1–21 of 30 ─╮")
		if got, want := h.thumbRows(79, "┃"), span(1, 14); !reflect.DeepEqual(got, want) {
			t.Errorf("thumb on rows %v, want %v:\n%s", got, want, h.screen())
		}
		h.press("end")
		h.wantScreen("10–30 of 30 ─╮")
		if got, want := h.thumbRows(79, "┃"), span(8, 21); !reflect.DeepEqual(got, want) {
			t.Errorf("thumb at the end on rows %v, want %v:\n%s", got, want, h.screen())
		}
	})
}

func TestWheelScrollsWithoutMovingCursor(t *testing.T) {
	test(t, func(t *testing.T) {
		h := longChecklist(t)
		for range 5 {
			h.wheel(40, 10, tea.MouseWheelDown)
		}
		h.wantScreen("6–26 of 30")
		h.noScreen("Task 5 ")
		h.wheel(40, 10, tea.MouseWheelUp)
		h.wantScreen("5–25 of 30")

		// The wheel stops at the ends.
		for range 40 {
			h.wheel(40, 10, tea.MouseWheelDown)
		}
		h.wantScreen("10–30 of 30")

		// The cursor stayed on Task 1; a key brings it back into view.
		h.wantCursor("Task 1")
		h.wantScreen("1–21 of 30")
		h.press("down")
		h.wantCursor("Task 2")
	})
}

func TestScrollbarClickAndDrag(t *testing.T) {
	test(t, func(t *testing.T) {
		h := longChecklist(t)
		// A click on the track below the thumb scrolls so the thumb's
		// middle is there: at the end, here.
		h.click(79, 21)
		h.wantScreen("10–30 of 30")
		// Still held by its middle, the thumb follows the mouse.
		h.drag(79, 11)
		h.wantScreen("4–24 of 30")
		h.drag(79, 0)
		h.wantScreen("1–21 of 30")
		h.release(79, 0)
		h.drag(79, 21)
		h.wantScreen("1–21 of 30") // released

		// Grabbing the thumb itself doesn't move it.
		h.click(79, 3)
		h.wantScreen("1–21 of 30")
		h.drag(79, 6)
		h.wantScreen("4–24 of 30")
		h.release(79, 6)
		h.wantCursor("Task 1")
	})
}

func TestScrollbarWinsOverDivider(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeThreeViews(t, svc)
		for _, title := range numbered(30) {
			if _, err := svc.CreateTask(t.Context(), todo.Task{CollectionID: v.a.Collection, Title: title}, todo.QueryOptions{}); err != nil {
				t.Fatal(err)
			}
		}
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: v.threeWidgets()})
		h := start(t, svc, 80, 24)
		h.press("shift+right") // focus B
		before := h.root()

		// A's right edge, shared with B and C, holds A's scrollbar.
		h.click(39, 21)
		h.drag(45, 21)
		h.release(45, 21)
		h.wantScreen("11–31 of 31")
		if got := h.root(); !reflect.DeepEqual(got, before) {
			t.Errorf("the layout changed to %+v", got)
		}
		h.wantFocus("Task B") // the scrollbar doesn't focus

		// The neighbour's side of the border still drags the divider.
		h.click(40, 10)
		h.drag(50, 10)
		h.release(50, 10)
		if got := h.root(); reflect.DeepEqual(got, before) {
			t.Error("dragging B's left border didn't move the divider")
		}
	})
}

func TestTableScrollbarBesideRows(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		rows := make([]tableRow, 30)
		for i, title := range numbered(30) {
			rows[i] = tableRow{title: title}
		}
		arrangeTable(t, svc, rows...)
		h := start(t, svc, 80, 24)
		// The header and the line under it take two lines, so 19 rows
		// show, and the track starts beside the first.
		h.wantScreen("1–19 of 30 ─╮")
		if got, want := h.thumbRows(79, "┃"), span(3, 14); !reflect.DeepEqual(got, want) {
			t.Errorf("thumb on rows %v, want %v:\n%s", got, want, h.screen())
		}
		h.wheel(40, 10, tea.MouseWheelDown)
		h.wantScreen("2–20 of 30")
		h.click(79, 21)
		h.wantScreen("12–30 of 30")
		h.release(79, 21)
		h.wantCell("Task 1", "Title")
	})
}

func TestScrollSettings(t *testing.T) {
	for _, tt := range []struct {
		name     string
		opts     []tui.Option
		position bool
		thumb    string // "" for no scrollbar
	}{
		{"default", nil, true, "┃"},
		{"large", []tui.Option{tui.WithScrollbarSize(tui.ScrollbarLarge)}, true, "▌"},
		{"scrollbar only", []tui.Option{tui.WithScrollIndicator(tui.ScrollScrollbar)}, false, "┃"},
		{"position only", []tui.Option{tui.WithScrollIndicator(tui.ScrollPosition)}, true, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			test(t, func(t *testing.T) {
				h := longChecklist(t, tt.opts...)
				if got := strings.Contains(h.screen(), "1–21 of 30"); got != tt.position {
					t.Errorf("position shown: %v, want %v:\n%s", got, tt.position, h.screen())
				}
				if got, want := h.edge(79, 1), cmp.Or(tt.thumb, "│"); got != want {
					t.Errorf("right edge %q, want %q:\n%s", got, want, h.screen())
				}
				// Without a scrollbar, a click on the edge does nothing.
				h.click(79, 21)
				if want := tt.thumb != ""; strings.Contains(h.screen(), "Task 30") != want {
					t.Errorf("click on the edge scrolled: %v, want %v", !want, want)
				}
			})
		})
	}
}

func TestSettingsCycleScrollingLive(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeChecklist(t, svc, numbered(30)...)
		f := newFakeSettings()
		h := start(t, svc, 80, 24, tui.WithSettings(f))

		h.openSettings(f, "scrollbar_size")
		h.press("enter", "esc")
		h.wantScreen("1–21 of 30")
		if got := h.edge(79, 1); got != "▌" {
			t.Errorf("thumb %q after choosing large, want ▌", got)
		}

		h.openSettings(f, "scroll_indicator")
		h.press("enter", "esc") // scrollbar
		h.noScreen("1–21 of 30")
		h.openSettings(f, "scroll_indicator")
		h.press("enter", "esc") // position
		h.wantScreen("1–21 of 30")
		if got := h.edge(79, 1); got != "│" {
			t.Errorf("right edge %q with the position only, want │", got)
		}
	})
}

// boxEdge returns where the modal titled title has its top-right corner.
func (h *harness) boxEdge(title string) (x, y int) {
	h.t.Helper()
	for y, l := range strings.Split(h.screen(), "\n") {
		before, after, found := strings.Cut(l, "╭─ "+title+" ")
		if !found {
			continue
		}
		if i := strings.IndexRune(after, '╮'); i >= 0 {
			return len([]rune(before)) + len([]rune("╭─ "+title+" ")) + len([]rune(after[:i])), y
		}
	}
	h.t.Fatalf("no modal titled %q:\n%s", title, h.screen())
	return 0, 0
}

func TestOverlaysScroll(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeChecklist(t, svc, "Milk")
		h := start(t, svc, 50, 16)
		h.press("?")
		h.wantScreen(" 1–12 of 59 ─╮")
		h.wheel(0, 0, tea.MouseWheelDown) // anywhere
		h.wantScreen(" 2–13 of 59 ─╮")

		x, y := h.boxEdge("Help")
		h.click(x, y+13) // the track's last cell, under the search line
		h.wantScreen(" 48–59 of 59 ─╮")
		h.drag(x, y+2)
		h.release(x, y+2)
		h.wantScreen(" 1–12 of 59 ─╮")
		h.press("esc")
		h.wantTasks(v, "Milk") // the clicks didn't reach the widget
	})
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeStocked(t, svc)
		h := start(t, svc, 80, 24)
		h.press("C")
		h.wantScreen("1–16 of 26 ─╮")
		h.wheel(40, 10, tea.MouseWheelDown)
		h.wheel(40, 10, tea.MouseWheelDown)
		h.wantScreen("3–18 of 26 ─╮")
		// The cursor stayed on Name, out of view now: down moves it to
		// "Browse tasks", out of view too, and again to "Done when", which
		// shows, so the page stays put.
		h.press("down")
		h.wantScreen("2–17 of 26 ─╮", "› Tasks       Browse tasks")
		h.press("down")
		h.wantScreen("2–17 of 26 ─╮", "› Done when")
		h.press("up", "up")
		h.wantScreen("1–16 of 26 ─╮", "› Name")
	})
}

func TestGoldenScrolled(t *testing.T) {
	// A Checklist scrolled by the wheel beside a Table of the same 40
	// tasks, each with its scrollbar and position.
	golden(t, "scrolled", func(t *testing.T, svc todo.Service) {
		c := mustCreateCollection(t, svc, "Groceries")
		for _, title := range numbered(40) {
			if _, err := svc.CreateTask(t.Context(), todo.Task{CollectionID: c.ID, Title: title}, todo.QueryOptions{}); err != nil {
				t.Fatal(err)
			}
		}
		v := mustSaveView(t, svc, todo.View{Name: "Groceries", Type: todo.ViewChecklist, Collection: c.ID})
		tv := mustSaveView(t, svc, todo.View{Name: "All", Type: todo.ViewTable, Collection: c.ID})
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.Split{Dir: todo.LeftRight, Ratio: 0.5,
			A: todo.WidgetNode{ViewID: v.ID}, B: todo.WidgetNode{ViewID: tv.ID}}})
	}, func(h *harness) {
		for range 3 {
			h.wheel(10, 5, tea.MouseWheelDown)
		}
	})
}
