// Package checklist is the Checklist view type: a view's tasks as rows
// with a title, which the user adds, edits and deletes in place. When the
// view has a check (see [todo.Check]), each row has a box beside its
// title showing the check, which the user ticks off.
package checklist

import (
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/connection"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/search"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/values"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// Keymap stacks above Canvas and Global: browsing, editing a title, and
// typing a search, and with tasks selected.
var (
	contexts          = []keymap.Context{keymap.Checklist, keymap.List, keymap.Widget}
	editingContexts   = []keymap.Context{keymap.Editing, keymap.Checklist, keymap.List, keymap.Widget}
	searchingContexts = []keymap.Context{keymap.Searching, keymap.Checklist, keymap.List, keymap.Widget}
	selectingContexts = []keymap.Context{keymap.Selecting, keymap.Checklist, keymap.List, keymap.Widget}
)

// Row layout: a one-cell margin (the unfocused cursor marker), the box
// and a space when the view has a check, then the title.
const (
	boxStart = 1
	boxEnd   = 4 // exclusive
)

// Model is a Checklist widget. It implements [widget.Widget].
type Model struct {
	env  widget.Env
	view todo.View
	// columns are the view's columns, as its last result gave them: the
	// check is one of them.
	columns []todo.ViewColumn
	// collection is the view's collection, as last loaded: its defaults
	// decide what unticking a Status check sets.
	collection todo.Collection
	// tasks are the rows: the view's tasks, or those search leaves of
	// them.
	tasks  []todo.Task
	search search.Search
	hidden int // tasks the view's filter hid
	loaded bool
	// last is the view as the service last gave it, with the changes
	// saved since: what a change lost with the connection goes back to.
	last todo.ViewResult

	cursor int // index into tasks
	// follow, when set, is the task the cursor moves to when the next
	// result arrives: a task just added.
	follow todo.TaskID

	// viewport is the scroll position, and rowAt the row drawn on each
	// body line, as last drawn, which clicks use.
	viewport widget.Viewport
	rowAt    []int

	// edit is the open title field, if any.
	edit *editor
	// unsaved are titles that couldn't be saved because the connection
	// was lost, to open again once nothing else is being typed.
	unsaved []*editor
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
}

// editor is a title being typed: a new task's or an existing one's.
type editor struct {
	field textfield.Field
	// task is the task being renamed, or 0 for a new task.
	task todo.TaskID
	// at is where a new task's row is drawn: the index in tasks it is
	// inserted before.
	at int
	// after is set on the draft opened by saving the one before it: it
	// stays just below the task the cursor follows.
	after bool
	// start is the title the field opened with.
	start string
	// maybe is set on a draft whose task may have been created, when the
	// connection was lost.
	maybe bool
	// with is the last task added before that one as one, 0 for none.
	with todo.TaskID
	// lines are pasted lines that couldn't be added, on the draft that holds
	// the first of them: saving it adds them all.
	lines []todo.TaskLine
}

// dirty reports whether there is typed text to lose.
func (e *editor) dirty() bool { return e.field.Value() != e.start || len(e.lines) > 0 }

var (
	_ widget.Widget   = (*Model)(nil)
	_ widget.Scroller = (*Model)(nil)
	_ widget.Selecter = (*Model)(nil)
	_ widget.Dragger  = (*Model)(nil)
	_ search.Searcher = (*Model)(nil)

	_ widget.Reconfigurer = (*Model)(nil)
	_ widget.LostText     = savedMsg{}
)

// New returns a Checklist showing v. Its data loads in Init.
func New(env widget.Env, v todo.View) *Model {
	return &Model{env: env, view: v, search: search.New(env.Keymap, func(t todo.Task) []string { return []string{t.Title} })}
}

// SearchState implements [search.Searcher].
func (m *Model) SearchState() search.State { return m.search.State() }

// RestoreSearch implements [search.Searcher].
func (m *Model) RestoreSearch(s search.State) { m.search.Restore(s) }

// Reconfigure implements [widget.Reconfigurer].
func (m *Model) Reconfigure(env widget.Env) {
	m.env = env
	if m.search.Follow(env.Keymap) {
		m.narrow()
	}
}

// savedMsg reports the end of a change to the service. focus, when set, is
// the task the cursor should land on once the view reloads. tasks are the
// tasks as saved, and edit the field whose title was saved, if any.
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

// pastedMsg is the answer that the pasted lines are to be added, more of them
// than are without asking. edit is the draft they were pasted in.
type pastedMsg struct {
	edit  *editor
	lines []todo.TaskLine
}

// LostText implements [widget.LostText].
func (s savedMsg) LostText() string {
	if len(s.left) > 0 {
		return todo.JoinTitles(s.left)
	}
	if s.edit == nil || !connection.Lost(s.err) {
		return ""
	}
	return s.edit.field.Value()
}

// Init implements [widget.Widget].
func (m *Model) Init() tea.Cmd { return m.env.Query(m.view.ID) }

// Contexts implements [widget.Widget].
func (m *Model) Contexts() []keymap.Context {
	if m.edit != nil {
		return editingContexts
	}
	if m.search.Typing() {
		return searchingContexts
	}
	if m.selection.On() {
		return selectingContexts
	}
	return contexts
}

// Action implements [widget.Widget]. An action it handles shows the
// cursor row again if the list was scrolled away from it. A task
// lingering after its toggle goes once the cursor has left it, as does one
// edited so that the search no longer finds it.
func (m *Model) Action(a keymap.Action, count int) (tea.Cmd, bool) {
	m.leaveLinger()
	cmd, ok := m.action(a, count)
	if ok {
		m.viewport.Follow()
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
	m.tasks, m.cursor = m.search.Leave(m.tasks, m.cursor)
	if m.linger.On() {
		if t, ok := m.current(); !ok || !m.linger.Has(t.ID) {
			m.dropLinger()
		}
	}
}

// dropLinger ends the linger, dropping the rows that only the linger kept; the
// cursor stays on its task.
func (m *Model) dropLinger() {
	before, at := m.tasks, m.cursor
	for _, id := range m.linger.Stop() {
		m.tasks, m.cursor = m.search.Remove(id, m.tasks, m.cursor)
	}
	m.cursor = m.selection.Follow(before, at, m.tasks, m.cursor)
}

// Selected implements [widget.Selecter].
func (m *Model) Selected() int {
	from, to := m.selection.Rows(m.tasks, m.cursor)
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
	case a == keymap.ToggleCheck:
		return m.toggleSelected(), true
	case a.ForOneTask():
		return m.env.NotWhileSelecting(widget.Stack(m)), true
	default:
		return nil, false
	}
	return nil, true
}

// narrow shows the rows the search leaves after a change to it, with the
// cursor in view.
func (m *Model) narrow() {
	m.tasks, m.cursor = m.search.Narrow(m.tasks, m.cursor)
	m.viewport.Follow()
	m.leaveLinger()
}

// Scroll implements [widget.Scroller].
func (m *Model) Scroll() widget.Scroll { return m.search.Scroll(m.viewport.Scroll()) }

// ScrollTo implements [widget.Scroller].
func (m *Model) ScrollTo(first int) { m.viewport.ScrollTo(first) }

func (m *Model) action(a keymap.Action, count int) (tea.Cmd, bool) {
	if m.edit != nil {
		return m.editAction(a)
	}
	if m.selection.On() {
		if cmd, ok := m.selectingAction(a); ok {
			return cmd, true
		}
	}
	if m.search.Action(a) {
		m.narrow()
		return nil, true
	}
	if !m.loaded {
		return nil, false
	}
	steps := max(1, count)
	switch a {
	case keymap.NextMatch, keymap.PrevMatch:
		if a == keymap.PrevMatch {
			steps = -steps
		}
		i, ok := m.search.Next(m.tasks, m.cursor, steps)
		if !ok {
			return widget.ErrorCmd(m.search.NoMatch(m.env.KeyFor(keymap.FilterItems, widget.Stack(m)))), true
		}
		m.cursor = i
	case keymap.AddTask:
		if m.search.Reveal() {
			m.narrow()
		}
		at := 0
		if len(m.tasks) > 0 {
			at = m.cursor + 1
		}
		m.edit = &editor{at: at}
	case keymap.EditTask, keymap.EditAtStart, keymap.EditAtEnd, keymap.ClearEdit:
		if t, ok := m.current(); ok && t.ID != 0 {
			m.edit = &editor{field: textfield.Open(t.Title, widget.EditAtOf(a)), task: t.ID, start: t.Title}
		}
	case keymap.ToggleCheck:
		return m.toggle(), true
	case keymap.SelectTasks:
		if t, ok := m.current(); ok {
			m.selection.Start(t, m.view)
		}
	case keymap.OpenTask:
		if t, ok := m.current(); ok && t.ID != 0 {
			return widget.OpenTask(t.ID, m.view.ID), true
		}
	case keymap.OpenLink:
		if t, ok := m.current(); ok {
			return widget.OpenLink(t.Title, t, widget.ColumnsOf(m.columns)), true
		}
	case keymap.Put, keymap.PutAbove:
		if m.search.Reveal() {
			m.narrow()
		}
		return m.env.Put(m.view, m.tasks, m.cursor, a == keymap.PutAbove, m.env.Query(m.view.ID)), true
	default:
		if op, from, to, ok := widget.Covered(a, count, m.cursor, len(m.tasks)); ok {
			one := a == keymap.Copy && count <= 1
			if m.selection.On() {
				from, to = m.selection.Rows(m.tasks, m.cursor)
				one = false
				m.selection.End()
			}
			tasks := widget.Saved(m.tasks[from:to])
			if op == keymap.DeleteTask {
				return m.delete(tasks), true
			}
			return m.copy(tasks, one), true
		}
		i, ok := widget.MoveCursor(a, count, m.cursor, len(m.tasks), m.viewport.RowsShown())
		m.cursor = i
		return nil, ok
	}
	return nil, true
}

// current returns the task under the cursor.
func (m *Model) current() (todo.Task, bool) {
	if m.cursor < 0 || m.cursor >= len(m.tasks) {
		return todo.Task{}, false
	}
	return m.tasks[m.cursor], true
}

// editAction handles an action while a title field is open.
func (m *Model) editAction(a keymap.Action) (tea.Cmd, bool) {
	switch a {
	case keymap.SaveEdit, keymap.SaveEditNext:
		return m.save(false), true
	case keymap.LeaveEdit:
		return m.save(true), true
	case keymap.CancelEdit:
		id := m.edit.task
		m.edit = nil
		if m.env.Remote && id != 0 && index(m.last.Tasks, id) < 0 {
			return m.env.Query(m.view.ID), true // only the field kept its row
		}
	case keymap.DeleteWord, keymap.DeleteToStart:
		m.edit.field.Delete(a)
	default:
		return nil, false
	}
	return nil, true
}

// save stores the open field's title. Saving a new task opens the next
// one's draft below it, so the user can add task after task; saving an
// empty draft discards it and stops adding. An existing task can't be
// given an empty title, so the field stays open and says so; an unchanged
// title just closes it. A draft with pasted lines waiting adds them all, less
// its own if that is empty, and closes. With leave, the field always closes: no draft opens, and an
// empty title leaves the one there was.
func (m *Model) save(leave bool) tea.Cmd {
	e := m.edit
	title := strings.TrimSpace(e.field.Value())
	if len(e.lines) > 0 {
		m.edit = nil
		lines := slices.Clone(e.lines)
		lines[0].Title = title
		if title == "" {
			lines = lines[1:]
		}
		return m.createAll(e, lines)
	}
	if e.task == 0 {
		m.edit = nil
		if title == "" {
			return nil
		}
		cmd := m.create(title, e)
		if !leave {
			m.edit = &editor{at: m.cursor + 1, after: true}
		}
		return cmd
	}
	i := m.index(e.task)
	switch {
	case i < 0:
		m.edit = nil // the task has gone
		return nil
	case title == "" && !leave:
		return widget.EmptyCmd(m.collection.Title().Name)
	}
	m.edit = nil
	if title == "" || title == m.tasks[i].Title {
		return nil
	}
	was, p := m.tasks[i], todo.TaskPatch{Title: &title}
	m.tasks, m.cursor = m.search.Replace(was.Apply(p), m.tasks, m.cursor)
	return m.env.Edit(was, m.collection.Title(), p, func(t todo.Task, err error) tea.Msg {
		return savedMsg{tasks: []todo.Task{t}, edit: e, err: err}
	})
}

// create adds a task titled title, the draft e's, with the values the
// view's filter gives it (see [todo.Filter.NewTaskValues]). It is shown at
// the draft's row until the view reloads, and then the cursor follows it to
// wherever the view puts it.
func (m *Model) create(title string, e *editor) tea.Cmd {
	t := m.insert(e.at, todo.TaskLine{Title: title})
	return m.env.Add(t, func(created todo.Task, err error) tea.Msg {
		return savedMsg{focus: created.ID, tasks: []todo.Task{created}, edit: e, err: err}
	})
}

// insert shows a new task for l at row at, with the cursor on it, and returns
// it as the service is to add it. With l done it is ticked as space would.
func (m *Model) insert(at int, l todo.TaskLine) todo.Task {
	now, weekStart := time.Now(), m.env.QueryOptions.WeekStart
	t := todo.Task{CollectionID: m.view.Collection, Title: l.Title}
	given := m.view.Filter.NewTaskValues(m.columns, now, weekStart)
	if c, ok := m.checks().CheckColumn(); ok && l.Done {
		full := todo.Task{Values: m.collection.ResolveDefaults(now, weekStart)}.Apply(todo.TaskPatch{Set: given})
		if v, ok := m.checks().Tick(full).Values[c.ID]; ok {
			if given == nil {
				given = map[todo.ColumnID]todo.Value{}
			}
			given[c.ID] = v
		}
	}
	m.tasks, m.cursor = m.search.Insert(at, t.Apply(todo.TaskPatch{Set: given}))
	t.Values = given // the empty ones too, which keep a default out
	return t
}

// paste puts text in the open field. Several lines that aren't blank, pasted in
// a draft, add a task each and close it: the first at the text cursor, so that
// it joins what was typed. Many are asked about first, which leaves the field
// as it is until then.
func (m *Model) paste(text string) tea.Cmd {
	e := m.edit
	lines := todo.TaskLines(text)
	if e.task != 0 || len(lines) < 2 {
		e.field.Paste(text)
		return nil
	}
	if n := len(lines) + max(0, len(e.lines)-1); n > widget.PasteLimit {
		return widget.ConfirmPaste(n, pastedMsg{edit: e, lines: lines})
	}
	return m.addPasted(e, lines)
}

// addPasted adds a task for each of lines, pasted in the draft e, and closes
// it.
func (m *Model) addPasted(e *editor, lines []todo.TaskLine) tea.Cmd {
	if m.edit == e {
		m.edit = nil
	}
	e.field.Paste(lines[0].Title)
	lines[0].Title = strings.TrimSpace(e.field.Value())
	if len(e.lines) > 0 {
		lines[0].Done = lines[0].Done || e.lines[0].Done
		lines = append(lines, e.lines[1:]...)
	}
	return m.createAll(e, lines)
}

// createAll adds a task for each of lines as one, from the draft e's row on.
// The cursor ends on the last.
func (m *Model) createAll(e *editor, lines []todo.TaskLine) tea.Cmd {
	if len(lines) == 0 {
		return nil
	}
	tasks := make([]todo.Task, len(lines))
	for i, l := range lines {
		tasks[i] = m.insert(e.at+i, l)
	}
	m.saving++
	return m.env.AddAll(tasks, func(added []todo.Task, err error) tea.Msg {
		msg := savedMsg{tasks: added, edit: e, several: true, left: lines[len(added):], err: err}
		if n := len(added); n > 0 {
			msg.focus = added[n-1].ID
		}
		return msg
	})
}

// notAdded takes back the pasted lines that weren't added: a draft opens with
// the first of them, below the last that was, and saving it adds them all. The
// canvas has said how many were added, unless there was only one.
func (m *Model) notAdded(msg savedMsg) tea.Cmd {
	e := msg.edit
	e.lines, e.field, e.start = msg.left, textfield.New(msg.left[0].Title), ""
	if msg.focus != 0 {
		e.maybe, e.with, m.follow = false, msg.focus, msg.focus
	}
	m.lost(msg)
	if msg.focus != 0 {
		e.at, e.after = m.cursor+1, true
	}
	cmd := m.env.Query(m.view.ID)
	if len(msg.tasks)+len(msg.left) == 1 {
		return tea.Batch(widget.ErrorCmd(msg.err), cmd)
	}
	return cmd
}

// checks is what the view's check needs to read and toggle tasks: the
// view and its columns.
func (m *Model) checks() todo.ViewResult {
	return todo.ViewResult{View: m.view, Collection: m.collection, Columns: m.columns}
}

// boxed reports whether rows have a box: whether the view has a check.
func (m *Model) boxed() bool {
	_, ok := m.checks().CheckColumn()
	return ok
}

// titleStart is the column where titles start.
func (m *Model) titleStart() int {
	if m.boxed() {
		return boxEnd + 1
	}
	return boxStart
}

// toggle flips the check of the task under the cursor. With no check,
// it says how to choose one.
func (m *Model) toggle() tea.Cmd {
	t, ok := m.current()
	if !ok || t.ID == 0 {
		return nil
	}
	checks := m.checks()
	p, ok := checks.ToggleCheck(t)
	if !ok {
		return m.noCheck()
	}
	if !values.Changes(t, p) {
		return nil // a category without statuses
	}
	c, _ := checks.CheckColumn()
	ticked := t.Apply(p)
	m.tasks, m.cursor = m.search.Replace(ticked, m.tasks, m.cursor)
	return tea.Batch(m.linger.Start(m.env.Waits, m.env.DoneLinger, ticked), m.env.Edit(t, c.Column, p, func(saved todo.Task, err error) tea.Msg {
		return savedMsg{tasks: []todo.Task{saved}, err: err}
	}))
}

// noCheck says how to choose what marks tasks done.
func (m *Model) noCheck() tea.Cmd {
	key := m.env.KeyFor(keymap.ViewSettings, widget.Stack(m))
	return widget.ErrorCmd(fmt.Errorf("Nothing marks tasks done: choose \"Done when\" in View settings (%s)", key))
}

// toggleSelected ticks the tasks selected, or unticks them if all are ticked.
func (m *Model) toggleSelected() tea.Cmd {
	checks := m.checks()
	c, ok := checks.CheckColumn()
	if !ok {
		return m.noCheck()
	}
	from, to := m.selection.Rows(m.tasks, m.cursor)
	return m.flipAll(m.tasks[from:to], c.Column, checks.Checked, func(t todo.Task) todo.TaskPatch {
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
	m.tasks, m.cursor = m.search.ReplaceAll(flipped, m.tasks, m.cursor)
	m.saving++
	return tea.Batch(m.linger.Start(m.env.Waits, m.env.DoneLinger, flipped...), m.env.EditAll(edits, c, func(saved []todo.Task, err error) tea.Msg {
		return savedMsg{tasks: saved, several: true, err: err}
	}))
}

// copy copies tasks, some of the rows: the title of one, or their titles.
func (m *Model) copy(tasks []todo.Task, one bool) tea.Cmd {
	switch {
	case len(tasks) == 0:
		return nil
	case !one:
		return widget.CopyTasks(tasks)
	}
	msg := widget.CopyMsg{Text: tasks[0].Title, What: m.collection.Title().Name, Tasks: tasks}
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
		m.tasks, m.cursor = m.search.Remove(t.ID, m.tasks, m.cursor)
	}
	return m.env.DeleteTasks(tasks, func(err error) tea.Msg { return savedMsg{err: err} })
}

// index returns the position of the task with the given ID, or -1.
func (m *Model) index(id todo.TaskID) int { return index(m.tasks, id) }

func index(tasks []todo.Task, id todo.TaskID) int {
	return slices.IndexFunc(tasks, func(t todo.Task) bool { return t.ID == id })
}

// lost takes back a change the connection was lost under: the rows go back
// to what was last read, and a title typed opens again to be saved again.
func (m *Model) lost(msg savedMsg) {
	m.linger.Stop()
	if m.loaded {
		m.load(m.last)
	}
	if e := msg.edit; e != nil {
		e.after = false
		e.maybe = e.maybe || e.task == 0 && connection.MaybeSaved(msg.err)
		m.unsaved = append(m.unsaved, e)
	}
	m.reopen()
}

// reopen opens the next title that couldn't be saved, unless something is
// being typed. A draft just opened with nothing in it gives way.
func (m *Model) reopen() {
	busy := m.edit != nil && (!m.edit.after || m.edit.dirty())
	if len(m.unsaved) == 0 || busy || m.search.Typing() || m.selection.On() {
		return
	}
	e := m.unsaved[0]
	m.unsaved = m.unsaved[1:]
	if (e.task == 0 || m.index(e.task) < 0) && m.search.Reveal() {
		m.narrow()
	}
	m.edit = e
	if i := m.index(e.task); e.task != 0 && i >= 0 {
		m.cursor = i
	}
	m.viewport.Follow()
}

// saved notes tasks as the service saved them, so that going back to what
// was last read doesn't undo it.
func (m *Model) saved(tasks []todo.Task) {
	for _, t := range tasks {
		switch i := index(m.last.Tasks, t.ID); {
		case t.ID == 0:
		case i >= 0:
			m.last.Tasks[i] = t
		default:
			m.last.Tasks = append(m.last.Tasks, t)
		}
	}
}

// added looks for the task a draft may have created when the connection was
// lost, among tasks that weren't there before. If it is there, the draft
// moves below it, so that they are seen together, and the footer says so. Where
// more pasted lines wait, the draft goes on to the next of them.
func (m *Model) added(before []todo.Task) tea.Cmd {
	if m.edit == nil || !m.edit.maybe {
		return nil
	}
	title := strings.TrimSpace(m.edit.field.Value())
	i := slices.IndexFunc(m.tasks, func(t todo.Task) bool { return t.Title == title && index(before, t.ID) < 0 })
	if i < 0 {
		return nil
	}
	e, said := m.edit, widget.AlreadyAdded(title)
	found := widget.Found(m.tasks[i], e.with)
	e.at, e.maybe, e.with = i+1, false, 0
	if len(e.lines) > 1 {
		e.lines = e.lines[1:]
		e.field, said = textfield.New(e.lines[0].Title), widget.OnlyAdded(title)
	}
	return tea.Batch(widget.ErrorCmd(said), found)
}

// Text implements [widget.Widget].
func (m *Model) Text(msg tea.KeyPressMsg) tea.Cmd {
	switch {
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
	if m.edit == nil {
		return nil
	}
	return &m.edit.field
}

// Click implements [widget.Widget]. Clicking a row moves the cursor to it;
// clicking its box also toggles it, and double-clicking its title opens
// the task. Clicks are ignored while a title is being edited, and on the
// search line; they work on the rows while a search is typed. While tasks are
// selected a click only moves the cursor, which extends the selection. From any
// row but its box a drag may follow: see [Model.Drag].
func (m *Model) Click(x, y int) (tea.Cmd, keymap.Action) {
	m.selection.Drop()
	pressed := y
	y -= m.search.Top()
	if m.edit != nil || !m.loaded {
		return nil, ""
	}
	if y < 0 || y >= len(m.rowAt) || m.rowAt[y] >= len(m.tasks) {
		return nil, ""
	}
	i := m.rowAt[y]
	m.cursor = i
	if m.selection.On() {
		m.clicks = widget.Clicks{}
		m.selection.Press(m.tasks[i], pressed)
		return nil, ""
	}
	if x >= boxStart && x < boxEnd && m.boxed() {
		m.clicks = widget.Clicks{}
		cmd, _ := m.Action(keymap.ToggleCheck, 0)
		return cmd, ""
	}
	t := m.tasks[i]
	if x >= m.titleStart() && t.ID != 0 && m.clicks.Double(t.ID) {
		return widget.OpenTask(t.ID, m.view.ID), ""
	}
	m.leaveLinger()
	if !m.search.Typing() {
		m.selection.Press(t, pressed)
	}
	return nil, ""
}

// Drag implements [widget.Dragger]: dragging over the rows selects them, from
// the one pressed to the one under the mouse.
func (m *Model) Drag(_, y int) (cmd tea.Cmd) {
	if m.dragging() {
		m.cursor, cmd = m.selection.Drag(m.env.Waits, y, m.dragged())
		if m.selection.On() {
			m.clicks = widget.Clicks{} // the press is no half of a double click
		}
	}
	return cmd
}

// Release implements [widget.Dragger]. The selection stays.
func (m *Model) Release() tea.Cmd {
	m.selection.Drop()
	return nil
}

// dragging ends a drag over the rows if something is being typed, and reports
// whether it may go on.
func (m *Model) dragging() bool {
	if m.edit != nil || m.search.Typing() {
		m.selection.Drop()
		return false
	}
	return true
}

// dragged is the rows, for a drag over them.
func (m *Model) dragged() widget.Rows {
	return widget.Rows{Tasks: m.tasks, Cursor: m.cursor, View: m.view, Top: m.search.Top(), At: m.rowAt, Viewport: &m.viewport}
}

// Update implements [widget.Widget].
func (m *Model) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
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
			m.cursor, cmd = m.selection.DragOn(m.env.Waits, msg, m.dragged())
			return cmd
		}
	case todo.Event:
		if msg.Affects(m.view) && m.saving == 0 {
			return m.env.Query(m.view.ID)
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
			return tea.Batch(widget.ErrorCmd(msg.err), m.env.Query(m.view.ID))
		}
		if msg.err != nil {
			m.linger.Stop()
			return tea.Batch(widget.ErrorCmd(msg.err), m.env.Query(m.view.ID))
		}
		m.follow = msg.focus
		if msg.focus != 0 {
			return tea.Batch(m.env.Query(m.view.ID), m.env.SayIfLeftOut(m.view, msg.tasks))
		}
		return m.env.Query(m.view.ID)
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
			e = &editor{at: m.cursor + 1}
		}
		return m.addPasted(e, msg.lines)
	case tea.PasteMsg:
		switch {
		case m.edit != nil:
			return m.paste(msg.Content)
		case m.search.Typing():
			m.search.Paste(msg.Content)
			m.narrow()
		}
	}
	return nil
}

// load shows a fresh result. The cursor stays on the task it was on (or
// moves to the one being followed); if that task has gone, it keeps its
// row. See [search.Search.Load] for what a search does to this.
//
// With a remote service, a task whose title is being typed keeps its row
// even if the view no longer has it: it may have gone during an outage the
// user was typing through.
func (m *Model) load(r todo.ViewResult) {
	// Edits shown before they are saved change the rows, not the result.
	tasks := m.linger.Keep(slices.Clone(r.Tasks), m.search.Index)
	if m.env.Remote {
		for _, e := range append(slices.Clone(m.unsaved), m.edit) {
			if e != nil && e.task != 0 && e.dirty() {
				tasks = m.search.Keep(e.task, tasks)
			}
		}
	}
	m.selection.EndIfChanged(r.View)
	m.view, m.collection, m.columns, m.hidden, m.loaded = r.View, r.Collection, r.Columns, r.Hidden, true
	var open todo.TaskID
	if m.edit != nil {
		open = m.edit.task
	}
	if m.selection.On() {
		m.follow = 0 // it would select what lies between
	}
	before, at := m.tasks, m.cursor
	m.tasks, m.cursor = m.search.Load(tasks, m.tasks, m.cursor, m.follow, open)
	m.cursor = m.selection.Follow(before, at, m.tasks, m.cursor)
	m.follow = 0
	if m.edit != nil && m.edit.task == 0 && m.edit.after {
		m.edit.at = min(m.cursor+1, len(m.tasks))
	}
	if m.edit != nil && m.edit.task != 0 && m.index(m.edit.task) < 0 {
		m.edit = nil // the task being renamed has gone
	}
}

// Title implements [widget.Widget].
func (m *Model) Title() widget.Title {
	t := widget.Title{Name: m.view.Name, Locked: m.view.Locked}
	if m.loaded {
		t.Detail = m.search.Count(m.linger.Kept())
	}
	return t
}

// adding reports whether a new task's title is being typed.
func (m *Model) adding() bool {
	return m.edit != nil && m.edit.task == 0
}

// HintLabel implements [widget.HintLabeler]: while adding, saving opens
// the next task and cancelling stops adding. Toggling names what the
// view checks with, as in "toggle Done" (a Checkbox column, a status or
// a status category).
func (m *Model) HintLabel(a keymap.Action) string {
	if m.selection.On() && widget.SelectingHint(a) != "" {
		return widget.SelectingHint(a)
	}
	if l := m.search.HintLabel(a); l != "" && m.edit == nil {
		return l
	}
	if l := m.checks().CheckLabel(); l != "" && a == keymap.ToggleCheck {
		return "toggle " + l
	}
	if m.adding() && len(m.edit.lines) > 0 {
		if l := widget.PendingHint(a, len(m.edit.lines)); l != "" {
			return l
		}
	}
	return widget.AddingHint(a, m.adding())
}

// Hints implements [widget.Widget].
func (m *Model) Hints() []keymap.Action {
	switch {
	case m.adding():
		return []keymap.Action{keymap.SaveEdit, keymap.LeaveEdit, keymap.CancelEdit}
	case m.edit != nil:
		return []keymap.Action{keymap.SaveEdit, keymap.CancelEdit}
	case m.search.Typing():
		return m.search.TypingHints()
	case m.selection.On() && m.boxed():
		return []keymap.Action{keymap.ToggleCheck, keymap.DeleteTask, keymap.EndSelection, keymap.Copy}
	case m.selection.On():
		return []keymap.Action{keymap.DeleteTask, keymap.EndSelection, keymap.Copy}
	case len(m.tasks) > 0 && m.boxed():
		return m.search.Hints([]keymap.Action{keymap.ToggleCheck, keymap.AddTask, keymap.DeleteTask, keymap.OpenTask})
	case len(m.tasks) > 0:
		return m.search.Hints([]keymap.Action{keymap.AddTask, keymap.DeleteTask, keymap.OpenTask})
	}
	return m.search.Hints([]keymap.Action{keymap.AddTask})
}

// row is one line of the list: a task, or the draft of a new one.
type row struct {
	task  todo.Task
	draft bool
}

// rows lists what the body shows, with a new task's draft in place, and
// the index of the cursor row.
func (m *Model) rows() ([]row, int) {
	rows := make([]row, 0, len(m.tasks)+1)
	for _, t := range m.tasks {
		rows = append(rows, row{task: t})
	}
	if m.edit != nil && m.edit.task == 0 {
		at := min(m.edit.at, len(rows))
		return slices.Insert(rows, at, row{draft: true}), at
	}
	return rows, m.cursor
}

// View implements [widget.Widget]: the search line, while there is a
// search, then the rows.
func (m *Model) View(width, height int, focused bool) string {
	return m.search.View(width, height, func(height int) string { return m.body(width, height, focused) })
}

// body draws the rows. It scrolls so that the cursor row is
// shown, and remembers the scroll position and page size for clicks and
// paging. When the view wraps titles (Title's [todo.View.Wrap]), a row is
// as tall as its title; the rows still scroll one at a time.
func (m *Model) body(width, height int, focused bool) string {
	if !m.loaded {
		return widget.Block(nil, width, height)
	}
	rows, cursor := m.rows()
	if len(rows) == 0 {
		if m.search.Narrows() {
			return widget.Block([]string{" " + widget.Faint.Render(search.NoMatches)}, width, height)
		}
		if m.hidden > 0 {
			msg := widget.NoTasks(m.hidden, "")
			return widget.Block([]string{" " + widget.Faint.Render(msg)}, width, height)
		}
		return widget.Nothing(m.env.KeyFor(keymap.AddTask, widget.Stack(m)), width, height)
	}

	room := max(0, width-m.titleStart())
	titles := make([][]string, len(rows))
	heights := make([]int, len(rows))
	for i, r := range rows {
		titles[i] = m.titleLines(r, m.titleRoom(r, room))
		heights[i] = len(titles[i])
	}
	first, shown := m.viewport.PlaceRows(cursor, heights, 0, height, 0)
	from, to := m.selection.Rows(m.tasks, m.cursor)
	lines := make([]string, 0, height)
	m.rowAt = m.rowAt[:0]
	for i := first; i < first+shown; i++ {
		marks := m.search.Marks(rows[i].task.Title, titles[i])
		for k, title := range titles[i][:min(heights[i], height-len(lines))] {
			mark := k == heights[i]-1 && m.titleRoom(rows[i], room) < room
			var lit []bool
			if marks != nil {
				lit = marks[k]
			}
			lines = append(lines, m.line(rows[i], k, title, lit, mark, i == cursor, i >= from && i < to, focused, width))
			m.rowAt = append(m.rowAt, i)
		}
	}
	return widget.Block(lines, width, height)
}

// titleLines returns row r's title as drawn room cells wide: one line,
// cut short with …, unless the view wraps titles. A row being edited
// takes one line, for the field.
// titleRoom is how many cells row r's title may take of room: less the
// width of [widget.BodyMark] when the task has a body and it fits, so
// that the mark follows the title's last line.
func (m *Model) titleRoom(r row, room int) int {
	if r.draft || (m.edit != nil && m.edit.task == r.task.ID) || r.task.Body == "" || room <= widget.BodyMarkWidth {
		return room
	}
	return room - widget.BodyMarkWidth
}

func (m *Model) titleLines(r row, room int) []string {
	w := m.view.Wrap(todo.TitleColumnID)
	if r.draft || (m.edit != nil && m.edit.task == r.task.ID) || w == todo.WrapOff {
		return []string{ansi.Truncate(r.task.Title, room, "…")}
	}
	return textfield.WrapUpTo(r.task.Title, room, w.Lines())
}

// line renders line k of a row, showing title: the box and the cursor
// marker go on its first line, and the rest line up under the title. The
// cursor row is highlighted in a focused widget and marked with a faint ›
// otherwise; so are all the selected ones, and then the cursor's has a › too; a row being edited shows the field. With mark set, a faint
// [widget.BodyMark] follows the title. lit are the title's runes the
// search matched.
func (m *Model) line(r row, k int, title string, lit []bool, mark, cursor, selected, focused bool, width int) string {
	checked := m.checks().Checked(r.task)
	box := ""
	if m.boxed() {
		box = "[ ] "
		if checked {
			box = "[x] "
		}
	}
	start := m.titleStart()
	if r.draft || (m.edit != nil && m.edit.task == r.task.ID) {
		return " " + box + m.edit.field.View(width-start)
	}

	margin, boxStyle, titleStyle := " ", lipgloss.NewStyle(), lipgloss.NewStyle()
	if cursor && !focused && k == 0 {
		margin = widget.Faint.Render("›")
	}
	if cursor && selected && focused && k == 0 {
		margin = widget.Accent.Render("›")
	}
	if checked {
		boxStyle, titleStyle = widget.Good.Style(), widget.Done.Style()
	}
	line := margin
	switch {
	case box != "" && k > 0:
		line += strings.Repeat(" ", len(box))
	case box != "":
		line += boxStyle.Render(strings.TrimSuffix(box, " ")) + " "
	}
	line += search.Paint(title, lit, titleStyle, m.search.Match(titleStyle, cursor && focused))
	if mark {
		line += widget.Faint.Render(widget.BodyMark)
	}
	if (cursor || selected) && focused {
		return widget.Highlight(line, width)
	}
	return widget.Fit(line, width)
}
