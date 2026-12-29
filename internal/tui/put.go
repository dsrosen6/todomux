package tui

import (
	"errors"
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/connection"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// This file is putting tasks: what was last copied or deleted goes below or
// above the task under the cursor. After a copy it is copies that go there,
// after a delete the tasks themselves, which is how a task is moved. Undo
// takes a put back as it does a delete (undo.go).

// A register holds the tasks last copied or deleted here. Its zero value
// holds none.
type register struct {
	things     []widget.Thing
	collection todo.CollectionID
	// deleted is the delete that took them, nil when they were copied.
	deleted *change
}

// putting is how the things of a [change] were put.
type putting struct {
	// source are the tasks that were copied, nil when they were moved.
	source []widget.Thing
	// placed is set when they went right before the task before, or last if
	// that is 0, in their collection's own order.
	placed bool
	before todo.TaskID
	// back is where moved tasks were in that order.
	back []todo.TaskRun
	// again is the task moved tasks were right before when the put was
	// undone, 0 if they were last. Unlike before it may be one in the Trash,
	// such as a task added after them whose adding was undone first.
	again todo.TaskID
}

// putDoneMsg reports the end of a put. things are those that were put, even
// if something then failed.
type putDoneMsg struct {
	change *change
	things []widget.Thing
	back   []todo.TaskRun
	err    error
	// all is what was to be put, set for a redo, as in [deletedMsg].
	all []widget.Thing
}

// put carries out a widget's or overlay's request for the tasks last copied
// or deleted. wrap sends the request's own result back to what asked.
func (m *Model) put(msg widget.PutMsg, wrap func(tea.Cmd) tea.Cmd) tea.Cmd {
	if m.occupied() {
		return m.later(func() tea.Cmd { return m.put(msg, wrap) })
	}
	r := m.register
	switch {
	case len(r.things) == 0:
		m.status = "Nothing to put yet: copy or delete a task first"
		return nil
	case r.collection != msg.Collection:
		s := " can only be put in its own collection"
		if len(r.things) > 1 {
			s = " can only be put in their own collection"
		}
		m.status = nameAll(r.things) + s
		return nil
	}
	d := &change{things: r.things, put: &putting{placed: msg.Placed, before: msg.Before}, running: true}
	if r.deleted == nil {
		d.put.source = r.things
	}
	m.remembers(d)
	env := m.env
	return env.Saving(func() (tea.Msg, error) {
		var done putDoneMsg
		if r.deleted == nil {
			done = copyThings(env, d)
		} else {
			done = putAgain(env, d)
		}
		result := func() tea.Msg { return done }
		if done.err != nil {
			return done, done.err
		}
		return tea.BatchMsg{result, wrap(func() tea.Msg { return msg.Done(done.things) })}, nil
	})
}

// copyThings puts copies of d's source, less those deleted since.
func copyThings(env widget.Env, d *change) putDoneMsg {
	msg := putDoneMsg{change: d}
	var before todo.TaskID // last, where a view that sorts has them
	if d.put.placed {
		before = d.put.before
	}
	source := d.put.source
	copies, err := env.Service.CopyTasks(env.Ctx, taskIDs(source), before, env.QueryOptions)
	if errors.Is(err, todo.ErrNotFound) {
		if source, err = remaining(env, source); err == nil && len(source) == 0 {
			err = goneError{nameAll(d.put.source) + " " + have(len(d.put.source)) + " been deleted since"}
		}
		if err == nil && before != 0 {
			_, err = env.Service.GetTask(env.Ctx, before, env.QueryOptions)
			if errors.Is(err, todo.ErrNotFound) {
				before, err = 0, nil
			}
		}
		if err == nil {
			copies, err = env.Service.CopyTasks(env.Ctx, taskIDs(source), before, env.QueryOptions)
		}
	}
	msg.things, msg.err = widget.ThingsOf(copies), err
	return msg
}

// goneError says that there is nothing left to put.
type goneError struct{ text string }

func (e goneError) Error() string { return e.text }

// remaining returns those of things, tasks, that haven't been deleted.
func remaining(env widget.Env, things []widget.Thing) ([]widget.Thing, error) {
	var out []widget.Thing
	for _, t := range things {
		_, err := env.Service.GetTask(env.Ctx, todo.TaskID(t.Ref.ID), env.QueryOptions)
		switch {
		case err == nil:
			out = append(out, t)
		case !errors.Is(err, todo.ErrNotFound):
			return nil, err
		}
	}
	return out, nil
}

// putAgain puts d's things, which are in the Trash, less those that aren't
// any more: tasks deleted to be moved, or copies whose put was undone. Those
// copies are still where they were.
func putAgain(env widget.Env, d *change) putDoneMsg {
	r := restoreThings(env, d)
	msg := putDoneMsg{change: d, things: r.things, err: r.err}
	if errors.Is(r.err, todo.ErrNotFound) {
		msg.err = goneError{notInTrashAnymore(d.things, r.err).Error()}
	}
	if msg.err != nil || d.put.source != nil || !d.put.placed {
		return msg
	}
	ids := taskIDs(msg.things)
	if d.put.again != 0 {
		msg.back, msg.err = env.Service.MoveTasks(env.Ctx, ids, d.put.again)
		if !errors.Is(msg.err, todo.ErrNotFound) {
			return msg
		}
	}
	msg.back, msg.err = move(env, ids, d.put.before)
	return msg
}

// move moves tasks right before another, and returns where they were. If one
// of them has been deleted meanwhile, or the other for good, it leaves them
// where they are.
func move(env widget.Env, ids []todo.TaskID, before todo.TaskID) ([]todo.TaskRun, error) {
	were, err := env.Service.MoveTasks(env.Ctx, ids, before)
	if errors.Is(err, todo.ErrNotFound) {
		return nil, nil
	}
	return were, err
}

func taskIDs(things []widget.Thing) []todo.TaskID {
	ids := make([]todo.TaskID, len(things))
	for i, t := range things {
		ids[i] = todo.TaskID(t.Ref.ID)
	}
	return ids
}

// putDone notes the end of a put. The footer says what was put, or why not.
func (m *Model) putDone(msg putDoneMsg) tea.Cmd {
	d := msg.change
	m.ended(d, msg.things)
	d.put.back = msg.back
	_, gone := errors.AsType[goneError](msg.err)
	switch {
	case gone:
		m.status = msg.err.Error()
	case msg.err != nil && msg.all != nil:
		m.redoFailed(d, msg.all, msg.err)
		m.queue = nil
		return nil
	case msg.err != nil:
		m.report(msg.err)
		m.queue = nil
		return nil
	default:
		m.good("Put " + d.what() + m.toUndo())
	}
	return m.doWaiting()
}

// putUndoneMsg reports the end of undoing a put.
type putUndoneMsg struct {
	change *change
	again  todo.TaskID // see [putting]
	err    error
}

// takeAway takes back d, a put: the tasks go to the Trash, the moved ones
// from where they were before, so that undoing their delete too has them
// there.
func takeAway(env widget.Env, d *change) putUndoneMsg {
	msg := putUndoneMsg{change: d, again: d.put.again}
	ids := taskIDs(d.things)
	for _, r := range d.put.back {
		were, err := move(env, r.IDs, r.Next)
		if err != nil {
			msg.err = err
			return msg
		}
		for _, w := range were {
			if slices.Contains(w.IDs, ids[len(ids)-1]) && !slices.Contains(ids, w.Next) {
				msg.again = w.Next
			}
		}
	}
	for _, t := range d.things {
		if err := deleteRef(env, t.Ref); err != nil && !errors.Is(err, todo.ErrNotFound) {
			msg.err = err
			return msg
		}
	}
	return msg
}

// putUndone notes the end of undoing a put, and starts what was asked for
// meanwhile.
func (m *Model) putUndone(msg putUndoneMsg) tea.Cmd {
	m.undoing = false
	d := msg.change
	d.put.again = msg.again
	switch {
	case msg.err != nil:
		m.report(msg.err)
		if connection.Lost(msg.err) {
			m.done = append(m.done, d) // to try again
			m.queue = nil
			return nil
		}
		return m.doWaiting()
	case d.put.source != nil && len(d.things) == 1:
		m.good("Removed the copy of " + d.what())
	case d.put.source != nil:
		m.good(fmt.Sprintf("Removed %d copies", len(d.things)))
	case len(d.things) == 1:
		m.good(d.what() + " is back in the Trash")
	default:
		m.good(d.what() + " are back in the Trash")
	}
	m.undone = append(m.undone, d)
	return m.doWaiting()
}
