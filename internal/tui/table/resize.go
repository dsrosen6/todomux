package table

import (
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// Resizing columns, with keys, in resize mode or by dragging a divider.
// Every way moves the column's right border: the columns after it shift.
// A width set by hand belongs to the view (its column entries), so it
// changes for every widget showing it.
//
// The table shows a new width at once and saves it in the background, one
// save at a time: key repeat sends many changes, and saves running side by
// side could land out of order. A change made while a save runs waits for
// it, and only the latest is sent. Until the last save is done, and while
// a divider is dragged, results from the service keep the widths shown
// here.

// doubleClick is how soon a second press on a divider must follow the
// first to make its column automatic.
const doubleClick = 400 * time.Millisecond

// moreCells is how far the resize mode's bigger steps move a border.
const moreCells = 5

// resizing tracks width changes on their way to the service.
type resizing struct {
	// saving is set while a save runs; unsaved when the widths changed
	// since it started.
	saving, unsaved bool
	// drag is the divider being dragged, if any.
	drag *drag
	// pressed is the column whose divider was last pressed, and when.
	pressed todo.ColumnID
	at      time.Time
}

// busy reports whether the widths shown here may be newer than the
// service's.
func (r resizing) busy() bool { return r.saving || r.unsaved || r.drag != nil }

// drag is a divider being dragged: the right edge of a column.
type drag struct {
	column todo.ColumnID
	// from is the column's width as drawn when the drag began, was the
	// width the view set then (0 for automatic), and x where it began;
	// moved is set once the width changes.
	from, was, x int
	moved        bool
}

// widthSavedMsg reports the end of a width save.
type widthSavedMsg struct{ err error }

// resize changes the width of column i by delta cells, from its own
// width, automatic or not; it is no narrower than a checkbox.
func (m *Model) resize(i, delta int) tea.Cmd {
	if i >= len(m.natural) {
		return nil // not drawn yet
	}
	return m.setWidth(m.columns[i], max(minWidth, m.natural[i]+delta))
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

// dividerAt returns the column whose divider is drawn at (x, y) of the
// body, if any: on the header and the line under it, and down the rows
// too unless only the header has dividers.
func (m *Model) dividerAt(x, y int) (int, bool) {
	bottom := m.bottom
	if m.env.Dividers == widget.DividersHeader {
		bottom = headerRows - 1
	}
	if y < 0 || y > bottom || len(m.placed.dividers) != len(m.columns) {
		return 0, false
	}
	i := slices.Index(m.placed.dividers, x)
	return i, i >= 0
}

// Hover implements [widget.Hoverer]: the divider under the mouse lights
// up, showing it can be dragged.
func (m *Model) Hover(x, y int) {
	m.hover = -1
	if i, ok := m.dividerAt(x, y); ok && m.resizing.drag == nil {
		m.hover = i
	}
}

// pressDivider handles a press on column i's divider at x: it starts
// dragging it, or on a second press soon after the first makes the column
// automatic. The cursor moves to the column.
func (m *Model) pressDivider(i, x int) tea.Cmd {
	c := m.columns[i]
	id := c.custom.ID
	m.col = i
	now := time.Now()
	if m.resizing.pressed == id && now.Sub(m.resizing.at) < doubleClick {
		m.resizing.pressed = 0
		return m.setWidth(c, 0)
	}
	m.resizing.pressed, m.resizing.at = id, now
	m.resizing.drag = &drag{column: id, from: m.placed.widths[i], was: m.view.Width(id), x: x}
	return nil
}

// Drag implements [widget.Dragger]: dragging a divider moves it with the
// mouse, changing the width of the column to its left by as many cells as
// the mouse moved from where the drag began. The table doesn't scroll
// meanwhile, so the divider stays under the mouse.
func (m *Model) Drag(x, _ int) tea.Cmd {
	d := m.resizing.drag
	if d == nil {
		return nil
	}
	if !slices.ContainsFunc(m.columns, func(c column) bool { return c.custom.ID == d.column }) {
		m.resizing.drag = nil // the column has gone
		return nil
	}
	w := d.was // back where it began
	if x != d.x {
		w = max(minWidth, d.from+x-d.x)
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
	m.resizing.pressed = 0 // a press after a drag starts another
	return m.saveWidths()
}

// resizeAction handles an action in resize mode: the border keys resize
// the cursor's column, the column keys move to the next or previous one,
// round the end, and done leaves.
func (m *Model) resizeAction(a keymap.Action, steps int) (tea.Cmd, bool) {
	n := len(m.columns)
	switch a {
	case keymap.ColumnNarrow:
		return m.resize(m.col, -steps), true
	case keymap.ColumnWiden:
		return m.resize(m.col, steps), true
	case keymap.ColumnNarrowMore:
		return m.resize(m.col, -steps*moreCells), true
	case keymap.ColumnWidenMore:
		return m.resize(m.col, steps*moreCells), true
	case keymap.CellRight:
		m.col = (m.col + steps) % n
	case keymap.CellLeft:
		m.col = ((m.col-steps)%n + n) % n
	case keymap.ColumnAutoWidth:
		return m.setWidth(m.columns[m.col], 0), true
	case keymap.ColumnResizeDone:
		m.mode = false
	default:
		return nil, false
	}
	return nil, true
}
