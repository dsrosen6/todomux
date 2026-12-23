package tui

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/connection"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// This file holds what spans canvases: the list of canvases behind the
// tabs and the picker, switching, creating, renaming and deleting.

// canvasListMsg carries a fresh list of every canvas.
type canvasListMsg struct {
	list []canvasRef
}

// canvasCreatedMsg reports the end of creating a canvas from the name
// prompt.
type canvasCreatedMsg struct {
	canvas todo.Canvas
	err    error
}

// canvasRenamedMsg reports the end of renaming a canvas that isn't open.
type canvasRenamedMsg struct {
	id   todo.CanvasID
	name string
	err  error
}

// Requests from the canvas picker and the name prompt, which the root
// carries out (see [Model.canvasRequest]).
type (
	// openCanvasMsg opens a canvas and closes the picker.
	openCanvasMsg struct{ id todo.CanvasID }
	// deleteCanvasMsg moves a canvas to the Trash.
	deleteCanvasMsg struct{ id todo.CanvasID }
	// createCanvasMsg creates a canvas with one empty widget and opens it.
	createCanvasMsg struct{ name string }
	// renameCanvasMsg renames a canvas.
	renameCanvasMsg struct {
		id   todo.CanvasID
		name string
	}
)

// canvasRequest carries out a request from the picker or the name prompt.
func (m *Model) canvasRequest(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case openCanvasMsg:
		if m.refuse(cantOpen) {
			return nil // the picker stays
		}
		m.closeOverlay()
		return m.switchTo(msg.id)
	case deleteCanvasMsg:
		return m.deleteCanvas(msg.id)
	case createCanvasMsg:
		return m.createCanvas(msg.name)
	case renameCanvasMsg:
		return m.renameCanvas(msg.id, msg.name)
	}
	return nil
}

// canvasDeletedMsg reports the end of deleting a canvas.
type canvasDeletedMsg struct {
	id todo.CanvasID
	// ref is the canvas as it was in the list, and index where it was.
	ref   canvasRef
	index int
	// deletion is the delete, for Undo; nil if it was deleted elsewhere.
	deletion *deletion
	// fresh is the Main created because it was the last, 0 for none.
	fresh todo.CanvasID
	// list is every canvas left, including a fresh Main when the last
	// was deleted; nil when the server can't be reached to list them.
	list []canvasRef
	err  error
	// was is the canvas if it was open, to go back to if it couldn't be
	// deleted for want of the server.
	was *canvas
}

// setCanvases replaces the list of canvases.
func (m *Model) setCanvases(list []canvasRef) {
	m.canvases = list
}

// canvasList returns every canvas and the open one's index: what the
// canvas picker shows.
func (m *Model) canvasList() ([]canvasRef, int) {
	return m.canvases, m.canvasIndex()
}

// canvasIndex returns where the open canvas is in the list, or -1.
func (m *Model) canvasIndex() int {
	if m.canvas == nil {
		return -1
	}
	return slices.IndexFunc(m.canvases, func(c canvasRef) bool { return c.id == m.canvas.id })
}

// listCanvases returns a command re-reading the list of canvases.
func (m *Model) listCanvases() tea.Cmd {
	env := m.env
	return func() tea.Msg {
		canvases, err := env.Service.ListCanvases(env.Ctx)
		if err != nil {
			return widget.ErrorMsg{Err: fmt.Errorf("listing canvases: %w", err)}
		}
		return canvasListMsg{list: refs(canvases)}
	}
}

// canvasChanged reports whether e may change the list of canvases.
func canvasChanged(e todo.Event) bool {
	switch e.Kind {
	case todo.CanvasCreated, todo.CanvasUpdated, todo.CanvasDeleted, todo.Resync:
		return true
	}
	return false
}

// remember records name as the canvas to reopen at the next launch.
func (m *Model) remember(name string) tea.Cmd {
	fn := m.canvasOpened
	if fn == nil {
		return nil
	}
	return func() tea.Msg {
		if err := fn(name); err != nil {
			return widget.ErrorMsg{Err: fmt.Errorf("saving state: %w", err)}
		}
		return nil
	}
}

// switchTo opens the canvas with the given ID, once pending saves of the
// open one have finished.
func (m *Model) switchTo(id todo.CanvasID) tea.Cmd {
	if m.canvas != nil && m.canvas.id == id || m.refuse(cantOpen) {
		return nil
	}
	return m.whenSaved(m.loadCanvas(canvasTarget{id: id}))
}

// cycleCanvas opens the canvas step places along the list, wrapping
// around.
func (m *Model) cycleCanvas(step int) tea.Cmd {
	n := len(m.canvases)
	i := m.canvasIndex()
	if n < 2 || i < 0 {
		return nil
	}
	return m.switchTo(m.canvases[(i+step+n)%n].id)
}

// nameTaken reports whether another canvas than id is called name,
// ignoring case.
func (m *Model) nameTaken(name string, id todo.CanvasID) bool {
	return slices.ContainsFunc(m.canvases, func(c canvasRef) bool {
		return c.id != id && strings.EqualFold(c.name, name)
	})
}

// askNewCanvas opens the prompt naming a new canvas.
func (m *Model) askNewCanvas() tea.Cmd {
	return m.openOverlay(&namePrompt{
		title:   "New canvas",
		request: func(name string) tea.Msg { return createCanvasMsg{name: name} },
	}, 0)
}

// createCanvas creates a canvas called name holding one empty widget, and
// opens it.
func (m *Model) createCanvas(name string) tea.Cmd {
	if m.nameTaken(name, 0) {
		m.status = fmt.Sprintf("canvas %q already exists", name)
		return nil
	}
	env := m.env
	return func() tea.Msg {
		c, err := env.Service.SaveCanvas(env.Ctx, todo.Canvas{Name: name, Root: todo.WidgetNode{}})
		return canvasCreatedMsg{canvas: c, err: err}
	}
}

// created handles the end of creating a canvas: on success the prompt, or the
// picker naming it, closes and the new canvas opens; on failure it stays open.
func (m *Model) created(msg canvasCreatedMsg) tea.Cmd {
	if msg.err != nil {
		if connection.Lost(msg.err) {
			m.report(msg.err)
		} else {
			m.status = fmt.Sprintf("creating canvas: %v", msg.err)
		}
		return nil
	}
	m.closeNaming(0)
	return m.switchTo(msg.canvas.ID)
}

// closeNaming closes what names canvas id, if it is open: its name prompt, or
// its field in the canvas picker, which stays, as the manager does. For a new
// canvas, id 0, the picker closes too, as the canvas opens.
func (m *Model) closeNaming(id todo.CanvasID) {
	if m.overlay == nil {
		return
	}
	switch o := m.overlay.overlay.(type) {
	case *namePrompt:
		if o.id == id {
			m.closeOverlay()
		}
	case *canvasPicker:
		switch {
		case o.edit == nil || o.edit.id != id:
		case id == 0:
			m.closeOverlay()
		default:
			o.edit = nil
		}
	}
}

// askRenameCanvas opens the prompt renaming the open canvas.
func (m *Model) askRenameCanvas() tea.Cmd {
	if m.canvas == nil {
		return nil
	}
	return m.openOverlay(newRenamePrompt(m.canvas.id, m.canvas.name), 0)
}

// newRenamePrompt returns the prompt renaming canvas id, holding name.
func newRenamePrompt(id todo.CanvasID, name string) *namePrompt {
	return &namePrompt{
		title:   "Rename canvas",
		id:      id,
		field:   textfield.New(name),
		request: func(name string) tea.Msg { return renameCanvasMsg{id: id, name: name} },
	}
}

// renameCanvas renames a canvas and saves it. The open one has its new name at
// once, which is remembered. One that has gone isn't renamed.
func (m *Model) renameCanvas(id todo.CanvasID, name string) tea.Cmd {
	index := slices.IndexFunc(m.canvases, func(c canvasRef) bool { return c.id == id })
	if index < 0 {
		m.closeNaming(id)
		return nil
	}
	if m.nameTaken(name, id) {
		m.status = fmt.Sprintf("canvas %q already exists", name)
		return nil
	}
	c := m.canvas
	if c == nil || c.id != id {
		return m.renameSaved(id, name)
	}
	m.closeNaming(id)
	c.name = name
	if i := m.canvasIndex(); i >= 0 {
		m.canvases[i].name = name
	}
	return tea.Batch(m.saveCanvas(), m.remember(name))
}

// renameSaved renames a canvas that isn't open, once pending saves, which may
// be of its layout, have finished.
func (m *Model) renameSaved(id todo.CanvasID, name string) tea.Cmd {
	env := m.env
	return m.whenSaved(func() tea.Msg {
		c, err := env.Service.GetCanvas(env.Ctx, id)
		if err == nil {
			c.Name = name
			_, err = env.Service.SaveCanvas(env.Ctx, c)
		}
		return canvasRenamedMsg{id: id, name: name, err: err}
	})
}

// renamed handles the end of renaming a canvas that wasn't open: the field
// closes, or on failure stays open.
func (m *Model) renamed(msg canvasRenamedMsg) {
	switch {
	case connection.Lost(msg.err):
		m.report(msg.err)
		return
	case msg.err != nil:
		m.status = fmt.Sprintf("renaming canvas: %v", msg.err)
		return
	}
	m.closeNaming(msg.id)
	if i := slices.IndexFunc(m.canvases, func(c canvasRef) bool { return c.id == msg.id }); i >= 0 {
		m.canvases[i].name = msg.name
	}
}

// deleteCanvas moves a canvas to the Trash, keeping its views, once pending
// saves have finished. Deleting the last canvas leaves a fresh empty Main.
// The canvas leaves the list at once.
func (m *Model) deleteCanvas(id todo.CanvasID) tea.Cmd {
	index := slices.IndexFunc(m.canvases, func(c canvasRef) bool { return c.id == id })
	if index < 0 {
		return nil // it is being deleted already
	}
	ref := m.canvases[index]
	d := &deletion{things: []widget.Thing{{Ref: todo.InTrash(id), Name: ref.name}}, running: true}
	m.remembers(d)
	m.setCanvases(slices.Delete(slices.Clone(m.canvases), index, index+1))
	var was *canvas
	if m.canvas != nil && m.canvas.id == id {
		was = m.canvas
		d.wasOpen = true
		// Nothing more is saved to the canvas being deleted; the
		// canvas that takes its place opens once the delete is done.
		m.keepSearches() // in case it can't be deleted
		m.canvas = nil
		m.drag = nil
	}
	env := m.env
	return m.whenSaved(func() tea.Msg {
		msg := canvasDeletedMsg{id: id, ref: ref, index: index, deletion: d, was: was}
		msg.err = env.Service.DeleteCanvas(env.Ctx, id)
		list, fresh, err := canvasesLeft(env)
		msg.fresh = fresh
		if err != nil && !connection.Lost(err) {
			return fatalMsg{err}
		}
		msg.list = list
		return msg
	})
}

// canvasesLeft lists the canvases left after a delete, creating Main when
// none is (see [todo.CreateFirstCanvas]), and returns its ID then as fresh.
func canvasesLeft(env widget.Env) (list []canvasRef, fresh todo.CanvasID, err error) {
	canvases, err := env.Service.ListCanvases(env.Ctx)
	if err != nil {
		return nil, 0, fmt.Errorf("listing canvases: %w", err)
	}
	if len(canvases) == 0 {
		c, err := todo.CreateFirstCanvas(env.Ctx, env.Service)
		if err != nil {
			return nil, 0, err
		}
		canvases, fresh = []todo.Canvas{c}, c.ID
	}
	return refs(canvases), fresh, nil
}

// deleted handles the end of deleting a canvas. When it was the open
// canvas, the canvas now in its place in the list opens. If it couldn't
// be deleted for want of the server, it is back as it was.
func (m *Model) deleted(msg canvasDeletedMsg) tea.Cmd {
	var undo tea.Cmd
	if msg.deletion != nil {
		msg.deletion.fresh = msg.fresh
		undo = m.deleteDone(deletedMsg{deletion: msg.deletion, things: msg.deletion.things, err: msg.err})
	}
	if connection.Lost(msg.err) {
		m.report(msg.err)
		if !slices.ContainsFunc(m.canvases, func(c canvasRef) bool { return c.id == msg.id }) {
			m.setCanvases(slices.Insert(slices.Clone(m.canvases), min(msg.index, len(m.canvases)), msg.ref))
		}
		if m.canvas == nil {
			m.canvas = msg.was
		}
		return undo // what became of it is read again after reconnecting
	}
	if msg.list == nil { // it has gone, and the rest are as last read
		msg.list = slices.DeleteFunc(slices.Clone(m.canvases), func(c canvasRef) bool { return c.id == msg.id })
	}
	m.setCanvases(msg.list)
	if msg.err != nil {
		m.status = fmt.Sprintf("deleting canvas: %v", msg.err)
	}
	if m.canvas != nil {
		return undo
	}
	var target canvasTarget
	if len(msg.list) > 0 {
		target.id = msg.list[min(msg.index, len(msg.list)-1)].id
	}
	if msg.err != nil {
		target.id = msg.id // still there: reopen it
	}
	return tea.Batch(undo, m.loadCanvas(target))
}
