package tui_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// arrangeWide creates Wide, a collection with six Text columns "Col A" to
// "Col F" (and no Done) whose values are 15 cells wide, two tasks, and a
// canvas showing a Table of it: at 80 cells only three of the columns
// fit.
func arrangeWide(t *testing.T, svc todo.Service) todo.View {
	t.Helper()
	c := mustCreateCollection(t, svc, "Wide")
	if err := svc.DeleteColumn(t.Context(), doneColumn(t, svc, c.ID).ID); err != nil {
		t.Fatal(err)
	}
	values := map[todo.ColumnID]todo.Value{}
	for _, name := range []string{"A", "B", "C", "D", "E", "F"} {
		col := mustAddColumn(t, svc, c.ID, "Col "+name, todo.TypeText)
		values[col.ID] = todo.Text(fmt.Sprintf("%s value here...", name))
	}
	for _, title := range []string{"First", "Second"} {
		if _, err := svc.CreateTask(t.Context(), todo.Task{CollectionID: c.ID, Title: title, Values: values}, todo.QueryOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	v := mustSaveView(t, svc, todo.View{Name: "Wide", Type: todo.ViewTable, Collection: c.ID})
	mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: v.ID}})
	return v
}

func TestTableScrollsWithCursor(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeWide(t, svc)
		h := start(t, svc, 80, 24)
		h.wantScreen("│  Title", "Col A", "Col B", "Col C", "3›")
		h.noScreen("‹", "Col D")

		// Moving onto a column out of view scrolls a whole column at a
		// time, just enough to show it. Nothing is pinned: Title scrolls
		// away, and ‹N at the header's left end, before the first name
		// shown, counts the columns out of view on the left.
		h.press("right", "right", "right", "right")
		h.wantCell("First", "Col D")
		h.wantScreen("│ ‹1 Col A ", "Col D", "2›")
		h.noScreen("Title", "Col E")
		// At the right end, the last column fills what is left.
		h.press("right", "right")
		h.wantCell("First", "Col F")
		h.wantScreen("│ ‹3 Col C ", "Col E", "Col F")
		h.noScreen("›")
		h.wantFilled()

		// Moving left within what shows doesn't scroll; past it does.
		h.press("left", "left", "left")
		h.wantCell("First", "Col C")
		h.wantScreen("‹3 Col C ")
		h.press("left")
		h.wantScreen("│ ‹2 Col B ", "Col E", "1›")

		// Back on Title, it shows again from the left.
		h.press("left", "left")
		h.wantCell("First", "Title")
		h.wantScreen("│  Title", "3›")
		h.noScreen("‹")
	})
}

// wantFilled fails unless the table reaches the right edge of the pane:
// the line under the header runs to the widget's border padding.
func (h *harness) wantFilled() {
	h.t.Helper()
	line := []rune(screenLine(h.screen(), 2))
	if n := len(line); n < 3 || line[n-3] != '─' {
		h.t.Errorf("the table doesn't fill the pane:\n%s", h.screen())
	}
}

// The wheel and trackpad scroll sideways a column per event without
// moving the cursor, Title scrolling away like any column; a key brings
// the cursor's column back.
func TestTableScrollsSideways(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeWide(t, svc)
		h := start(t, svc, 80, 24)
		h.wheel(40, 5, tea.MouseWheelRight)
		h.wantScreen("│ ‹1 Col A ", "2›")
		h.noScreen("Title")
		h.wheelMod(40, 5, tea.MouseWheelDown, tea.ModShift)
		h.wantScreen("│ ‹2 Col B ", "1›")
		// No further than the end.
		for range 5 {
			h.wheel(40, 5, tea.MouseWheelRight)
		}
		h.wantScreen("│ ‹3 Col C ", "Col F")
		h.wantFilled()
		h.wheelMod(40, 5, tea.MouseWheelUp, tea.ModShift)
		h.wantScreen("│ ‹2 Col B ")
		h.wantCell("First", "Title")

		// The cursor on Title, out of view: a key shows it again.
		h.press("down")
		h.wantScreen("│  Title")
		h.noScreen("‹")
	})
}

// In a narrow pane, where Title and the next column don't fit side by
// side, each wheel event still moves a column.
func TestTableScrollsSidewaysNarrow(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeWide(t, svc)
		h := start(t, svc, 40, 24)
		h.wantScreen("│  Title", "6›")
		h.wheel(20, 5, tea.MouseWheelRight)
		h.wantScreen("│ ‹1 Col A ", "A value here...", "4›")
		h.noScreen("Title")
		h.wheel(20, 5, tea.MouseWheelRight)
		h.wantScreen("│ ‹2 Col B ", "B value here...", "3›")
		// No further than the last two columns, which fit.
		for range 10 {
			h.wheel(20, 5, tea.MouseWheelRight)
		}
		h.wantScreen("│ ‹5 Col E ", "Col F")
		h.noScreen("›")
		h.wheel(20, 5, tea.MouseWheelLeft)
		h.wantScreen("│ ‹4 Col D ", "1›")
	})
}

// The bottom edge holds a scrollbar while the columns overflow, sized by
// scrollbar_size; dragging it scrolls by whole columns.
func TestTableSideScrollbar(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeWide(t, svc)
		h := start(t, svc, 80, 24)
		// The columns, Title included, are 128 cells across with 75
		// shown, so the thumb is 78×75/128 = 45 cells, from the left
		// corner.
		bottom := 22
		if got, want := h.thumbCols(bottom, "━"), span(1, 45); !reflect.DeepEqual(got, want) {
			t.Errorf("thumb on columns %v, want %v:\n%s", got, want, h.screen())
		}
		// Dragging it to the far end scrolls to the last columns.
		h.click(10, bottom)
		h.drag(79, bottom)
		h.release(79, bottom)
		h.wantScreen("│ ‹3 Col C ", "Col F")
		if got, want := h.thumbCols(bottom, "━"), span(34, 78); !reflect.DeepEqual(got, want) {
			t.Errorf("thumb on columns %v, want %v:\n%s", got, want, h.screen())
		}
		// Clicking the track at the start scrolls back.
		h.click(2, bottom)
		h.release(2, bottom)
		h.wantScreen("│  Title", "│ Col A")
		h.noScreen("‹")
		h.wantCell("First", "Title")

		// Large thumbs are half blocks; with the position only, there is
		// no scrollbar.
		large := start(t, svc, 80, 24, tui.WithScrollbarSize(tui.ScrollbarLarge))
		if got := large.thumbCols(bottom, "▀"); len(got) != 45 {
			t.Errorf("large thumb on columns %v, want 45 of them:\n%s", got, large.screen())
		}
		none := start(t, svc, 80, 24, tui.WithScrollIndicator(tui.ScrollPosition))
		if got := none.thumbCols(bottom, "━"); len(got) != 0 {
			t.Errorf("thumb on columns %v with the position only, want none:\n%s", got, none.screen())
		}
	})
}

// thumbCols returns the screen columns of row y whose cell is glyph.
func (h *harness) thumbCols(y int, glyph string) []int {
	var cols []int
	for x, r := range []rune(screenLine(h.screen(), y)) {
		if string(r) == glyph {
			cols = append(cols, x)
		}
	}
	return cols
}

func TestTableColumnMarkersSetting(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeWide(t, svc)
		h := start(t, svc, 80, 24, tui.WithColumnMarkers(false))
		h.press("right", "right", "right", "right")
		h.wantScreen("│  Col A           │ Col B", "Col D")
		h.noScreen("Title", "‹", "›")
	})
}

func TestTableColumnMenuMove(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := tableApp(t, groceries[:1]...)
		// On the first custom column, Done, Move left is greyed out: down
		// skips it to Move right.
		h.press("right", "m", "down", "down", "down", "down", "down", "down", "enter")
		h.wantRows(v, "Milk|Aldi|[ ]|2|[ ]")
		h.wantScreen("Title", "Store │ Done │ Qty")
		h.wantCell("Milk", "Done")

		// Move left brings it back.
		h.press("m", "down", "down", "down", "down", "down", "down", "enter")
		h.wantRows(v, "Milk|[ ]|Aldi|2|[ ]")
		h.wantCell("Milk", "Done")
	})
}

func TestTableColumnMenuHide(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := tableApp(t, groceries[:1]...)
		h.press("right", "right", "m", "end", "enter")
		h.noScreen("Store", "Aldi")
		// The cursor keeps its place, now on the next column; the column
		// and its values are still there.
		h.wantCell("Milk", "Qty")
		h.wantRows(v, "Milk|[ ]|Aldi|2|[ ]")
		if got := h.view(v.ID).Columns; len(got) < 2 || !got[1].Hidden {
			t.Errorf("view entries = %+v, want Store hidden, after Done", got)
		}

		// Moving passes over hidden columns: Qty moves left past Store
		// to before Done.
		h.press("m", "down", "down", "down", "down", "down", "down", "enter")
		h.wantRows(v, "Milk|2|[ ]|Aldi|[ ]")
	})
}

func TestTableSpaceWithDoneHidden(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := tableApp(t, groceries[:1]...)
		h.press("right", "m", "end", "enter")
		h.noScreen("Done")
		h.wantCell("Milk", "Store")
		// space on a row still toggles the view's check, Done, while
		// Done is hidden …
		h.press("space")
		h.wantRows(v, "Milk|[x]|Aldi|2|[ ]")
		// … and toggles a Checkbox cell when on one.
		h.press("right", "right", "space")
		h.wantRows(v, "Milk|[x]|Aldi|2|[x]")
	})
}

func TestViewSettingsColumns(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := tableApp(t, groceries[:1]...)
		// Hide Store and Done from the column menu.
		h.press("right", "right", "m", "end", "enter")
		h.press("left", "m", "end", "enter")
		h.noScreen("Store", "Done")

		h.press("v")
		h.wantScreen("Columns     [x] Title", "[ ] Done", "[ ] Store", "[x] Qty", "[x] Urgent")
		// Show as, Name, Collection, + New condition…, + New sort…, Check
		// with, Title (which only pins), then Done.
		h.press("down", "down", "down", "down", "down", "down", "space")
		h.noScreen("[ ] Title")
		h.press("down", "space")
		h.wantScreen("[x] Done")
		h.press("down", "space")
		h.wantScreen("[x] Store")
		// shift+down moves Store below Qty, and the cursor goes with it.
		h.press("shift+down", "shift+down")
		h.wantScreen("[x] Qty", "[x] Urgent", "[x] Store")
		h.press("esc")
		h.wantScreen("Title", "Done │ Qty │ Urgent │ Store")
		h.wantRows(v, "Milk|[ ]|2|[ ]|Aldi")
	})
}

func TestViewSettingsColumnsOnlyForTables(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := startShared(t)
		h.press("v")
		h.noScreen("Columns")
	})
}

func TestTableDividerStyles(t *testing.T) {
	// The tasks are on screen rows 3 to 5 (Milk under the cursor, Eggs,
	// Bread), below the header and the line under it; in the grid style
	// they are on rows 3, 5 and 7 with lines between them.
	tests := []struct {
		dividers widget.Dividers
		want     []string // on screen
		no       []string // not on screen
		check    func(t *testing.T, h *harness)
	}{
		{widget.DividersFull, []string{"│ Qty │ Urgent", "──┼──", "Aldi                  │   2"}, []string{"┴"}, nil},
		{widget.DividersHeader, []string{"│ Qty │ Urgent", "──┴──", "Aldi                      2"}, []string{"┼"}, nil},
		{widget.DividersGrid, []string{"│ Qty │ Urgent", "Aldi                  │   2"}, nil, func(t *testing.T, h *harness) {
			for y, want := range map[int]string{3: "Milk", 4: "┼", 5: "Eggs", 6: "┼", 7: "Bread"} {
				if line := screenLine(h.screen(), y); !strings.Contains(line, want) {
					t.Errorf("row %d = %q, want %q in it", y, line, want)
				}
			}
			// Clicks find rows past the lines between them; a line
			// between rows takes none.
			h.click(5, 7)
			h.wantCursor("Bread")
			h.click(5, 4)
			h.wantCursor("Bread")
		}},
		{widget.DividersUnderline, []string{"Aldi                  │   2"}, nil, func(t *testing.T, h *harness) {
			// Every row but the last is underlined, in its own line.
			for y, want := range map[int]bool{3: true, 4: true, 5: false} {
				if got := strings.Contains(h.rawLine(y), "58;2;69;71;90"); got != want {
					t.Errorf("row %d underlined = %v, want %v: %q", y, got, want, h.rawLine(y))
				}
			}
		}},
		{widget.DividersStripes, []string{"Aldi                  │   2"}, nil, func(t *testing.T, h *harness) {
			// Every other row is shaded; the cursor row is highlighted
			// instead.
			for y, want := range map[int]bool{3: false, 4: true, 5: false} {
				if got := strings.Contains(h.rawLine(y), stripeBg); got != want {
					t.Errorf("row %d shaded = %v, want %v: %q", y, got, want, h.rawLine(y))
				}
			}
		}},
	}
	for _, tt := range tests {
		t.Run(string(tt.dividers), func(t *testing.T) {
			test(t, func(t *testing.T) {
				svc := localtest.New(t)
				arrangeTable(t, svc, groceries...)
				h := start(t, svc, 80, 24, tui.WithTableDividers(tt.dividers))
				h.wantScreen(tt.want...)
				h.noScreen(tt.no...)
				if tt.check != nil {
					tt.check(t, h)
				}
			})
		})
	}
}

// stripeBg is the SGR background of a striped row.
const stripeBg = "48;2;38;38;55"

// Only the header has dividers to grab in the header style.
func TestTableHeaderDividersGrabbedInTheHeader(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeTable(t, svc, groceries...)
		h := start(t, svc, 80, 24, tui.WithTableDividers(widget.DividersHeader))
		border := h.dividerX("Qty")
		h.click(border, 4)
		h.drag(border-5, 4)
		h.release(border-5, 4)
		if got := h.width(v, "Store"); got != 0 {
			t.Errorf("Store width after dragging from a row = %d, want 0", got)
		}
		h.click(border, 1)
		h.drag(border-5, 1)
		h.release(border-5, 1)
		if got := h.width(v, "Store"); got != 16 {
			t.Errorf("Store width after dragging from the header = %d, want 16", got)
		}
	})
}

func TestTableSettingsLive(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeWide(t, svc)
		f := newFakeSettings()
		h := start(t, svc, 80, 24, tui.WithSettings(f))
		h.wantScreen("3›")

		h.openSettings(f, "column_markers")
		h.press("enter", "esc")
		h.noScreen("3›")
		h.openSettings(f, "table_dividers")
		h.press("enter", "esc") // header
		h.wantScreen("▏ Col A", "▁▁▁▁▁")
		h.noScreen("\U0001FB7C")
		h.openSettings(f, "table_lines")
		h.press("enter", "esc") // plain
		h.wantScreen("──┴──")
	})
}

func TestGoldenTableGrid(t *testing.T) {
	goldenWith(t, "table-grid", []tui.Option{tui.WithTableDividers(widget.DividersGrid)}, func(t *testing.T, svc todo.Service) {
		arrangeTable(t, svc, groceries...)
	}, func(h *harness) {
		h.press("down", "right", "right")
	})
}

// A burst of sideways wheel events, as one notch or a quick swipe sends,
// scrolls a single column; the next column waits 80ms.
func TestTableSideWheelBurst(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeWide(t, svc)
		h := start(t, svc, 80, 24)
		for range 10 {
			h.send(tea.MouseWheelMsg{X: 40, Y: 5, Button: tea.MouseWheelRight})
		}
		h.wantScreen("‹1")
		h.noScreen("‹2")
		h.wheel(40, 5, tea.MouseWheelRight)
		h.wantScreen("‹2")
	})
}
