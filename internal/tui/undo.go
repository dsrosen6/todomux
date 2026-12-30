package tui

import (
	"errors"
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/connection"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// This file is deleting and undoing it, and redoing what was undone; putting
// tasks is in put.go, and editing and adding them in edit.go. Everything the
// app deletes goes through [Model.delete] or, for a canvas,
// [Model.deleteCanvas], which remember it, so that Undo can restore the last
// of them from the Trash, then the one before. Only what
// this Model did is remembered: what another window, machine or assistant
// deleted is restored from the Trash overlay (trash.go).

// A change is what one key did here that Undo takes back: a delete of one
// thing or of several tasks, a put of tasks, an edit of one value of a task or of
// several, or a task or several added.
type change struct {
	// things are what was deleted, put, edited or added.
	things []widget.Thing
	// edits are what an edit changed, one for each of things, none for anything
	// else, and added is set for tasks added. collection is the tasks', for both.
	edits      []*edit
	added      bool
	collection todo.CollectionID
	// unsure is set for tasks added when undoing or redoing that may have been
	// carried out before for some of them, the connection having been lost.
	unsure bool
	// put is how they were put, nil for anything but a put.
	put *putting
	// running is set until it has finished.
	running bool
	// wasOpen is set for a canvas that was the open one, which undoing the
	// delete opens again.
	wasOpen bool
	// fresh is the canvas created because the last one was deleted, 0 for
	// none. Undoing the delete takes it away again if nothing was done
	// with it.
	fresh todo.CanvasID
}

// isDelete reports whether d is a delete.
func (d *change) isDelete() bool { return d.put == nil && len(d.edits) == 0 && !d.added }

// what names what was changed: "Milk" in quotes, or "3 tasks".
func (d *change) what() string { return nameAll(d.things) }

func nameAll(things []widget.Thing) string {
	if len(things) == 1 {
		return shortName(things[0].Name)
	}
	return widget.Tasks(len(things))
}

// undoLimit is how many changes are remembered.
const undoLimit = 1000

// remembers adds d to the changes Undo goes back through.
func (m *Model) remembers(d *change) {
	m.done = append(m.done, d)
	if n := len(m.done) - undoLimit; n > 0 {
		m.done = slices.Delete(m.done, 0, n)
	}
}

// deletedMsg reports the end of a delete. things are those that were
// deleted, even if then one couldn't be.
type deletedMsg struct {
	change *change
	things []widget.Thing
	err    error
	// all is what was to be deleted, set for a redo, which nothing else
	// reports on.
	all []widget.Thing
}

// delete carries out a widget's or overlay's request to move something to
// the Trash. wrap sends the request's own result back to what asked.
func (m *Model) delete(msg widget.DeleteMsg, wrap func(tea.Cmd) tea.Cmd) tea.Cmd {
	d := &change{things: msg.Things, running: true}
	m.remembers(d)
	if msg.Collection != 0 {
		m.register = register{things: msg.Things, collection: msg.Collection, deleted: d}
	}
	env, before := m.env, m.several
	return env.Saving(func() (tea.Msg, error) {
		waitFor(env.Ctx, before) // else it would edit what is in the Trash
		things, err := deleteThings(env, msg.Things)
		return tea.BatchMsg{
			func() tea.Msg { return deletedMsg{change: d, things: things, err: err} },
			wrap(func() tea.Msg { return msg.Done(err) }),
		}, err
	})
}

// deleteThings moves things to the Trash, up to one that can't be, and
// returns those it moved. One of several that someone else deleted
// meanwhile is gone as asked.
func deleteThings(env widget.Env, things []widget.Thing) ([]widget.Thing, error) {
	var deleted []widget.Thing
	for _, t := range things {
		err := deleteRef(env, t.Ref)
		if len(things) > 1 && errors.Is(err, todo.ErrNotFound) {
			continue
		}
		if err != nil {
			return deleted, err
		}
		deleted = append(deleted, t)
	}
	return deleted, nil
}

// deleteRef moves what ref names to the Trash.
func deleteRef(env widget.Env, ref todo.TrashRef) error {
	ctx, svc := env.Ctx, env.Service
	switch ref.Kind {
	case todo.TrashTask:
		return svc.DeleteTask(ctx, todo.TaskID(ref.ID))
	case todo.TrashCollection:
		return svc.DeleteCollection(ctx, todo.CollectionID(ref.ID))
	case todo.TrashView:
		return svc.DeleteView(ctx, todo.ViewID(ref.ID))
	case todo.TrashCanvas:
		return svc.DeleteCanvas(ctx, todo.CanvasID(ref.ID))
	case todo.TrashColumn:
		return svc.DeleteColumn(ctx, todo.ColumnID(ref.ID))
	}
	return todo.NotFoundf("there is no way to delete a %s", ref.Kind)
}

// deleteDone notes the end of a delete. The footer says what was deleted
// and which key brings it back; what asked for it reports a failure. Undo
// pressed meanwhile is carried out now, unless there is nothing to undo.
func (m *Model) deleteDone(msg deletedMsg) tea.Cmd {
	d := msg.change
	m.ended(d, msg.things)
	if m.register.deleted == d && msg.all == nil {
		m.register.things = slices.Clone(d.things)
	}
	gone := msg.all != nil && len(d.things) == 0
	switch {
	case gone && (msg.err == nil || errors.Is(msg.err, todo.ErrNotFound)):
		m.status = nameAll(msg.all) + " " + have(len(msg.all)) + " been deleted already"
	case msg.err != nil:
		if msg.all != nil {
			m.redoFailed(d, msg.all, msg.err)
		}
		m.queue = nil
		return nil
	case len(d.things) > 0: // else others had deleted them all
		m.good("Deleted " + d.what() + m.toUndo())
	}
	return m.doWaiting()
}

// ended notes that d has finished, having changed things: with none, there is
// nothing to undo.
func (m *Model) ended(d *change, things []widget.Thing) {
	d.running, d.things = false, things
	if len(things) == 0 {
		m.done = slices.DeleteFunc(m.done, func(o *change) bool { return o == d })
	}
}

// toUndo ends what the footer says of a change with the key that undoes it.
func (m *Model) toUndo() string {
	if key := m.env.KeyFor(keymap.Undo, []keymap.Context{keymap.Global}); key != "" {
		return " · " + key + " to undo"
	}
	return ""
}

// have is the verb that goes with n things.
func have(n int) string {
	if n == 1 {
		return "has"
	}
	return "have"
}

// good shows s, good news, in the footer.
func (m *Model) good(s string) { m.status, m.notice = s, s }

// shortName is name in quotes, cut short enough that the footer has room
// for what is said about it.
func shortName(name string) string {
	return `"` + ansi.Truncate(name, 24, "…") + `"`
}

// restoredMsg reports the end of undoing a delete.
type restoredMsg struct {
	change *change
	// entry is the last thing that was restored, and things are them all.
	entry  todo.TrashEntry
	things []widget.Thing
	// left are those not restored because the connection was lost.
	left []widget.Thing
	err  error
	// was is the open canvas, if it was closed for this.
	was *canvas
}

// occupied reports whether undoing, redoing or putting has to wait: for one
// that is still being carried out, for the last change, or for the canvas
// that opens in place of one that has gone.
func (m *Model) occupied() bool {
	return m.undoing || m.canvas == nil || len(m.done) > 0 && m.done[len(m.done)-1].running
}

// later carries out do once [Model.occupied] is over.
func (m *Model) later(do func() tea.Cmd) tea.Cmd {
	m.queue = append(m.queue, do)
	return nil
}

// doWaiting carries out what waited for [Model.occupied] to be over.
func (m *Model) doWaiting() tea.Cmd {
	var cmds []tea.Cmd
	for len(m.queue) > 0 && !m.occupied() {
		do := m.queue[0]
		m.queue = m.queue[1:]
		said := m.status
		cmds = append(cmds, do())
		if m.stayed != nil {
			m.status = said // not that there is nothing to undo
		}
	}
	return tea.Batch(cmds...)
}

// quietly is m.env for undoing and redoing, which are no changes that empty
// what can be redone.
func (m *Model) quietly() widget.Env {
	env := m.env
	env.Service = m.quiet
	return env
}

// freshen forgets what can be redone if anything has been changed since it
// was undone, saved yet or not. What another window changed doesn't count,
// nor does a change that failed since, which leaves fewer.
func (m *Model) freshen() {
	n := m.changes.Load()
	if n > m.at {
		m.undone = nil
	}
	m.at = n
}

// undo takes back the last change made here.
func (m *Model) undo() tea.Cmd {
	n := len(m.done)
	switch {
	case n == 0 && !m.undoing:
		m.status = "Nothing to undo"
		return nil
	case m.occupied():
		return m.later(m.undo)
	}
	m.freshen()
	d := m.done[n-1]
	m.done = m.done[:n-1]
	m.undoing = true
	env := m.quietly()
	switch {
	case len(d.edits) > 0 || d.added:
		return env.Saving(func() (tea.Msg, error) { return revert(env, d, false) })
	case d.put != nil:
		return env.Saving(func() (tea.Msg, error) {
			msg := takeAway(env, d)
			return msg, msg.err
		})
	}
	if d.fresh == 0 || m.canvas.id != d.fresh {
		return env.Saving(func() (tea.Msg, error) {
			msg := restoreThings(env, d)
			return msg, msg.err
		})
	}
	was := m.canvas
	m.keepSearches()
	m.canvas, m.drag = nil, nil
	return m.whenSaved(m.env.Saving(func() (tea.Msg, error) {
		msg := restoreThings(env, d)
		if msg.err == nil {
			msg.entry.Name = replaceFresh(env, d, msg.entry)
		}
		msg.was = was
		return msg, msg.err
	}))
}

// redo does again what Undo last took back, unless something else has been
// changed since.
func (m *Model) redo() tea.Cmd {
	if m.occupied() {
		return m.later(m.redo)
	}
	m.freshen()
	n := len(m.undone)
	if n == 0 {
		m.status = "Nothing to redo"
		return nil
	}
	d, env := m.undone[n-1], m.quietly()
	if ref := d.things[0].Ref; d.isDelete() && ref.Kind == todo.TrashCanvas {
		cmd := m.deleteCanvas(env, todo.CanvasID(ref.ID))
		if cmd != nil { // else it is locked, or gone
			m.undone = m.undone[:n-1]
		}
		return cmd
	}
	m.undone = m.undone[:n-1]
	d.running = true
	m.remembers(d)
	all := d.things
	if len(d.edits) > 0 || d.added {
		return env.Saving(func() (tea.Msg, error) { return revert(env, d, true) })
	}
	if d.put != nil {
		return env.Saving(func() (tea.Msg, error) {
			msg := putAgain(env, d)
			msg.all = all
			return msg, msg.err
		})
	}
	return env.Saving(func() (tea.Msg, error) {
		things, err := deleteThings(env, all)
		return deletedMsg{change: d, things: things, err: err, all: all}, err
	})
}

// redoFailed reports that redoing d failed. all is what it was of: those of
// them not done for want of the server can be redone again.
func (m *Model) redoFailed(d *change, all []widget.Thing, err error) {
	m.report(err)
	if !connection.Lost(err) {
		return
	}
	left := slices.DeleteFunc(slices.Clone(all), func(t widget.Thing) bool { return slices.Contains(d.things, t) })
	if len(left) > 0 {
		again := &change{things: left}
		if d.put != nil {
			again.put = new(*d.put)
		}
		m.undone = append(m.undone, again)
	}
}

// restoreThings restores what d deleted. Of several, it restores all it
// can, and reports the first that failed; that some have left the Trash
// matters only if all have.
func restoreThings(env widget.Env, d *change) restoredMsg {
	msg := restoredMsg{change: d}
	var gone error
	for i, t := range d.things {
		entry, err := env.Service.Restore(env.Ctx, t.Ref)
		switch {
		case err == nil:
			msg.entry = entry
			msg.things = append(msg.things, t)
		case errors.Is(err, todo.ErrNotFound):
			gone = err
		case connection.Lost(err):
			msg.left, msg.err = d.things[i:], err
			return msg
		case msg.err == nil:
			msg.err = err
		}
	}
	if msg.err == nil && len(msg.things) == 0 {
		msg.err = gone
	}
	return msg
}

// notInTrashAnymore words err when it is that none of things can be restored:
// see [notInTrash].
func notInTrashAnymore(things []widget.Thing, err error) error {
	if len(things) > 1 && errors.Is(err, todo.ErrNotFound) {
		return fmt.Errorf("%s aren't in the Trash anymore", nameAll(things))
	}
	return notInTrash(things[0].Name, err)
}

// replaceFresh takes away the canvas that was created when d, the last
// canvas, was deleted, if it is still as it was created, and gives the
// restored canvas its name back if that canvas had it. It returns the
// restored canvas's name. What fails leaves both canvases, which is
// harmless.
func replaceFresh(env widget.Env, d *change, restored todo.TrashEntry) string {
	fresh, err := env.Service.GetCanvas(env.Ctx, d.fresh)
	if err != nil || fresh.Name != todo.FirstCanvas || fresh.Root != todo.Node(todo.WidgetNode{}) {
		return restored.Name
	}
	if err := env.Service.DeleteCanvas(env.Ctx, d.fresh); err != nil {
		return restored.Name
	}
	_ = env.Service.DeleteForGood(env.Ctx, todo.InTrash(d.fresh)) // else it is only listed in the Trash
	name := d.things[0].Name
	if restored.Name == name {
		return restored.Name
	}
	c, err := env.Service.GetCanvas(env.Ctx, todo.CanvasID(d.things[0].Ref.ID))
	if err != nil {
		return restored.Name
	}
	c.Name = name
	if c, err = env.Service.SaveCanvas(env.Ctx, c); err != nil {
		return restored.Name
	}
	return c.Name
}

// restored notes the end of undoing a delete, and starts the next one
// asked for meanwhile. What has left the Trash since, restored or deleted
// for good by someone else, can't be undone any more, and the next Undo
// goes back to the one before it.
func (m *Model) restored(msg restoredMsg) tea.Cmd {
	m.undoing = false
	d := msg.change
	switch {
	case msg.err == nil && len(d.things) > 1:
		m.good("Restored " + widget.Tasks(len(msg.things)))
	case msg.err == nil:
		m.good(restoredStatus(d.things[0].Name, msg.entry.Name))
	case errors.Is(msg.err, todo.ErrNotFound):
		m.status = notInTrashAnymore(d.things, msg.err).Error()
	case connection.Lost(msg.err):
		m.report(msg.err)
		d.things = msg.left
		m.done = append(m.done, d) // to try again
		m.queue = nil
	default:
		m.status = fmt.Sprintf("restoring %s: %v", d.what(), msg.err)
	}
	if msg.err != nil {
		if m.canvas == nil && msg.was != nil {
			m.canvas = msg.was
		}
		return m.doWaiting()
	}
	d.things = msg.things
	m.undone = append(m.undone, d)
	var open tea.Cmd
	switch id := todo.CanvasID(d.things[0].Ref.ID); {
	case m.canvas == nil:
		open = m.loadCanvas(canvasTarget{id: id})
	case d.wasOpen:
		open = m.switchTo(id)
	}
	return tea.Batch(open, m.doWaiting())
}

// restoredStatus says that name was restored, as now unless that is the
// same.
func restoredStatus(name, now string) string {
	s := "Restored " + shortName(name)
	if now != name {
		s += " as " + shortName(now)
	}
	return s
}

// forget drops the deletes of refs, which have left the Trash, so that Undo
// doesn't come to them.
func (m *Model) forget(refs []todo.TrashRef) {
	m.done = slices.DeleteFunc(m.done, func(d *change) bool {
		if d.running || !d.isDelete() {
			return false
		}
		d.things = slices.DeleteFunc(slices.Clone(d.things), func(t widget.Thing) bool { return slices.Contains(refs, t.Ref) })
		return len(d.things) == 0
	})
}
