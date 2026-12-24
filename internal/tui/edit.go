package tui

import (
	"errors"
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/connection"
	"github.com/dsrosen6/todomux/internal/tui/values"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// This file is editing tasks and adding them, and undoing and redoing both.
// Every edit goes through [Model.edit] and every task typed through
// [Model.add], which remember it. Undoing an edit puts back the one value it
// changed, and only if that is still what the edit left there: anything else
// is someone else's change. Undoing an added task moves it to the Trash.

// An edit is the change of one value of a task.
type edit struct {
	task todo.TaskID
	// column is the column as it was then.
	column todo.Column
	// before and after are its value before the edit and as saved, nil when
	// empty.
	before, after todo.Value
	// unsure is set when undoing or redoing it may have been carried out
	// before, the connection having been lost.
	unsure bool
}

// editedMsg reports the end of an edit, or of adding a task: task is as
// saved.
type editedMsg struct {
	change *change
	task   todo.Task
	err    error
}

// edit carries out a widget's or overlay's request to edit a task. wrap sends
// the request's own result back to what asked.
func (m *Model) edit(msg widget.EditMsg, wrap func(tea.Cmd) tea.Cmd) tea.Cmd {
	d := &change{
		collection: msg.Task.CollectionID,
		edit:       &edit{task: msg.Task.ID, column: msg.Column, before: valueOf(msg.Task, msg.Column)},
	}
	return m.changeTask(d, msg.Done, wrap, func(env widget.Env) (todo.Task, error) {
		return env.Service.UpdateTask(env.Ctx, msg.Task.ID, msg.Patch, env.QueryOptions)
	})
}

// add carries out a widget's or overlay's request to add a task, as
// [Model.edit] does.
func (m *Model) add(msg widget.AddMsg, wrap func(tea.Cmd) tea.Cmd) tea.Cmd {
	return m.changeTask(&change{added: true, collection: msg.Task.CollectionID}, msg.Done, wrap, func(env widget.Env) (todo.Task, error) {
		return env.Service.CreateTask(env.Ctx, msg.Task, env.QueryOptions)
	})
}

// changeTask makes a change with do and remembers it as d.
func (m *Model) changeTask(d *change, done func(todo.Task, error) tea.Msg, wrap func(tea.Cmd) tea.Cmd, do func(widget.Env) (todo.Task, error)) tea.Cmd {
	d.running = true
	m.remembers(d)
	env := m.env
	return func() tea.Msg {
		t, err := do(env)
		return tea.BatchMsg{
			func() tea.Msg { return editedMsg{change: d, task: t, err: err} },
			wrap(func() tea.Msg { return done(t, err) }),
		}
	}
}

// valueOf is t's value in column c, nil when it is empty.
func valueOf(t todo.Task, c todo.Column) todo.Value {
	v, ok := todo.ViewColumn{Column: c}.Value(t)
	if !ok {
		return nil
	}
	return v
}

// editDone notes the end of an edit or of adding a task, and starts the undo
// asked for meanwhile. One that failed, which what asked for it reports, or
// that changed nothing is not remembered.
func (m *Model) editDone(msg editedMsg) tea.Cmd {
	d := msg.change
	if msg.err != nil {
		if m.done[len(m.done)-1] == d {
			m.queue = nil // it was for this
		}
		m.ended(d, nil)
		return nil
	}
	things := widget.ThingsOf([]todo.Task{msg.task})
	if d.edit != nil {
		d.edit.after = valueOf(msg.task, d.edit.column)
		if todo.SameValue(d.edit.before, d.edit.after) {
			things = nil
		}
	}
	m.ended(d, things)
	return m.doWaiting()
}

// revertedMsg reports the end of undoing an edit or an added task, or with
// redo of redoing it. name is the task's title as it is now, if it was
// carried out.
type revertedMsg struct {
	change *change
	redo   bool
	name   string
	err    error
}

// A cantError is why a change can't be undone or redone, and never will be.
type cantError struct{ why string }

func (e cantError) Error() string { return e.why }

const taskInTrash = "the task is in the Trash"

// revert undoes d, an edit or an added task, or redoes it.
func revert(env widget.Env, d *change, redo bool) revertedMsg {
	msg := revertedMsg{change: d, redo: redo, name: d.things[0].Name}
	switch {
	case d.edit != nil:
		var t todo.Task
		if t, msg.err = d.edit.revert(env, d.collection, redo); msg.err == nil {
			msg.name = t.Title
		}
	case redo:
		var entry todo.TrashEntry
		if entry, msg.err = env.Service.Restore(env.Ctx, d.things[0].Ref); msg.err == nil {
			msg.name = entry.Name
		} else if errors.Is(msg.err, todo.ErrNotFound) {
			msg.err = cantError{"it isn't in the Trash anymore"}
			if d.unsure {
				t, err := env.Service.GetTask(env.Ctx, todo.TaskID(d.things[0].Ref.ID), env.QueryOptions)
				if !errors.Is(err, todo.ErrNotFound) {
					msg.name, msg.err = t.Title, err
				}
			}
		}
	default:
		if msg.err = deleteRef(env, d.things[0].Ref); errors.Is(msg.err, todo.ErrNotFound) {
			msg.err = whereIs(env, d.things[0].Ref, d.collection)
			if d.unsure && msg.err == (cantError{taskInTrash}) {
				msg.err = nil
			}
		}
	}
	return msg
}

// revert puts back the value there was before e, or with redo the one after
// it, if the other is still there, and returns the task as it now is, which is
// one of collection.
func (e *edit) revert(env widget.Env, collection todo.CollectionID, redo bool) (todo.Task, error) {
	from, to := e.after, e.before
	if redo {
		from, to = to, from
	}
	p := values.Patch(e.column.ID, to)
	if e.column.ID == todo.TitleColumnID {
		title, _ := to.(todo.Text)
		p = todo.TaskPatch{Title: new(string(title))}
	}
	p.If = map[todo.ColumnID]todo.Value{e.column.ID: from}
	t, err := env.Service.UpdateTask(env.Ctx, e.task, p, env.QueryOptions)
	switch {
	case errors.Is(err, todo.ErrNotFound):
		return t, whereIs(env, todo.InTrash(e.task), collection)
	case errors.Is(err, todo.ErrConflict) && e.unsure:
		now, readErr := env.Service.GetTask(env.Ctx, e.task, env.QueryOptions)
		if readErr != nil || todo.SameValue(valueOf(now, e.column), to) {
			return now, readErr
		}
		return t, e.why(env, collection, err, from, to)
	case errors.Is(err, todo.ErrConflict), errors.Is(err, todo.ErrInvalid):
		return t, e.why(env, collection, err, from, to)
	}
	return t, err
}

// why says why to can't be put in place of from, which the service refused
// with err: what has become of the column, or else that someone changed it.
func (e *edit) why(env widget.Env, collection todo.CollectionID, err error, from, to todo.Value) error {
	if todo.IsCustom(e.column.ID) {
		columns, err := env.Service.ListColumns(env.Ctx, collection)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(columns, func(c todo.Column) bool { return c.ID == e.column.ID })
		switch {
		case i < 0:
			return cantError{"the column has been deleted"}
		case columns[i].Type != e.column.Type:
			return cantError{"the column has another type now"}
		case lacksOption(columns[i], from) || lacksOption(columns[i], to):
			if columns[i].Type == todo.TypeStatus {
				return cantError{"the status has been deleted"}
			}
			return cantError{"the option has been deleted"}
		case !columns[i].HasTime && (widget.HasTime(from) || widget.HasTime(to)):
			return cantError{"the column has no time of day now"}
		}
	}
	if errors.Is(err, todo.ErrConflict) {
		return cantError{"it has been changed since"}
	}
	return cantError{err.Error()}
}

// lacksOption reports whether v names an option or status that c doesn't
// have.
func lacksOption(c todo.Column, v todo.Value) bool {
	var ids []todo.OptionID
	switch v := v.(type) {
	case todo.Select:
		ids = []todo.OptionID{todo.OptionID(v)}
	case todo.Status:
		ids = []todo.OptionID{todo.OptionID(v)}
	case todo.MultiSelect:
		ids = v
	}
	return slices.ContainsFunc(ids, func(id todo.OptionID) bool {
		_, ok := c.Option(id)
		return !ok
	})
}

// whereIs says what has become of ref, a task of collection that isn't there.
func whereIs(env widget.Env, ref todo.TrashRef, collection todo.CollectionID) error {
	trash, err := env.Service.ListTrash(env.Ctx)
	if err != nil {
		return err
	}
	in := func(ref todo.TrashRef) bool {
		return slices.ContainsFunc(trash, func(e todo.TrashEntry) bool { return e.TrashRef == ref })
	}
	switch {
	case in(ref):
		return cantError{taskInTrash}
	case in(todo.InTrash(collection)):
		return cantError{"its collection is in the Trash"}
	}
	return cantError{"the task isn't there anymore"}
}

// reverted notes the end of undoing or redoing an edit or an added task, and
// starts what was asked for meanwhile. One that can't be is forgotten, so
// that the next goes on to the change before it; one that only failed can be
// tried again.
func (m *Model) reverted(msg revertedMsg) tea.Cmd {
	d := msg.change
	if msg.redo {
		m.ended(d, d.things)
	} else {
		m.undoing = false
	}
	if msg.err != nil {
		if msg.redo {
			m.done = slices.DeleteFunc(m.done, func(o *change) bool { return o == d })
		}
		if why, ok := errors.AsType[cantError](msg.err); ok {
			verb := "undo "
			if msg.redo {
				verb = "redo "
			}
			m.status = "Can't " + verb + d.did() + ": " + why.why
			return m.doWaiting()
		}
		if d.edit != nil {
			d.edit.unsure = d.edit.unsure || connection.MaybeSaved(msg.err)
		} else {
			d.unsure = d.unsure || connection.MaybeSaved(msg.err)
		}
		if msg.redo {
			m.undone = append(m.undone, d)
		} else {
			m.done = append(m.done, d)
		}
		m.report(msg.err)
		m.queue = nil
		return nil
	}
	d.things[0].Name, d.unsure = msg.name, false
	if !msg.redo {
		m.undone = append(m.undone, d)
	}
	switch {
	case d.edit != nil && msg.redo:
		m.good("Redid " + d.did())
	case d.edit != nil:
		m.good("Undid " + d.did())
	case msg.redo:
		m.good("Added " + d.what() + " again" + m.toUndo())
	default:
		m.good("Undid " + d.did() + ": it is in the Trash")
	}
	return m.doWaiting()
}

// did names what d did: `Status of "Milk"` for an edit, or `adding "Milk"`.
func (d *change) did() string {
	if d.edit == nil {
		return "adding " + d.what()
	}
	return fmt.Sprintf("%s of %s", ansi.Truncate(d.edit.column.Name, 20, "…"), d.what())
}
