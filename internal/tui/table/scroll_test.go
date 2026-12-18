package table

import (
	"strings"
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

func TestPlace(t *testing.T) {
	// Title 20, then six columns 10 wide, 3 apart, nothing pinned. In 50
	// cells the margin leaves 49; the columns start at 0, 23, 36, 49, 62,
	// 75 and 88 and end at 98, so the furthest the table scrolls is to
	// column 3.
	natural := []int{20, 10, 10, 10, 10, 10, 10}
	tests := []struct {
		name  string
		width int
		s     scrolling
		first int
		after int
		last  int // the last column's width as drawn
	}{
		{"AllFit", 120, scrolling{cursor: 6}, 0, 0, 119 - 88},
		{"OnTitle", 50, scrolling{cursor: 0}, 0, 4, 10},
		// Scrolling right by as little as shows the cursor's column,
		// Title included.
		{"CursorRight", 50, scrolling{cursor: 3}, 1, 2, 10},
		{"CursorLast", 50, scrolling{cursor: 6}, 3, 0, 10},
		// Moving left within what shows doesn't scroll; past it does,
		// back to Title too.
		{"CursorLeftShown", 50, scrolling{first: 2, cursor: 3}, 2, 1, 10},
		{"CursorLeftHidden", 50, scrolling{first: 3, cursor: 1}, 1, 2, 10},
		{"BackToTitle", 50, scrolling{first: 2, cursor: 0}, 0, 4, 10},
		// Scrolled away from the cursor, it stays, within how far the
		// table scrolls.
		{"Free", 50, scrolling{first: 2, cursor: 6, free: true}, 2, 1, 10},
		{"Clamped", 50, scrolling{first: 5, cursor: 0, free: true}, 3, 0, 10},
		// While a border is dragged, nothing moves it; the last column
		// fills the gap after it.
		{"Held", 50, scrolling{first: 5, cursor: 1, hold: true}, 5, 0, 49 - 13},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := place(natural, tt.width, 0, tt.s)
			if p.first != tt.first || p.after != tt.after || p.widths[6] != tt.last {
				t.Errorf("place: first %d, after %d, last column %d; want %d, %d, %d",
					p.first, p.after, p.widths[6], tt.first, tt.after, tt.last)
			}
			if !tt.s.free && !tt.s.hold && !p.shown(tt.s.cursor) {
				t.Errorf("place: cursor column %d not shown", tt.s.cursor)
			}
			if p.shown(0) != (p.first == 0) {
				t.Errorf("place: Title shown %v with first %d: Title scrolls like any column", p.shown(0), p.first)
			}
			if d := p.dividers[p.first]; d != margin+natural[p.first]+1 || p.dividers[6] != -1 {
				t.Errorf("place: dividers %v, want the first shown column's at %d and none after the last", p.dividers, margin+natural[p.first]+1)
			}
			if end := p.spans[6].end; p.shown(6) && end != tt.width {
				t.Errorf("place: the last column ends at %d, want %d (the width)", end, tt.width)
			}
		})
	}
}

func TestPlaceSideScroll(t *testing.T) {
	natural := []int{20, 10, 10, 10, 10, 10, 10}
	p := place(natural, 50, 0, scrolling{first: 2, free: true})
	if want := (widget.Scroll{First: 36, Shown: 49, Total: 98}); p.side != want {
		t.Errorf("side = %+v, want %+v", p.side, want)
	}
	for x, want := range map[int]int{0: 0, 11: 0, 12: 1, 29: 1, 30: 2, 42: 2, 43: 3, 99: 3} {
		if got := p.nearest(x); got != want {
			t.Errorf("nearest(%d) = %d, want %d (no further than column 3)", x, got, want)
		}
	}
	if fits := place(natural, 120, 0, scrolling{}); fits.side.Overflows() {
		t.Errorf("side = %+v while everything fits, want no overflow", fits.side)
	}
}

func TestPlaceNarrow(t *testing.T) {
	// The cursor's column is wider than the body: it shows alone, from
	// the margin, cut short at the edge.
	p := place([]int{20, 30}, 25, 0, scrolling{cursor: 1})
	if p.first != 1 || p.shown(0) || p.spans[1] != (span{margin, 25}) {
		t.Errorf("place = first %d, spans %v; want the cursor's column alone", p.first, p.spans)
	}
	// Title alone fills the body.
	p = place([]int{20}, 40, 0, scrolling{})
	if p.widths[0] != 39 || p.spans[0] != (span{margin, 40}) || p.dividers[0] != -1 {
		t.Errorf("place = %+v, want Title filling the body", p)
	}
}

func TestNaturalWidths(t *testing.T) {
	text := func(name string, values ...string) (column, []todo.Task) {
		m := todo.Column{ID: 1, Name: name, Type: todo.TypeText}
		var tasks []todo.Task
		for _, v := range values {
			tasks = append(tasks, todo.Task{Values: map[todo.ColumnID]todo.Value{1: todo.Text(v)}})
		}
		return column{kind: customColumn, custom: todo.ViewColumn{Column: m}}, tasks
	}
	custom := func(typ todo.ColumnType, name string) column {
		return column{kind: customColumn, custom: todo.ViewColumn{Column: todo.Column{Name: name, Type: typ}}}
	}

	short, shortTasks := text("Notes", "a", "bb")
	long, longTasks := text("N", "a very long note that goes on and on and on")
	tests := []struct {
		name  string
		col   column
		tasks []todo.Task
		want  int
	}{
		{"Done", custom(todo.TypeCheckbox, "Done"), nil, 4},
		{"Title", column{kind: titleColumn}, nil, minTitle},
		{"TitleCapped", column{kind: titleColumn, custom: todo.ViewColumn{Column: todo.Column{Name: strings.Repeat("Long title ", 5)}}}, nil, maxTitle},
		{"TextFitsHeader", short, shortTasks, 5},
		// Measured over every task, capped at 30.
		{"TextCapped", long, longTasks, 30},
		{"CheckboxShortName", custom(todo.TypeCheckbox, "X"), nil, 3},
		{"Number", custom(todo.TypeNumber, "Estimate in hours"), nil, 12},
		{"Select", custom(todo.TypeSelect, "A rather long select name"), nil, 16},
		{"MultiSelect", custom(todo.TypeMultiSelect, "A rather long multi-select column"), nil, 30},
		{"Date", custom(todo.TypeDate, "Due"), nil, 10},
		{"DateTime", column{kind: customColumn, custom: todo.ViewColumn{Column: todo.Column{Name: "Due", Type: todo.TypeDate, HasTime: true}}}, nil, 16},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := naturalWidths([]column{tt.col}, tt.tasks, todo.View{})[0]; got != tt.want {
				t.Errorf("width = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestPlacePinned(t *testing.T) {
	natural := []int{20, 10, 10, 10, 10, 10, 10}

	// Title and column 1 pinned in 80 cells: they take 37 of the 40
	// they may, the heavier divider's gap included, and stay put; the
	// other five scroll in the 43 left, counted from column 2.
	p := place(natural, 80, 2, scrolling{cursor: 6})
	if p.pinned != 2 || p.edge != 1 || p.spans[0] != (span{1, 21}) || p.spans[1] != (span{24, 34}) || p.dividers[1] != 35 {
		t.Errorf("pinned: pinned %d, edge %d, spans %v, dividers %v", p.pinned, p.edge, p.spans[:2], p.dividers[:2])
	}
	if want := (widget.Scroll{First: 26, Shown: 43, Total: 62}); p.first != 4 || p.side != want {
		t.Errorf("scrolling: first %d, side %+v; want 4, %+v", p.first, p.side, want)
	}
	if p.spans[4].start != 37 || p.shown(2) || p.shown(3) {
		t.Errorf("scrolling spans %v, want column 4 first, after the pinned ones", p.spans[2:])
	}
	if got := p.nearest(0); got != 2 {
		t.Errorf("nearest(0) = %d, want 2, the first scrolling column", got)
	}
	// Scrolled away to the start, the cursor on a pinned column.
	if p := place(natural, 80, 2, scrolling{first: 0, cursor: 0}); p.first != 2 {
		t.Errorf("first = %d with the cursor pinned, want 2", p.first)
	}

	// In 50 cells they may take 25: Title fits, and column 1 scrolls
	// with the rest, first of them.
	p = place(natural, 50, 2, scrolling{})
	if p.edge != 0 || p.pinned != 1 || p.widths[0] != 20 || !p.shown(1) || p.first != 1 || p.side.Shown != 26 {
		t.Errorf("narrow: edge %d, pinned %d, Title %d, column 1 shown %v, first %d, side %+v", p.edge, p.pinned, p.widths[0], p.shown(1), p.first, p.side)
	}
	// In 30, Title is cut short to 11.
	p = place(natural, 30, 1, scrolling{})
	if p.edge != 0 || p.widths[0] != 11 || p.side.Shown != 15 {
		t.Errorf("narrower: edge %d, Title %d, side %+v", p.edge, p.widths[0], p.side)
	}

	// Over half the body, the widest pinned column is cut first: Title
	// gives up 15 cells and Status shows whole, the run ending by half
	// of 100.
	p = place([]int{42, 16, 10, 10}, 100, 2, scrolling{})
	if p.edge != 1 || p.widths[0] != 27 || p.widths[1] != 16 || p.dividers[1] != 1+27+3+16+1 {
		t.Errorf("widest first: edge %d, widths %v, dividers %v", p.edge, p.widths[:2], p.dividers[:2])
	}
	// Both are cut, the widest first, down to 12 before one is left out:
	// in 66 cells Title and Status share 26.
	p = place([]int{42, 16, 10, 10}, 66, 2, scrolling{})
	if p.edge != 1 || p.widths[0] != 13 || p.widths[1] != 13 {
		t.Errorf("both cut: edge %d, widths %v", p.edge, p.widths[:2])
	}
	// In 60 they would need less than 12 each: Status scrolls with the
	// rest, and Title takes the room.
	p = place([]int{42, 16, 10, 10}, 60, 2, scrolling{})
	if p.edge != 0 || p.pinned != 1 || p.widths[0] != 26 || !p.shown(1) || p.first != 1 {
		t.Errorf("unpinned: edge %d, pinned %d, Title %d, Status shown %v, first %d", p.edge, p.pinned, p.widths[0], p.shown(1), p.first)
	}

	// The last column always scrolls.
	p = place([]int{20, 10}, 80, 2, scrolling{})
	if p.pinned != 1 || p.first != 1 || p.widths[1] != 80-24 {
		t.Errorf("all pinned: pinned %d, first %d, last column %d; want 1, 1 and the rest", p.pinned, p.first, p.widths[1])
	}
}
