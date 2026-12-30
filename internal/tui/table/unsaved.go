package table

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/connection"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// What becomes of a task change the connection to the server was lost
// under. A Checklist does the same with its titles.

// lost takes such a change back: the rows go back to what was last read,
// and a cell typed opens again to be saved again.
func (m *Model) lost(msg savedMsg) {
	if e := msg.edit; e != nil {
		if e.draft != nil {
			e.draft.after = false
			e.draft.maybe = e.draft.maybe || connection.MaybeSaved(msg.err)
		}
		m.unsaved = append(m.unsaved, e)
	}
	m.linger.Stop()
	if m.loaded {
		m.load(m.last)
	}
	m.reopen()
}

// reopen opens the next cell that couldn't be saved, unless something is
// open. A field just moved to or opened, with nothing typed in it, gives
// way.
func (m *Model) reopen() {
	if len(m.unsaved) == 0 || m.menu != nil || m.picker != nil || m.mode || m.search.Typing() || m.selection.On() || m.resizing.drag != nil {
		return
	}
	if e := m.edit; e != nil && (e.dirty() || e.draft != nil && !e.draft.after) {
		return
	}
	e := m.unsaved[0]
	m.unsaved = m.unsaved[1:]
	if (e.draft != nil || m.index(e.task) < 0) && m.search.Reveal() {
		m.narrow()
	}
	e.col = m.columnIndex(e.key)
	if e.col < 0 {
		e.col = titleIndex(m.columns) // hidden meanwhile
		if e.draft == nil {
			return // its column has gone, and the value with it
		}
		e.field, e.start = textfield.New(e.draft.task.Title), ""
	}
	m.edit, m.col = e, e.col
	if i := m.index(e.task); e.draft == nil && i >= 0 {
		m.row = i
	}
	m.viewport.Follow()
	m.scroll.free = false
}

// saved notes tasks as the service saved them, so that going back to what
// was last read doesn't undo it.
func (m *Model) saved(tasks []todo.Task) {
	for _, t := range tasks {
		switch i := slices.IndexFunc(m.last.Tasks, func(o todo.Task) bool { return o.ID == t.ID }); {
		case t.ID == 0:
		case i >= 0:
			m.last.Tasks[i] = t
		default:
			m.last.Tasks = append(m.last.Tasks, t)
		}
	}
}

// added looks for the task a draft may have created when the connection was
// lost, among tasks that weren't there before. If it is there, the draft
// moves below it, so that they are seen together, and the footer says so. Where
// more pasted lines wait, the draft goes on to the next of them.
func (m *Model) added(before []todo.Task) tea.Cmd {
	if m.edit == nil || m.edit.draft == nil || !m.edit.draft.maybe {
		return nil
	}
	d := m.edit.draft
	i := slices.IndexFunc(m.tasks, func(t todo.Task) bool {
		return t.Title == strings.TrimSpace(d.task.Title) && !slices.ContainsFunc(before, func(o todo.Task) bool { return o.ID == t.ID })
	})
	if i < 0 {
		return nil
	}
	said, found := widget.AlreadyAdded(d.task.Title), widget.Found(m.tasks[i], d.with)
	d.at, d.maybe, d.with = i+1, false, 0
	if len(d.lines) > 1 {
		said = widget.OnlyAdded(d.task.Title)
		e := m.newEditor(d.at, false)
		e.hold(d.lines[1:])
		m.edit, m.col = e, e.col
	}
	return tea.Batch(widget.ErrorCmd(said), found)
}
