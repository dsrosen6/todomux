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

// This file is deleting and undoing it. Everything the app deletes goes
// through [Model.delete] or, for a canvas, [Model.deleteCanvas], which
// remember it, so that Undo can restore the last of them from the Trash,
// then the one before. Only what this Model deleted is remembered: what
// another window, machine or assistant deleted is restored from the Trash
// overlay (trash.go).

// A deletion is what one key deleted here, for Undo to restore: one thing,
// or several tasks.
type deletion struct {
	things []widget.Thing
	// running is set until the delete has finished.
	running bool
	// wasOpen is set for a canvas that was the open one, which undoing the
	// delete opens again.
	wasOpen bool
	// fresh is the canvas created because the last one was deleted, 0 for
	// none. Undoing the delete takes it away again if nothing was done
	// with it.
	fresh todo.CanvasID
}

// what names what was deleted: "Milk" in quotes, or "3 tasks".
func (d *deletion) what() string {
	if len(d.things) == 1 {
		return shortName(d.things[0].Name)
	}
	return widget.Tasks(len(d.things))
}

// undoLimit is how many deletions are remembered.
const undoLimit = 1000

// remembers adds d to the deletions Undo goes back through.
func (m *Model) remembers(d *deletion) {
	m.deletions = append(m.deletions, d)
	if n := len(m.deletions) - undoLimit; n > 0 {
		m.deletions = slices.Delete(m.deletions, 0, n)
	}
}

// deletedMsg reports the end of a delete. things are those that were
// deleted, even if then one couldn't be.
type deletedMsg struct {
	deletion *deletion
	things   []widget.Thing
	err      error
}

// delete carries out a widget's or overlay's request to move something to
// the Trash. wrap sends the request's own result back to what asked.
func (m *Model) delete(msg widget.DeleteMsg, wrap func(tea.Cmd) tea.Cmd) tea.Cmd {
	d := &deletion{things: msg.Things, running: true}
	m.remembers(d)
	env := m.env
	return func() tea.Msg {
		things, err := deleteThings(env, msg.Things)
		return tea.BatchMsg{
			func() tea.Msg { return deletedMsg{deletion: d, things: things, err: err} },
			wrap(func() tea.Msg { return msg.Done(err) }),
		}
	}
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
	return fmt.Errorf("deleting a %s: %w", ref.Kind, todo.ErrNotFound)
}

// deleteDone notes the end of a delete. The footer says what was deleted
// and which key brings it back; what asked for it reports a failure. Undo
// pressed meanwhile is carried out now, unless there is nothing to undo.
func (m *Model) deleteDone(msg deletedMsg) tea.Cmd {
	d := msg.deletion
	d.running, d.things = false, msg.things
	if len(d.things) == 0 {
		m.deletions = slices.DeleteFunc(m.deletions, func(o *deletion) bool { return o == d })
	}
	if msg.err != nil {
		m.undos = 0
		return nil
	}
	if len(d.things) == 0 {
		return m.undoWaiting() // others had deleted them all
	}
	s := "Deleted " + d.what()
	if key := m.env.KeyFor(keymap.Undo, []keymap.Context{keymap.Global}); key != "" {
		s += " · " + key + " to undo"
	}
	m.good(s)
	return m.undoWaiting()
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
	deletion *deletion
	// entry is the one thing that was restored, or the last of several, and
	// count how many were.
	entry todo.TrashEntry
	count int
	// left are those not restored because the connection was lost.
	left []widget.Thing
	err  error
	// was is the open canvas, if it was closed for this.
	was *canvas
}

// undo restores the last thing deleted here. While that thing is still
// being deleted, or the one after it restored, or a canvas opened in place
// of one that has gone, it waits for that.
func (m *Model) undo() tea.Cmd {
	n := len(m.deletions)
	switch {
	case m.undoing:
		m.undos++
		return nil
	case n == 0:
		m.status = "Nothing to undo"
		return nil
	case m.deletions[n-1].running || m.canvas == nil:
		m.undos++
		return nil
	}
	d := m.deletions[n-1]
	m.deletions = m.deletions[:n-1]
	m.undoing = true
	env := m.env
	if d.fresh == 0 || m.canvas.id != d.fresh {
		return func() tea.Msg {
			return restoreThings(env, d)
		}
	}
	was := m.canvas
	m.keepSearches()
	m.canvas, m.drag = nil, nil
	return m.whenSaved(func() tea.Msg {
		msg := restoreThings(env, d)
		if msg.err == nil {
			msg.entry.Name = replaceFresh(env, d, msg.entry)
		}
		msg.was = was
		return msg
	})
}

// restoreThings restores what d deleted. Of several, it restores all it
// can, and reports the first that failed; that some have left the Trash
// matters only if all have.
func restoreThings(env widget.Env, d *deletion) restoredMsg {
	msg := restoredMsg{deletion: d}
	var gone error
	for i, t := range d.things {
		entry, err := env.Service.Restore(env.Ctx, t.Ref)
		switch {
		case err == nil:
			msg.entry = entry
			msg.count++
		case errors.Is(err, todo.ErrNotFound):
			gone = err
		case connection.Lost(err):
			msg.left, msg.err = d.things[i:], err
			return msg
		case msg.err == nil:
			msg.err = err
		}
	}
	if msg.err == nil && msg.count == 0 {
		msg.err = gone
	}
	return msg
}

// replaceFresh takes away the canvas that was created when d, the last
// canvas, was deleted, if it is still as it was created, and gives the
// restored canvas its name back if that canvas had it. It returns the
// restored canvas's name. What fails leaves both canvases, which is
// harmless.
func replaceFresh(env widget.Env, d *deletion, restored todo.TrashEntry) string {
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
	d := msg.deletion
	switch {
	case msg.err == nil && len(d.things) > 1:
		m.good("Restored " + widget.Tasks(msg.count))
	case msg.err == nil:
		m.good(restoredStatus(d.things[0].Name, msg.entry.Name))
	case errors.Is(msg.err, todo.ErrNotFound) && len(d.things) > 1:
		m.status = d.what() + " aren't in the Trash anymore"
	case errors.Is(msg.err, todo.ErrNotFound):
		m.status = notInTrash(d.things[0].Name, msg.err).Error()
	case connection.Lost(msg.err):
		m.report(msg.err)
		d.things = msg.left
		m.deletions = append(m.deletions, d) // to try again
		m.undos = 0
	default:
		m.status = fmt.Sprintf("restoring %s: %v", d.what(), msg.err)
	}
	if msg.err != nil {
		if m.canvas == nil && msg.was != nil {
			m.canvas = msg.was
		}
		return m.undoWaiting()
	}
	var open tea.Cmd
	switch id := todo.CanvasID(d.things[0].Ref.ID); {
	case m.canvas == nil:
		open = m.loadCanvas(canvasTarget{id: id})
	case d.wasOpen:
		open = m.switchTo(id)
	}
	return tea.Batch(open, m.undoWaiting())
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

// undoWaiting carries out an Undo pressed while another delete or undo was
// running.
func (m *Model) undoWaiting() tea.Cmd {
	if m.undos == 0 {
		return nil
	}
	m.undos--
	return m.undo()
}

// forget drops the deletions of refs, which have left the Trash, so that
// Undo doesn't come to them.
func (m *Model) forget(refs []todo.TrashRef) {
	m.deletions = slices.DeleteFunc(m.deletions, func(d *deletion) bool {
		if d.running {
			return false
		}
		d.things = slices.DeleteFunc(slices.Clone(d.things), func(t widget.Thing) bool { return slices.Contains(refs, t.Ref) })
		return len(d.things) == 0
	})
}
