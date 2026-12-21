package tui_test

import (
	"errors"
	"fmt"
	"image/color"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/theme"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// cell is one screen cell's text and the SGR state it was drawn in.
type cell struct {
	text     string
	bg       string // the background parameters, "" for none
	fg       string // the foreground parameters, "" for none
	reversed bool
	bold     bool
	// underlined is set for any underline; ul is its color's parameters,
	// "" for the text's own.
	underlined bool
	ul         string
	struck     bool
}

// cells decodes one rendered line into cells, tracking the SGR state.
func cells(line string) []cell {
	var out []cell
	var cur cell
	p := ansi.GetParser()
	defer ansi.PutParser(p)
	state := byte(0)
	for len(line) > 0 {
		seq, width, n, newState := ansi.DecodeSequence(line, state, p)
		state = newState
		line = line[n:]
		if width > 0 {
			c := cur
			c.text = seq
			out = append(out, c)
			continue
		}
		if !strings.HasPrefix(seq, "\x1b[") || !strings.HasSuffix(seq, "m") {
			continue
		}
		params := strings.Split(strings.TrimSuffix(strings.TrimPrefix(seq, "\x1b["), "m"), ";")
		for i := 0; i < len(params); i++ {
			switch params[i] {
			case "", "0":
				cur = cell{}
			case "1":
				cur.bold = true
			case "4":
				cur.underlined = true
			case "7":
				cur.reversed = true
			case "9":
				cur.struck = true
			case "22":
				cur.bold = false
			case "24":
				cur.underlined = false
			case "27":
				cur.reversed = false
			case "29":
				cur.struck = false
			case "30", "31", "32", "33", "34", "35", "36", "37":
				cur.fg = "5;" + params[i][1:]
			case "90", "91", "92", "93", "94", "95", "96", "97":
				n, _ := strconv.Atoi(params[i])
				cur.fg = fmt.Sprintf("5;%d", n-82)
			case "39":
				cur.fg = ""
			case "49":
				cur.bg = ""
			case "59":
				cur.ul = ""
			case "38", "48", "58":
				end := i + 2 // 38;5;n
				if i+1 < len(params) && params[i+1] == "2" {
					end = i + 4 // 38;2;r;g;b
				}
				end = min(end, len(params)-1)
				v := strings.Join(params[i+1:end+1], ";")
				switch params[i] {
				case "38":
					cur.fg = v
				case "48":
					cur.bg = v
				case "58":
					cur.ul = v
				}
				i = end
			}
		}
	}
	return out
}

// sgr is color c as SGR parameters, as a [cell] holds them.
func sgr(c color.Color) string {
	switch c := c.(type) {
	case nil:
		return ""
	case ansi.BasicColor:
		return fmt.Sprintf("5;%d", c)
	case ansi.IndexedColor:
		return fmt.Sprintf("5;%d", c)
	}
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("2;%d;%d;%d", r>>8, g>>8, b>>8)
}

// defaultTheme is what the app is drawn in unless told otherwise.
var defaultTheme = theme.Choice{}.Theme(false)

// selectionBg is the selection background as SGR parameters, and
// cursorCellBg the background of the cell under a Table's cursor.
var (
	selectionBg  = sgr(defaultTheme.Selection)
	cursorCellBg = sgr(defaultTheme.Cell)
)

// rawLine returns row y of the rendered screen, with its styles.
func (h *harness) rawLine(y int) string {
	return strings.Split(h.m.View().Content, "\n")[y]
}

// wantHighlight fails the test unless row y is highlighted exactly from
// column from to column to (exclusive), the inside of a widget's border.
func (h *harness) wantHighlight(y, from, to int, lit func(cell) bool) {
	h.t.Helper()
	cs := cells(h.rawLine(y))
	for x, c := range cs {
		if want := x >= from && x < to; lit(c) != want {
			h.t.Errorf("row %d, column %d (%q): highlighted = %v, want %v\n%q", y, x, c.text, lit(c), want, h.rawLine(y))
			return
		}
	}
}

// hasSelectionBg reports whether c is on a highlighted row, the cell under
// a Table's cursor included.
func hasSelectionBg(c cell) bool { return c.bg == selectionBg || c.bg == cursorCellBg }

func TestCursorRowHighlightSpansStyledText(t *testing.T) {
	test(t, func(t *testing.T) {
		// The cursor is on Milk, which is done: its title has a style of
		// its own, which must not cut the highlight short.
		h, _ := checklistApp(t, "x Milk", "Eggs")
		// The body is columns 2 to 77, inside the border and its padding.
		h.wantHighlight(1, 2, 78, hasSelectionBg)
		h.wantHighlight(2, 0, 0, hasSelectionBg)

		h.press("down")
		h.wantHighlight(1, 0, 0, hasSelectionBg)
		h.wantHighlight(2, 2, 78, hasSelectionBg)
	})
}

func TestTableCursorRowHighlight(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := tableApp(t, groceries...)
		h.press("down")
		// Row 1 is the header and row 2 the line under it; the cursor is
		// on the second task.
		h.wantHighlight(4, 2, 78, hasSelectionBg)
		h.wantHighlight(3, 0, 0, hasSelectionBg)
	})
}

func TestHighlightOnSixteenColours(t *testing.T) {
	test(t, func(t *testing.T) {
		t.Cleanup(func() { widget.SetColorProfile(colorprofile.TrueColor) })
		h, _ := checklistApp(t, "Milk", "Eggs")
		// The selection background would downsample to black, so 16-color
		// terminals get reverse video instead.
		h.send(tea.ColorProfileMsg{Profile: colorprofile.ANSI})
		h.wantHighlight(1, 2, 78, func(c cell) bool { return c.reversed })

		// With 256 colors it is the nearest of those.
		h.send(tea.ColorProfileMsg{Profile: colorprofile.ANSI256})
		h.wantHighlight(1, 2, 78, func(c cell) bool { return c.bg == "5;237" })
	})
}

func TestModalDimsCanvas(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := checklistApp(t, "Milk", "Eggs")
		faint := func(y int) bool {
			for _, c := range cells(h.rawLine(y)) {
				if c.text == "E" { // Eggs, on row 2
					return c.fg == "2;88;91;112" && c.bg == ""
				}
			}
			t.Fatalf("no Eggs on row %d:\n%s", y, h.screen())
			return false
		}
		if faint(2) {
			t.Fatal("the canvas is dim with no modal open")
		}
		for _, open := range [][]string{{"v"}, {"ctrl+w", "x"}} {
			h.press(open...)
			if !faint(2) {
				t.Errorf("after %v the canvas isn't dimmed:\n%q", open, h.rawLine(2))
			}
			h.press("esc")
		}
	})
}

func TestFocusedBorderIsAccent(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := startThree(t, 80, 24)
		accent := func(x, y int) bool { return cells(h.rawLine(y))[x].fg == "2;138;173;244" }
		// A (left) is focused; B (top right) isn't.
		if !accent(0, 0) || accent(40, 0) {
			t.Errorf("A's border is accent = %v, B's = %v; want only A's", accent(0, 0), accent(40, 0))
		}
		h.press("tab")
		if accent(0, 0) || !accent(40, 0) {
			t.Errorf("after tab, A's border is accent = %v, B's = %v; want only B's", accent(0, 0), accent(40, 0))
		}
	})
}

// wantCommand fails the test unless every line of content showing command
// shows it in the accent color, the text before and after it in another,
// and some line does; and unless no backtick that marked it is left.
func wantCommand(t *testing.T, content, command string) {
	t.Helper()
	if strings.Contains(content, "`") {
		t.Errorf("a mark is left on screen:\n%s", ansi.Strip(content))
	}
	const accent = "2;138;173;244"
	found := false
	for line := range strings.SplitSeq(content, "\n") {
		cs := cells(line)
		at := -1
		for i := range len(cs) - len(command) + 1 {
			var b strings.Builder
			for _, c := range cs[i : i+len(command)] {
				b.WriteString(c.text)
			}
			if b.String() == command {
				at = i
				break
			}
		}
		if at < 0 {
			continue
		}
		found = true
		for i := at; i < at+len(command); i++ {
			if cs[i].text != " " && cs[i].fg != accent {
				t.Errorf("%q of %q isn't in the accent color: %q", cs[i].text, command, line)
				return
			}
		}
		if at >= 2 && cs[at-2].fg == accent {
			t.Errorf("the text before %q is in the accent color: %q", command, line)
		}
		if end := at + len(command); end < len(cs) && cs[end].text != " " && cs[end].fg == accent {
			t.Errorf("the text after %q is in the accent color: %q", command, line)
		}
	}
	if !found {
		t.Errorf("no line shows %q:\n%s", command, ansi.Strip(content))
	}
}

func TestFooterColorsCommands(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := checklistApp(t, "Milk")
		h.send(widget.ErrorMsg{Err: errors.New("the server is older: run `todomux serve restart` on it")})
		footer := h.rawLine(23)
		// The message ends a cell from the right edge, measured without
		// its marks.
		if want := "the server is older: run todomux serve restart on it"; !strings.HasSuffix(ansi.Strip(footer), want) || ansi.StringWidth(footer) != 79 {
			t.Errorf("footer = %q, want it to end with %q a cell from the edge", ansi.Strip(footer), want)
		}
		wantCommand(t, footer, "todomux serve restart")
	})
}

// TestFooterKeepsWhatMattersWithManyCanvases shows a message whole, a
// question's answers and the way to help when the canvases' names would
// fill the footer: the others' tabs give up their room, then the open one's.
func TestFooterKeepsWhatMattersWithManyCanvases(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeChecklist(t, svc, "Milk", "Eggs")
		for _, name := range []string{"Planning", "Home", "Reading list", "Next quarter", "Someday", "Errands in town", "Archive"} {
			mustSaveCanvas(t, svc, todo.Canvas{Name: name})
		}
		h := start(t, svc, 80, 24)
		if got := h.footer(); !strings.HasPrefix(got, " ◆ Main ") || !strings.HasSuffix(strings.TrimSpace(got), "? help") || strings.Contains(got, "Planning") {
			t.Errorf("footer = %q, want the open canvas and the way to help", got)
		}
		h.press("d")
		h.wantFooter(`Deleted "Milk" · u to undo`)
		h.press("ctrl+w", "x")
		h.wantFooter("y yes · n no")
		h.press("n")

		// A name as long as the footer gives way too.
		h.press("ctrl+w", "r")
		h.typeText(strings.Repeat("L", 100))
		h.press("enter")
		if got := h.footer(); !strings.HasPrefix(got, " ◆ MainLLLL") || !strings.HasSuffix(strings.TrimSpace(got), "… ? help") {
			t.Errorf("footer = %q, want the name cut short for the way to help", got)
		}
		h.press("d")
		h.wantFooter(`Deleted "Eggs" · u to undo`)
	})

	// While they fit, every tab shows, and a click on one opens it.
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeChecklist(t, svc, "Milk")
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Planning"})
		h := start(t, svc, 80, 24)
		if got := h.footer(); !strings.HasPrefix(got, " ◆ Main  Planning ") {
			t.Errorf("footer = %q, want both tabs", got)
		}
		h.click(12, 23)
		if got := h.footer(); !strings.HasPrefix(got, " Main  ◆ Planning ") {
			t.Errorf("footer = %q, want Planning open after a click on its tab", got)
		}
	})
}
