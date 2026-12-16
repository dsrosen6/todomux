package table

import (
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
)

func TestPlace(t *testing.T) {
	// Done 4, Title, then four columns 10 wide. Done and Title take
	// 1 (margin) + 4 + 1 (gap) + 20 at least.
	natural := []int{4, minTitle, 10, 10, 10, 10}
	tests := []struct {
		name                         string
		width, first, cursor         int
		wantFirst, wantLast, wantTit int
	}{
		{"AllFit", 200, 2, 5, 2, 6, 200 - 6 - 44},
		{"OnTitle", 60, 2, 1, 2, 4, 60 - 6 - 26},
		// Scrolling right by as little as shows the cursor's column.
		{"CursorRight", 60, 2, 5, 4, 6, 60 - 6 - 25},
		// Moving left within what shows doesn't scroll.
		{"CursorLeftShown", 60, 4, 4, 4, 6, 60 - 6 - 25},
		{"CursorLeftHidden", 60, 4, 3, 3, 5, 60 - 6 - 29},
		{"CursorLeftOfAll", 60, 4, 2, 2, 4, 60 - 6 - 26},
		// The cursor on a pinned column keeps the scroll.
		{"PinnedKeepsScroll", 60, 4, 0, 4, 6, 60 - 6 - 25},
		// Widened: columns come back on the left.
		{"Widened", 66, 4, 5, 3, 6, 66 - 6 - 36},
		// Too narrow even for Done and Title: Title is cut short.
		{"Narrow", 20, 2, 1, 2, 2, 20 - 6 - 4},
		// The cursor's column still shows, cut short; Title shrinks to 1.
		{"NarrowCursor", 20, 2, 3, 3, 4, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := place(natural, 2, tt.width, tt.first, tt.cursor)
			if p.first != tt.wantFirst || p.last != tt.wantLast || p.widths[1] != tt.wantTit {
				t.Errorf("place: first %d, last %d, title %d; want %d, %d, %d", p.first, p.last, p.widths[1], tt.wantFirst, tt.wantLast, tt.wantTit)
			}
			if p.before != p.first-2 || p.after != len(natural)-p.last {
				t.Errorf("place: before %d, after %d; want %d, %d", p.before, p.after, p.first-2, len(natural)-p.last)
			}
			if tt.cursor >= 2 && !p.shown(tt.cursor) {
				t.Errorf("place: cursor column %d not shown", tt.cursor)
			}
			end := p.spans[1].end
			if p.after > 0 {
				end = p.right.end
			} else if p.last > p.first {
				end = p.spans[p.last-1].end
			}
			if end != tt.width {
				t.Errorf("place: line ends at %d, want %d (the width)", end, tt.width)
			}
		})
	}
}

func TestPlaceWithoutDone(t *testing.T) {
	p := place([]int{minTitle, 10}, 1, 40, 1, 0)
	if p.first != 1 || p.last != 2 || p.widths[0] != 40-1-11 || p.spans[0].start != margin {
		t.Errorf("place = %+v, want Title from the margin and the column after it", p)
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
