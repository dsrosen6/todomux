// Package taskpage is the task page: one task read and edited in full, in
// a modal over the canvas. It opens with `o` on a Checklist or Table row,
// or by double-clicking a task's title.
//
// The page shows the task's title at the top, then every custom column of
// its collection in creation order (columns a view hides included) as
// "Label: value" lines. Below them, under a faint "Info" heading, come
// what the page shows but can't edit, dimmed and skipped by the cursor:
// Created, Updated and "Shown in". Last, under a heading with its name, is
// the task's body: its free text, as wide as the page. Long values wrap in
// full, and a Text value keeps its line breaks. The cursor moves between
// the editable fields, the body last, and each is edited in place as a
// Table cell is: typed (Title, Number, Date), toggled (Checkbox) or
// picked (Select, Multi-select, Status), from a list that can also add an
// option to a Select or Multi-select. A Text field and the body open in
// a text area of several lines, where enter breaks the line and ctrl+s or
// esc saves.
//
// "Shown in" names the Checklist and Table views of the collection whose
// filter includes the task now (see [todo.Service.MatchingViews]), a
// fainter "(not on a canvas)" after one no widget shows, or "no view".
// Number views are left out: they count tasks but never show them.
//
// How big the page is (centered, side panel or full screen) is the
// app's to choose: the page draws in whatever size it is given.
//
// Deleting the task moves it to the Trash and closes the page, back to what it
// was opened from. The fields are the collection's columns, which are added,
// renamed and deleted in Collection settings.
//
// Every change is saved at once through the service, so every widget and
// window showing the task follows; the page follows changes made
// elsewhere, and closes if the task is deleted.
package taskpage

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/connection"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/optionpicker"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/values"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// Keymap stacks, without Global: browsing the fields, typing in a
// field, and typing in a text area. An open picker has its own.
var (
	contexts      = []keymap.Context{keymap.TaskPage, keymap.List}
	fieldContexts = []keymap.Context{keymap.Editing, keymap.TaskPage, keymap.List}
	areaContexts  = []keymap.Context{keymap.EditingLines, keymap.TaskPage, keymap.List}
)

var _ widget.HintLabeler = (*Model)(nil)

// Model is the task page.
type Model struct {
	env widget.Env
	id  todo.TaskID
	// viewID is the view the page was opened from, or 0, and view what that
	// is now: its check says whether the task is done.
	viewID todo.ViewID
	view   todo.View
	// first is a column whose field opens for editing, as firstAt says,
	// once the page has loaded, or 0.
	first   todo.ColumnID
	firstAt widget.EditAt

	task       todo.Task
	collection todo.Collection
	// columns are the collection's custom columns, in creation order.
	columns []todo.Column
	// shownIn are the Checklist and Table views that include the task.
	shownIn []shownView
	loaded  bool
	// last is the task as the service last gave it: what a change lost
	// with the connection goes back to.
	last todo.Task
	// gone is set once the task is found deleted while the user is typing
	// with a remote service: the page stays until they are done.
	gone bool
	// deleting is set once the task is being deleted here.
	deleting bool

	// cursor is the index of the field under the cursor (see fields);
	// viewport is the page's scroll position.
	cursor   int
	viewport widget.Viewport

	// At most one of these is open, on the field under the cursor.
	field *textfield.Field
	area  *textfield.Area
	pick  *optionpicker.Picker
	// start is the text the open field or area began with.
	start string
	// unsaved are fields that couldn't be saved because the connection
	// was lost, to open again once none is open.
	unsaved []*typed
}

// typed is a field or text area as it was when saved, and its column.
type typed struct {
	column todo.ColumnID
	field  *textfield.Field
	area   *textfield.Area
	start  string
}

func (t *typed) text() string {
	if t.area != nil {
		return t.area.Value()
	}
	return t.field.Value()
}

// typed returns the open field or area, or nil.
func (m *Model) typed() *typed {
	if m.field == nil && m.area == nil {
		return nil
	}
	return &typed{column: m.selected().ID, field: m.field, area: m.area, start: m.start}
}

// New returns the page of the task that open asks for. It loads in Init.
func New(env widget.Env, open widget.OpenTaskMsg) *Model {
	return &Model{env: env, id: open.Task, viewID: open.View, first: open.Edit, firstAt: open.At}
}

// loadedMsg carries what the page shows, as the service has it now.
type loadedMsg struct {
	task       todo.Task
	view       todo.View
	collection todo.Collection
	columns    []todo.Column
	shownIn    []shownView
}

// shownView is a view that includes the task, and whether a widget on any
// canvas shows it.
type shownView struct {
	name     string
	onCanvas bool
}

// savedMsg reports the end of a change to the task: the task as saved, and
// the field it was typed in, if it was.
type savedMsg struct {
	task todo.Task
	edit *typed
	err  error
}

// LostText implements [widget.LostText].
func (s savedMsg) LostText() string {
	if s.edit == nil || !connection.Lost(s.err) {
		return ""
	}
	return s.edit.text()
}

// goneMsg reports that the task has been deleted.
type goneMsg struct{}

// deletedMsg reports the end of deleting the task.
type deletedMsg struct {
	err error
}

// delete moves the task to the Trash, once however often it is asked to. The
// page then closes.
func (m *Model) delete() tea.Cmd {
	if m.deleting {
		return nil
	}
	m.deleting = true
	return widget.DeleteTasks([]todo.Task{m.task}, func(err error) tea.Msg { return deletedMsg{err} })
}

// errGone is what the page says when its task has gone while the user was
// typing.
var errGone = errors.New("this task was deleted elsewhere: what you typed here can't be saved")

// Reconfigure implements [widget.Reconfigurer].
func (m *Model) Reconfigure(env widget.Env) { m.env = env }

// Init loads the task.
func (m *Model) Init() tea.Cmd { return m.load() }

// load reads the task, its collection and its columns. A task that has
// gone closes the page.
func (m *Model) load() tea.Cmd {
	env, id, viewID := m.env, m.id, m.viewID
	return func() tea.Msg {
		t, err := env.Service.GetTask(env.Ctx, id, env.QueryOptions)
		if errors.Is(err, todo.ErrNotFound) {
			return goneMsg{}
		}
		if err != nil {
			return widget.ErrorMsg{Err: err}
		}
		collections, err := env.Service.ListCollections(env.Ctx)
		if err != nil {
			return widget.ErrorMsg{Err: err}
		}
		i := slices.IndexFunc(collections, func(c todo.Collection) bool { return c.ID == t.CollectionID })
		if i < 0 {
			return goneMsg{} // deleted meanwhile
		}
		columns, err := env.Service.ListColumns(env.Ctx, t.CollectionID)
		if errors.Is(err, todo.ErrNotFound) {
			return widget.CloseMsg{}
		}
		if err != nil {
			return widget.ErrorMsg{Err: err}
		}
		shownIn, err := shownIn(env, t.ID)
		if errors.Is(err, todo.ErrNotFound) {
			return widget.CloseMsg{}
		}
		if err != nil {
			return widget.ErrorMsg{Err: err}
		}
		var view todo.View
		if viewID != 0 {
			// One deleted meanwhile leaves the page as if opened from none.
			if view, err = env.Service.GetView(env.Ctx, viewID); err != nil && !errors.Is(err, todo.ErrNotFound) {
				return widget.ErrorMsg{Err: err}
			}
		}
		return loadedMsg{task: t, view: view, collection: collections[i], columns: columns, shownIn: shownIn}
	}
}

// shownIn lists the Checklist and Table views that include the task with
// the given ID, in creation order.
func shownIn(env widget.Env, id todo.TaskID) ([]shownView, error) {
	views, err := env.Service.MatchingViews(env.Ctx, id, env.QueryOptions)
	if err != nil {
		return nil, err
	}
	canvases, err := env.Service.ListCanvases(env.Ctx)
	if err != nil {
		return nil, err
	}
	var out []shownView
	for _, v := range views {
		if v.Type == todo.ViewNumber {
			continue
		}
		n, _ := todo.Usage(canvases, v.ID)
		out = append(out, shownView{name: v.Name, onCanvas: n > 0})
	}
	return out, nil
}

// fields lists the page's editable fields in order: Title, the custom
// columns and the body. Created and Updated, in the Info section, are
// not among them: the cursor skips them.
func (m *Model) fields() []todo.Column {
	out := make([]todo.Column, 0, len(m.columns)+2)
	out = append(out, m.collection.Title())
	out = append(out, m.columns...)
	return append(out, m.collection.Body())
}

// selected returns the field under the cursor.
func (m *Model) selected() todo.Column {
	fields := m.fields()
	m.cursor = max(0, min(m.cursor, len(fields)-1))
	return fields[m.cursor]
}

// value returns the task's value of column c, nil when empty.
func (m *Model) value(c todo.Column) todo.Value {
	v, _ := todo.ViewColumn{Column: c}.Value(m.task)
	return v
}

// editing reports whether a field is open.
func (m *Model) editing() bool { return m.field != nil || m.area != nil || m.pick != nil }

// Contexts returns the page's keymap contexts.
func (m *Model) Contexts() []keymap.Context {
	switch {
	case m.field != nil:
		return fieldContexts
	case m.area != nil:
		return areaContexts
	case m.pick != nil:
		return m.pick.Contexts()
	}
	return contexts
}

// Title is the box's title: the collection's name, then what the page
// is.
func (m *Model) Title() string {
	if !m.loaded {
		return "Task"
	}
	return m.collection.Name + " · task"
}

// Hints lists the actions worth showing in the footer now.
func (m *Model) Hints() []keymap.Action {
	switch {
	case m.field != nil:
		return []keymap.Action{keymap.SaveEdit, keymap.CancelEdit}
	case m.area != nil:
		return []keymap.Action{keymap.SaveEdit, keymap.CancelEdit}
	case m.pick != nil:
		return m.pick.Hints()
	}
	return []keymap.Action{keymap.EditField, keymap.DeleteTask, keymap.Cancel, keymap.CycleSize}
}

// HintLabel implements [widget.HintLabeler]: an open picker's keys say what
// they do as text is typed into it.
func (m *Model) HintLabel(a keymap.Action) string {
	if m.pick != nil {
		return m.pick.HintLabel(a)
	}
	return ""
}

// Scroll implements [widget.Scroller].
func (m *Model) Scroll() widget.Scroll { return m.viewport.Scroll() }

// ScrollTo implements [widget.Scroller].
func (m *Model) ScrollTo(first int) { m.viewport.ScrollTo(first) }

// Action handles an action. Cancel with nothing open is left to the
// canvas, which closes the page. An action it handles shows the cursor's
// field again if the page was scrolled away from it.
func (m *Model) Action(a keymap.Action, count int) (tea.Cmd, bool) {
	cmd, ok := m.action(a, count)
	if ok {
		m.viewport.Follow()
	}
	if m.gone && !m.editing() {
		return tea.Batch(cmd, widget.Close), ok
	}
	m.reopen()
	return cmd, ok
}

// Click handles a left click on line y of the body: it moves the cursor to the
// field there, on any of its lines, or to the entry of the open picker, and a
// double click does what enter does on it. While a field is typed into it does
// nothing; what is typed into a picker only filters it.
func (m *Model) Click(_, y int) (tea.Cmd, keymap.Action) {
	switch {
	case !m.loaded, m.field != nil, m.area != nil:
		return nil, ""
	case m.pick != nil:
		return nil, m.pick.Click(&m.viewport, y)
	}
	return nil, m.viewport.Click(y, &m.cursor, keymap.EditField)
}

func (m *Model) action(a keymap.Action, count int) (tea.Cmd, bool) {
	switch {
	case m.field != nil:
		return m.fieldAction(a)
	case m.area != nil:
		return m.areaAction(a)
	case m.pick != nil:
		return m.pickAction(a, count)
	case !m.loaded:
		return nil, false
	}
	switch a {
	case keymap.EditField, keymap.EditAtStart, keymap.EditAtEnd, keymap.ClearEdit:
		return m.edit(m.selected(), widget.EditAtOf(a)), true
	case keymap.ToggleCell:
		if c := m.selected(); c.Type == todo.TypeCheckbox && !todo.IsBuiltIn(c.ID) {
			return m.edit(c, widget.AtEnd), true
		}
	case keymap.DeleteTask:
		return m.delete(), true
	case keymap.Copy:
		c := m.selected()
		return widget.Copy(values.Show(c, m.value(c), m.env.Dates), c.Name), true
	case keymap.OpenLink:
		c := m.selected()
		return widget.OpenLink(values.Show(c, m.value(c), m.env.Dates), m.task, m.columns), true
	default:
		i, ok := widget.MoveCursor(a, count, m.cursor, len(m.fields()), m.viewport.RowsShown())
		m.cursor = i
		return nil, ok
	}
	return nil, true
}

// edit starts editing column c's field: a text area for Text and the
// body, a text field for Title, Number and Date, a toggle for Checkbox,
// and a picker for Select, Multi-select and Status. What is typed opens as
// at says. Created and Updated aren't fields, but can't be edited either.
func (m *Model) edit(c todo.Column, at widget.EditAt) tea.Cmd {
	v := m.value(c)
	switch {
	case todo.IsStamp(c.ID):
		return widget.ErrorCmd(fmt.Errorf("%s can't be edited: todomux keeps it as the task changes", c.Name))
	case c.ID == todo.TitleColumnID:
		f := textfield.Open(m.task.Title, at)
		m.field, m.start = &f, m.task.Title
	case c.Type == todo.TypeText:
		text := values.Show(c, v, m.env.Dates)
		a := textfield.OpenArea(text, at)
		m.area, m.start = &a, textfield.NewArea(text).Value()
	case values.Typed(c.Type):
		text := values.Show(c, v, m.env.Dates)
		f := textfield.Open(text, at)
		m.field, m.start = &f, text
	case c.Type == todo.TypeCheckbox:
		checked, _ := v.(todo.Checkbox)
		return m.patch(c, todo.CheckPatch(c.ID, !bool(checked)), nil)
	default:
		if c.Type == todo.TypeStatus && len(c.Statuses()) == 0 {
			return widget.ErrorCmd(fmt.Errorf("%s has no statuses yet: add some in Collection settings", c.Name))
		}
		m.pick = optionpicker.New(c, v)
	}
	return nil
}

// fieldAction handles an action while a text field is open.
func (m *Model) fieldAction(a keymap.Action) (tea.Cmd, bool) {
	if m.selected().ID == todo.TitleColumnID {
		a = widget.LeaveNamed(a, m.field.Value())
	}
	switch a {
	case keymap.SaveEdit, keymap.SaveEditNext, keymap.LeaveEdit:
		return m.saveField(), true
	case keymap.CancelEdit:
		m.field = nil
	case keymap.DeleteWord, keymap.DeleteToStart:
		m.field.Delete(a)
	default:
		return nil, false
	}
	return nil, true
}

// saveField stores the open text field's value. A value that doesn't
// parse, or an empty title, leaves the field open and says so.
func (m *Model) saveField() tea.Cmd {
	c := m.selected()
	text := m.field.Value()
	var p todo.TaskPatch
	if c.ID == todo.TitleColumnID {
		title := strings.TrimSpace(text)
		if title == "" {
			return widget.EmptyCmd(c.Name)
		}
		p.Title = &title
	} else {
		v, err := values.Parse(c, text, m.env.Dates, time.Now(), m.env.QueryOptions.WeekStart)
		if err != nil {
			return widget.ErrorCmd(err)
		}
		p = values.Patch(c.ID, v)
	}
	edit := m.typed()
	m.field = nil
	return m.patch(c, p, edit)
}

// areaAction handles an action while a text area is open. Only a keymap
// that binds cancelling there, as the vim one does, has a way out that drops
// the lines typed: esc saves them.
func (m *Model) areaAction(a keymap.Action) (tea.Cmd, bool) {
	switch a {
	case keymap.CancelEdit:
		m.area = nil
	case keymap.SaveEdit:
		c := m.selected()
		// Line breaks typed at the end show nothing: they are dropped.
		text := strings.TrimRight(m.area.Value(), "\n")
		edit := m.typed()
		m.area = nil
		v, _ := values.Parse(c, text, m.env.Dates, time.Now(), m.env.QueryOptions.WeekStart)
		return m.patch(c, values.Patch(c.ID, v), edit), true
	case keymap.DeleteWord, keymap.DeleteToStart:
		m.area.Delete(a)
	default:
		return nil, false
	}
	return nil, true
}

// patch applies p, a change to column c, to the task: at once on screen, then through the
// service, if it changes anything. edit is the field it was typed in, if
// it was.
func (m *Model) patch(c todo.Column, p todo.TaskPatch, edit *typed) tea.Cmd {
	if !values.Changes(m.task, p) {
		return nil
	}
	was := m.task
	m.task = m.task.Apply(p)
	return widget.Edit(was, c, p, func(t todo.Task, err error) tea.Msg {
		return savedMsg{task: t, edit: edit, err: err}
	})
}

// lost takes back a change the connection was lost under: the page goes
// back to the task as last read, and a field typed opens again to be saved
// again.
func (m *Model) lost(msg savedMsg) {
	m.task = m.last
	if msg.edit != nil {
		m.unsaved = append(m.unsaved, msg.edit)
	}
	m.reopen()
}

// reopen opens the next field that couldn't be saved, unless one is open.
// One whose column has gone can't be.
func (m *Model) reopen() {
	for len(m.unsaved) > 0 && !m.editing() {
		e := m.unsaved[0]
		m.unsaved = m.unsaved[1:]
		if i := slices.IndexFunc(m.fields(), func(c todo.Column) bool { return c.ID == e.column }); i >= 0 {
			m.cursor, m.field, m.area, m.start = i, e.field, e.area, e.start
			m.viewport.Follow()
		}
	}
}

// Text receives a key for the open text field or area, or the picker.
func (m *Model) Text(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case m.field != nil:
		m.field.Key(msg)
	case m.area != nil:
		m.area.Key(msg)
	case m.pick != nil:
		m.pick.Key(msg)
	}
	m.viewport.Follow()
	return nil
}

// OpenField implements [textfield.Owner].
func (m *Model) OpenField() textfield.Editor {
	switch {
	case m.field != nil:
		return m.field
	case m.area != nil:
		return m.area
	}
	return nil
}

// Update receives the page's command results, service events and
// pastes.
func (m *Model) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case loadedMsg:
		return m.show(msg)
	case goneMsg:
		if e := m.typed(); m.env.Remote && e != nil && e.text() != e.start {
			m.gone = true
			return widget.ErrorCmd(errGone)
		}
		return widget.Close
	case deletedMsg:
		if msg.err != nil {
			m.deleting = false
			return widget.ErrorCmd(msg.err)
		}
		return widget.Close
	case savedMsg:
		// Reload whatever happened: on failure, this undoes the change
		// already shown.
		if connection.Lost(msg.err) {
			m.lost(msg)
			return tea.Batch(widget.ErrorCmd(msg.err), m.load())
		}
		if msg.task.ID != 0 {
			m.last = msg.task
		}
		if msg.err != nil {
			return tea.Batch(widget.ErrorCmd(msg.err), m.load())
		}
		return m.load()
	case optionpicker.AddedMsg:
		return m.optionAdded(msg)
	case todo.Event:
		// View and canvas changes change "Shown in".
		if msg.Kind == todo.Resync || msg.Kind == todo.DayChanged || msg.ViewID != 0 || msg.CanvasID != 0 ||
			(m.loaded && msg.CollectionID == m.task.CollectionID) {
			return m.load()
		}
	case tea.PasteMsg:
		switch {
		case m.field != nil:
			m.field.Paste(msg.Content)
		case m.area != nil:
			m.area.Paste(msg.Content)
		case m.pick != nil:
			m.pick.Paste(msg.Content)
		default:
			return nil
		}
		m.viewport.Follow()
	}
	return nil
}

// show takes freshly loaded data. The cursor stays on its field, and an
// open field stays open, unless its column has gone; the first load
// opens the field the page was asked to edit.
func (m *Model) show(msg loadedMsg) tea.Cmd {
	var at todo.ColumnID
	if m.loaded {
		at = m.selected().ID
	}
	m.task, m.view, m.collection, m.columns, m.shownIn = msg.task, msg.view, msg.collection, msg.columns, msg.shownIn
	m.last = msg.task
	first := !m.loaded
	m.loaded = true
	i := slices.IndexFunc(m.fields(), func(c todo.Column) bool { return c.ID == at })
	switch {
	case first && m.first != 0:
		at = m.first
		m.cursor = max(0, slices.IndexFunc(m.fields(), func(c todo.Column) bool { return c.ID == at }))
		if m.selected().ID == at {
			return m.edit(m.selected(), m.firstAt)
		}
	case first:
	case i >= 0:
		m.cursor = i
	default:
		m.field, m.area, m.pick = nil, nil, nil // the field being edited has gone
	}
	if m.pick != nil && !m.pick.Reload(m.selected()) {
		m.pick = nil // its column has changed type
	}
	m.reopen()
	return nil
}

// labelWidth is the most a field's label takes, colon included.
const labelWidth = 16

// View renders the page width cells wide and at most maxHeight lines
// tall, scrolled to show the cursor.
func (m *Model) View(width, maxHeight int) string {
	if !m.loaded {
		return widget.Block([]string{"", widget.Faint.Render("  Loading…"), ""}, width, 3)
	}
	lines, stops, open, filterLine, cursorLine := m.page(width)
	room := max(1, maxHeight)
	lead := cursorLine
	if m.pick != nil {
		lead = filterLine // what is typed shows with the cursor
		if len(stops) > 0 && cursorLine == stops[0].First && cursorLine-open.First < room {
			lead = open.First // and the first entry with the field too
		}
	}
	first := m.viewport.PlaceOpen(open, lead, cursorLine, len(lines), room, 0)
	m.viewport.SetRowStops(stops)
	out := lines[first : first+m.viewport.Scroll().Shown]
	return widget.Block(out, width, len(out))
}

// page renders every line of the page, returning the rows the cursor stops
// on (an open picker's entries, or else the fields) with the lines of each, the
// lines of an open picker and of the field it is under, the picker's filter
// line, and the line the cursor is on.
func (m *Model) page(width int) (lines []string, stops []widget.Span, open widget.Span, filterLine, cursorLine int) {
	fields := m.fields()
	cur := m.selected()
	browsing := !m.editing()
	// The body, last, has a heading instead of a label.
	body := fields[len(fields)-1]
	fields = fields[:len(fields)-1]
	stamps := m.collection.Stamps()
	lw := ansi.StringWidth(shownLabel)
	for _, c := range slices.Concat(fields[1:], stamps) {
		lw = max(lw, ansi.StringWidth(c.Name)+1)
	}
	lw = min(lw, labelWidth, max(4, width/3))
	indent := 2 + lw + 2
	vw := max(1, width-indent)

	lines = []string{""}
	// add adds a field's lines, marked and highlighted under the cursor
	// while browsing.
	add := func(c todo.Column, field []string) {
		if m.pick == nil {
			stops = append(stops, widget.Span{First: len(lines), Shown: len(field)})
		}
		if c.ID != cur.ID {
			for _, l := range field {
				lines = append(lines, "  "+l)
			}
			return
		}
		cursorLine = len(lines)
		for i, l := range field {
			mark := "  "
			if i == 0 {
				mark = "› "
			}
			if browsing {
				l = widget.Highlight(mark+l, width)
			} else {
				l = mark + l
			}
			lines = append(lines, l)
		}
	}

	// The title, in bold, wrapped in full.
	title := fields[0]
	switch {
	case m.field != nil && cur.ID == title.ID:
		add(title, []string{m.field.View(width - 2)})
	default:
		wrapped := textfield.WrapUpTo(m.task.Title, width-2, 0)
		for i, l := range wrapped {
			wrapped[i] = widget.Bold.Render(l)
		}
		add(title, wrapped)
	}
	lines = append(lines, "")

	for _, c := range fields[1:] {
		label := widget.Faint.Render(pad(widget.Fit(c.Name+":", lw), lw+2))
		var body []string
		switch {
		case c.ID == cur.ID && m.field != nil:
			body = []string{m.field.View(vw)}
		case c.ID == cur.ID && m.area != nil:
			body = m.area.View(vw)
			if body[0] == "" {
				body[0] = " "
			}
		default:
			body = m.shown(c, vw)
		}
		field := make([]string, len(body))
		for i, l := range body {
			if i == 0 {
				field[i] = label + l
			} else {
				field[i] = strings.Repeat(" ", lw+2) + l
			}
		}
		add(c, field)
		if c.ID == cur.ID && m.area != nil {
			cursorLine += m.area.CursorRow()
		}
		if c.ID == cur.ID && m.pick != nil {
			entries, on, at := pickerLines(m.pick, width-indent)
			filterLine = len(lines)
			open = widget.Span{First: filterLine - len(field), Shown: len(field) + len(entries)}
			for _, i := range on {
				stops = append(stops, widget.Span{First: filterLine + i, Shown: 1})
			}
			cursorLine = filterLine + at
			for _, e := range entries {
				lines = append(lines, strings.Repeat(" ", indent)+e)
			}
		}
	}
	// Info: what the page shows but can't edit, dimmed.
	lines = append(lines, "", "  "+sectionHeading(infoHeading, width-2))
	info := func(label string, value []string) {
		for i, l := range value {
			lead := strings.Repeat(" ", lw+2)
			if i == 0 {
				lead = widget.Faint.Render(pad(widget.Fit(label, lw), lw+2))
			}
			lines = append(lines, "  "+lead+l)
		}
	}
	for _, c := range stamps {
		v := values.Show(c, m.value(c), m.env.Dates)
		if v == "" {
			info(c.Name+":", []string{widget.Fainter.Render("empty")})
			continue
		}
		info(c.Name+":", []string{widget.Faint.Render(ansi.Truncate(v, vw, "…"))})
	}
	info(shownLabel, shownLines(m.shownIn, vw))
	lines = append(lines, "")
	add(body, m.bodyLines(body, cur.ID == body.ID, width-2))
	if cur.ID == body.ID && m.area != nil {
		cursorLine += 1 + m.area.CursorRow()
	}
	lines = append(lines, "")
	if browsing && cur.ID == body.ID {
		cursorLine = len(lines) - 1 // the last field shows the page's end
	}
	return lines, stops, open, filterLine, cursorLine
}

// infoHeading heads the fields the page shows but can't edit.
const infoHeading = "Info"

// shownLabel labels the views that include the task.
const shownLabel = "Shown in:"

// notOnCanvas follows the name of a view no widget shows.
const notOnCanvas = " (not on a canvas)"

// shownLines lays out the views that include the task, dimmed,
// comma-separated and width cells wide, breaking lines only between views
// (a name too long for a line is cut short); "no view" when there are
// none.
func shownLines(views []shownView, width int) []string {
	if len(views) == 0 {
		return []string{widget.Fainter.Render("no view")}
	}
	var lines []string
	line, used := "", 0
	for i, v := range views {
		name := v.name
		if i < len(views)-1 && v.onCanvas {
			name += ","
		}
		text, w := widget.Faint.Render(name), ansi.StringWidth(name)
		if !v.onCanvas {
			after := notOnCanvas
			if i < len(views)-1 {
				after += ","
			}
			text += widget.Fainter.Render(after)
			w += ansi.StringWidth(after)
		}
		if used > 0 && used+1+w > width {
			lines = append(lines, line)
			line, used = "", 0
		}
		if used > 0 {
			line += " "
			used++
		}
		line += text
		used += w
	}
	lines = append(lines, line)
	for i, l := range lines {
		lines[i] = ansi.Truncate(l, width, "…")
	}
	return lines
}

// bodyLines renders the body, width cells wide: a heading of its name
// and a faint rule, then its text in full, or the open text area when
// editing is set.
func (m *Model) bodyLines(c todo.Column, editing bool, width int) []string {
	out := []string{sectionHeading(c.Name, width)}
	switch {
	case editing && m.area != nil:
		text := m.area.View(width)
		if text[0] == "" {
			text[0] = " "
		}
		return append(out, text...)
	case m.task.Body == "":
		return append(out, widget.Fainter.Render("empty"))
	}
	return append(out, textfield.WrapUpTo(m.task.Body, width, 0)...)
}

// sectionHeading is a section's heading, width cells wide: its name, faint,
// and a fainter rule.
func sectionHeading(name string, width int) string {
	name = ansi.Truncate(name, max(1, width-2), "…")
	return widget.Faint.Render(name) + " " + widget.Fainter.Render(strings.Repeat("─", max(0, width-ansi.StringWidth(name)-1)))
}

// shown is column c's value as the page shows it, wrapped to width: faint
// "empty" when it has none.
func (m *Model) shown(c todo.Column, width int) []string {
	v := m.value(c)
	s := values.Show(c, v, m.env.Dates)
	if s == "" {
		return []string{widget.Fainter.Render("empty")}
	}
	if c.Type == todo.TypeCheckbox && v == nil {
		return []string{widget.Fainter.Render(s)}
	}
	lines := textfield.WrapUpTo(s, width, 0)
	if m.overdue(c) {
		for i, l := range lines {
			lines[i] = widget.Warning.Render(l)
		}
		return lines
	}
	return values.Paint(c, v, s, lines, widget.OptionStyle)
}

// overdue reports whether the task's date in column c is overdue today.
func (m *Model) overdue(c todo.Column) bool {
	r := todo.ViewResult{View: m.view, Collection: m.collection}
	for _, c := range m.columns {
		r.Columns = append(r.Columns, todo.ViewColumn{Column: c})
	}
	return r.Overdue(c, m.task, m.env.QueryOptions.Today(time.Now()))
}

// pad pads s with spaces to width cells.
func pad(s string, width int) string {
	return s + strings.Repeat(" ", max(0, width-ansi.StringWidth(s)))
}
