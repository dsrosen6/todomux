// Package table is the Table view type: a view's tasks as rows and its
// columns (Title and the custom columns) as columns, with a cell
// cursor. The user edits cells in place, adds and deletes tasks, and adds,
// renames, deletes and pins columns from the column menu.
//
// The same table, made with [NewCollection], is the collection browser's:
// every task of a collection with a fixed layout (see
// [todo.Service.QueryCollection]). Its tasks and the collection's columns
// change as in any Table, but nothing that would change the view does.
package table

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/connection"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/optionpicker"
	"github.com/dsrosen6/todomux/internal/tui/search"
	"github.com/dsrosen6/todomux/internal/tui/statusedit"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/values"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// Keymap stacks above Canvas and Global: browsing, editing a cell, and
// typing a search, and with tasks selected.
var (
	contexts          = []keymap.Context{keymap.Table, keymap.List, keymap.Widget}
	editingContexts   = []keymap.Context{keymap.Editing, keymap.Table, keymap.List, keymap.Widget}
	searchingContexts = []keymap.Context{keymap.Searching, keymap.Table, keymap.List, keymap.Widget}
	selectingContexts = []keymap.Context{keymap.Selecting, keymap.Table, keymap.List, keymap.Widget}
)

// Model is a Table widget. It implements [widget.Widget].
type Model struct {
	env  widget.Env
	view todo.View
	// collection is the view's collection, as last loaded: new tasks'
	// drafts start with its defaults.
	collection todo.Collection
	// all are the view's custom columns, hidden ones included, as the
	// service ordered them; columns are those shown, Title included.
	all     []todo.ViewColumn
	columns []column
	// tasks are the rows: the view's tasks, or those search leaves of
	// them.
	tasks  []todo.Task
	search search.Search
	// searchCol is the column the cursor was on as the search began, to go
	// back to with its row.
	searchCol key
	hidden    int // tasks the view's filter hid
	loaded    bool
	// last is the view as the service last gave it, with the task changes
	// saved since: what a change lost with the connection goes back to.
	last todo.ViewResult

	// row and col are the cell cursor: indexes into tasks and columns.
	row, col int
	// follow, when set, is the task the cursor moves to when the next
	// result arrives: a task just added. followCol is the same for a
	// column just added.
	follow    todo.TaskID
	followCol todo.ColumnID

	// viewport is the rows' scroll position, as last drawn; rowAt is the
	// row drawn on each body line, or -1; placed is where the columns were
	// drawn, natural their own widths, and bottom the last body line with a
	// row (or the line under the header). Clicks, hovering, paging and
	// resizing use them.
	viewport widget.Viewport
	rowAt    []int
	placed   placement
	natural  []int
	bottom   int
	// scroll is where the columns are scrolled sideways: see [place].
	scroll scrolling
	// hover is the column whose divider is under the mouse, or -1.
	hover int
	// mode is set in resize mode, which resizes the cursor's column.
	mode bool

	// edit is the cell being typed into, if any.
	edit *editor
	// unsaved are cells that couldn't be saved because the connection was
	// lost, to open again once nothing else is open.
	unsaved []*editor
	// menu is the open column menu, if any.
	menu *menu
	// picker is the open option picker, if any.
	picker *picker

	resizing resizing
	// linger keeps tasks just toggled on screen a while after the
	// view's filter drops them.
	linger widget.Linger
	// selection is the tasks selected, if any.
	selection widget.Selection
	// saving is how many edits of several tasks are being saved. What the
	// service has meanwhile is some of them, so results wait until it is 0.
	saving int
	// clicks tells a double click on a title, which opens its task.
	clicks widget.Clicks

	// fixed is set for a collection's fixed view (see [NewCollection]):
	// the table shows QueryCollection's result, and its layout can't
	// change.
	fixed bool
}

var (
	_ widget.Widget        = (*Model)(nil)
	_ widget.Dragger       = (*Model)(nil)
	_ widget.Hoverer       = (*Model)(nil)
	_ widget.Scroller      = (*Model)(nil)
	_ widget.SideScroller  = (*Model)(nil)
	_ widget.PopupScroller = (*Model)(nil)
	_ widget.Selecter      = (*Model)(nil)
	_ search.Searcher      = (*Model)(nil)
	_ widget.Reconfigurer  = (*Model)(nil)
	_ widget.LostText      = savedMsg{}
)

// New returns a Table showing v. Its data loads in Init.
func New(env widget.Env, v todo.View) *Model {
	m := &Model{env: env, view: v, columns: columnsOf(todo.ViewResult{}, env.Dates), hover: -1}
	m.search = search.New(env.Keymap, m.texts)
	return m
}

// texts are what a search of task t reads: the whole value of each column
// shown, as its cell shows it. Checkboxes are left out: they hold no text,
// and an "x" typed would find every ticked one.
func (m *Model) texts(t todo.Task) []string {
	out := make([]string, 0, len(m.columns))
	for _, c := range m.columns {
		if !c.toggled() {
			out = append(out, c.full(t))
		}
	}
	return out
}

// SearchState implements [search.Searcher].
func (m *Model) SearchState() search.State { return m.search.State() }

// RestoreSearch implements [search.Searcher].
func (m *Model) RestoreSearch(s search.State) { m.search.Restore(s) }

// NewCollection returns a Table of every task in the collection with the
// given ID, with the fixed layout of [todo.Service.QueryCollection]:
// tasks, cells and the collection's columns change as in any Table, but
// widths, sorts, the pin, wraps and column order and visibility don't,
// and the keys that would change them say so. Its data loads in Init.
func NewCollection(env widget.Env, id todo.CollectionID) *Model {
	m := New(env, todo.View{Type: todo.ViewTable, Collection: id})
	m.fixed = true
	return m
}

// Collection is the ID of the collection the table shows tasks of.
func (m *Model) Collection() todo.CollectionID { return m.view.Collection }

// ErrFixed is what the collection browser's table says to a key that would
// change its layout.
var ErrFixed = errors.New("The collection browser's layout is fixed: change columns, sorts and widths in a view")

// query returns a command reloading what the table shows. The
// collection browser's table asks to be closed ([widget.CloseMsg]) once
// its collection has gone.
func (m *Model) query() tea.Cmd {
	if !m.fixed {
		return m.env.Query(m.view.ID)
	}
	env, id := m.env, m.view.Collection
	return func() tea.Msg {
		r, err := env.Service.QueryCollection(env.Ctx, id, env.QueryOptions)
		if errors.Is(err, todo.ErrNotFound) {
			return widget.CloseMsg{}
		}
		if err != nil {
			return widget.ErrorMsg{Err: err}
		}
		return widget.ResultMsg{Result: r}
	}
}

// savedMsg reports the end of a change to the service. focus, when set, is
// the task the cursor should land on once the view reloads. tasks are the
// tasks as saved, and edit the cell that was saved, if one was typed.
type savedMsg struct {
	focus todo.TaskID
	tasks []todo.Task
	edit  *editor
	// several is set for an edit of several tasks at once, or the adding of
	// pasted ones.
	several bool
	// left are the pasted lines that weren't added.
	left []todo.TaskLine
	err  error
}

// LostText implements [widget.LostText].
func (s savedMsg) LostText() string {
	if len(s.left) > 0 {
		return todo.JoinTitles(s.left)
	}
	if s.edit == nil || !connection.Lost(s.err) {
		return ""
	}
	if d := s.edit.draft; d != nil {
		return d.task.Title
	}
	return s.edit.field.Value()
}

// Reconfigure implements [widget.Reconfigurer]: the cells show dates and
// the like as env now says.
func (m *Model) Reconfigure(env widget.Env) {
	m.env = env
	if m.loaded {
		m.load(m.last)
	}
	if m.search.Follow(env.Keymap) {
		m.narrow()
	}
}

// Init implements [widget.Widget].
func (m *Model) Init() tea.Cmd { return m.query() }

// Contexts implements [widget.Widget].
func (m *Model) Contexts() []keymap.Context {
	switch {
	case m.menu != nil:
		return m.menu.contexts()
	case m.picker != nil:
		return m.picker.Contexts()
	case m.edit != nil:
		return editingContexts
	case m.mode:
		return []keymap.Context{keymap.ColumnResizing}
	case m.search.Typing():
		return searchingContexts
	case m.selection.On():
		return selectingContexts
	}
	return contexts
}

// Action implements [widget.Widget]. An action it handles shows the
// cursor's row and column again if the table was scrolled away from them.
// A task lingering after its toggle goes once the cursor has left it, as
// does one edited so that the search no longer finds it.
func (m *Model) Action(a keymap.Action, count int) (tea.Cmd, bool) {
	m.leaveLinger()
	cmd, ok := m.action(a, count)
	if ok {
		m.viewport.Follow()
		m.scroll.free = false
	}
	m.leaveLinger()
	m.reopen()
	return cmd, ok
}

// leaveLinger ends the linger once the cursor is off the lingering tasks,
// and likewise drops those the search only kept for the cursor. While tasks
// are selected the cursor moves among them, and they all stay.
func (m *Model) leaveLinger() {
	if m.selection.On() {
		return
	}
	m.tasks, m.row = m.search.Leave(m.tasks, m.row)
	if m.linger.On() {
		if t, ok := m.current(); !ok || !m.linger.Has(t.ID) {
			m.dropLinger()
		}
	}
}

// dropLinger ends the linger, dropping the rows that only the linger kept; the
// cursor stays on its task.
func (m *Model) dropLinger() {
	before, at := m.tasks, m.row
	for _, id := range m.linger.Stop() {
		m.tasks, m.row = m.search.Remove(id, m.tasks, m.row)
	}
	m.row = m.selection.Follow(before, at, m.tasks, m.row)
}

// Selected implements [widget.Selecter].
func (m *Model) Selected() int {
	from, to := m.selection.Rows(m.tasks, m.row)
	return to - from
}

// EndSelection implements [widget.Selecter].
func (m *Model) EndSelection() { m.selection.End() }

// selectingAction handles the actions that do something else while tasks are
// selected. The others, such as moving the cursor, are as ever.
func (m *Model) selectingAction(a keymap.Action) (tea.Cmd, bool) {
	switch {
	case a == keymap.EndSelection, a == keymap.SelectTasks, a == keymap.Cancel:
		m.selection.End()
	case a == keymap.FilterItems:
		m.selection.End()
		return nil, false // and the search starts
	case a == keymap.ToggleCell:
		return m.toggleSelected(), true
	case a.ForOneTask():
		return m.env.NotWhileSelecting(widget.Stack(m)), true
	default:
		return nil, false
	}
	return nil, true
}

// narrow shows the rows the search leaves after a change to it, with the
// cursor's row in view. A search in place that moves the cursor to a match
// moves it to the first cell that matches, and back with its row.
func (m *Model) narrow() {
	m.tasks, m.row = m.search.Narrow(m.tasks, m.row)
	switch m.search.Moved() {
	case search.Began:
		m.searchCol = m.columns[m.col].key()
	case search.ToMatch, search.ToNext:
		m.toMatch()
	case search.Returned:
		m.scroll.free = false
		if i := m.columnIndex(m.searchCol); i >= 0 {
			m.col = i
		}
	}
	m.viewport.Follow()
	m.leaveLinger()
}

// toMatch puts the cursor on the first cell of its row that the search
// matches.
func (m *Model) toMatch() {
	m.scroll.free = false
	t, ok := m.current()
	if !ok {
		return
	}
	for i, c := range m.columns {
		if !c.toggled() && m.search.Finds(c.full(t)) {
			m.col = i
			return
		}
	}
}

// Scroll implements [widget.Scroller].
func (m *Model) Scroll() widget.Scroll { return m.search.Scroll(m.viewport.Scroll()) }

// ScrollTo implements [widget.Scroller].
func (m *Model) ScrollTo(first int) { m.viewport.ScrollTo(first) }

// PopupScroll implements [widget.PopupScroller]: an open picker's options, or
// the column menu's list.
func (m *Model) PopupScroll() (widget.Scroller, widget.Box, bool) {
	var list widget.Scroller
	var box widget.Box
	switch {
	case m.menu != nil:
		list, box = m.menu.list(), m.menu.box
	case m.picker != nil:
		list, box = &m.picker.viewport, m.picker.box
	}
	if list == nil || !list.Scroll().Overflows() {
		return nil, widget.Box{}, false
	}
	box.Y += m.search.Top()
	return list, box, true
}

// SideScroll implements [widget.SideScroller]: the columns,
// in cells.
func (m *Model) SideScroll() widget.Scroll { return m.placed.side }

// ScrollSideTo implements [widget.SideScroller]: the table scrolls to
// the column starting nearest cell first.
func (m *Model) ScrollSideTo(first int) {
	if m.placed.side.Overflows() {
		m.scrollTo(m.placed.nearest(first))
	}
}

// ScrollSide implements [widget.SideScroller]: a whole column in n's
// direction, at most one per wheelInterval each way.
func (m *Model) ScrollSide(n int) {
	if n == 0 || !m.placed.side.Overflows() {
		return
	}
	dir := 1
	if n < 0 {
		dir = -1
	}
	now := time.Now()
	if dir == m.scroll.dir && now.Sub(m.scroll.stepped) < wheelInterval {
		return
	}
	m.scroll.stepped, m.scroll.dir = now, dir
	m.scrollTo(m.scroll.first + dir)
}

// scrollTo shows the columns from column first, within how far
// the table scrolls, leaving the cursor where it is.
func (m *Model) scrollTo(first int) {
	m.scroll.first = max(m.placed.pinned, min(first, m.placed.last))
	m.scroll.free = true
	m.hover = -1 // the dividers moved; the next move finds the one under the mouse
}

func (m *Model) action(a keymap.Action, count int) (tea.Cmd, bool) {
	switch {
	case m.menu != nil:
		return m.menuAction(a, count)
	case m.picker != nil:
		return m.pickerAction(a, count)
	case m.edit != nil:
		return m.editAction(a)
	}
	if m.selection.On() && !m.mode {
		if cmd, ok := m.selectingAction(a); ok {
			return cmd, true
		}
	}
	switch {
	case !m.mode && m.search.Action(a):
		m.narrow()
		return nil, true
	case !m.loaded:
		return nil, false
	case m.mode:
		return m.resizeAction(a, max(1, count))
	}
	steps := max(1, count)
	switch a {
	case keymap.ColumnNarrow, keymap.ColumnWiden, keymap.ColumnAutoWidth, keymap.ColumnResize:
		if m.fixed {
			return widget.ErrorCmd(ErrFixed), true
		}
		if m.view.Locked {
			return widget.ErrorCmd(m.env.ViewLocked(m.view)), true
		}
	}
	switch a {
	case keymap.CellLeft:
		m.col = max(0, m.col-steps)
	case keymap.CellRight:
		m.col = min(len(m.columns)-1, m.col+steps)
	case keymap.FirstColumn:
		m.col = 0
	case keymap.LastColumn:
		m.col = len(m.columns) - 1
	case keymap.NextMatch, keymap.PrevMatch:
		if a == keymap.PrevMatch {
			steps = -steps
		}
		i, ok := m.search.Next(m.tasks, m.row, steps)
		if !ok {
			return widget.ErrorCmd(m.search.NoMatch(m.env.KeyFor(keymap.FilterItems, widget.Stack(m)))), true
		}
		m.row = i
		m.toMatch()
	case keymap.EditCell, keymap.EditAtStart, keymap.EditAtEnd, keymap.ClearEdit:
		return m.editCell(widget.EditAtOf(a)), true
	case keymap.ToggleCell:
		return m.toggle(), true
	case keymap.SelectTasks:
		if t, ok := m.current(); ok {
			m.selection.Start(t, m.view)
		}
	case keymap.OpenTask:
		if t, ok := m.current(); ok {
			return widget.OpenTask(t.ID, m.view.ID), true
		}
	case keymap.OpenLink:
		if t, ok := m.current(); ok {
			return widget.OpenLink(m.columns[m.col].full(t), t, widget.ColumnsOf(m.all)), true
		}
	case keymap.AddTask:
		if m.search.Reveal() {
			m.narrow()
		}
		m.add()
	case keymap.Put, keymap.PutAbove:
		if m.search.Reveal() {
			m.narrow()
		}
		return m.env.Put(m.view, m.tasks, m.row, a == keymap.PutAbove, m.query()), true
	case keymap.ColumnMenu:
		m.menu = newMenu(m.columns[m.col])
		m.menu.fixed = m.fixed
		m.placeMenu()
	case keymap.ColumnNarrow:
		return m.resize(m.col, -steps), true
	case keymap.ColumnWiden:
		return m.resize(m.col, steps), true
	case keymap.ColumnAutoWidth:
		return m.setWidth(m.columns[m.col], 0), true
	case keymap.ColumnResize:
		m.mode = true
	default:
		if op, from, to, ok := widget.Covered(a, count, m.row, len(m.tasks)); ok {
			one := a == keymap.Copy && count <= 1
			if m.selection.On() {
				from, to = m.selection.Rows(m.tasks, m.row)
				one = false
				m.selection.End()
			}
			tasks := widget.Saved(m.tasks[from:to])
			if op == keymap.DeleteTask {
				return m.delete(tasks), true
			}
			return m.copy(tasks, one), true
		}
		i, ok := widget.MoveCursor(a, count, m.row, len(m.tasks), m.viewport.RowsShown())
		m.row = i
		return nil, ok
	}
	return nil, true
}

// current returns the task under the cursor.
func (m *Model) current() (todo.Task, bool) {
	if m.row < 0 || m.row >= len(m.tasks) {
		return todo.Task{}, false
	}
	return m.tasks[m.row], true
}

// index returns the position of the task with the given ID, or -1.
func (m *Model) index(id todo.TaskID) int {
	return slices.IndexFunc(m.tasks, func(t todo.Task) bool { return t.ID == id })
}

// checks is what the view's check needs to read and toggle tasks: the
// view and its columns.
func (m *Model) checks() todo.ViewResult {
	return todo.ViewResult{View: m.view, Collection: m.collection, Columns: m.all}
}

// toggle flips the Checkbox cell under the cursor. On any other cell it
// flips the view's check, as space does in a Checklist, wherever its
// column sits and even when the view hides it; with no check it does
// nothing.
func (m *Model) toggle() tea.Cmd {
	t, ok := m.current()
	if !ok {
		return nil
	}
	if c := m.columns[m.col]; c.toggled() {
		return m.flip(c, t)
	}
	checks := m.checks()
	if p, ok := checks.ToggleCheck(t); ok && values.Changes(t, p) {
		c, _ := checks.CheckColumn()
		return m.toggled(t, c.Column, p)
	}
	return nil
}

// flip toggles Checkbox column c's box in task t.
func (m *Model) flip(c column, t todo.Task) tea.Cmd {
	_, checked := t.Values[c.custom.ID]
	return m.toggled(t, c.custom.Column, todo.CheckPatch(c.custom.ID, !checked))
}

// toggled is [Model.patch] for a toggle: the task lingers if the view's
// filter drops it.
func (m *Model) toggled(t todo.Task, c todo.Column, p todo.TaskPatch) tea.Cmd {
	cmd := m.patch(t, c, p, nil)
	if i := m.index(t.ID); i >= 0 {
		cmd = tea.Batch(m.linger.Start(m.env.Waits, m.env.DoneLinger, m.tasks[i]), cmd)
	}
	return cmd
}

// patch applies p, a change to column c, to t: at once on screen, then
// through the service. e is the cell it was typed in, if it was.
func (m *Model) patch(t todo.Task, c todo.Column, p todo.TaskPatch, e *editor) tea.Cmd {
	if i := m.index(t.ID); i >= 0 {
		m.tasks, m.row = m.search.Replace(m.tasks[i].Apply(p), m.tasks, m.row)
	}
	return m.env.Edit(t, c, p, func(saved todo.Task, err error) tea.Msg {
		return savedMsg{tasks: []todo.Task{saved}, edit: e, err: err}
	})
}

// toggleSelected is [Model.toggle] for the tasks selected: it ticks the
// Checkbox column under the cursor, or else the view's check, in all of them, or
// unticks it if all are ticked.
func (m *Model) toggleSelected() tea.Cmd {
	from, to := m.selection.Rows(m.tasks, m.row)
	tasks := m.tasks[from:to]
	if c := m.columns[m.col]; c.toggled() {
		ticked := func(t todo.Task) bool { return t.Values[c.custom.ID] != nil }
		return m.flipAll(tasks, c.custom.Column, ticked, func(t todo.Task) todo.TaskPatch {
			return todo.CheckPatch(c.custom.ID, !ticked(t))
		})
	}
	checks := m.checks()
	c, ok := checks.CheckColumn()
	if !ok {
		return nil
	}
	return m.flipAll(tasks, c.Column, checks.Checked, func(t todo.Task) todo.TaskPatch {
		p, _ := checks.ToggleCheck(t)
		return p
	})
}

// flipAll flips column c of tasks, some of the rows, as one: it ticks those
// that ticked says aren't, or unticks them all if all are. toggle is the change
// that flips one. They all linger if the view's filter drops them.
func (m *Model) flipAll(tasks []todo.Task, c todo.Column, ticked func(todo.Task) bool, toggle func(todo.Task) todo.TaskPatch) tea.Cmd {
	edits := values.Toggles(widget.Saved(tasks), ticked, toggle)
	if len(edits) == 0 {
		return nil
	}
	flipped := make([]todo.Task, len(edits))
	for i, e := range edits {
		flipped[i] = e.Task.Apply(e.Patch)
	}
	m.tasks, m.row = m.search.ReplaceAll(flipped, m.tasks, m.row)
	m.saving++
	return tea.Batch(m.linger.Start(m.env.Waits, m.env.DoneLinger, flipped...), m.env.EditAll(edits, c, func(saved []todo.Task, err error) tea.Msg {
		return savedMsg{tasks: saved, several: true, err: err}
	}))
}

// copy copies tasks, some of the rows: the cell under the cursor when it is
// one, or their titles.
func (m *Model) copy(tasks []todo.Task, one bool) tea.Cmd {
	switch {
	case len(tasks) == 0:
		return nil
	case !one:
		return widget.CopyTasks(tasks)
	}
	c := m.columns[m.col]
	msg := widget.CopyMsg{Text: c.full(tasks[0]), What: c.name(), Tasks: tasks}
	return func() tea.Msg { return msg }
}

// delete moves tasks, some of the rows, to the Trash, as one. Their rows go
// at once, and come back if the delete fails.
func (m *Model) delete(tasks []todo.Task) tea.Cmd {
	if len(tasks) == 0 {
		return nil
	}
	for _, t := range tasks {
		m.linger.Forget(t.ID)
		m.tasks, m.row = m.search.Remove(t.ID, m.tasks, m.row)
	}
	return m.env.DeleteTasks(tasks, func(err error) tea.Msg { return savedMsg{err: err} })
}

// Text implements [widget.Widget].
func (m *Model) Text(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case m.menu != nil && m.menu.stage == statuses:
		m.menu.viewport.Follow()
		m.menu.status.Text(msg)
	case m.menu != nil && m.menu.naming():
		m.menu.field.Key(msg)
	case m.menu != nil && m.menu.stage == options:
		m.menu.text(msg)
	case m.picker != nil:
		m.picker.viewport.Follow()
		m.picker.Key(msg)
	case m.edit != nil:
		m.edit.field.Key(msg)
	case m.search.Typing():
		m.search.Key(msg)
		m.narrow()
	}
	return nil
}

// OpenField implements [textfield.Owner].
func (m *Model) OpenField() textfield.Editor {
	switch {
	case m.menu != nil && m.menu.stage == statuses:
		return m.menu.status.OpenField()
	case m.menu != nil && m.menu.naming():
		return &m.menu.field
	case m.menu == nil && m.picker == nil && m.edit != nil:
		return &m.edit.field
	}
	return nil
}

// Click implements [widget.Widget]. Clicking a cell moves the cursor to
// it; clicking a checkbox also toggles it, and double-clicking a title
// opens its task. Pressing a divider starts
// dragging it, and pressing it twice makes its column automatic: see
// [Model.pressDivider]. Neither scrolls the table, and a locked view refuses
// both. While the column menu or a picker is open a click moves its cursor to the entry clicked, and a
// double click chooses that; clicks outside it are ignored. So are clicks
// while a cell is being edited, and on the search line; they work on the rows
// while a search is typed. While tasks are selected a click on a cell only moves
// the cursor, which extends the selection. From any cell but a checkbox a drag
// over the rows may follow: see [Model.Drag].
func (m *Model) Click(x, y int) (tea.Cmd, keymap.Action) {
	m.selection.Drop()
	pressed := y
	y -= m.search.Top()
	if m.menu != nil {
		return nil, m.menu.click(x, y)
	}
	if m.picker != nil {
		return nil, m.picker.click(x, y)
	}
	if m.edit != nil || !m.loaded {
		return nil, ""
	}
	if i, ok := m.dividerAt(x, y); ok && !m.fixed {
		if m.view.Locked {
			return widget.ErrorCmd(m.env.ViewLocked(m.view)), ""
		}
		m.scroll.free = true
		return m.pressDivider(i, x), ""
	}
	i, ok := m.rowOf(y)
	if !ok || i >= len(m.tasks) {
		return nil, ""
	}
	col := slices.IndexFunc(m.placed.spans, func(s span) bool { return x >= s.start && x < s.end })
	if col < 0 {
		return nil, ""
	}
	m.row, m.col = i, col
	m.scroll.free = true
	if m.selection.On() {
		m.clicks = widget.Clicks{}
		m.selection.Press(m.tasks[i], pressed)
		return nil, ""
	}
	m.leaveLinger()
	t := m.tasks[m.row]
	switch c := m.columns[col]; {
	case c.toggled():
		m.clicks = widget.Clicks{}
		return m.flip(c, t), ""
	case c.kind != titleColumn:
		m.clicks = widget.Clicks{}
	case m.clicks.Double(t.ID):
		return widget.OpenTask(t.ID, m.view.ID), ""
	}
	if !m.mode && !m.search.Typing() {
		m.selection.Press(t, pressed)
	}
	return nil, ""
}

// dragRows selects the rows from the one pressed to the one on body line y, as
// the mouse is dragged there. The cursor stays in its column.
func (m *Model) dragRows(y int) (cmd tea.Cmd) {
	if m.dragging() {
		m.row, cmd = m.selection.Drag(m.env.Waits, y, m.dragged())
		if m.selection.On() {
			m.clicks = widget.Clicks{} // the press is no half of a double click
		}
	}
	return cmd
}

// dragging ends a drag over the rows if something is open or being typed, and
// reports whether it may go on.
func (m *Model) dragging() bool {
	if m.menu != nil || m.picker != nil || m.edit != nil || m.mode || m.search.Typing() {
		m.selection.Drop()
		return false
	}
	return true
}

// dragged is the rows, for a drag over them.
func (m *Model) dragged() widget.Rows {
	return widget.Rows{Tasks: m.tasks, Cursor: m.row, View: m.view, Top: m.search.Top(), At: m.rowAt, Viewport: &m.viewport}
}

// Update implements [widget.Widget].
func (m *Model) Update(msg tea.Msg) tea.Cmd {
	if cmd, ok := statusedit.Update(msg); ok {
		return cmd
	}
	switch msg := msg.(type) {
	case statusSavedMsg:
		return m.statusSaved(msg)
	case widget.ResultMsg:
		if msg.Result.View.ID == m.view.ID {
			before := m.last.Tasks
			m.last = msg.Result
			if m.saving > 0 {
				return nil // it is read again once they are saved
			}
			m.load(msg.Result)
			m.reopen()
			return m.added(before)
		}
	case widget.LingerMsg:
		if m.linger.Expired(msg) {
			m.dropLinger()
		}
	case widget.DragMsg:
		if m.dragging() {
			var cmd tea.Cmd
			m.row, cmd = m.selection.DragOn(m.env.Waits, msg, m.dragged())
			return cmd
		}
	case todo.Event:
		if msg.Affects(m.view) && m.saving == 0 {
			return m.query()
		}
	case savedMsg:
		if msg.several {
			m.saving = max(0, m.saving-1) // the widget may be newer than the edit
		}
		m.saved(msg.tasks)
		if len(msg.left) > 0 {
			return m.notAdded(msg)
		}
		// Reload whatever happened: on failure, this undoes the change
		// already shown, and nothing lingers.
		if connection.Lost(msg.err) {
			m.lost(msg)
			return tea.Batch(widget.ErrorCmd(msg.err), m.query())
		}
		if msg.err != nil {
			m.linger.Stop()
			return tea.Batch(widget.ErrorCmd(msg.err), m.query())
		}
		m.follow = msg.focus
		if msg.focus != 0 {
			return tea.Batch(m.query(), m.env.SayIfLeftOut(m.view, msg.tasks))
		}
		return m.query()
	case columnSavedMsg:
		return m.columnSaved(msg)
	case widthSavedMsg:
		return m.widthSaved(msg)
	case optionpicker.AddedMsg:
		return m.optionAdded(msg)
	case optionsSavedMsg:
		return m.optionsSaved(msg)
	case widget.PutShownMsg:
		r, ok := msg.Result.(widget.ResultMsg)
		if !ok {
			return func() tea.Msg { return msg.Result }
		}
		m.follow = msg.First(r.Result.Tasks)
		return tea.Batch(m.Update(r), msg.SayIfLeftOut(r.Result))
	case pastedMsg:
		e := msg.edit
		if m.edit != e { // it was saved, or gave way to another, meanwhile
			e = m.newEditor(m.row+1, false)
		}
		return m.addPasted(e, msg.lines)
	case tea.PasteMsg:
		switch {
		case m.menu != nil && m.menu.stage == statuses:
			m.menu.viewport.Follow()
			m.menu.status.Paste(msg.Content)
		case m.menu != nil && m.menu.naming():
			m.menu.field.Paste(msg.Content)
		case m.menu != nil && m.menu.stage == options:
			m.menu.paste(msg.Content)
		case m.picker != nil:
			m.picker.viewport.Follow()
			m.picker.Paste(msg.Content)
		case m.edit != nil:
			return m.paste(msg.Content)
		case m.search.Typing():
			m.search.Paste(msg.Content)
			m.narrow()
		}
	}
	return nil
}

// load shows a fresh result. The cursor stays on the task and column it
// was on (or moves to those being followed); if one has gone, the cursor
// keeps its place. See [search.Search.Load] for what a search does to
// this.
//
// With a remote service, a task with a cell being typed into keeps its
// row even if the view no longer has it: it may have gone during an outage
// the user was typing through.
func (m *Model) load(r todo.ViewResult) {
	wantCol := m.columns[m.col].key()
	editCol := key{}
	if m.edit != nil {
		editCol = m.columns[m.edit.col].key()
	}

	m.selection.EndIfChanged(r.View)
	if r.View.Locked {
		m.mode, m.resizing.drag = false, nil // locked elsewhere meanwhile
	}
	if m.resizing.busy() {
		r.View = m.keepWidths(r)
	}
	// Edits shown before they are saved change the rows, not the result.
	tasks := m.linger.Keep(slices.Clone(r.Tasks), m.search.Index)
	if m.env.Remote {
		for _, e := range append(slices.Clone(m.unsaved), m.edit) {
			if e != nil && e.draft == nil && e.dirty() {
				tasks = m.search.Keep(e.task, tasks)
			}
		}
	}
	m.view, m.collection, m.hidden, m.loaded = r.View, r.Collection, r.Hidden, true
	m.all, m.columns = r.Columns, columnsOf(r, m.env.Dates)
	var open todo.TaskID
	switch {
	case m.edit != nil:
		open = m.edit.task
	case m.picker != nil:
		open = m.picker.task
	}
	if m.selection.On() {
		m.follow = 0 // it would select what lies between
	}
	before, at := m.tasks, m.row
	m.tasks, m.row = m.search.Load(tasks, m.tasks, m.row, m.follow, open)
	m.row = m.selection.Follow(before, at, m.tasks, m.row)
	m.follow = 0
	m.col = max(0, min(m.col, len(m.columns)-1))
	if i := m.columnIndex(wantCol); i >= 0 {
		m.col = i
	}
	if m.followCol != 0 {
		if i := slices.IndexFunc(m.columns, func(c column) bool { return c.kind == customColumn && c.custom.ID == m.followCol }); i >= 0 {
			m.col = i
		}
		m.followCol = 0
	}

	if m.edit != nil && m.edit.draft != nil && m.edit.draft.after {
		m.edit.draft.at = min(m.row+1, len(m.tasks))
	}
	if m.edit != nil {
		i := m.columnIndex(editCol)
		if i < 0 || (m.edit.draft == nil && m.index(m.edit.task) < 0) {
			m.edit = nil // the cell being edited has gone
		} else {
			m.edit.col = i
		}
	}
	if m.menu != nil {
		m.reloadMenu()
	}
	if m.picker != nil {
		m.reloadPicker()
	}
}

// columnIndex returns the position of the column with key k, or -1.
func (m *Model) columnIndex(k key) int {
	return slices.IndexFunc(m.columns, func(c column) bool { return c.key() == k })
}

// Title implements [widget.Widget]. In resize mode it names the column
// being resized.
func (m *Model) Title() widget.Title {
	t := widget.Title{Name: m.view.Name, Locked: m.view.Locked}
	if m.loaded {
		t.Detail = m.search.Count(m.linger.Kept())
	}
	if m.mode && m.col < len(m.columns) {
		t.Mode = "resizing " + m.columns[m.col].name()
	}
	return t
}

// HintLabel implements [widget.HintLabeler]: while a new task's draft is
// open, saving opens the next task, the next-cell key only moves along
// the draft, and cancelling stops adding. Resizing is said briefly, the
// column under the cursor being the one resized, and in resize mode the
// column keys move to another column to resize.
func (m *Model) HintLabel(a keymap.Action) string {
	if m.menu == nil && m.picker != nil {
		return m.picker.HintLabel(a)
	}
	if m.selection.On() && m.menu == nil && !m.mode {
		if a == keymap.ToggleCell {
			return "toggle " + m.toggles()
		}
		if l := widget.SelectingHint(a); l != "" {
			return l
		}
	}
	if l := m.search.HintLabel(a); l != "" && m.menu == nil && m.edit == nil && !m.mode {
		return l
	}
	if m.menu != nil {
		return m.menu.hintLabel(a)
	}
	switch a {
	case keymap.ColumnNarrow:
		return "narrow"
	case keymap.ColumnWiden:
		return "widen"
	case keymap.ColumnResizeDone:
		return "done"
	}
	if m.mode {
		switch a {
		case keymap.CellRight:
			return "next column"
		case keymap.CellLeft:
			return "previous column"
		}
	}
	adding := m.menu == nil && m.edit != nil && m.edit.draft != nil
	if adding && len(m.edit.draft.lines) > 0 {
		if l := widget.PendingHint(a, len(m.edit.draft.lines)); l != "" {
			return l
		}
	}
	if adding && a == keymap.SaveEditNext {
		return "next cell"
	}
	return widget.AddingHint(a, adding)
}

// toggles names what space toggles with the cursor where it is, "" when that is
// nothing.
func (m *Model) toggles() string {
	if c := m.columns[m.col]; c.toggled() {
		return c.name()
	}
	return m.checks().CheckLabel()
}

// Hints implements [widget.Widget].
func (m *Model) Hints() []keymap.Action {
	switch {
	case m.menu != nil:
		return m.menu.hints()
	case m.picker != nil:
		return m.picker.Hints()
	case m.edit != nil:
		if m.edit.draft != nil && len(m.edit.draft.lines) > 0 {
			return []keymap.Action{keymap.SaveEdit, keymap.LeaveEdit, keymap.CancelEdit}
		}
		if m.edit.draft != nil {
			return []keymap.Action{keymap.SaveEdit, keymap.SaveEditNext, keymap.LeaveEdit, keymap.CancelEdit}
		}
		return []keymap.Action{keymap.SaveEdit, keymap.SaveEditNext, keymap.CancelEdit}
	case m.mode:
		return []keymap.Action{keymap.ColumnNarrow, keymap.ColumnWiden, keymap.CellRight, keymap.ColumnAutoWidth, keymap.ColumnResizeDone}
	case m.search.Typing():
		return m.search.TypingHints()
	case m.selection.On() && m.toggles() != "":
		return []keymap.Action{keymap.ToggleCell, keymap.DeleteTask, keymap.EndSelection, keymap.Copy}
	case m.selection.On():
		return []keymap.Action{keymap.DeleteTask, keymap.EndSelection, keymap.Copy}
	case m.fixed && len(m.tasks) > 0:
		return m.search.Hints([]keymap.Action{keymap.EditCell, keymap.AddTask, keymap.OpenTask, keymap.DeleteTask, keymap.ColumnMenu})
	case m.fixed:
		return m.search.Hints([]keymap.Action{keymap.AddTask, keymap.ColumnMenu})
	case len(m.tasks) > 0:
		return m.search.Hints([]keymap.Action{keymap.EditCell, keymap.AddTask, keymap.ColumnMenu, keymap.OpenTask, keymap.ColumnNarrow, keymap.ColumnWiden})
	}
	return m.search.Hints([]keymap.Action{keymap.AddTask, keymap.ColumnMenu, keymap.ColumnNarrow, keymap.ColumnWiden})
}

// editor is a cell being typed into, of a task or of the draft of a new
// one.
type editor struct {
	field textfield.Field
	col   int // index into columns
	// task is the task being edited; draft is set instead for a new task.
	task  todo.TaskID
	draft *draft
	// start is the text the field opened with. key is the column's, set
	// when the cell is saved, to find it again if it must open once more.
	start string
	key   key
}

// dirty reports whether there is typed text to lose.
func (e *editor) dirty() bool {
	return e.field.Value() != e.start || e.draft != nil && (e.draft.task.Title != "" || len(e.draft.lines) > 0)
}

// draft is a new task being filled in. It is created when the user saves
// its last cell; until then it is drawn at row at.
type draft struct {
	task todo.Task
	at   int
	// after is set on the draft opened by creating the one before it: it
	// stays just below the task the cursor follows.
	after bool
	// maybe is set when the task may have been created, the connection
	// having been lost.
	maybe bool
	// with is the last task added before that one as one, 0 for none.
	with todo.TaskID
	// lines are pasted lines that couldn't be added, on the draft whose title is
	// the first of them: saving that adds them all.
	lines []todo.TaskLine
}

// newDraft returns the draft of a new task at row at, starting with the
// collection's defaults, resolved now, as the service would resolve them,
// and over them the values the view's filter gives it (see
// [todo.Filter.NewTaskValues]).
func (m *Model) newDraft(at int, after bool) *draft {
	now, weekStart := time.Now(), m.env.QueryOptions.WeekStart
	t := todo.Task{CollectionID: m.view.Collection, Values: m.collection.ResolveDefaults(now, weekStart)}
	t = t.Apply(todo.TaskPatch{Set: m.view.Filter.NewTaskValues(m.all, now, weekStart)})
	return &draft{task: t, at: at, after: after}
}

// add starts a new task below the cursor, typing its title.
func (m *Model) add() {
	at := 0
	if len(m.tasks) > 0 {
		at = m.row + 1
	}
	m.col = titleIndex(m.columns)
	m.edit = m.newEditor(at, false)
}

// newEditor returns the title field of a [Model.newDraft].
func (m *Model) newEditor(at int, after bool) *editor {
	return &editor{col: titleIndex(m.columns), draft: m.newDraft(at, after)}
}

// editCell starts editing the cell under the cursor: typing for Title,
// Text, Number and Date cells, in a field that opens as at says, toggling for checkboxes, and an option
// picker for Select and Multi-select cells. A Text value of several
// lines opens the task page to edit it there, keeping its lines. Created
// and Updated cells can't be edited.
func (m *Model) editCell(at widget.EditAt) tea.Cmd {
	t, ok := m.current()
	if !ok {
		return nil
	}
	c := m.columns[m.col]
	switch {
	case c.stamp():
		return widget.ErrorCmd(fmt.Errorf("%s can't be edited: todomux keeps it as tasks change", c.name()))
	case c.toggled():
		return m.flip(c, t)
	case c.lines(t):
		return func() tea.Msg { return widget.OpenTaskMsg{Task: t.ID, View: m.view.ID, Edit: c.custom.ID, At: at} }
	case c.typed():
		m.edit = &editor{field: textfield.Open(c.full(t), at), col: m.col, task: t.ID, start: c.full(t)}
	case c.picked():
		m.picker = newPicker(c, m.col, t)
	}
	return nil
}

// editing returns the task whose cell is being edited: the draft, or a
// task in the table.
func (m *Model) editing() (todo.Task, bool) {
	if m.edit.draft != nil {
		return m.edit.draft.task, true
	}
	i := m.index(m.edit.task)
	if i < 0 {
		return todo.Task{}, false
	}
	return m.tasks[i], true
}

// editAction handles an action while a cell is being edited.
func (m *Model) editAction(a keymap.Action) (tea.Cmd, bool) {
	switch a {
	case keymap.SaveEdit:
		return m.save(closeEdit), true
	case keymap.SaveEditNext:
		return m.save(nextCell), true
	case keymap.LeaveEdit:
		return m.save(leaveEdit), true
	case keymap.CancelEdit:
		id := m.edit.task
		m.edit = nil // a draft is discarded with it
		if m.env.Remote && id != 0 && !slices.ContainsFunc(m.last.Tasks, func(t todo.Task) bool { return t.ID == id }) {
			return m.query(), true // only the field kept its row
		}
	case keymap.DeleteWord, keymap.DeleteToStart:
		m.edit.field.Delete(a)
	default:
		return nil, false
	}
	return nil, true
}

// after is what follows saving a cell.
type after int

const (
	// closeEdit ends editing, or opens the next task's draft after one.
	closeEdit after = iota
	// nextCell edits the next cell to the right that takes typing; when
	// there is none it is closeEdit.
	nextCell
	// leaveEdit ends editing, a draft's too. An empty title leaves the one
	// there was.
	leaveEdit
)

// save stores the cell being edited and goes on as then says. A draft is created when editing ends, and
// the next task's draft opens below it, so the user can add task after
// task; a draft with an empty title is discarded instead, which stops
// adding. A draft with pasted lines waiting adds them all, less its own if that
// is empty.
//
// A value that doesn't parse, or an empty title for an existing task,
// leaves the field open and says so.
func (m *Model) save(then after) tea.Cmd {
	e := m.edit
	t, ok := m.editing()
	if !ok {
		m.edit = nil // the task has gone
		return nil
	}
	if e.draft != nil && len(e.draft.lines) > 0 {
		m.edit = nil
		lines := slices.Clone(e.draft.lines)
		lines[0].Title = strings.TrimSpace(e.field.Value())
		if lines[0].Title == "" {
			lines = lines[1:]
		}
		return m.createAll(e, lines)
	}
	c := m.columns[e.col]
	e.key = c.key()
	p, err := m.cellPatch(c, t, e.field.Value())
	if err != nil {
		return widget.ErrorCmd(err)
	}
	if e.draft == nil && p.Title != nil && *p.Title == "" {
		if then == leaveEdit {
			m.edit = nil
			return nil
		}
		return widget.EmptyCmd(c.name())
	}

	var cmd tea.Cmd
	if e.draft != nil {
		e.draft.task = t.Apply(p)
	} else if values.Changes(t, p) {
		cmd = m.patch(t, c.custom.Column, p, e)
		t = t.Apply(p)
	}

	if then == nextCell {
		for i := e.col + 1; i < len(m.columns); i++ {
			// A value of several lines is edited on the task page: the
			// next cell skips it.
			if c := m.columns[i]; c.typed() && !c.lines(t) {
				m.col = i
				m.edit = &editor{field: textfield.New(c.full(t)), col: i, task: e.task, draft: e.draft, start: c.full(t)}
				return cmd
			}
		}
	}
	m.edit = nil
	if e.draft != nil {
		cmd := m.create(e)
		if cmd != nil && then != leaveEdit {
			m.col = titleIndex(m.columns)
			m.edit = m.newEditor(m.row+1, true)
		}
		return cmd
	}
	return cmd
}

// cellPatch is the change that typing s into column c's cell makes to t.
func (m *Model) cellPatch(c column, t todo.Task, s string) (todo.TaskPatch, error) {
	if c.kind == titleColumn {
		return todo.TaskPatch{Title: new(strings.TrimSpace(s))}, nil
	}
	v, err := values.Parse(c.custom.Column, s, c.dates, time.Now(), m.env.QueryOptions.WeekStart)
	if err != nil {
		return todo.TaskPatch{}, err
	}
	return values.Patch(c.custom.ID, v), nil
}

// create adds the task drafted in e. The cursor follows it to wherever
// the view puts it.
func (m *Model) create(e *editor) tea.Cmd {
	d := e.draft
	if d.task.Title == "" {
		return nil
	}
	return m.env.Add(m.insert(d.at, d.task), func(created todo.Task, err error) tea.Msg {
		return savedMsg{focus: created.ID, tasks: []todo.Task{created}, edit: e, err: err}
	})
}

// insert shows the drafted task at row at, with the cursor on it, and returns
// it as the service is to add it.
func (m *Model) insert(at int, drafted todo.Task) todo.Task {
	m.tasks, m.row = m.search.Insert(at, drafted)
	// The task is created as drafted: a column whose default was cleared,
	// by the user or the view's filter, is sent empty, so that the service doesn't apply it again, and a
	// value of a column deleted meanwhile is dropped.
	t := drafted
	t.Values = map[todo.ColumnID]todo.Value{}
	for _, c := range m.all {
		if v, ok := drafted.Values[c.ID]; ok {
			t.Values[c.ID] = v
		} else if _, ok := m.collection.Defaults[c.ID]; ok {
			t.Values[c.ID] = nil
		}
	}
	return t
}
