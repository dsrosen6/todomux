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

// A deletion is one thing deleted here, for Undo to restore.
type deletion struct {
	ref  todo.TrashRef
	name string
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

// undoLimit is how many deletions are remembered.
const undoLimit = 1000

// remembers adds d to the deletions Undo goes back through.
func (m *Model) remembers(d *deletion) {
	m.deletions = append(m.deletions, d)
	if n := len(m.deletions) - undoLimit; n > 0 {
		m.deletions = slices.Delete(m.deletions, 0, n)
	}
}

// deletedMsg reports the end of a delete.
type deletedMsg struct {
	deletion *deletion
	err      error
}

// delete carries out a widget's or overlay's request to move something to
// the Trash. wrap sends the request's own result back to what asked.
func (m *Model) delete(msg widget.DeleteMsg, wrap func(tea.Cmd) tea.Cmd) tea.Cmd {
	d := &deletion{ref: msg.Ref, name: msg.Name, running: true}
	m.remembers(d)
	env := m.env
	return func() tea.Msg {
		err := deleteRef(env, d.ref)
		return tea.BatchMsg{
			func() tea.Msg { return deletedMsg{deletion: d, err: err} },
			wrap(func() tea.Msg { return msg.Done(err) }),
		}
	}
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
	d.running = false
	if msg.err != nil {
		m.deletions = slices.DeleteFunc(m.deletions, func(o *deletion) bool { return o == d })
		m.undos = 0
		return nil
	}
	s := "Deleted " + shortName(d.name)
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
	entry    todo.TrashEntry
	err      error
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
		m.status = "nothing to undo"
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
			entry, err := env.Service.Restore(env.Ctx, d.ref)
			return restoredMsg{deletion: d, entry: entry, err: err}
		}
	}
	was := m.canvas
	m.keepSearches()
	m.canvas, m.drag = nil, nil
	return m.whenSaved(func() tea.Msg {
		entry, err := env.Service.Restore(env.Ctx, d.ref)
		if err == nil {
			entry.Name = replaceFresh(env, d, entry)
		}
		return restoredMsg{deletion: d, entry: entry, err: err, was: was}
	})
}

// replaceFresh takes away the canvas that was created when d, the last
// canvas, was deleted, if it is still as it was created, and gives the
// restored canvas its name back if that canvas had it. It returns the
// restored canvas's name. What fails leaves both canvases, which is
// harmless.
func replaceFresh(env widget.Env, d *deletion, restored todo.TrashEntry) string {
	fresh, err := env.Service.GetCanvas(env.Ctx, d.fresh)
	if err != nil || fresh.Name != firstCanvasName || fresh.Root != todo.Node(todo.WidgetNode{}) {
		return restored.Name
	}
	if err := env.Service.DeleteCanvas(env.Ctx, d.fresh); err != nil {
		return restored.Name
	}
	_ = env.Service.DeleteForGood(env.Ctx, todo.InTrash(d.fresh)) // else it is only listed in the Trash
	if restored.Name == d.name {
		return restored.Name
	}
	c, err := env.Service.GetCanvas(env.Ctx, todo.CanvasID(d.ref.ID))
	if err != nil {
		return restored.Name
	}
	c.Name = d.name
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
	case msg.err == nil:
		m.good(restoredStatus(d.name, msg.entry.Name))
	case errors.Is(msg.err, todo.ErrNotFound):
		m.status = notInTrash(d.name, msg.err).Error()
	case connection.Lost(msg.err):
		m.report(msg.err)
		m.deletions = append(m.deletions, d) // to try again
		m.undos = 0
	default:
		m.status = fmt.Sprintf("restoring %s: %v", shortName(d.name), msg.err)
	}
	if msg.err != nil {
		if m.canvas == nil && msg.was != nil {
			m.canvas = msg.was
		}
		return m.undoWaiting()
	}
	var open tea.Cmd
	switch id := todo.CanvasID(d.ref.ID); {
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
		return !d.running && slices.Contains(refs, d.ref)
	})
}
