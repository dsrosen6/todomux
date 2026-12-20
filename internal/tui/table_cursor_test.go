package tui_test

import (
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// cellSpan returns the screen columns, from start to end (exclusive), of
// the cells of the column whose header, on screen row y, is name.
func (h *harness) cellSpan(y int, name string) (start, end int) {
	h.t.Helper()
	cs := cells(h.rawLine(y))
	var line strings.Builder
	for _, c := range cs {
		line.WriteString(c.text)
	}
	at := strings.Index(line.String(), name)
	if at < 0 {
		h.t.Fatalf("no column %q on row %d: %q", name, y, line.String())
	}
	start = len([]rune(line.String()[:at]))
	for name != "Title" && !strings.Contains("│┃▏", cs[start-2].text) {
		start-- // a right-aligned name
	}
	for end = start; !strings.Contains("│┃▏▕", cs[end].text); end++ {
	}
	if cs[end].text == "▕" {
		return start, end // which takes the space's place
	}
	return start, end - 1
}

// wantCursorCell fails the test unless, inside the body's columns from
// left to right (exclusive) of row y, exactly the columns from start to
// end (exclusive), the space each side of them, and the dividers there that a
// background can't end at, look like the cell under the cursor: text bold and
// in the accent color, on a background of their own, or on 16-color terminals
// out of the row's reverse video.
func (h *harness) wantCursorCell(y, left, right, start, end int, basic bool) {
	h.t.Helper()
	const dividers = "│┃▏▕"
	row := cells(h.rawLine(y))
	start, end = start-1, min(end+1, right) // no divider after the last column
	if start > left && strings.Contains("│┃▏", row[start-1].text) {
		start--
	}
	if end < right && strings.Contains("│┃", row[end].text) {
		end++
	}
	for x, c := range row[left:right] {
		x += left
		in := x >= start && x < end
		text := c.text == " " || c.bold && c.fg == accentFg || strings.Contains(dividers, c.text) && c.fg != "" && c.fg != cursorCellBg
		ok := false
		switch {
		case in && basic:
			ok = text && !c.reversed && c.bg == ""
		case in:
			ok = text && c.bg == cursorCellBg
		case basic:
			ok = !c.bold && c.reversed && c.bg == ""
		default:
			ok = !c.bold && c.bg == selectionBg
		}
		if !ok {
			h.t.Errorf("row %d, column %d (%q): %+v; the cursor's cell is columns %d to %d\n%q", y, x, c.text, c, start, end, h.rawLine(y))
			return
		}
	}
}

// The cell under the cursor looks the same in every column and on every
// row, done or not and striped or not, and only in a highlighted row.
func TestTableCursorCell(t *testing.T) {
	for _, d := range []widget.Dividers{widget.DividersFull, widget.DividersHeader, widget.DividersUnderline, widget.DividersStripes} {
		for _, look := range []struct {
			name  string
			lines widget.Lines
			basic bool
		}{
			{"", widget.LinesFitted, false},
			{"/16 colors", widget.LinesFitted, true},
			{"/plain", widget.LinesPlain, false},
			{"/plain/16 colors", widget.LinesPlain, true},
		} {
			name, basic := string(d)+look.name, look.basic
			t.Run(name, func(t *testing.T) {
				test(t, func(t *testing.T) {
					t.Cleanup(func() { widget.SetColorProfile(colorprofile.TrueColor) })
					svc := localtest.New(t)
					arrangeTable(t, svc, groceries...)
					h := start(t, svc, 80, 24, tui.WithTableDividers(d), tui.WithTableLines(look.lines))
					if basic {
						h.send(tea.ColorProfileMsg{Profile: colorprofile.ANSI})
					}
					for i, g := range groceries { // Eggs is done, and shaded with stripes
						for _, column := range []string{"Title", "Done", "Store", "Qty", "Urgent"} {
							from, to := h.cellSpan(1, column)
							h.wantCursorCell(3+i, 2, 78, from, to, basic)
							if column == "Title" {
								for x, c := range cells(h.rawLine(3 + i))[from:to] {
									if want := g.done && x < len(g.title); c.struck != want {
										t.Errorf("%s, column %d: %q is struck through = %v, want %v", g.title, x, c.text, c.struck, want)
									}
								}
							}
							h.press("right")
						}
						h.press("left", "left", "left", "left", "left", "down")
					}
				})
			})
		}
	}
}

// Every line of a wrapped cell under the cursor is marked, and where
// another cell makes the row taller, the lines below its text.
func TestTableCursorCellWrapped(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := narrowStore(t, svc, arrangeTable(t, svc, tableRow{title: "Bread", done: true, store: "Bakery on Main Street"}))
		mustSaveView(t, svc, v.WithWrap(v.Columns[1].Column, todo.WrapFull))
		h := start(t, svc, 80, 24)
		h.wantScreen("Street")
		for _, column := range []string{"Title", "Done", "Store"} {
			from, to := h.cellSpan(1, column)
			for y := 3; y < 6; y++ {
				h.wantCursorCell(y, 2, 78, from, to, false)
			}
			h.press("right")
		}
	})
}

// The cell reaches the dividers beside pinned columns too, and the body's
// left edge where a table is scrolled.
func TestTableCursorCellPinnedAndScrolled(t *testing.T) {
	for _, lines := range []widget.Lines{widget.LinesFitted, widget.LinesPlain} {
		test(t, func(t *testing.T) {
			svc := localtest.New(t)
			arrangeWide(t, svc)
			h := start(t, svc, 80, 24, tui.WithTableLines(lines))
			h.pinColA()
			h.press("left")
			for _, column := range []string{"Title", "Col A", "Col B", "Col C"} {
				from, to := h.cellSpan(1, column)
				h.wantCursorCell(3, 2, 78, from, to, false)
				h.press("right")
			}
		})
	}
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeWide(t, svc)
		h := start(t, svc, 80, 24)
		for range 10 {
			h.press("right")
		}
		h.noScreen("Title")
		for range 10 {
			h.wheel(60, 5, tea.MouseWheelRight)
		}
		from, to := h.cellSpan(1, "Col F")
		h.wantCursorCell(3, 2, 78, from, to, false)
		h.press("left", "left")
		from, to = h.cellSpan(1, "Col D")
		h.wantCursorCell(3, 2, 78, from, to, false)
	})
}

// The mark of a task with a body is part of Title's cell.
func TestTableCursorCellWithBody(t *testing.T) {
	for _, done := range []bool{false, true} {
		test(t, func(t *testing.T) {
			svc := localtest.New(t)
			v := arrangeTable(t, svc, tableRow{title: "Milk", done: done})
			task := queryTask(t, svc, v)
			if _, err := svc.UpdateTask(t.Context(), task, todo.TaskPatch{Body: new("Two litres")}, todo.QueryOptions{}); err != nil {
				t.Fatal(err)
			}
			h := start(t, svc, 80, 24)
			h.wantScreen("Milk ≡")
			from, to := h.cellSpan(1, "Title")
			h.wantCursorCell(3, 2, 78, from, to, false)
		})
	}
}

func queryTask(t *testing.T, svc todo.Service, v todo.View) todo.TaskID {
	t.Helper()
	r, err := svc.QueryView(t.Context(), v.ID, todo.QueryOptions{})
	if err != nil || len(r.Tasks) == 0 {
		t.Fatalf("QueryView = %d tasks, %v", len(r.Tasks), err)
	}
	return r.Tasks[0].ID
}

// A search's matched letters are underlined in the cell under the cursor
// in the accent color, so that they show in the underline style too,
// whose own underline is in the cell's background color.
func TestTableCursorCellSearched(t *testing.T) {
	for _, d := range []widget.Dividers{widget.DividersFull, widget.DividersUnderline} {
		for _, basic := range []bool{false, true} {
			test(t, func(t *testing.T) {
				t.Cleanup(func() { widget.SetColorProfile(colorprofile.TrueColor) })
				svc := localtest.New(t)
				arrangeTable(t, svc, groceries...)
				mustCreateTask(t, svc, queryCollection(t, svc), "Eggplant")
				h := start(t, svc, 80, 24, tui.WithTableDividers(d))
				if basic {
					h.send(tea.ColorProfileMsg{Profile: colorprofile.ANSI})
				}
				h.search("egg")
				h.press("enter")
				h.wantCursor("Eggs") // done, above Eggplant: rows 4 and 5
				from, to := h.cellSpan(2, "Title")
				h.wantCursorCell(4, 2, 78, from, to, basic)
				got := ""
				for _, c := range cells(h.rawLine(4))[2:78] {
					if c.underlined && c.ul == accentFg {
						got += c.text
					}
				}
				if got != "Egg" {
					t.Errorf("%s: %q is underlined in the accent color, want Egg\n%q", d, got, h.rawLine(4))
				}
			})
		}
	}
}

func queryCollection(t *testing.T, svc todo.Service) todo.CollectionID {
	t.Helper()
	cs, err := svc.ListCollections(t.Context())
	if err != nil || len(cs) == 0 {
		t.Fatalf("ListCollections = %v, %v", cs, err)
	}
	return cs[0].ID
}

// While a cell is edited its field keeps the cell's background, on 16
// colors too, where the caret would be lost in the row's reverse video.
func TestTableCursorCellEditing(t *testing.T) {
	test(t, func(t *testing.T) {
		t.Cleanup(func() { widget.SetColorProfile(colorprofile.TrueColor) })
		h, _ := tableApp(t, groceries...)
		from, to := h.cellSpan(1, "Title")
		h.press("enter")
		caret := from + len("Milk")
		for x, c := range cells(h.rawLine(3))[2:78] {
			want := selectionBg
			if x += 2; x >= from-1 && x < to+2 { // the divider too
				want = cursorCellBg
			}
			if c.bg != want || c.reversed != (x == caret) {
				t.Fatalf("column %d (%q): %+v, want background %s", x, c.text, c, want)
			}
		}
		h.send(tea.ColorProfileMsg{Profile: colorprofile.ANSI})
		for x, c := range cells(h.rawLine(3))[from:to] {
			if c.reversed != (from+x == caret) {
				t.Fatalf("on 16 colors, column %d (%q): %+v", from+x, c.text, c)
			}
		}
	})
}

// A box drawn over the table leaves the cell as it was, and a table
// without the focus has none.
func TestTableCursorCellUnderMenuAndUnfocused(t *testing.T) {
	test(t, func(t *testing.T) {
		t.Cleanup(func() { widget.SetColorProfile(colorprofile.TrueColor) })
		svc := localtest.New(t)
		var rows []tableRow
		for i := range 20 {
			rows = append(rows, tableRow{title: "Egg " + strconv.Itoa(i), done: true})
		}
		arrangeTable(t, svc, rows...)
		h := start(t, svc, 80, 40)
		from, to := h.cellSpan(1, "Title")
		h.press("end", "m") // the last row, below the menu
		h.wantScreen("Add column")
		h.wantCursorCell(22, 2, 78, from, to, false)
		h.send(tea.ColorProfileMsg{Profile: colorprofile.ANSI})
		h.wantCursorCell(22, 2, 78, from, to, true)
		h.send(tea.ColorProfileMsg{Profile: colorprofile.TrueColor})
		h.press("esc")

		h.press("ctrl+w", "-") // the new widget takes the focus
		for y := range 40 {
			for x, c := range cells(h.rawLine(y)) {
				if c.bg == cursorCellBg {
					t.Fatalf("unfocused, row %d, column %d (%q) is marked: %+v", y, x, c.text, c)
				}
			}
		}
	})
}

// The collection browser is a Table too.
func TestBrowserCursorCell(t *testing.T) {
	test(t, func(t *testing.T) {
		t.Cleanup(func() { widget.SetColorProfile(colorprofile.TrueColor) })
		h, _ := startBrowser(t)
		h.press("right", "space") // ticked, though a browser has no done style
		y := lineIndex(h, "Aldi")
		head := y - 2
		for _, basic := range []bool{false, true} {
			if basic {
				h.send(tea.ColorProfileMsg{Profile: colorprofile.ANSI})
			}
			h.press("left", "left", "left", "left")
			for _, column := range []string{"Title", "Done", "Store", "Qty"} {
				from, to := h.cellSpan(head, column)
				left, _ := h.cellSpan(head, "Title")
				_, right := h.cellSpan(head, "Updated")
				h.wantCursorCell(y, left-1, right, from, to, basic)
				h.press("right")
			}
		}
	})
}
