package widget

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
)

// dragRows is a list of n tasks with IDs from 1, of which the first two show, a
// line each.
func dragRows(n int) Rows {
	r := Rows{At: []int{0, 1}, Viewport: &Viewport{}}
	heights := make([]int, n)
	for i := range n {
		r.Tasks = append(r.Tasks, todo.Task{ID: todo.TaskID(i + 1)})
		heights[i] = 1
	}
	r.Viewport.PlaceRows(0, heights, 0, 2, 0)
	return r
}

func TestNoDragFromATaskBeingCreated(t *testing.T) {
	r := dragRows(2)
	r.Tasks[0].ID = 0
	var s Selection
	s.Press(r.Tasks[0], 0)
	if cursor, _ := s.Drag(t.Context(), 1, r); s.On() || cursor != 0 {
		t.Errorf("it starts a selection, with the cursor on row %d", cursor)
	}
}

// A tick that arrives after what it was for does nothing: the pointer came back,
// the button was released, or it was pressed again.
func TestLateDragTick(t *testing.T) {
	for name, then := range map[string]func(*Selection, Rows){
		"back": func(s *Selection, r Rows) { s.Drag(t.Context(), 1, r) },
		"back and out": func(s *Selection, r Rows) {
			s.Drag(t.Context(), 1, r)
			s.Drag(t.Context(), 5, r)
		},
		"released":      func(s *Selection, _ Rows) { s.Drop() },
		"ended":         func(s *Selection, _ Rows) { s.End() },
		"pressed again": func(s *Selection, r Rows) { s.Press(r.Tasks[0], 0) },
	} {
		t.Run(name, func(t *testing.T) {
			r := dragRows(5)
			var s Selection
			s.Press(r.Tasks[0], 0)
			var cmd tea.Cmd
			r.Cursor, cmd = s.Drag(t.Context(), 5, r)
			if cmd == nil || r.Cursor != 1 {
				t.Fatalf("past the edge: the cursor is on row %d", r.Cursor)
			}
			late := DragMsg{drag: s.drag, tick: s.drag.tick}
			then(&s, r)
			if cursor, cmd := s.DragOn(t.Context(), late, r); cursor != r.Cursor || cmd != nil {
				t.Errorf("a late tick moves the cursor to row %d, or goes on", cursor)
			}
		})
	}
}
