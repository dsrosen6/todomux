package table

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// Pasting several lines in the title of a new task adds a task for each. A
// Checklist does the same.

// pastedMsg is the answer that the pasted lines are to be added, more of them
// than are without asking. edit is the draft they were pasted in.
type pastedMsg struct {
	edit  *editor
	lines []todo.TitleLine
}

// paste puts text in the open field. Several lines that aren't blank, pasted in
// a draft's title, add a task each and close it: the first at the text cursor,
// so that it joins what was typed. Many are asked about first, which leaves the
// field as it is until then.
func (m *Model) paste(text string) tea.Cmd {
	e := m.edit
	lines := todo.TitleLines(text)
	if e.draft == nil || m.columns[e.col].kind != titleColumn || len(lines) < 2 {
		e.field.Paste(text)
		return nil
	}
	if n := len(lines) + max(0, len(e.draft.lines)-1); n > widget.PasteLimit {
		return widget.ConfirmPaste(n, pastedMsg{edit: e, lines: lines})
	}
	return m.addPasted(e, lines)
}

// addPasted adds a task for each of lines, pasted in the title of the draft in
// e, and closes it.
func (m *Model) addPasted(e *editor, lines []todo.TitleLine) tea.Cmd {
	if m.edit == e {
		m.edit = nil
	}
	e.field.Paste(lines[0].Title)
	lines[0].Title = strings.TrimSpace(e.field.Value())
	if held := e.draft.lines; len(held) > 0 {
		lines[0].Done = lines[0].Done || held[0].Done
		lines = append(lines, held[1:]...)
	}
	return m.createAll(e, lines)
}

// createAll adds a task for each of lines as one, from the row of the draft in
// e on. The first has what else was filled in of that draft. The cursor ends on
// the last.
func (m *Model) createAll(e *editor, lines []todo.TitleLine) tea.Cmd {
	if len(lines) == 0 {
		return nil
	}
	tasks := make([]todo.Task, len(lines))
	for i, l := range lines {
		t := e.draft.task
		if i > 0 {
			t = m.newDraft(0, false).task
		}
		t.Title = l.Title
		if l.Done {
			t = m.checks().Tick(t)
		}
		tasks[i] = m.insert(e.draft.at+i, t)
	}
	m.saving++
	return widget.AddAll(tasks, func(added []todo.Task, err error) tea.Msg {
		msg := savedMsg{tasks: added, edit: e, several: true, left: lines[len(added):], err: err}
		if n := len(added); n > 0 {
			msg.focus = added[n-1].ID
		}
		return msg
	})
}

// notAdded takes back the pasted lines that weren't added: a draft opens with
// the first of them, below the last that was, and saving it adds them all. The
// canvas has said how many were added, unless there was only one.
func (m *Model) notAdded(msg savedMsg) tea.Cmd {
	e := msg.edit
	if msg.focus != 0 {
		e.draft = m.newDraft(0, false)
		e.draft.with, m.follow = msg.focus, msg.focus
	}
	e.hold(msg.left)
	m.lost(msg)
	if msg.focus != 0 {
		e.draft.at, e.draft.after = m.row+1, true
	}
	if len(msg.tasks)+len(msg.left) == 1 {
		return tea.Batch(widget.ErrorCmd(msg.err), m.query())
	}
	return m.query()
}

// hold has the draft in e hold lines, pasted ones that weren't added, with the
// first in its title field.
func (e *editor) hold(lines []todo.TitleLine) {
	e.draft.lines, e.draft.task.Title = lines, lines[0].Title
	e.field, e.start = textfield.New(lines[0].Title), ""
	e.key = key{titleColumn, todo.TitleColumnID}
}
