package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/layout"
)

// This file locks and unlocks the open canvas and the focused widget's view,
// and refuses changes to a locked canvas before they show. A view's widgets,
// its settings and Collection settings refuse changes to a locked view. The
// service refuses them all too: here it is done before a form opens or a drag
// starts.

// lockedMsg reports the end of locking or unlocking the canvas or view called
// name.
type lockedMsg struct {
	canvas todo.CanvasID // 0 for a view
	name   string
	locked bool
	err    error
}

// lockCanvas locks the open canvas, or unlocks it, once saves of it have
// finished.
func (m *Model) lockCanvas(locked bool) tea.Cmd {
	if m.canvas == nil || m.refuse(cantChange) {
		return nil
	}
	env, id, name := m.env, m.canvas.id, m.canvas.name
	return m.whenSaved(m.env.Saving(func() (tea.Msg, error) {
		err := env.Service.LockCanvas(env.Ctx, id, locked)
		return lockedMsg{canvas: id, name: name, locked: locked, err: err}, err
	}))
}

// lockView locks the view the widget leaf shows, or unlocks it. An empty
// widget has none.
func (m *Model) lockView(leaf layout.LeafID, locked bool) tea.Cmd {
	if m.canvas == nil {
		return nil
	}
	l, ok := m.canvas.leaves[leaf]
	if !ok || l.node.ViewID == 0 || m.refuse(cantChange) {
		return nil
	}
	env, id, name := m.env, l.node.ViewID, l.widget.Title().Name
	return env.Saving(func() (tea.Msg, error) {
		err := env.Service.LockView(env.Ctx, id, locked)
		return lockedMsg{name: name, locked: locked, err: err}, err
	})
}

// viewIsLocked reports whether the view the widget leaf shows is locked.
func (m *Model) viewIsLocked(leaf layout.LeafID) bool {
	if m.canvas == nil {
		return false
	}
	l, ok := m.canvas.leaves[leaf]
	return ok && l.widget.Title().Locked
}

// lockDone takes the end of locking or unlocking something. A view's widgets
// hear of it as of any change to the view.
func (m *Model) lockDone(msg lockedMsg) {
	if msg.err != nil {
		m.report(msg.err)
		return
	}
	what, did := "view ", "Unlocked "
	if msg.canvas != 0 {
		what = "canvas "
		m.setLocked(msg.canvas, msg.locked)
	}
	if msg.locked {
		did = "Locked "
	}
	m.good(did + what + shortName(msg.name))
}

// setLocked notes that a canvas is locked or isn't.
func (m *Model) setLocked(id todo.CanvasID, locked bool) {
	if m.canvas != nil && m.canvas.id == id {
		m.canvas.locked = locked
	}
	if i := slices.IndexFunc(m.canvases, func(c canvasRef) bool { return c.id == id }); i >= 0 {
		m.canvases[i].locked = locked
	}
}

// nameLock words the command palette's entry for a, if that is locking the
// open canvas or the view of the widget leaf, by what it does now, and has it
// do that. It reports whether there is one to lock.
func (m *Model) nameLock(e *paletteEntry, a keymap.Action, leaf layout.LeafID) bool {
	locked, what := false, " canvas"
	switch a {
	case keymap.LockCanvas:
		if m.canvas == nil {
			return false
		}
		locked = m.canvas.locked
		e.run = func(m *Model, _ layout.LeafID) tea.Cmd { return m.lockCanvas(!locked) }
	case keymap.LockView:
		locked, what = m.viewIsLocked(leaf), " view"
		e.run = func(m *Model, leaf layout.LeafID) tea.Cmd { return m.lockView(leaf, !locked) }
	default:
		return true
	}
	e.label = "Lock" + what
	if locked {
		e.label = "Unlock" + what
	}
	return true
}

// refuseLayout reports whether the open canvas is locked, and then says so in
// the footer: everything that changes its layout or its name asks it first.
func (m *Model) refuseLayout() bool {
	if m.canvas == nil || !m.canvas.locked {
		return false
	}
	m.status = m.env.Locked("Canvas", m.canvas.name, "").Error()
	return true
}

// refuseCanvas is [Model.refuseLayout] for any canvas.
func (m *Model) refuseCanvas(id todo.CanvasID) bool {
	if m.canvas != nil && m.canvas.id == id {
		return m.refuseLayout()
	}
	i := slices.IndexFunc(m.canvases, func(c canvasRef) bool { return c.id == id })
	if i < 0 || !m.canvases[i].locked {
		return false
	}
	m.status = m.env.Locked("Canvas", m.canvases[i].name, "open it").Error()
	return true
}

// layoutActions are the canvas's actions that change its layout.
var layoutActions = []keymap.Action{
	keymap.SplitRight, keymap.SplitBelow, keymap.CloseWidget,
	keymap.ResizeLeft, keymap.ResizeRight, keymap.ResizeUp, keymap.ResizeDown,
	keymap.NarrowWidget, keymap.WidenWidget, keymap.ShortenWidget, keymap.HeightenWidget,
	keymap.EvenOut,
}

// layoutLocked goes back to the open canvas as last saved, after saving it was
// refused because it had been locked elsewhere, and reads it again. The saves
// of it that wait, which would be refused too, are dropped.
func (m *Model) layoutLocked() tea.Cmd {
	c := m.canvas
	m.queued = slices.DeleteFunc(m.queued, func(q canvasSave) bool { return q.canvas.ID == c.id })
	name := c.name
	c.restore(c.saved)
	m.setLocked(c.id, true)
	var remember tea.Cmd
	if c.name != name {
		if i := m.canvasIndex(); i >= 0 {
			m.canvases[i].name = c.name
		}
		remember = m.remember(c.name)
	}
	c.edits++ // what was read before this is out of date
	return tea.Batch(remember, m.refreshCanvas())
}
