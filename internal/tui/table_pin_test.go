package tui_test

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// pinColA pins the Wide table's run up to Col A from the column menu: on
// a Text column after Title, Pin up to here follows Add, Rename, Delete
// and the two sorts.
func (h *harness) pinColA() {
	h.t.Helper()
	h.press("right", "m")
	h.wantScreen("Pin up to here")
	h.press("down", "down", "down", "down", "down", "enter")
}

// Pinning a column pins the run up to it: Title and Col A stay at the
// left edge, after the heavier divider, while the rest scroll; the
// markers count only the scrolling columns.
func TestTablePinnedColumnsStay(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeWide(t, svc)
		h := start(t, svc, 80, 24)
		h.pinColA()
		if got := h.view(v.ID).Pin; got != h.query(v).Columns[0].ID {
			t.Errorf("view pin = %d, want Col A's ID", got)
		}
		h.wantScreen("│  Title            │ Col A           ┃ Col B ", "3›")
		// Half the pane is 38 cells: Title, the widest, is cut short so
		// that Col A shows whole.
		h.wantScreen("│  First            ▐ A value here... ▌ B value")

		// Keys scroll only the columns after the pin, as little as
		// shows the cursor's column.
		h.press("right", "right", "right")
		h.wantCell("First", "Col D")
		h.wantScreen("│  Title            │ Col A           ┃ ‹1 Col C ", "Col D", "2›")
		h.noScreen("Col B")
		// Back past Col B scrolls back to it.
		h.press("left", "left", "left")
		h.wantCell("First", "Col A")
		h.wantScreen("┃ Col B ")
		// The wheel scrolls them too, no further than the end, leaving
		// the cursor where it is.
		for range 5 {
			h.wheel(60, 5, tea.MouseWheelRight)
		}
		h.wantScreen("│  Title            │ Col A           ┃ ‹3 Col E ", "Col F")
		h.noScreen("›")
		h.wantFilled()
		// A key on a pinned column scrolls nothing: it shows already.
		h.press("down")
		h.wantCell("Second", "Col A")
		h.wantScreen("┃ ‹3 Col E ")

		// The pin is saved with the view: it survives a restart.
		again := start(t, svc, 80, 24)
		again.wantScreen("│  Title            │ Col A           ┃ Col B ")

		// Unpinning from the menu clears it: Title scrolls again.
		h.press("m")
		h.wantScreen("Unpin columns")
		h.press("down", "down", "down", "down", "down", "enter")
		if got := h.view(v.ID).Pin; got != 0 {
			t.Errorf("view pin after unpinning = %d, want 0", got)
		}
		h.noScreen("┃")
		h.press("right", "right", "right")
		h.noScreen("Title")
	})
}

// A pin made in one window shows in another on the same view.
func TestTablePinSyncs(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeWide(t, svc)
		one, two := start(t, svc, 80, 24), start(t, svc, 80, 24)
		one.pinColA()
		settleAll(one, two)
		two.wantScreen("│ Col A           ┃ Col B ")
		two.press("right", "right", "right", "right", "right")
		two.wantScreen("│  Title            │ Col A           ┃ ‹2 Col D ")
	})
}

// However wide the pinned columns, they take at most half the pane: in
// a narrow one Col A scrolls with the rest instead, in a wide one it
// shows whole.
func TestTablePinnedTakeAtMostHalf(t *testing.T) {
	for _, tt := range []struct {
		width   int
		want    []string
		no      []string
		pinned  int // cells before the heavier divider, from the frame's left edge
		minimum int // the cells left to the scrolling columns
	}{
		// Title is cut short too, and Col A scrolls.
		{40, []string{"│  Title          ┃ Col A "}, nil, 18, 18},
		{80, []string{"│  Title            │ Col A           ┃ Col B "}, nil, 38, 38},
		{120, []string{"│ Col A           ┃ Col B "}, nil, 42, 74},
	} {
		t.Run(fmt.Sprint(tt.width), func(t *testing.T) {
			test(t, func(t *testing.T) {
				svc := localtest.New(t)
				arrangeWide(t, svc)
				h := start(t, svc, tt.width, 24)
				h.pinColA()
				h.wantScreen(tt.want...)
				h.noScreen(tt.no...)
				h.press("down") // off the first row, whose cell's highlight covers the divider
				line := []rune(screenLine(h.screen(), 3))
				edge := -1
				for x, r := range line {
					if r == '┃' {
						edge = x
						break
					}
				}
				if edge != tt.pinned {
					t.Errorf("heavier divider at column %d, want %d:\n%s", edge, tt.pinned, h.screen())
				}
				// The body is the frame's width less its borders and
				// padding, from screen column 2; the scrolling columns
				// start two cells after the divider.
				body := tt.width - 4
				if left := body - edge; left != tt.minimum || left < body/2 {
					t.Errorf("%d cells left to scroll in a %d-cell body, want at least half", left, body)
				}
			})
		})
	}
}

// The heavier divider marks the pinned run's edge in every divider style,
// down the rows too.
func TestTablePinnedEdgeInEveryStyle(t *testing.T) {
	for _, d := range []widget.Dividers{widget.DividersFull, widget.DividersHeader, widget.DividersGrid, widget.DividersUnderline, widget.DividersStripes} {
		t.Run(string(d), func(t *testing.T) {
			test(t, func(t *testing.T) {
				svc := localtest.New(t)
				arrangeWide(t, svc)
				h := start(t, svc, 120, 40, tui.WithTableDividers(d))
				h.pinColA()
				h.press("down") // off the first row, whose cell's highlight covers the divider
				for y, want := range map[int]string{1: "│ Col A           ┃ Col B", 2: "─╂─", 3: "┃ B value here..."} {
					if line := screenLine(h.screen(), y); !strings.Contains(line, want) {
						t.Errorf("row %d = %q, want %q in it", y, line, want)
					}
				}
				if d == widget.DividersGrid {
					if line := screenLine(h.screen(), 4); !strings.Contains(line, "─╂─") {
						t.Errorf("line between rows = %q, want the edge crossing it", line)
					}
				}
			})
		})
	}
}

// View settings pins and unpins with p, Title included, and marks the
// pinned run.
func TestViewSettingsPin(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := tableApp(t, groceries[:1]...)
		h.press("v")
		// Show as, Name, Collection, + Add condition, + Add sort…, Done
		// when, then Title, Done and Store.
		h.press("down", "down", "down", "down", "down", "down", "down", "down")
		h.press("p")
		h.wantScreen("[x] Title  pinned", "[x] Done  pinned", "[x] Store  pinned")
		h.noScreen("Qty  pinned")
		if got := h.view(v.ID).Pin; got != h.query(v).Columns[1].ID {
			t.Errorf("view pin = %d, want Store's ID", got)
		}
		// p on a pinned column unpins them all.
		h.press("up", "p")
		h.noScreen("pinned")
		// Title alone.
		h.press("up", "p")
		h.wantScreen("[x] Title  pinned")
		h.noScreen("Done  pinned")
		h.press("esc")
		h.wantScreen("│  Title                ┃ Done │", "│  Milk                 ▌ [ ]  │")
		if got := h.view(v.ID).Pin; got != todo.TitleColumnID {
			t.Errorf("view pin = %d, want Title", got)
		}
	})
}

func TestGoldenTablePinned(t *testing.T) {
	golden(t, "table-pinned", func(t *testing.T, svc todo.Service) {
		v := arrangeWide(t, svc)
		r, err := svc.QueryView(t.Context(), v.ID, todo.QueryOptions{})
		if err != nil {
			t.Fatal(err)
		}
		v.Pin = r.Columns[0].ID
		mustSaveView(t, svc, v)
	}, func(h *harness) {
		h.press("right", "right", "right", "right")
	})
}

// Over half the pane, the widest pinned column is cut first, down to 12
// cells, before one stops being pinned: Title gives way so that Col A, or
// a Status column after a long Title, still shows.
func TestTablePinnedCutWidestFirst(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeWide(t, svc)
		long := "A title long enough to take forty cells of the table"
		if _, err := svc.CreateTask(t.Context(), todo.Task{CollectionID: v.Collection, Title: long}, todo.QueryOptions{}); err != nil {
			t.Fatal(err)
		}
		h := start(t, svc, 100, 24)
		h.pinColA()
		// Half of 96 is 48: Title's 40 cells become 26, Col A keeps 15.
		h.wantScreen("│  A title long enough to ta… │ ", " A value here... ┃ B value")
		// At 64 even 12 each is too much: Col A scrolls with the rest.
		h.send(tea.WindowSizeMsg{Width: 64, Height: 24})
		h.wantScreen("│  A title long enough to ta… ┃ ", "┃ Col A ")
	})
}

// A pinned column resizes from the width it is drawn at: narrowing it
// gives Title its room back, and widening it past half the pane takes
// room from the widest other pinned column, down to 12 cells, saving
// both widths; past that the footer says the pinned columns are full.
func TestTablePinnedResizeKeys(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeWide(t, svc)
		h := start(t, svc, 80, 24)
		h.pinColA()
		h.wantCell("First", "Col A")
		h.press("<")
		h.wantScreen("│  First             ▐ A value here.… ▌ B value")
		if a, title := h.width(v, "Col A"), h.width(v, "Title"); a != 14 || title != 0 {
			t.Errorf("after < Col A = %d, Title = %d; want 14 and 0 (automatic)", a, title)
		}
		h.press(">", ">")
		h.wantScreen("│  First           ▐ A value here...  ▌ B value")
		if a, title := h.width(v, "Col A"), h.width(v, "Title"); a != 16 || title != 15 {
			t.Errorf("after > > Col A = %d, Title = %d; want 16 and 15", a, title)
		}
		h.press(">", ">", ">")
		if a, title := h.width(v, "Col A"), h.width(v, "Title"); a != 19 || title != 12 {
			t.Errorf("Col A = %d, Title = %d; want 19 and 12", a, title)
		}
		h.press(">")
		h.wantScreen("pinned columns are at half the width")
		if a, title := h.width(v, "Col A"), h.width(v, "Title"); a != 19 || title != 12 {
			t.Errorf("past the half: Col A = %d, Title = %d; want 19 and 12", a, title)
		}
	})
}

// Dragging a pinned column's border works the same way: the column grows
// as far as the mouse moves, taking room from Title past half the pane,
// so Title's border moves rather than the one dragged, which stays at
// the half.
func TestTablePinnedResizeDrag(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeWide(t, svc)
		h := start(t, svc, 80, 24)
		h.pinColA()
		border := h.dividerX("Col B")
		h.click(border, 3)
		h.drag(border+6, 3)
		h.wantScreen("pinned columns are at half the width")
		colA := h.headerX("Col A")
		h.drag(border+2, 3)
		if got := h.headerX("Col A"); got != colA+2 {
			t.Errorf("Col A starts at %d during the drag, want %d", got, colA+2)
		}
		h.release(border+2, 3)
		if a, title := h.width(v, "Col A"), h.width(v, "Title"); a != 17 || title != 14 {
			t.Errorf("Col A = %d, Title = %d; want 17 and 14", a, title)
		}
		// Narrowing gives Title back its own width.
		border = h.dividerX("Col B")
		h.click(border, 3)
		h.drag(border-5, 3)
		h.release(border-5, 3)
		if a, title := h.width(v, "Col A"), h.width(v, "Title"); a != 12 || title != 14 {
			t.Errorf("Col A = %d, Title = %d; want 12 and 14", a, title)
		}
	})
}
