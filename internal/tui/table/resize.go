package table

import (
	"errors"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/connection"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// Resizing columns, with keys, in resize mode or by dragging a divider.
// Every way moves the column's right border: the columns after it shift.
// A pinned column resizes from the width it is drawn at, and past half the
// body takes room from the other pinned columns (see [pinnedWidths]), so
// there the border before it moves instead.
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
	// For a pinned column, at is its place in the pinned run, pinned the
	// run's widths as drawn when the drag began and pinnedWas the widths
	// the view set them; full is set once the footer has said the run
	// can't grow.
	at                int
	pinned, pinnedWas []int
	full              bool
}

// widthSavedMsg reports the end of a width save: view is the view as
// saved.
type widthSavedMsg struct {
	view todo.View
	err  error
}

// ErrPinnedFull is what the table says when a pinned column can't widen:
// the pinned columns take half the width, and the others are as narrow as
// they go.
var ErrPinnedFull = errors.New("Pinned columns are at half the width")

// resize changes the width of column i by delta cells, from its own
// width, automatic or not, or from the width it is drawn at when it is
// pinned and shown (see [Model.resizePinned]); it is no narrower than a
// checkbox.
func (m *Model) resize(i, delta int) tea.Cmd {
	if i >= len(m.natural) {
		return nil // not drawn yet
	}
	if i <= m.placed.edge {
		return m.resizePinned(i, m.placed.widths[i]+delta)
	}
	return m.setWidth(m.columns[i], max(minWidth, m.natural[i]+delta))
}

// pinnedWidths returns the widths the pinned columns shown would take
// with column i at w cells: when they would take more than half the body,
// the widest of the others gives up room first, down to minPinned, and
// then w is cut to what is left. from are their widths as drawn, and full
// is set when w was cut.
func pinnedWidths(from []int, i, w, width int) (run []int, full bool) {
	run = slices.Clone(from)
	run[i] = max(minWidth, w)
	if left := shrinkWidest(run, sum(run)-pinnedRoom(width, len(run)), i); left > 0 {
		run[i] = max(minWidth, run[i]-left)
		full = true
	}
	return run, full
}

// resizePinned sets pinned column i to w cells, taking room from the
// other pinned columns as [pinnedWidths] says, and saves the widths of
// each one that changed; when it can't widen as far as asked the footer
// says so.
func (m *Model) resizePinned(i, w int) tea.Cmd {
	p := m.placed
	run, full := pinnedWidths(p.widths[:p.edge+1], i, w, p.width)
	var said tea.Cmd
	if full {
		said = widget.ErrorCmd(ErrPinnedFull)
	}
	changed := false
	for j, rw := range run {
		id := m.columns[j].custom.ID
		if (j == i || rw != p.widths[j]) && m.view.Width(id) != rw {
			m.view, changed = m.withWidth(m.view, id, rw), true
		}
	}
	if !changed {
		return said
	}
	return tea.Batch(said, m.saveWidths())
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
	m.selection.End() // the view has changed
	if m.resizing.saving {
		m.resizing.unsaved = true
		return nil
	}
	m.resizing.saving, m.resizing.unsaved = true, false
	v, env := m.view, m.env
	return env.Saving(func() (tea.Msg, error) {
		v, err := env.Service.SaveView(env.Ctx, v)
		return widthSavedMsg{view: v, err: err}, err
	})
}

// widthSaved sends the next save, if the widths changed meanwhile, or
// reloads the view.
func (m *Model) widthSaved(msg widthSavedMsg) tea.Cmd {
	m.resizing.saving = false
	if msg.err != nil {
		m.resizing.unsaved = false
		if connection.Lost(msg.err) && m.loaded {
			m.load(m.last) // the widths last read
		}
		return tea.Batch(widget.ErrorCmd(msg.err), m.query())
	}
	m.last.View = msg.view
	if m.resizing.unsaved && m.resizing.drag == nil {
		return m.saveWidths()
	}
	return m.query()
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
	if i, ok := m.dividerAt(x, y-m.search.Top()); ok && m.resizing.drag == nil && !m.fixed && !m.view.Locked {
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
	d := &drag{column: id, from: m.placed.widths[i], was: m.view.Width(id), x: x, at: i}
	if i <= m.placed.edge {
		d.pinned = slices.Clone(m.placed.widths[:m.placed.edge+1])
		for _, c := range m.columns[:len(d.pinned)] {
			d.pinnedWas = append(d.pinnedWas, m.view.Width(c.custom.ID))
		}
	}
	m.resizing.drag = d
	return nil
}

// Drag implements [widget.Dragger]: dragging from a row selects tasks (see
// [Model.dragRows]), and dragging a divider moves it with the
// mouse, changing the width of the column to its left by as many cells as
// the mouse moved from where the drag began. The table doesn't scroll
// meanwhile, so the divider stays under the mouse.
func (m *Model) Drag(x, y int) tea.Cmd {
	d := m.resizing.drag
	if d == nil {
		return m.dragRows(y)
	}
	if !slices.ContainsFunc(m.columns, func(c column) bool { return c.custom.ID == d.column }) {
		m.resizing.drag = nil // the column has gone
		return nil
	}
	if d.pinned != nil {
		return m.dragPinned(d, x)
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

// dragPinned is [Model.Drag] for a pinned column: room it takes past half
// the body comes from the other pinned columns, as with keys (see
// [pinnedWidths]), and each of them drawn as it was when the drag began
// is set back as the view had it.
func (m *Model) dragPinned(d *drag, x int) tea.Cmd {
	if len(m.columns) < len(d.pinned) || m.columns[d.at].custom.ID != d.column {
		m.resizing.drag = nil // the columns have changed
		return nil
	}
	run, full := slices.Clone(d.pinnedWas), false
	if x != d.x {
		run, full = pinnedWidths(d.pinned, d.at, d.from+x-d.x, m.placed.width)
		for j := range run {
			if run[j] == d.pinned[j] {
				run[j] = d.pinnedWas[j]
			}
		}
	}
	for j, w := range run {
		if id := m.columns[j].custom.ID; m.view.Width(id) != w {
			m.view = m.withWidth(m.view, id, w)
			d.moved = true
		}
	}
	if full && !d.full {
		d.full = true
		return widget.ErrorCmd(ErrPinnedFull)
	}
	return nil
}

// Release implements [widget.Dragger]: the end of a divider's drag saves the
// column's new width, and the end of one over rows leaves them selected.
func (m *Model) Release() tea.Cmd {
	m.selection.Drop()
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
