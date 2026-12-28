package widget

import (
	"fmt"
	"reflect"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
)

// A Selection is the tasks of a Checklist or Table that are selected, to act on
// at once: the run of rows from the task it was started on to the cursor's,
// both included, whichever is above. So moving the cursor extends or shrinks
// it, and what others do to the rows changes what lies between. Its zero value
// is none.
//
// It ends with the task it was started on, and with any change to the view.
type Selection struct {
	from todo.TaskID // 0 for none
	view todo.View
	// drag is the press on a row that is being held, if any: see [Selection.Press].
	drag *rowDrag
}

// A Selecter is a widget or overlay whose tasks can be selected. Only the
// focused widget has a selection: the canvas ends any other.
type Selecter interface {
	// Selected is how many tasks are selected, 0 when there is no selection.
	Selected() int
	EndSelection()
}

// Start starts a selection on t, a task that v shows. One still being created
// can't be selected.
func (s *Selection) Start(t todo.Task, v todo.View) { s.from, s.view = t.ID, v }

// On reports whether there is a selection.
func (s *Selection) On() bool { return s.from != 0 }

// End ends the selection, and the drag that may be making it.
func (s *Selection) End() { *s = Selection{} }

// EndIfChanged ends the selection if the view is no longer as it was when it
// was started.
func (s *Selection) EndIfChanged(v todo.View) {
	if s.On() && !reflect.DeepEqual(s.view, v) {
		s.End()
	}
}

// Rows returns the rows selected, from from up to but not including to, with the
// cursor on row cursor of rows: none without a selection.
func (s *Selection) Rows(rows []todo.Task, cursor int) (from, to int) {
	i := indexOf(rows, s.from)
	if !s.On() || i < 0 || cursor < 0 || cursor >= len(rows) {
		return 0, 0
	}
	return min(i, cursor), max(i, cursor) + 1
}

// Follow returns where the cursor goes now that the rows have changed from
// before, with the cursor on row at, to rows, which left it on row cursor. That
// is where it is, unless its task has gone: then the selection shrinks to what
// is left of it, rather than take in a row the user didn't select. If the task
// it was started on has gone the selection ends.
func (s *Selection) Follow(before []todo.Task, at int, rows []todo.Task, cursor int) int {
	if !s.On() {
		return cursor
	}
	if indexOf(rows, s.from) < 0 {
		s.End()
		return cursor
	}
	from := indexOf(before, s.from)
	if from < 0 || at < 0 || at >= len(before) {
		return cursor
	}
	step := 1
	if from < at {
		step = -1
	}
	for i := at; i != from; i += step {
		if before[i].ID == 0 {
			continue
		}
		if now := indexOf(rows, before[i].ID); now >= 0 {
			if i == at {
				return cursor
			}
			return now
		}
	}
	if at == from {
		return cursor
	}
	return indexOf(rows, s.from)
}

func indexOf(tasks []todo.Task, id todo.TaskID) int {
	return slices.IndexFunc(tasks, func(t todo.Task) bool { return t.ID == id })
}

// NotWhileSelecting reports that an action for one task ([keymap.Action.ForOneTask])
// does nothing during a selection, and which key ends it. stack is the
// widget's.
func (e Env) NotWhileSelecting(stack []keymap.Context) tea.Cmd {
	key := e.KeyFor(keymap.EndSelection, stack)
	if key == "" {
		key = e.KeyFor(keymap.Cancel, stack)
	}
	if key == "" {
		return ErrorCmd(fmt.Errorf("Not while tasks are selected"))
	}
	return ErrorCmd(fmt.Errorf("Not while tasks are selected: %s ends the selection", key))
}

// SelectingHint is how a widget words a hint during a selection, "" for any it
// leaves as it is.
func SelectingHint(a keymap.Action) string {
	switch a {
	case keymap.DeleteTask:
		return "delete"
	case keymap.Copy:
		return "copy"
	}
	return ""
}
