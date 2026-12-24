package tui

import (
	"context"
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
// is someone else's change. Of several tasks edited as one, each is put back or
// not on its own. Undoing an added task moves it to the Trash.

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

// editedMsg reports the end of an edit, of one task or several, or of adding a
// task: tasks are those saved, as saved, even if then one couldn't be.
type editedMsg struct {
	change *change
	tasks  []todo.Task
	err    error
}

// edit carries out a widget's or overlay's request to edit tasks. wrap sends
// the request's own result back to what asked.
func (m *Model) edit(msg widget.EditMsg, wrap func(tea.Cmd) tea.Cmd) tea.Cmd {
	d := &change{collection: msg.Edits[0].Task.CollectionID}
	for _, e := range msg.Edits {
		d.edits = append(d.edits, &edit{task: e.Task.ID, column: msg.Column, before: valueOf(e.Task, msg.Column)})
	}
	return m.changeTasks(d, msg.Done, wrap, func(env widget.Env) ([]todo.Task, error) { return saveEdits(env, msg.Edits) })
}

// saveEdits saves edits, up to one that can't be for want of the server, and
// returns the tasks it saved. Of several, one that someone deleted meanwhile
// is left out, and any other failure, the first of which it returns, doesn't
// keep the rest from being saved.
func saveEdits(env widget.Env, edits []widget.TaskEdit) ([]todo.Task, error) {
	var saved []todo.Task
	var failed, gone error
	for _, e := range edits {
		t, err := env.Service.UpdateTask(env.Ctx, e.Task.ID, e.Patch, env.QueryOptions)
		switch {
		case err == nil:
			saved = append(saved, t)
		case connection.Lost(err):
			return saved, err
		case errors.Is(err, todo.ErrNotFound):
			gone = err
		case failed == nil:
			failed = err
		}
	}
	if failed == nil && len(saved) == 0 {
		failed = gone
	}
	return saved, failed
}

// add carries out a widget's or overlay's request to add a task, as
// [Model.edit] does.
func (m *Model) add(msg widget.AddMsg, wrap func(tea.Cmd) tea.Cmd) tea.Cmd {
	done := func(added []todo.Task, err error) tea.Msg {
		if err != nil {
			return msg.Done(todo.Task{}, err)
		}
		return msg.Done(added[0], nil)
	}
	return m.changeTasks(&change{added: true, collection: msg.Task.CollectionID}, done, wrap, func(env widget.Env) ([]todo.Task, error) {
		t, err := env.Service.CreateTask(env.Ctx, msg.Task, env.QueryOptions)
		if err != nil {
			return nil, err
		}
		return []todo.Task{t}, nil
	})
}

// changeTasks makes a change with do and remembers it as d. It waits for an
// edit of several tasks that is still being saved, which takes a while, so that
// a key pressed again meanwhile has the last word on each of them.
func (m *Model) changeTasks(d *change, done func([]todo.Task, error) tea.Msg, wrap func(tea.Cmd) tea.Cmd, do func(widget.Env) ([]todo.Task, error)) tea.Cmd {
	d.running = true
	m.remembers(d)
	env, before := m.env, m.several
	saved := func() {}
	if len(d.edits) > 1 {
		ch := make(chan struct{})
		m.several, saved = ch, func() { close(ch) }
	}
	return func() tea.Msg {
		waitFor(env.Ctx, before)
		tasks, err := do(env)
		saved()
		return tea.BatchMsg{
			func() tea.Msg { return editedMsg{change: d, tasks: tasks, err: err} },
			wrap(func() tea.Msg { return done(tasks, err) }),
		}
	}
}

// waitFor waits until done is closed, if it isn't nil, or ctx ends.
func waitFor(ctx context.Context, done <-chan struct{}) {
	if done == nil {
		return
	}
	select {
	case <-done:
	case <-ctx.Done():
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
// asked for meanwhile. What failed, which what asked for it reports, and what
// changed nothing is not remembered.
func (m *Model) editDone(msg editedMsg) tea.Cmd {
	d := msg.change
	if msg.err != nil && m.done[len(m.done)-1] == d {
		m.queue = nil // it was for this
	}
	changed := msg.tasks
	if !d.added {
		changed = nil
		var edits []*edit
		for _, e := range d.edits {
			i := slices.IndexFunc(msg.tasks, func(t todo.Task) bool { return t.ID == e.task })
			if i < 0 {
				continue
			}
			if e.after = valueOf(msg.tasks[i], e.column); !todo.SameValue(e.before, e.after) {
				edits, changed = append(edits, e), append(changed, msg.tasks[i])
			}
		}
		d.edits = edits
	}
	m.ended(d, widget.ThingsOf(changed))
	if msg.err != nil {
		return nil
	}
	return m.doWaiting()
}

// revertedMsg reports the end of undoing an added task, or with redo of
// redoing it. name is the task's title as it is now, if it was carried out.
type revertedMsg struct {
	change *change
	redo   bool
	name   string
	err    error
}

// editsRevertedMsg reports the end of undoing edits made as one, or with redo
// of redoing them. done are those carried out, with their tasks, cant why each
// of the others that never will be isn't, and left those not come to, as err
// says why.
type editsRevertedMsg struct {
	change *change
	redo   bool
	done   reverted
	cant   []refused
	left   reverted
	err    error
}

// reverted are edits and their tasks, each at the place of the other.
type reverted struct {
	edits []*edit
	tasks []widget.Thing
}

// refused is a task whose edit can't be undone or redone, and why.
type refused struct {
	task widget.Thing
	why  string
}

// A cantError is why a change can't be undone or redone, and never will be.
type cantError struct{ why string }

func (e cantError) Error() string { return e.why }

// Why an edit can't be undone or redone, where it is the task's doing.
const (
	changedSince = "it has been changed since"
	taskInTrash  = "the task is in the Trash"
	taskGone     = "the task isn't there anymore"
)

// revert undoes d, an added task, or redoes it.
func revert(env widget.Env, d *change, redo bool) tea.Msg {
	if len(d.edits) > 0 {
		return revertEdits(env, d, redo)
	}
	msg := revertedMsg{change: d, redo: redo, name: d.things[0].Name}
	if redo {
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
		return msg
	}
	if msg.err = deleteRef(env, d.things[0].Ref); errors.Is(msg.err, todo.ErrNotFound) {
		msg.err = whereIs(env, d.things[0].Ref, d.collection)
		if d.unsure && msg.err == (cantError{taskInTrash}) {
			msg.err = nil
		}
	}
	return msg
}

// revertEdits undoes d's edits, or redoes them, each on its own: one that can't
// be leaves the others.
func revertEdits(env widget.Env, d *change, redo bool) editsRevertedMsg {
	msg := editsRevertedMsg{change: d, redo: redo}
	for i, e := range d.edits {
		t, err := e.revert(env, d.collection, redo)
		why, cant := errors.AsType[cantError](err)
		switch {
		case err == nil:
			msg.done.edits = append(msg.done.edits, e)
			msg.done.tasks = append(msg.done.tasks, widget.Thing{Ref: d.things[i].Ref, Name: t.Title})
		case cant:
			msg.cant = append(msg.cant, refused{d.things[i], why.why})
		default:
			msg.left, msg.err = reverted{d.edits[i:], d.things[i:]}, err
			return msg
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
		return cantError{changedSince}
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
	return cantError{taskGone}
}

// reverted notes the end of undoing or redoing an added task, and starts what
// was asked for meanwhile. What can't be is forgotten, so that the next goes on
// to the change before it; what only failed can be tried again.
func (m *Model) reverted(msg revertedMsg) tea.Cmd {
	d := msg.change
	if msg.redo {
		m.ended(d, d.things)
	} else {
		m.undoing = false
	}
	if msg.err != nil {
		if msg.redo {
			m.drop(d)
		}
		if why, ok := errors.AsType[cantError](msg.err); ok {
			m.status = "Can't " + undoing(msg.redo) + " " + d.did() + ": " + why.why
			return m.doWaiting()
		}
		d.unsure = d.unsure || connection.MaybeSaved(msg.err)
		m.tryAgain(d, msg.redo)
		m.report(msg.err)
		m.queue = nil
		return nil
	}
	d.things[0].Name, d.unsure = msg.name, false
	if msg.redo {
		m.good("Added " + d.what() + " again" + m.toUndo())
	} else {
		m.undone = append(m.undone, d)
		m.good("Undid " + d.did() + ": it is in the Trash")
	}
	return m.doWaiting()
}

// editsReverted is [Model.reverted] for edits: those carried out can be redone,
// or undone, and those not come to tried again.
func (m *Model) editsReverted(msg editsRevertedMsg) tea.Cmd {
	d := msg.change
	all := d.did()
	d.edits, d.things = msg.done.edits, msg.done.tasks
	if msg.redo {
		m.ended(d, d.things)
	} else {
		m.undoing = false
		if len(d.edits) > 0 {
			m.undone = append(m.undone, d)
		}
	}
	if msg.err != nil {
		e := msg.left.edits[0]
		e.unsure = e.unsure || connection.MaybeSaved(msg.err)
		m.tryAgain(&change{collection: d.collection, edits: msg.left.edits, things: msg.left.tasks}, msg.redo)
		m.report(msg.err)
		m.queue = nil
		return nil
	}
	did := "Undid "
	if msg.redo {
		did = "Redid "
	}
	switch {
	case len(msg.cant) == 0:
		m.good(did + d.did())
	case len(d.edits) == 0:
		m.status = "Can't " + undoing(msg.redo) + " " + all + ": " + whyNot(msg.cant)
	case len(msg.cant) == 1:
		m.status = did + d.did() + ", but not of " + shortName(msg.cant[0].task.Name) + ": " + whyNot(msg.cant)
	default:
		m.status = fmt.Sprintf("%s%s, but not of %d others: %s", did, d.did(), len(msg.cant), whyNot(msg.cant))
	}
	return m.doWaiting()
}

// whyNot says why the edits of tasks can't be undone or redone.
func whyNot(tasks []refused) string {
	why := tasks[0].why
	if len(tasks) == 1 {
		return why
	}
	if slices.ContainsFunc(tasks, func(r refused) bool { return r.why != why }) {
		return "they have been changed or deleted since"
	}
	// What is said of one task. The rest is said of its column or collection.
	switch why {
	case changedSince:
		return "they have been changed since"
	case taskInTrash:
		return "they are in the Trash"
	case taskGone:
		return "they aren't there anymore"
	}
	return why
}

// drop forgets d, a change that Undo would take back.
func (m *Model) drop(d *change) {
	m.done = slices.DeleteFunc(m.done, func(o *change) bool { return o == d })
}

// tryAgain has the next undo, or redo, take d again.
func (m *Model) tryAgain(d *change, redo bool) {
	if redo {
		m.undone = append(m.undone, d)
	} else {
		m.done = append(m.done, d)
	}
}

func undoing(redo bool) string {
	if redo {
		return "redo"
	}
	return "undo"
}

// did names what d did: `Status of "Milk"` or "Done of 3 tasks" for an edit, or
// `adding "Milk"`.
func (d *change) did() string {
	if d.added {
		return "adding " + d.what()
	}
	if len(d.edits) == 0 {
		return d.what()
	}
	return fmt.Sprintf("%s of %s", ansi.Truncate(d.edits[0].column.Name, 20, "…"), d.what())
}
