package widget

import (
	"context"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
)

// Dragging the mouse over the rows of a Checklist or Table starts a selection
// on the task pressed, or extends the one there is, and moves the cursor to the
// row under the pointer. The drag is part of the [Selection], so that whatever
// ends the selection ends the drag too, until the next press.

// While the pointer is held past the list's edge, dragInterval is how long the
// list takes to scroll each row when that is by one line. It scrolls twice as
// fast at two lines, and so on up to maxDragSpeed lines. The first line is quick
// already, as there may be no other between the list and the screen's edge.
const (
	dragInterval = 50 * time.Millisecond
	maxDragSpeed = 5
)

// rowDrag is a press on a row with the button still held.
type rowDrag struct {
	task todo.TaskID // the one pressed
	y    int         // the body line the pointer was last on
	// scrolling is how many lines the pointer is past the edge of the rows that
	// the list scrolls towards: negative up, positive down, 0 when it doesn't
	// scroll. tick counts the times it started or stopped, to tell a [DragMsg]
	// that is still wanted.
	scrolling, tick int
}

// DragMsg says it is time to scroll a list another row, as the pointer is held
// past its edge. A widget passes it to [Selection.DragOn].
type DragMsg struct {
	drag *rowDrag
	tick int
}

// Rows is the list a drag goes over, as the widget last drew it.
type Rows struct {
	Tasks  []todo.Task
	Cursor int
	View   todo.View
	// Top is how many body lines are above those of At, which has the row
	// drawn on each line, or -1.
	Top      int
	At       []int
	Viewport *Viewport
}

// Press notes a press on t's row, on body line y, from where a drag may follow.
// Without a selection, none can start from a task still being created.
func (s *Selection) Press(t todo.Task, y int) {
	s.drag = nil
	if t.ID != 0 || s.On() {
		s.drag = &rowDrag{task: t.ID, y: y}
	}
}

// Drop ends the drag, if there is one, and keeps the selection.
func (s *Selection) Drop() { s.drag = nil }

// Drag handles a move of the pointer to body line y with the button held, and
// returns where the cursor goes. The command it returns scrolls the list while
// the pointer stays past its edge; it gives up when ctx ends.
//
// Rows can shift under a pointer that is still, as when a lingering task goes:
// only one that comes to another line starts a selection.
func (s *Selection) Drag(ctx context.Context, y int, r Rows) (int, tea.Cmd) {
	d := s.drag
	first := slices.IndexFunc(r.At, func(row int) bool { return row >= 0 })
	if d == nil || first < 0 || len(r.Tasks) == 0 {
		return r.Cursor, nil
	}
	moved := y != d.y
	d.y = y
	y -= r.Top
	past := 0
	switch {
	case y < first:
		y, past = first, y-first
	case y >= len(r.At):
		y, past = len(r.At)-1, y-len(r.At)+1
	}
	if past < 0 && d.scrolling < 0 || past > 0 && d.scrolling > 0 {
		d.scrolling = past // it scrolls already, from its next row on at this speed
		return r.Cursor, nil
	}
	d.scrolling = 0
	d.tick++
	if !moved && !s.On() {
		return r.Cursor, nil
	}
	row := r.At[y]
	if row < 0 { // the line between two rows: the one nearer to where it started
		row = r.At[y-1]
		if y+1 < len(r.At) && indexOf(r.Tasks, s.start()) > row {
			row = r.At[y+1]
		}
	}
	cursor := s.dragTo(row, r)
	if cursor != r.Cursor {
		r.Viewport.Hold()
	}
	if s.drag == nil || past == 0 || !r.Viewport.more(past) {
		return cursor, nil
	}
	d.scrolling = past
	return cursor, d.wait(ctx)
}

// DragOn scrolls the list another row, if msg is of the drag there is now and
// the pointer is still past the edge, and returns where the cursor goes and the
// command for the row after.
func (s *Selection) DragOn(ctx context.Context, msg DragMsg, r Rows) (int, tea.Cmd) {
	d := s.drag
	if d == nil || d != msg.drag || d.tick != msg.tick || len(r.Tasks) == 0 {
		return r.Cursor, nil
	}
	shown := r.Viewport.Scroll().Rows
	var row int
	if d.scrolling < 0 {
		row = min(shown.First, max(r.Cursor-1, shown.First-1))
	} else {
		last := shown.First + shown.Shown - 1
		row = max(last, min(r.Cursor+1, last+1))
	}
	end := len(r.Tasks) - 1
	row = max(0, min(row, end))
	cursor := s.dragTo(row, r)
	if s.drag == nil {
		return cursor, nil
	}
	r.Viewport.Follow()
	if d.scrolling < 0 && row == 0 || d.scrolling > 0 && row == end {
		d.scrolling = 0
		d.tick++
		return cursor, nil
	}
	return cursor, d.wait(ctx)
}

// wait returns the command that scrolls the next row, the sooner the further the
// pointer is past the edge.
func (d *rowDrag) wait(ctx context.Context) tea.Cmd {
	speed := min(max(d.scrolling, -d.scrolling), maxDragSpeed)
	return After(ctx, dragInterval/time.Duration(speed), DragMsg{drag: d, tick: d.tick})
}

// start is the task the selection was started on, or would be by the drag.
func (s *Selection) start() todo.TaskID {
	if s.On() {
		return s.from
	}
	return s.drag.task
}

// dragTo returns the cursor for a pointer on row, having started a selection if
// that isn't the row pressed. If the task pressed has gone the drag ends.
func (s *Selection) dragTo(row int, r Rows) int {
	row = min(row, len(r.Tasks)-1)
	if s.On() {
		return row
	}
	switch i := indexOf(r.Tasks, s.drag.task); i {
	case -1:
		s.Drop()
		return r.Cursor
	case row:
		return r.Cursor
	default:
		s.Start(r.Tasks[i], r.View)
		return row
	}
}
