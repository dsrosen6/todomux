package table

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// Resizing columns, with keys or by dragging a header border. A width set
// by hand belongs to the view (its column entries), so it changes for
// every widget showing it.
//
// The table shows a new width at once and saves it in the background, one
// save at a time: key repeat sends many changes, and saves running side by
// side could land out of order. A change made while a save runs waits for
// it, and only the latest is sent. Until the last save is done, and while
// a border is dragged, results from the service keep the widths shown
// here.

// resizing tracks width changes on their way to the service.
type resizing struct {
	// saving is set while a save runs; unsaved when the widths changed
	// since it started.
	saving, unsaved bool
	// drag is the header border being dragged, if any.
	drag *drag
}

// busy reports whether the widths shown here may be newer than the
// service's.
func (r resizing) busy() bool { return r.saving || r.unsaved || r.drag != nil }

// drag is a header border being dragged: the right edge of a column.
type drag struct {
	column todo.ColumnID
	// from is the column's width when the drag began, was the width the
	// view set then (0 for automatic), and x where it began; moved is set
	// once the width changes.
	from  sized
	was   int
	x     int
	moved bool
}

// sized is a column's width as last drawn: natural is what it asked for
// (Title's is the least it takes), shown what it got.
type sized struct {
	natural, shown int
	title          bool
}

// sizeOf returns column i's width as last drawn.
func (m *Model) sizeOf(i int) (sized, bool) {
	if i >= len(m.natural) || i >= len(m.spans) {
		return sized{}, false // not drawn yet
	}
	return sized{natural: m.natural[i], shown: m.spans[i].end - m.spans[i].start, title: m.columns[i].kind == titleColumn}, true
}

// plus returns the width that changing s by delta cells sets. A column
// changes from what it takes now, automatic or not. Title changes from
// the least it takes when narrowed, so that columns scrolled out of view
// come back, and from what it shows when widened, so that it grows at
// once.
func (s sized) plus(delta int) int {
	w := s.natural
	switch {
	case s.title && delta > 0:
		w = max(w, s.shown)
	case s.title && delta < 0:
		w = min(w, s.shown)
	}
	return max(minWidth, w+delta)
}

// widthSavedMsg reports the end of a width save.
type widthSavedMsg struct{ err error }

// resize changes the width of column i by delta cells: see [sized.plus].
func (m *Model) resize(i, delta int) tea.Cmd {
	s, ok := m.sizeOf(i)
	if !ok {
		return nil
	}
	return m.setWidth(m.columns[i], s.plus(delta))
}

// setWidth sets column c's width (0 for automatic) and saves it.
func (m *Model) setWidth(c column, w int) tea.Cmd {
	if m.view.Width(c.custom.ID) == w {
		return nil
	}
	m.view = m.withWidth(m.view, c.custom.ID, w)
	return m.saveWidths()
}

// withWidth returns v with the given column's width set, its other column
// entries keeping the order the table shows.
func (m *Model) withWidth(v todo.View, id todo.ColumnID, w int) todo.View {
	return v.Arrange(m.all).WithWidth(id, w)
}

// saveWidths saves the view with the widths shown, unless a save is
// already running: then it runs when that one is done.
func (m *Model) saveWidths() tea.Cmd {
	if m.resizing.saving {
		m.resizing.unsaved = true
		return nil
	}
	m.resizing.saving, m.resizing.unsaved = true, false
	v, env := m.view, m.env
	return func() tea.Msg {
		_, err := env.Service.SaveView(env.Ctx, v)
		return widthSavedMsg{err: err}
	}
}

// widthSaved sends the next save, if the widths changed meanwhile, or
// reloads the view.
func (m *Model) widthSaved(msg widthSavedMsg) tea.Cmd {
	m.resizing.saving = false
	if msg.err != nil {
		m.resizing.unsaved = false
		return tea.Batch(widget.ErrorCmd(msg.err), m.env.Query(m.view.ID))
	}
	if m.resizing.unsaved && m.resizing.drag == nil {
		return m.saveWidths()
	}
	return m.env.Query(m.view.ID)
}

// keepWidths returns the view of a fresh result with the widths shown
// here, while they may be newer than the service's.
func (m *Model) keepWidths(r todo.ViewResult) todo.View {
	v := r.View.Arrange(r.Columns)
	ids := []todo.ColumnID{todo.TitleColumnID}
	for _, e := range v.Columns {
		ids = append(ids, e.Column)
	}
	for _, id := range ids {
		v = v.WithWidth(id, m.view.Width(id))
	}
	return v
}

// border returns the column whose right edge is the header gap at x, if
// any: the gap after a column shown, before another column or a scroll
// marker.
func (m *Model) border(x int) (int, bool) {
	i := slices.IndexFunc(m.spans, func(s span) bool { return s.end > s.start && x == s.end })
	if i < 0 || i >= len(m.columns) {
		return 0, false
	}
	return i, true
}

// startDrag starts dragging the header border at x, if there is one
// there.
func (m *Model) startDrag(x int) bool {
	i, ok := m.border(x)
	if !ok {
		return false
	}
	s, ok := m.sizeOf(i)
	if !ok {
		return false
	}
	id := m.columns[i].custom.ID
	m.resizing.drag = &drag{column: id, from: s, was: m.view.Width(id), x: x}
	return true
}

// Drag implements [widget.Dragger]: dragging a header border changes the
// width of the column to its left by as many cells as the mouse moved
// from where the drag began. Title fills the space the other columns
// leave, so while they all fit, a column grows or shrinks on its left and
// the border stays put.
func (m *Model) Drag(x, _ int) tea.Cmd {
	d := m.resizing.drag
	if d == nil {
		return nil
	}
	i := slices.IndexFunc(m.columns, func(c column) bool { return c.custom.ID == d.column })
	if i < 0 {
		m.resizing.drag = nil // the column has gone
		return nil
	}
	w := d.was // back where it began
	if x != d.x {
		w = d.from.plus(x - d.x)
	}
	if m.view.Width(d.column) != w {
		m.view = m.withWidth(m.view, d.column, w)
		d.moved = true
	}
	return nil
}

// Release implements [widget.Dragger]: the end of a drag saves the
// column's new width.
func (m *Model) Release() tea.Cmd {
	d := m.resizing.drag
	m.resizing.drag = nil
	if d == nil || !d.moved {
		return nil
	}
	return m.saveWidths()
}
