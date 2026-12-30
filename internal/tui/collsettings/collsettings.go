// Package collsettings is the collection settings page: the one home for
// a collection's name, views and columns. It opens with `C` from a widget
// (for the view's collection) or with `enter` on a collection in the
// manager.
//
// The page renames the collection; opens the collection browser, every
// task of the collection in a fixed table (a "Browse tasks" row under the
// name, which asks the canvas with [widget.BrowseMsg]); sets what marks its
// tasks done, its "Done when", which new views start with, from the list
// View settings has (see [picker.DoneWhen]); lists the
// collection's views in the user's order, each with its type and the
// canvases showing it (or "unused"), to put one in the widget the page
// was opened from (when there is one), rename, move or delete it, or make a new
// one of a type chosen from a list (`a` on a view's row does so too, and
// anywhere else on the page adds a column); lists its columns in creation order,
// after the built-in columns (Title, Created, Updated and the body), which
// can only be renamed; adds
// custom columns (name, then
// type, then a Date's time of day or a Select's options); renames,
// retypes and deletes them, warning before values are lost; chooses whether a
// Date column's past dates show as overdue; edits a
// Select or Multi-select column's options, their colors included, and a
// Status column's categories and statuses (see [statusedit]).
//
// A last section, "New tasks start with", sets the collection's default
// task: what each custom column starts as in a new task, edited as a
// Table cell is (typed, toggled or picked), and last the text the body
// starts as, edited in a text area of several lines as on the task page.
// A Date default typed as words that follow the day ("today", "fri")
// stays relative and is resolved when each task is created; other dates
// are fixed when typed.
//
// The page is searched by the names and types of its views and columns. The
// defaults go with their columns, and the other rows stay. A list of options or
// statuses open on it has a search of its own, on the same line.
//
// Column order belongs to each view, not the collection, so the page moves no
// columns: View settings does. Every change is saved at once.
package collsettings

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/connection"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/picker"
	"github.com/dsrosen6/todomux/internal/tui/reorder"
	"github.com/dsrosen6/todomux/internal/tui/search"
	"github.com/dsrosen6/todomux/internal/tui/statusedit"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// Keymap stacks, without Global: browsing the page, typing in
// a text field, naming something new, typing the body's default, editing a column's
// options, and choosing a default's. A list of types has the shared
// [picker.Contexts].
var (
	contexts        = []keymap.Context{keymap.CollectionForm, keymap.List}
	editingContexts = []keymap.Context{keymap.Editing, keymap.CollectionForm, keymap.List}
	askingContexts  = []keymap.Context{keymap.Prompt, keymap.CollectionForm, keymap.List}
	areaContexts    = []keymap.Context{keymap.EditingLines, keymap.CollectionForm, keymap.List}
	optionContexts  = []keymap.Context{keymap.OptionEditor, keymap.OptionColor, keymap.List}
	valueContexts   = []keymap.Context{keymap.Picker, keymap.Searchable, keymap.List}
)

// columnTypes are the types a column can have, in the order offered.
var columnTypes = []todo.ColumnType{
	todo.TypeText, todo.TypeNumber, todo.TypeDate, todo.TypeCheckbox, todo.TypeSelect, todo.TypeMultiSelect, todo.TypeStatus,
}

// Icon is how a column type is marked on the page, such as "#" for
// Number.
func Icon(t todo.ColumnType) string {
	switch t {
	case todo.TypeNumber:
		return "#"
	case todo.TypeDate:
		return "◷"
	case todo.TypeCheckbox:
		return "☑"
	case todo.TypeSelect:
		return "▾"
	case todo.TypeMultiSelect:
		return "≡"
	case todo.TypeStatus:
		return "◑"
	}
	return "Aa"
}

func hasOptions(t todo.ColumnType) bool {
	return t == todo.TypeSelect || t == todo.TypeMultiSelect
}

// Model is the collection settings page.
type Model struct {
	env widget.Env
	// id is the collection shown; 0 until the view's is known when the
	// page was opened for a view.
	id todo.CollectionID
	// view is the view the page was opened for, if any.
	view todo.ViewID
	// canAssign is set when the page was opened from a widget, which
	// `enter` on a view fills.
	canAssign bool

	collection todo.Collection
	// columns are the collection's custom columns, in creation order.
	columns []todo.Column
	// views are the collection's views, in the user's order, and moves the
	// changes to it.
	views    []todo.View
	moves    reorder.Moves[todo.View]
	canvases []todo.Canvas
	loaded   bool

	// cursor is the index of the selected item (see items); viewport is
	// the page's scroll position.
	cursor   int
	viewport widget.Viewport
	search   search.List
	// follow is a column the cursor moves to once it is loaded;
	// followView is a view it moves to.
	follow     todo.ColumnID
	followView todo.ViewID

	// At most one of these is open.
	edit *editor
	pick *typePicker
	// newView is the list of types for a new view, open under "+ New
	// view…".
	newView *viewTypePicker
	opts    *optionList
	status  *statusedit.Editor
	// doneWhen is the list of what can mark tasks done, shown in place of
	// the page.
	doneWhen *picker.Picker
	choose   *valuePicker
	// area is the body's default, open for editing.
	area *textfield.Area
	// unsaved is the body's default when it couldn't be saved because the
	// connection was lost, to open again once nothing else is open.
	unsaved *textfield.Area
}

// New returns the settings page of the collection with the given ID. It
// loads in Init.
func New(env widget.Env, id todo.CollectionID) *Model {
	return &Model{env: env, id: id, moves: newMoves()}
}

// ForView returns the settings page of the view's collection.
func ForView(env widget.Env, id todo.ViewID) *Model {
	return &Model{env: env, view: id, moves: newMoves()}
}

func newMoves() reorder.Moves[todo.View] {
	return reorder.New(func(v todo.View) int64 { return int64(v.ID) })
}

// CanAssign says whether there is a widget, the one the page was opened
// from, that `enter` on a view fills. The canvas sets it as the page
// opens.
func (m *Model) CanAssign(ok bool) { m.canAssign = ok }

// itemKind says what a selectable row is.
type itemKind int

const (
	nameItem itemKind = iota
	// browseItem opens the collection browser.
	browseItem
	// doneWhenItem is the collection's check.
	doneWhenItem
	// viewItem is one of the collection's views.
	viewItem
	// newViewItem is "+ New view…".
	newViewItem
	// builtinItem is a built-in column: Title, Created, Updated or the
	// body.
	builtinItem
	columnItem
	addItem
	// defaultItem is a custom column's default, in "New tasks start
	// with".
	defaultItem
	// bodyItem is the text the body starts as, last in "New tasks start
	// with".
	bodyItem
)

// item is a selectable row: the Name row, "Browse tasks", "Done when", a
// view, "+ New view…", a built-in column, a custom column, "+ New column…", a custom
// column's default, or the body's.
type item struct {
	kind itemKind
	col  todo.Column
	view todo.View
}

// is reports whether it and o are the same row.
func (it item) is(o item) bool {
	return it.kind == o.kind && it.col.ID == o.col.ID && it.view.ID == o.view.ID
}

// columnsStart is the index in items of the first custom column, after
// what comes before the views, the views, "+ New view…" and the four
// built-in columns.
func (m *Model) columnsStart() int {
	return viewsStart + 1 + len(m.views) + len(m.collection.BuiltIns())
}

// viewsStart is the index in items of the first view, after Name, "Browse
// tasks" and "Done when".
const viewsStart = 3

// items lists the selectable rows in order.
func (m *Model) items() []item {
	out := []item{{kind: nameItem}, {kind: browseItem}, {kind: doneWhenItem}}
	for _, v := range m.views {
		out = append(out, item{kind: viewItem, view: v})
	}
	out = append(out, item{kind: newViewItem})
	for _, c := range m.collection.BuiltIns() {
		out = append(out, item{kind: builtinItem, col: c})
	}
	for _, c := range m.columns {
		out = append(out, item{kind: columnItem, col: c})
	}
	out = append(out, item{kind: addItem})
	for _, c := range m.columns {
		out = append(out, item{kind: defaultItem, col: c})
	}
	return append(out, item{kind: bodyItem, col: m.collection.Body()})
}

// addIndex is the index in items of "+ New column…".
func (m *Model) addIndex() int { return m.columnsStart() + len(m.columns) }

// defaultsStart is the index in items of the first column's default.
func (m *Model) defaultsStart() int { return m.addIndex() + 1 }

// selected returns the item under the cursor.
func (m *Model) selected() item {
	items := m.items()
	m.cursor = m.search.Settle(m.rows(), m.cursor)
	return items[m.cursor]
}

// rowKey tells a row from the others, for the search.
type rowKey struct {
	kind itemKind
	col  todo.ColumnID
	view todo.ViewID
}

func (it item) key() rowKey { return rowKey{it.kind, it.col.ID, it.view.ID} }

// rows are the items as a search reads them: views and columns, with the
// columns' defaults.
func (m *Model) rows() []search.Row {
	items := m.items()
	out := make([]search.Row, len(items))
	for i, it := range items {
		out[i].Key = it.key()
		switch it.kind {
		case viewItem:
			out[i].Texts = []string{it.view.Name, widget.TypeName(it.view.Type)}
		case builtinItem, bodyItem:
			out[i].Texts = []string{it.col.Name, builtIn}
		case columnItem, defaultItem:
			out[i].Texts = []string{it.col.Name, it.col.Type.String()}
		}
	}
	return out
}

// builtIn is what the page says of a built-in column.
const builtIn = "built-in"

// browsing reports whether nothing is open on the page.
func (m *Model) browsing() bool {
	return m.pick == nil && m.newView == nil && m.opts == nil && m.edit == nil && m.choose == nil && m.status == nil && m.area == nil && m.doneWhen == nil
}

// target says which row shows a text field.
type target struct {
	kind itemKind
	col  todo.ColumnID
	view todo.ViewID
	// option is the index of the option being renamed, -1 for a new one,
	// when the field is in a column's option list.
	option *int
}

// named reports whether the field names something new.
func (t target) named() bool {
	return t.kind == addItem || t.option != nil && *t.option < 0
}

// editor is an open text field. done is called with the text when it is
// saved; a name is never blank.
type editor struct {
	field textfield.Field
	on    target
	done  func(text string) tea.Cmd
}

// typePicker is the list of types, open under a column to change its
// type, or under "+ New column…" for a new column. Under a Date column it is
// also the list of how its past dates look.
type typePicker struct {
	// col is the column whose type changes; its ID is 0 for a new column
	// named name.
	col  todo.Column
	name string
	// timing is set once Date is chosen, while choosing whether it has a
	// time of day.
	timing bool
	// past is set while choosing how a Date column's past dates look.
	past   bool
	cursor int
}

// size is the number of entries in the picker's list.
func (p *typePicker) size() int {
	if p.timing || p.past {
		return 2
	}
	return len(columnTypes)
}

// optionList is a Select or Multi-select column's options, open under
// its row.
type optionList struct {
	col    todo.Column
	cursor int // len(col.Options) is "+ New option…"
	search search.List
	// color is the open list of colors, if any, for the option colored.
	color   *picker.Picker
	colored todo.OptionID
}

// rows are the entries as a search reads them.
func (o *optionList) rows() []search.Row {
	return append(search.OptionRows(o.col.Options), search.Row{})
}

// settle puts the cursor on an entry that shows.
func (o *optionList) settle() { o.cursor = o.search.Settle(o.rows(), o.cursor) }

// searched returns the search of the list the keys are for, with its rows and
// cursor and the contexts of browsing it: the page's, or that of the options
// open on it. It is nil while a text field or a list without a search is open,
// and for the status editor, which does its own.
func (m *Model) searched() (s *search.List, rows []search.Row, cursor *int, browse []keymap.Context) {
	switch {
	case m.browsing():
		return &m.search, m.rows(), &m.cursor, contexts
	case m.edit != nil, m.list() != nil:
	case m.opts != nil:
		return &m.opts.search, m.opts.rows(), &m.opts.cursor, optionContexts
	case m.choose != nil:
		return &m.choose.search, m.choose.rows(), &m.choose.cursor, valueContexts
	}
	return nil, nil, nil, nil
}

// collectionMsg carries the collection of the view the page was opened
// for.
type collectionMsg struct {
	id todo.CollectionID
}

// loadedMsg carries everything the page shows.
type loadedMsg struct {
	collection todo.Collection
	columns    []todo.Column
	views      []todo.View
	canvases   []todo.Canvas
	// moves is how many moves of views had been made before they were read.
	moves int
}

// doneMsg reports the end of a change. col is the column it added or
// changed, if any. A failed change keeps its text field open.
type doneMsg struct {
	col todo.Column
	err error
	// area is the body's default as typed, when that was the change.
	area *textfield.Area
	// then runs after a success, such as opening a new Select column's
	// options.
	then func(todo.Column)
}

// LostText implements [widget.LostText].
func (d doneMsg) LostText() string {
	if d.area == nil || !connection.Lost(d.err) {
		return ""
	}
	return d.area.Value()
}

// reopen opens a body's default that couldn't be saved, unless something
// is open.
func (m *Model) reopen() {
	if m.unsaved == nil || !m.browsing() {
		return
	}
	m.search.Stop() // which may hide its row
	m.area, m.unsaved = m.unsaved, nil
	m.cursor = len(m.items()) - 1 // its row is the last
	m.viewport.Follow()
}

// Reconfigure implements [widget.Reconfigurer].
func (m *Model) Reconfigure(env widget.Env) { m.env = env }

// Init loads the page, after the view's collection when it was opened for
// a view.
func (m *Model) Init() tea.Cmd {
	if m.id == 0 {
		return m.loadView()
	}
	return m.load()
}

func (m *Model) loadView() tea.Cmd {
	env, id := m.env, m.view
	return func() tea.Msg {
		v, err := env.Service.GetView(env.Ctx, id)
		if errors.Is(err, todo.ErrNotFound) {
			return widget.CloseMsg{}
		}
		if err != nil {
			return widget.ErrorMsg{Err: err}
		}
		return collectionMsg{id: v.Collection}
	}
}

func (m *Model) load() tea.Cmd {
	env, id, moves := m.env, m.id, m.moves.Count()
	return func() tea.Msg {
		collections, err := env.Service.ListCollections(env.Ctx)
		if err != nil {
			return widget.ErrorMsg{Err: err}
		}
		i := slices.IndexFunc(collections, func(c todo.Collection) bool { return c.ID == id })
		if i < 0 {
			return widget.CloseMsg{} // deleted meanwhile
		}
		columns, err := env.Service.ListColumns(env.Ctx, id)
		if errors.Is(err, todo.ErrNotFound) {
			return widget.CloseMsg{}
		}
		if err != nil {
			return widget.ErrorMsg{Err: err}
		}
		views, err := env.Service.ListViews(env.Ctx)
		if err != nil {
			return widget.ErrorMsg{Err: err}
		}
		canvases, err := env.Service.ListCanvases(env.Ctx)
		if err != nil {
			return widget.ErrorMsg{Err: err}
		}
		return loadedMsg{collection: collections[i], columns: columns, views: views, canvases: canvases, moves: moves}
	}
}

// Contexts returns the overlay's keymap contexts.
func (m *Model) Contexts() []keymap.Context {
	switch {
	case m.status != nil:
		return m.status.Contexts()
	case m.edit != nil && m.edit.on.named():
		return askingContexts
	case m.edit != nil:
		return editingContexts
	case m.area != nil:
		return areaContexts
	case m.doneWhen != nil:
		return m.doneWhen.Contexts()
	case m.pick != nil, m.newView != nil:
		return picker.Contexts
	case m.opts != nil && m.opts.color != nil:
		return picker.Contexts
	}
	s, _, _, browse := m.searched()
	if s.Typing() {
		return append([]keymap.Context{keymap.Searching}, browse...)
	}
	return browse
}

// Title is the overlay's title: the collection's name, then what the page
// is.
func (m *Model) Title() string {
	if !m.loaded {
		return "Collection settings"
	}
	return m.collection.Name + " · collection settings"
}

// Action handles an action. Cancel with nothing open is left to the
// canvas, which closes the overlay. An action it handles shows the cursor
// row again if the page was scrolled away from it.
func (m *Model) Action(a keymap.Action, count int) (tea.Cmd, bool) {
	cmd, ok := m.action(a, count)
	m.reopen()
	if ok {
		m.viewport.Follow()
	}
	return cmd, ok
}

// list is the list shown in place of the page, if one is open: what can mark
// tasks done, or the colors of an option or status.
func (m *Model) list() *picker.Picker {
	switch {
	case m.status != nil:
		return m.status.Colors()
	case m.opts != nil:
		return m.opts.color
	}
	return m.doneWhen
}

// Scroll implements [widget.Scroller]: that of the list shown in place of
// the page while one is open, or the page's.
func (m *Model) Scroll() widget.Scroll {
	if l := m.list(); l != nil {
		return l.Scroll()
	}
	return m.viewport.Scroll()
}

// ScrollTo implements [widget.Scroller].
func (m *Model) ScrollTo(first int) {
	if l := m.list(); l != nil {
		l.ScrollTo(first)
		return
	}
	m.viewport.ScrollTo(first)
}

// Click handles a left click on line y of the body: it moves the cursor to the
// row there, of the list that is open or else of the page, and a double click
// does what enter does on it. While a text field is open it does nothing.
func (m *Model) Click(_, y int) (tea.Cmd, keymap.Action) {
	if l := m.list(); l != nil {
		return nil, l.Click(y)
	}
	if !m.loaded || m.edit != nil || m.area != nil || m.status != nil && m.status.Naming() {
		return nil, ""
	}
	switch {
	case m.status != nil:
		return nil, m.status.Click(&m.viewport, y)
	case m.pick != nil:
		return nil, m.viewport.Click(y, &m.pick.cursor, keymap.Select)
	case m.newView != nil:
		return nil, m.viewport.Click(y, &m.newView.cursor, keymap.Select)
	}
	s, rows, cursor, _ := m.searched()
	return nil, s.Click(&m.viewport, y, rows, cursor, keymap.Select)
}

func (m *Model) action(a keymap.Action, count int) (tea.Cmd, bool) {
	switch {
	case m.status != nil:
		if cmd, ok := m.status.Action(a, count, m.viewport.RowsShown()); ok {
			return cmd, true
		}
		if a == keymap.Cancel {
			m.status = nil
			return nil, true
		}
		return nil, false
	case m.edit != nil:
		return m.editAction(a)
	case m.area != nil:
		return m.areaAction(a)
	case m.id == 0:
		return nil, false
	case m.pick != nil:
		return m.pickAction(a, count)
	case m.newView != nil:
		return m.newViewAction(a, count)
	case m.opts != nil:
		return m.optionAction(a, count)
	case m.choose != nil:
		return m.chooseAction(a, count)
	case m.doneWhen != nil:
		cmd, open, ok := m.doneWhen.Action(a, count)
		if !open {
			m.doneWhen = nil
		}
		return cmd, ok
	case !m.loaded:
		return nil, false
	}
	if m.search.Action(a) {
		m.selected() // moves the cursor to a match
		return nil, true
	}
	if moved, ok := m.search.Move(a, count, m.rows(), m.cursor, m.viewport.RowsShown()); ok {
		m.cursor = moved
		return nil, true
	}
	it := m.selected()
	if a != keymap.DeleteItem {
		m.search.Hold(it.key()) // whatever it is changed to
	}
	switch a {
	case keymap.Select:
		switch it.kind {
		case nameItem:
			m.edit = &editor{field: textfield.New(m.collection.Name), on: target{kind: nameItem}, done: m.renameCollection}
		case builtinItem:
			m.edit = &editor{field: textfield.New(it.col.Name), on: target{kind: builtinItem, col: it.col.ID}, done: m.renameBuiltIn(it.col)}
		case columnItem:
			m.edit = &editor{field: textfield.New(it.col.Name), on: target{kind: columnItem, col: it.col.ID}, done: m.renameColumn(it.col)}
		case addItem:
			m.startAdd()
		case browseItem:
			id := m.collection.ID
			return func() tea.Msg { return widget.BrowseMsg{Collection: id} }, true
		case doneWhenItem:
			m.doneWhen = picker.DoneWhen(m.columns, m.collection.Check, m.setCheck)
		case viewItem:
			if !m.canAssign {
				return nil, true
			}
			v := it.view
			return m.env.Asking(func() tea.Msg { return widget.AssignViewMsg{View: v} }), true
		case newViewItem:
			m.startNewView()
		case defaultItem:
			return m.editDefault(it.col), true
		case bodyItem:
			a := textfield.NewArea(m.collection.BodyDefault)
			m.area = &a
		}
	case keymap.RenameItem:
		switch it.kind {
		case viewItem:
			if it.view.Locked {
				return m.refuseLocked(it.view), true
			}
			m.edit = &editor{field: textfield.New(it.view.Name), on: target{kind: viewItem, view: it.view.ID}, done: m.renameView(it.view)}
		case nameItem, builtinItem, columnItem:
			return m.action(keymap.Select, count)
		default:
			return nil, false
		}
	case keymap.AddItem:
		if it.kind == viewItem || it.kind == newViewItem {
			m.startNewView()
		} else {
			m.startAdd()
		}
	case keymap.ChangeType:
		if it.kind != columnItem {
			return nil, false
		}
		m.pick = &typePicker{col: it.col, cursor: slices.Index(columnTypes, it.col.Type)}
	case keymap.EditOptions:
		if it.kind != columnItem || (!hasOptions(it.col.Type) && it.col.Type != todo.TypeStatus && it.col.Type != todo.TypeDate) {
			return nil, false
		}
		if it.col.Type == todo.TypeDate {
			m.pick = &typePicker{col: it.col, past: true}
			if it.col.Overdue {
				m.pick.cursor = 1
			}
			return nil, true
		}
		m.openOptions(it.col)
	case keymap.MoveItemUp, keymap.MoveItemDown:
		if it.kind != viewItem {
			return nil, false
		}
		if a == keymap.MoveItemUp {
			return m.moveView(-1), true
		}
		return m.moveView(1), true
	case keymap.DeleteItem:
		switch it.kind {
		case columnItem:
			return m.askDelete(it.col), true
		case viewItem:
			if it.view.Locked {
				return m.refuseLocked(it.view), true
			}
			return m.deleteView(it.view), true
		case defaultItem:
			return m.setDefault(it.col.ID, todo.Default{}), true
		case bodyItem:
			return m.setBodyDefault("", nil), true
		}
		return nil, false
	default:
		return nil, false
	}
	return nil, true
}

// editAction handles an action while a text field is open. A blank name keeps
// the field open and says so; a blank default is none.
func (m *Model) editAction(a keymap.Action) (tea.Cmd, bool) {
	text, names := m.edit.field.Value(), m.edit.on.kind != defaultItem
	if names {
		a = widget.LeaveNamed(a, text)
	}
	switch a {
	case keymap.SaveEdit, keymap.SaveEditNext, keymap.LeaveEdit:
		if names && strings.TrimSpace(text) == "" {
			return widget.EmptyCmd("the name"), true
		}
		return m.edit.done(text), true
	case keymap.CancelEdit:
		m.edit = nil
	case keymap.DeleteWord, keymap.DeleteToStart:
		m.edit.field.Delete(a)
	default:
		return nil, false
	}
	return nil, true
}

// areaAction handles an action while the body's default is open: as on
// the task page, esc saves the lines typed, and only a keymap that binds
// cancelling there can drop them.
func (m *Model) areaAction(a keymap.Action) (tea.Cmd, bool) {
	switch a {
	case keymap.CancelEdit:
		m.area = nil
	case keymap.SaveEdit:
		// Line breaks typed at the end show nothing: they are dropped.
		text := strings.TrimRight(m.area.Value(), "\n")
		if strings.TrimSpace(text) == "" {
			text = ""
		}
		area := m.area
		m.area = nil
		return m.setBodyDefault(text, area), true
	case keymap.DeleteWord, keymap.DeleteToStart:
		m.area.Delete(a)
	default:
		return nil, false
	}
	return nil, true
}

// setBodyDefault saves the text the body of each new task starts as; ""
// clears it. area is where it was typed, if it was.
func (m *Model) setBodyDefault(text string, area *textfield.Area) tea.Cmd {
	if text == m.collection.BodyDefault {
		return nil
	}
	env, id := m.env, m.id
	return env.Saving(func() (tea.Msg, error) {
		_, err := env.Service.SetBodyDefault(env.Ctx, id, text)
		return doneMsg{err: err, area: area}, err
	})
}

// setCheck saves what marks the collection's tasks done. None is saved even
// when it was none, so that a column in the Trash doesn't bring its own
// back.
func (m *Model) setCheck(c todo.Check) tea.Cmd {
	if c == m.collection.Check && !c.IsZero() {
		return nil
	}
	env, id := m.env, m.id
	return env.Saving(func() (tea.Msg, error) {
		_, err := env.Service.SetCheck(env.Ctx, id, c)
		return doneMsg{err: err}, err
	})
}

// renameCollection saves a new name for the collection. An unchanged one
// just closes the field.
func (m *Model) renameCollection(text string) tea.Cmd {
	name := strings.TrimSpace(text)
	if name == m.collection.Name {
		m.edit = nil
		return nil
	}
	env, id := m.env, m.id
	return env.Saving(func() (tea.Msg, error) {
		_, err := env.Service.RenameCollection(env.Ctx, id, name)
		return doneMsg{err: err}, err
	})
}

// renameBuiltIn returns the editor's done function saving a new name
// for built-in column c. An unchanged one just closes the field.
func (m *Model) renameBuiltIn(c todo.Column) func(string) tea.Cmd {
	return func(text string) tea.Cmd {
		name := strings.TrimSpace(text)
		if name == c.Name {
			m.edit = nil
			return nil
		}
		env, id := m.env, m.id
		return env.Saving(func() (tea.Msg, error) {
			_, err := env.Service.RenameBuiltIn(env.Ctx, id, c.ID, name)
			return doneMsg{err: err}, err
		})
	}
}

// renameColumn returns the editor's done function renaming column c.
func (m *Model) renameColumn(c todo.Column) func(string) tea.Cmd {
	return func(text string) tea.Cmd {
		name := strings.TrimSpace(text)
		if name == c.Name {
			m.edit = nil
			return nil
		}
		env := m.env
		c.Name = name
		return env.Saving(func() (tea.Msg, error) {
			col, err := env.Service.UpdateColumn(env.Ctx, c)
			return doneMsg{col: col, err: err}, err
		})
	}
}

// renameView returns the editor's done function renaming view v. An
// unchanged name just closes the field.
func (m *Model) renameView(v todo.View) func(string) tea.Cmd {
	return func(text string) tea.Cmd {
		name := strings.TrimSpace(text)
		if name == v.Name {
			m.edit = nil
			return nil
		}
		env, id := m.env, v.ID
		return env.Saving(func() (tea.Msg, error) {
			v, err := env.Service.GetView(env.Ctx, id)
			if err == nil {
				v.Name = name
				_, err = env.Service.SaveView(env.Ctx, v)
			}
			return doneMsg{err: err}, err
		})
	}
}

// refuseLocked says that v, a locked view, can't be renamed or deleted. The
// command palette unlocks the view of the focused widget, which this one's may
// not be.
func (m *Model) refuseLocked(v todo.View) tea.Cmd {
	return widget.ErrorCmd(m.env.Locked("View", v.Name, "show it in a widget"))
}

// moveView moves the view under the cursor past the one before it, for a step
// of -1, or after it, for 1, of those that show, and the cursor with it. At
// either end of the views it does nothing. A locked view moves too: its place is
// the list's.
func (m *Model) moveView(step int) tea.Cmd {
	shown := m.search.Shown(m.rows())
	to := shown[slices.Index(shown, m.cursor)+step] // rows that always show are on both sides
	views, cmd := m.moves.Move(m.views, m.cursor-viewsStart, to-viewsStart, m.saveMove())
	m.reorder(views)
	return m.env.Saving(cmd)
}

// saveMove returns what saves a move of a view.
func (m *Model) saveMove() reorder.Save {
	env := m.env
	return func(id, before int64) error {
		if err := env.Service.MoveView(env.Ctx, todo.ViewID(id), todo.ViewID(before)); err != nil {
			return fmt.Errorf("moving view: %w", err)
		}
		return nil
	}
}

// moved handles the end of saving a move of a view, and saves the next. After
// the last the page is read again.
func (m *Model) moved(msg reorder.SavedMsg) tea.Cmd {
	views, next := m.moves.Saved(msg, m.views, m.saveMove())
	m.reorder(views)
	if next != nil || connection.Lost(msg.Err) { // then it is read again after reconnecting
		return m.env.Saving(next)
	}
	return m.load()
}

// reorder shows the views in another order, the cursor staying on its row.
func (m *Model) reorder(views []todo.View) {
	on := m.selected()
	m.views = views
	if i := slices.IndexFunc(m.items(), on.is); i >= 0 {
		m.cursor = i
	}
	m.selected() // clamps the cursor
}

// viewDeletedMsg reports the end of deleting a view.
type viewDeletedMsg struct {
	err error
}

// deleteView moves view v to the Trash. Its row goes at once, and comes
// back if the delete fails.
func (m *Model) deleteView(v todo.View) tea.Cmd {
	m.views = slices.DeleteFunc(slices.Clone(m.views), func(o todo.View) bool { return o.ID == v.ID })
	m.selected() // clamps the cursor
	return m.env.Asking(widget.Delete(todo.InTrash(v.ID), v.Name, func(err error) tea.Msg { return viewDeletedMsg{err} }))
}

// viewTypePicker is the list of view types, open under "+ New view…".
type viewTypePicker struct {
	cursor int
}

// startNewView opens the list of types for a new view, under its row. A search
// ends, as it does when a task is added.
func (m *Model) startNewView() {
	m.search.Stop()
	m.cursor = viewsStart + len(m.views)
	m.newView = &viewTypePicker{}
}

// newViewAction handles an action while the list of view types is open:
// choosing one makes a view of that type of the collection.
func (m *Model) newViewAction(a keymap.Action, count int) (tea.Cmd, bool) {
	p := m.newView
	if moved, ok := widget.MoveCursor(a, count, p.cursor, len(widget.ViewTypes), m.viewport.RowsShown()); ok {
		p.cursor = moved
		return nil, true
	}
	switch a {
	case keymap.Select:
		m.newView = nil
		return m.createView(widget.ViewTypes[p.cursor]), true
	case keymap.Cancel:
		m.newView = nil
		return nil, true
	}
	return nil, false
}

// viewCreatedMsg reports a view made from "+ New view…", which the cursor
// goes to.
type viewCreatedMsg struct {
	view todo.View
	err  error
}

// createView makes a view of type typ of the collection, named as the
// empty widget names one (see [widget.NewView]).
func (m *Model) createView(typ todo.ViewType) tea.Cmd {
	env, c := m.env, m.collection
	return env.Saving(func() (tea.Msg, error) {
		v, err := widget.NewView(env, c, typ)
		return viewCreatedMsg{view: v, err: err}, err
	})
}

// startAdd opens the name field of a new column, on "+ New column…". A search
// ends, as it does when a task is added.
func (m *Model) startAdd() {
	m.startAddWith("")
}

func (m *Model) startAddWith(name string) {
	m.search.Stop()
	m.cursor = m.addIndex()
	m.edit = &editor{field: textfield.New(name), on: target{kind: addItem}, done: func(text string) tea.Cmd {
		name := strings.TrimSpace(text)
		m.edit = nil
		m.pick = &typePicker{name: name}
		return nil
	}}
}

// pickAction handles an action while the type list is open.
func (m *Model) pickAction(a keymap.Action, count int) (tea.Cmd, bool) {
	p := m.pick
	if moved, ok := widget.MoveCursor(a, count, p.cursor, p.size(), m.viewport.RowsShown()); ok {
		p.cursor = moved
		return nil, true
	}
	switch a {
	case keymap.Select:
		if p.past {
			return m.setOverdue(p.cursor == 1), true
		}
		if !p.timing {
			if t := columnTypes[p.cursor]; t == todo.TypeDate {
				p.timing = true
				p.cursor = 0
				if p.col.Type == todo.TypeDate && p.col.HasTime {
					p.cursor = 1
				}
				return nil, true
			}
			return m.pickType(columnTypes[p.cursor], false), true
		}
		return m.pickType(todo.TypeDate, p.cursor == 1), true
	case keymap.Cancel:
		m.pick = nil
		return nil, true
	}
	return nil, false
}

// setOverdue saves whether past dates of the picker's column show as overdue.
func (m *Model) setOverdue(on bool) tea.Cmd {
	env, c := m.env, m.pick.col
	m.pick = nil
	if on == c.Overdue {
		return nil
	}
	c.Overdue = on
	return env.Saving(func() (tea.Msg, error) {
		col, err := env.Service.UpdateColumn(env.Ctx, c)
		return doneMsg{col: col, err: err}, err
	})
}

// pickType carries out the type chosen in the picker: it adds the new
// column, or changes the column's type after a warning counting the
// collection's tasks that lose a value. Turning off a Date's time of day
// asks only when some task's date has a time, counting those. A Date column
// chosen again with another time setting just changes that. A new or
// retyped Select or Multi-select column then opens its options.
func (m *Model) pickType(t todo.ColumnType, hasTime bool) tea.Cmd {
	p := m.pick
	m.pick = nil
	env := m.env
	openOptions := m.openOptions
	if p.col.ID == 0 {
		c := todo.Column{CollectionID: m.id, Name: p.name, Type: t, HasTime: hasTime}
		return env.Saving(func() (tea.Msg, error) {
			col, err := env.Service.AddColumn(env.Ctx, c)
			if err != nil {
				return addFailedMsg{name: c.Name, err: err}, err
			}
			return doneMsg{col: col, then: openOptions}, nil
		})
	}

	c := p.col
	if t == c.Type {
		if t != todo.TypeDate || hasTime == c.HasTime {
			return nil
		}
		c.HasTime = hasTime
		save := func() (tea.Msg, error) {
			col, err := env.Service.UpdateColumn(env.Ctx, c)
			return doneMsg{col: col, err: err}, err
		}
		if hasTime {
			return env.Saving(save)
		}
		prompt := func(n int) string {
			if n == 0 {
				return "" // nothing is lost: no need to ask
			}
			return widget.TimeOffPrompt(c.Name, n)
		}
		return widget.ConfirmLoss(env, m.id, c.ID, widget.HasTime, prompt, env.SavingLater(save))
	}
	from := c.Type
	c.Type, c.HasTime, c.Overdue, c.Options, c.Categories = t, hasTime, false, nil, nil
	prompt := func(n int) string { return retypePrompt(c.Name, from, t, n) }
	return widget.ConfirmLoss(env, m.id, c.ID, nil, prompt, env.SavingLater(func() (tea.Msg, error) {
		col, err := env.Service.ChangeColumnType(env.Ctx, c)
		return doneMsg{col: col, err: err, then: openOptions}, err
	}))
}

// retypePrompt asks to change column name from type from to type to, n
// of the collection's tasks having a value in it, such as `Change "Store"
// from Text to Select? This deletes its values from 12 tasks, and filters
// and sorts on it are removed.`
func retypePrompt(name string, from, to todo.ColumnType, n int) string {
	lost := "This deletes " + widget.ItsValues(n) + " from " + widget.Tasks(n)
	if n == 0 {
		lost = "No task has a value in it"
	}
	return fmt.Sprintf("Change %q from %s to %s? %s, and filters and sorts on it are removed.", name, from, to, lost)
}

// openOptions opens column c's options, or its statuses for a Status
// column; other types have neither.
func (m *Model) openOptions(c todo.Column) {
	switch {
	case hasOptions(c.Type):
		m.opts = &optionList{col: c}
	case c.Type == todo.TypeStatus:
		env := m.env
		m.status = statusedit.New(env, c, func(c todo.Column) tea.Cmd {
			return env.Saving(func() (tea.Msg, error) {
				col, err := env.Service.UpdateColumn(env.Ctx, c)
				return statusSavedMsg{col: col, err: err}, err
			})
		})
	}
}

// statusSavedMsg reports the end of a change made in the open status
// editor.
type statusSavedMsg struct {
	col todo.Column
	err error
}

// addFailedMsg reports a failed column add: the name field opens again
// with the name, to fix it.
type addFailedMsg struct {
	name string
	err  error
}

// askDelete confirms deleting column c, which takes its values from
// every task of the collection: the question counts those that have one.
func (m *Model) askDelete(c todo.Column) tea.Cmd {
	env, coll := m.env, m.collection.Name
	prompt := func(n int) string { return widget.DeleteColumnPrompt(c.Name, coll, n) }
	done := func(err error) tea.Msg { return doneMsg{err: err} }
	return widget.ConfirmLoss(env, m.id, c.ID, nil, prompt, widget.Delete(todo.InTrash(c.ID), c.Name, done))
}

// optionAction handles an action while a column's options are open.
// Every change is saved at once.
func (m *Model) optionAction(a keymap.Action, count int) (tea.Cmd, bool) {
	o := m.opts
	if o.color != nil {
		cmd, open, ok := o.color.Action(a, count)
		if !open {
			o.color = nil
		}
		return cmd, ok
	}
	if o.search.Action(a) {
		o.settle()
		return nil, true
	}
	if moved, ok := o.search.Move(a, count, o.rows(), o.cursor, m.viewport.RowsShown()); ok {
		o.cursor = moved
		return nil, true
	}
	opts := o.col.Options
	onOption := o.cursor < len(opts)
	if onOption && a != keymap.DeleteItem {
		o.search.Hold(opts[o.cursor].ID) // whatever it is changed to
	}
	switch a {
	case keymap.RenameItem:
		if onOption {
			return m.optionAction(keymap.Select, count)
		}
	case keymap.Select:
		if onOption {
			i := o.cursor
			m.edit = &editor{field: textfield.New(opts[i].Label), on: target{kind: columnItem, col: o.col.ID, option: &i}, done: m.optionName(i)}
			return nil, true
		}
		m.newOption()
	case keymap.SetColor:
		if onOption {
			o.colored, o.color = opts[o.cursor].ID, picker.Color(opts[o.cursor], m.setColor)
		}
	case keymap.AddItem:
		m.newOption()
	case keymap.DeleteItem:
		if !onOption {
			return nil, true
		}
		i := o.cursor
		rest := slices.Delete(slices.Clone(opts), i, i+1)
		o := opts[i]
		prompt := func(n int) string { return widget.DeleteOptionPrompt(fmt.Sprintf("option %q", o.Label), n) }
		return widget.ConfirmLoss(m.env, m.id, m.opts.col.ID, widget.HasOption(o.ID), prompt, m.env.SavingLater(m.optionsSave(rest, i))), true
	case keymap.MoveItemUp, keymap.MoveItemDown:
		moved, to, ok := search.Shift(&o.search, a, opts, o.rows(), o.cursor)
		if !ok {
			return nil, true
		}
		return m.env.Saving(m.optionsSave(moved, to)), true
	case keymap.Cancel:
		m.opts = nil
	default:
		return nil, false
	}
	return nil, true
}

// setColor saves the color chosen for the option whose colors are listed.
func (m *Model) setColor(c todo.Color) tea.Cmd {
	opts, i, ok := picker.Recolor(m.opts.col.Options, m.opts.colored, c)
	if !ok {
		return nil
	}
	return m.env.Saving(m.optionsSave(opts, i))
}

// newOption opens the name field of a new option, on the last row. A search
// ends, as it does when a task is added.
func (m *Model) newOption() {
	m.opts.search.Stop()
	m.opts.cursor = len(m.opts.col.Options)
	i := -1
	m.edit = &editor{field: textfield.New(""), on: target{kind: columnItem, col: m.opts.col.ID, option: &i}, done: m.optionName(-1)}
}

// optionName returns the editor's done function naming option i of the
// open column, or a new option when i is -1.
func (m *Model) optionName(i int) func(string) tea.Cmd {
	return func(text string) tea.Cmd {
		label := strings.TrimSpace(text)
		if m.opts == nil {
			return nil
		}
		opts := slices.Clone(m.opts.col.Options)
		if i < 0 {
			return m.env.Saving(m.optionsSave(append(opts, todo.Option{Label: label}), len(opts)))
		}
		if opts[i].Label == label {
			m.edit = nil
			return nil
		}
		opts[i].Label = label
		return m.env.Saving(m.optionsSave(opts, i))
	}
}

// optionsSavedMsg reports the end of a change to the open column's
// options; the cursor goes to entry cursor.
type optionsSavedMsg struct {
	col    todo.Column
	cursor int
	err    error
}

// optionsSave is what saves opts as the open column's options, for
// [widget.Env.Saving].
func (m *Model) optionsSave(opts []todo.Option, cursor int) widget.Save {
	env, c := m.env, m.opts.col
	c.Options = opts
	return func() (tea.Msg, error) {
		col, err := env.Service.UpdateColumn(env.Ctx, c)
		return optionsSavedMsg{col: col, cursor: cursor, err: err}, err
	}
}

// Text types into the open text field.
func (m *Model) Text(msg tea.KeyPressMsg) tea.Cmd {
	if m.status != nil {
		m.status.Text(msg)
		return nil
	}
	switch {
	case m.edit != nil:
		m.edit.field.Key(msg)
	case m.area != nil:
		m.area.Key(msg)
		m.viewport.Follow()
	case m.doneWhen != nil:
		m.doneWhen.Text(msg)
	default:
		if s, rows, cursor, _ := m.searched(); s != nil {
			s.Key(msg)
			*cursor = s.Settle(rows, *cursor)
			m.viewport.Follow()
		}
	}
	return nil
}

// OpenField implements [textfield.Owner].
func (m *Model) OpenField() textfield.Editor {
	switch {
	case m.status != nil:
		return m.status.OpenField()
	case m.edit != nil:
		return &m.edit.field
	case m.area != nil:
		return m.area
	}
	return nil
}

// Update handles the page's own results and service events.
func (m *Model) Update(msg tea.Msg) tea.Cmd {
	if cmd, ok := statusedit.Update(msg); ok {
		return cmd
	}
	switch msg := msg.(type) {
	case statusSavedMsg:
		if m.status == nil || m.status.Column().ID != msg.col.ID && msg.err == nil {
			return tea.Batch(widget.ErrorCmd(msg.err), m.load())
		}
		if msg.err != nil {
			m.status.Failed()
			return widget.ErrorCmd(msg.err)
		}
		m.status.Saved(msg.col)
		return m.load()
	case collectionMsg:
		m.id = msg.id
		return m.load()
	case loadedMsg:
		if m.moves.Outdated(msg.moves) {
			return nil // it is read again after the last move
		}
		m.show(msg)
	case reorder.SavedMsg:
		return m.moved(msg)
	case doneMsg:
		if msg.LostText() != "" {
			m.unsaved = msg.area
			m.reopen()
		}
		if msg.err != nil {
			return widget.ErrorCmd(msg.err) // a text field stays open to fix
		}
		m.edit = nil
		if msg.col.ID != 0 {
			m.follow = msg.col.ID
		}
		if msg.then != nil {
			msg.then(msg.col)
		}
		return m.load()
	case viewDeletedMsg:
		return tea.Batch(widget.ErrorCmd(msg.err), m.load())
	case viewCreatedMsg:
		if msg.err != nil {
			return widget.ErrorCmd(msg.err)
		}
		m.followView = msg.view.ID
		return m.load()
	case widget.AssignViewMsg:
		// The view is in the widget: the page, and the manager it may
		// have been opened from, are done.
		return widget.CloseAll
	case addFailedMsg:
		m.startAddWith(msg.name)
		return widget.ErrorCmd(msg.err)
	case optionsSavedMsg:
		if msg.err != nil {
			return widget.ErrorCmd(msg.err)
		}
		m.edit = nil
		if m.opts != nil && m.opts.col.ID == msg.col.ID {
			m.opts.col = msg.col
			m.opts.cursor = msg.cursor
			m.opts.settle()
		}
		return m.load()
	case todo.Event:
		switch {
		case m.id == 0:
			if msg.Kind == todo.Resync {
				return m.Init()
			}
		case msg.Kind == todo.TaskCreated, msg.Kind == todo.TaskUpdated, msg.Kind == todo.TaskDeleted:
			// The page shows no tasks.
		default:
			return m.load()
		}
	case tea.PasteMsg:
		if m.status != nil {
			m.status.Paste(msg.Content)
		}
		switch {
		case m.edit != nil:
			m.edit.field.Paste(msg.Content)
		case m.area != nil:
			m.area.Paste(msg.Content)
		case m.doneWhen != nil:
			m.doneWhen.Paste(msg.Content)
		default:
			if s, rows, cursor, _ := m.searched(); s != nil {
				s.Paste(msg.Content)
				*cursor = s.Settle(rows, *cursor)
				m.viewport.Follow()
			}
		}
	}
	return nil
}

// show shows freshly loaded data, keeping the cursor on its item, and
// closes what was open on a column that has gone.
func (m *Model) show(msg loadedMsg) {
	var on item
	if m.loaded {
		on = m.selected()
	}
	m.collection, m.columns, m.canvases, m.loaded = msg.collection, msg.columns, msg.canvases, true
	m.views = nil
	for _, v := range msg.views {
		if v.Collection == m.id {
			m.views = append(m.views, v)
		}
	}
	find := func(id todo.ColumnID) (todo.Column, int, bool) {
		i := slices.IndexFunc(m.columns, func(c todo.Column) bool { return c.ID == id })
		if i < 0 {
			return todo.Column{}, -1, false
		}
		return m.columns[i], i, true
	}
	findView := func(id todo.ViewID) int {
		return slices.IndexFunc(m.views, func(v todo.View) bool { return v.ID == id })
	}
	switch {
	case m.follow != 0:
		if _, i, ok := find(m.follow); ok {
			m.cursor = i + m.columnsStart()
		}
		m.follow = 0
	case m.followView != 0:
		if i := findView(m.followView); i >= 0 {
			m.cursor = viewsStart + i
		}
		m.followView = 0
	case on.kind == viewItem:
		if i := findView(on.view.ID); i >= 0 {
			m.cursor = viewsStart + i
		}
	case on.kind == newViewItem:
		m.cursor = viewsStart + len(m.views)
	case on.kind == builtinItem:
		if i := slices.IndexFunc(m.collection.BuiltIns(), func(c todo.Column) bool { return c.ID == on.col.ID }); i >= 0 {
			m.cursor = viewsStart + len(m.views) + 1 + i
		}
	case on.kind == columnItem:
		if _, i, ok := find(on.col.ID); ok {
			m.cursor = i + m.columnsStart()
		}
	case on.kind == addItem:
		m.cursor = m.addIndex()
	case on.kind == defaultItem:
		if _, i, ok := find(on.col.ID); ok {
			m.cursor = m.defaultsStart() + i
		}
	case on.kind == bodyItem:
		m.cursor = len(m.items()) - 1
	}
	m.selected() // clamps the cursor
	if m.opts != nil {
		if c, _, ok := find(m.opts.col.ID); ok && hasOptions(c.Type) {
			m.opts.col = c
			m.opts.settle()
			if _, ok := c.Option(m.opts.colored); !ok {
				m.opts.color = nil
			}
		} else {
			m.opts = nil
		}
	}
	if m.status != nil {
		if c, _, ok := find(m.status.Column().ID); ok && c.Type == todo.TypeStatus {
			m.status.Reload(c)
		} else {
			m.status = nil
		}
	}
	if v := m.choose; v != nil {
		if c, _, ok := find(v.col.ID); ok && (hasOptions(c.Type) || c.Type == todo.TypeStatus) && len(choices(c)) > 0 {
			v.col = c
			v.settle()
		} else {
			m.choose = nil
		}
	}
	if p := m.pick; p != nil && p.col.ID != 0 {
		c, _, ok := find(p.col.ID)
		switch {
		case !ok, p.past && c.Type != todo.TypeDate:
			m.pick = nil
		case p.past:
			p.col = c
		}
	}
	if e := m.edit; e != nil && e.on.kind == viewItem && findView(e.on.view) < 0 {
		m.edit = nil
	}
	if e := m.edit; e != nil && (e.on.kind == columnItem || e.on.kind == defaultItem) {
		if _, _, ok := find(e.on.col); !ok || (e.on.option != nil && m.opts == nil) {
			m.edit = nil
		}
	}
}

// Hints lists what the keys do now, for the footer, which words them
// with HintLabel.
func (m *Model) Hints() []keymap.Action {
	if m.doneWhen != nil {
		return m.doneWhen.Hints()
	}
	var out []keymap.Action
	for _, h := range m.hints() {
		out = append(out, h.action)
	}
	if s, _, _, _ := m.searched(); m.loaded && s != nil {
		out = s.Hints(out)
		if i := slices.Index(out, keymap.Cancel); i >= 0 && m.browsing() && m.selected().kind == viewItem && !m.search.Typing() {
			out = slices.Insert(out, i, keymap.MoveItemUp)
		}
	}
	return out
}

// HintLabel words a hint as the page means it now ("rename", "browse"),
// or "" for the action's own description.
func (m *Model) HintLabel(a keymap.Action) string {
	if m.doneWhen != nil {
		if l := m.doneWhen.HintLabel(a); l != "" {
			return l
		}
	}
	if s, _, _, _ := m.searched(); s != nil {
		if l := s.HintLabel(a); l != "" {
			return l
		}
	}
	if m.browsing() && a == keymap.MoveItemUp {
		return "move"
	}
	for _, h := range m.hints() {
		if h.action == a {
			return h.desc
		}
	}
	return ""
}

// hint is an action with what it does here.
type hint struct {
	action keymap.Action
	desc   string
}

func (m *Model) hints() []hint {
	switch {
	case m.status != nil:
		var out []hint
		for _, h := range m.status.Hints() {
			out = append(out, hint{h.Action, h.Desc})
		}
		return out
	case m.edit != nil:
		return []hint{{keymap.SaveEdit, "save"}, {keymap.CancelEdit, "cancel"}}
	case m.area != nil:
		return []hint{{keymap.SaveEdit, "save"}, {keymap.CancelEdit, "cancel"}}
	case m.id == 0:
		return []hint{{keymap.Cancel, "close"}}
	case m.pick != nil, m.newView != nil, m.doneWhen != nil:
		return []hint{{keymap.Select, "choose"}, {keymap.Cancel, "back"}}
	case m.opts != nil && m.opts.color != nil:
		return []hint{{keymap.Select, "choose"}, {keymap.Cancel, "back"}}
	case m.opts != nil && m.opts.cursor == len(m.opts.col.Options):
		return []hint{{keymap.Select, "new option"}, {keymap.Cancel, "done"}}
	case m.opts != nil:
		return []hint{{keymap.AddItem, "add"}, {keymap.Select, "rename"}, {keymap.SetColor, "color"}, {keymap.DeleteItem, "delete"},
			{keymap.MoveItemUp, "move"}, {keymap.Cancel, "done"}}
	case m.choose != nil && m.choose.multi():
		return []hint{{keymap.ToggleItem, "toggle"}, {keymap.Select, "save"}, {keymap.Cancel, "back"}}
	case m.choose != nil:
		return []hint{{keymap.Select, "choose"}, {keymap.Cancel, "back"}}
	case !m.loaded:
		return []hint{{keymap.Cancel, "close"}}
	}
	switch it := m.selected(); it.kind {
	case browseItem:
		return []hint{{keymap.Select, "browse"}, {keymap.Cancel, "close"}}
	case doneWhenItem:
		return []hint{{keymap.Select, "choose"}, {keymap.Cancel, "close"}}
	case nameItem:
		return []hint{{keymap.Select, "rename"}, {keymap.Cancel, "close"}}
	case builtinItem:
		return []hint{{keymap.Select, "rename"}, {keymap.AddItem, "new column"}, {keymap.Cancel, "close"}}
	case viewItem:
		var out []hint
		if m.canAssign {
			out = append(out, hint{keymap.Select, "show"})
		}
		if !it.view.Locked {
			out = append(out, hint{keymap.RenameItem, "rename"}, hint{keymap.DeleteItem, "delete"})
		}
		return append(out, hint{keymap.AddItem, "new view"}, hint{keymap.Cancel, "close"})
	case newViewItem:
		return []hint{{keymap.Select, "new view"}, {keymap.Cancel, "close"}}
	case columnItem:
		out := []hint{{keymap.Select, "rename"}, {keymap.ChangeType, "type"}}
		switch {
		case hasOptions(it.col.Type):
			out = append(out, hint{keymap.EditOptions, "options"})
		case it.col.Type == todo.TypeStatus:
			out = append(out, hint{keymap.EditOptions, "statuses"})
		case it.col.Type == todo.TypeDate:
			out = append(out, hint{keymap.EditOptions, "past dates"})
		}
		return append(out, hint{keymap.DeleteItem, "delete"}, hint{keymap.AddItem, "new column"}, hint{keymap.Cancel, "close"})
	case defaultItem:
		set := "set"
		switch {
		case it.col.Type == todo.TypeCheckbox:
			set = "toggle"
		case hasOptions(it.col.Type):
			set = "choose"
		}
		return []hint{{keymap.Select, set}, {keymap.DeleteItem, "clear"}, {keymap.Cancel, "close"}}
	case bodyItem:
		return []hint{{keymap.Select, "edit"}, {keymap.DeleteItem, "clear"}, {keymap.Cancel, "close"}}
	}
	return []hint{{keymap.Select, "new column"}, {keymap.Cancel, "close"}}
}

// showingIn returns the names of the canvases that show the view with the
// given ID.
func showingIn(canvases []todo.Canvas, id todo.ViewID) []string {
	var names []string
	for _, c := range canvases {
		if n, _ := todo.Usage([]todo.Canvas{c}, id); n > 0 {
			names = append(names, c.Name)
		}
	}
	return names
}

// typeText describes a column's type, as in "Date · with time · overdue" or
// "Select · 3 options".
func typeText(c todo.Column) string {
	s := c.Type.String()
	if c.HasTime {
		s += " · with time"
	}
	switch {
	case c.Overdue:
		s += " · overdue"
	case hasOptions(c.Type) && len(c.Options) == 1:
		s += " · 1 option"
	case hasOptions(c.Type):
		s += fmt.Sprintf(" · %d options", len(c.Options))
	case c.Type == todo.TypeStatus:
		s += " · " + statusedit.Summary(c)
	}
	return s
}

// labelWidth is the width of the labels of the rows at the top, as in View
// settings.
const labelWidth = 12

// typeWidth is the width of the widest view type's name, which where a
// view is shown follows.
const typeWidth = len("Checklist")

// pad pads s with spaces to width cells.
func pad(s string, width int) string {
	return s + strings.Repeat(" ", max(0, width-ansi.StringWidth(s)))
}

// heading styles a section heading.
var heading = widget.Faint.Bold()

// View renders the page under the search line, scrolled so that the cursor row
// shows.
func (m *Model) View(width, maxHeight int) string {
	if l := m.list(); l != nil {
		return l.View(m.env, width, maxHeight)
	}
	var lines []string
	var stops []int
	cursorLine := 0
	var open widget.Span
	switch {
	case !m.loaded:
		lines = []string{widget.Faint.Render("Loading…")}
	default:
		lines, stops, cursorLine, open = m.page(width)
	}
	lines = append(lines, "")

	lead := cursorLine
	if open.Shown > 0 && len(stops) > 0 && cursorLine == stops[0] {
		lead = open.First // the list's first entry shows with the row it is under
	}
	first := m.viewport.PlaceOpen(open, lead, cursorLine, len(lines), max(1, maxHeight-1), 1)
	m.viewport.SetStops(stops)
	out := append([]string{m.searchLine(width)}, lines[first:first+m.viewport.Scroll().Shown]...)
	return widget.Block(out, width, len(out))
}

// searchLine draws the line above the page: the search of the options or
// statuses open on it, or else the page's own.
func (m *Model) searchLine(width int) string {
	s, browse := &m.search, contexts
	switch {
	case m.status != nil:
		return m.status.SearchLine(m.env, width)
	case m.opts != nil:
		s, browse = &m.opts.search, optionContexts
	case m.choose != nil:
		s, browse = &m.choose.search, valueContexts
	}
	return s.Line(m.env.KeyFor(keymap.FilterItems, browse), width)
}

// page renders the page's sections, returning the lines the cursor stops on
// (the entries of a list open under a row, or else the page's rows), the
// line it is on, and the lines of that row and its list, if one is open.
func (m *Model) page(width int) (lines []string, stops []int, cursorLine int, open widget.Span) {
	nameW := min(22, max(8, width-28))
	cur := m.selected()
	browsing := m.browsing()
	// hidden reports whether the search leaves a row out.
	shown := map[rowKey]bool{}
	rows := m.rows()
	for _, i := range m.search.Shown(rows) {
		shown[rows[i].Key.(rowKey)] = true
	}
	hidden := func(it item) bool { return !shown[it.key()] }
	// row adds a selectable row, marked and highlighted under the cursor.
	row := func(it item, text string) {
		if browsing {
			stops = append(stops, len(lines))
		}
		if it.is(cur) {
			cursorLine = len(lines)
		}
		lines = append(lines, widget.ListRow(text, browsing && it.is(cur), width))
	}
	// list adds the lines of a list open under a row, its entries on those at
	// on, the cursor's at.
	list := func(entries []string, on []int, at int) {
		open = widget.Span{First: len(lines) - 1, Shown: 1 + len(entries)}
		for _, i := range on {
			stops = append(stops, len(lines)+i)
		}
		cursorLine = len(lines) + at
		lines = append(lines, entries...)
	}
	field := func(t target, w int) (string, bool) {
		e := m.edit
		if e == nil || e.on.kind != t.kind || e.on.col != t.col || e.on.view != t.view || (e.on.option == nil) != (t.option == nil) ||
			(t.option != nil && *e.on.option != *t.option) {
			return "", false
		}
		return e.field.View(w), true
	}

	name := widget.Bold.Render(m.collection.Name)
	if f, ok := field(target{kind: nameItem}, width-labelWidth-2); ok {
		name = f
	}
	row(item{kind: nameItem}, pad(widget.Faint.Render("Name"), labelWidth)+name)
	row(item{kind: browseItem}, pad(widget.Faint.Render("Tasks"), labelWidth)+"Browse tasks "+widget.Accent.Render("›"))
	row(item{kind: doneWhenItem}, pad(widget.Faint.Render("Done when"), labelWidth)+m.doneWhenView())

	lines = append(lines, "", "  "+heading.Render("VIEWS"))
	for _, v := range m.views {
		if hidden(item{kind: viewItem, view: v}) {
			continue
		}
		if f, ok := field(target{kind: viewItem, view: v.ID}, width-4); ok {
			cursorLine = len(lines)
			lines = append(lines, "› "+f)
			continue
		}
		where := widget.Fainter.Render("unused")
		if names := showingIn(m.canvases, v.ID); len(names) > 0 {
			where = widget.Faint.Render(strings.Join(names, ", "))
		}
		detail := widget.Faint.Render(pad(widget.TypeName(v.Type), typeWidth)) + "  " + where
		row(item{kind: viewItem, view: v}, pad(widget.LockName(v.Name, v.Locked, nameW+4), nameW+6)+detail)
	}
	row(item{kind: newViewItem}, "+ New view…")
	if p := m.newView; p != nil {
		var entries []string
		for _, t := range widget.ViewTypes {
			entries = append(entries, widget.TypeName(t))
		}
		list(listView(entries, p.cursor, width), each(len(entries)), p.cursor)
	}

	lines = append(lines, "", "  "+heading.Render("COLUMNS"))
	column := func(t todo.ColumnType, name, detail string) string {
		return widget.Accent.Render(pad(Icon(t), 4)) + pad(widget.Fit(name, nameW), nameW+2) + detail
	}
	for _, b := range m.collection.BuiltIns() {
		if hidden(item{kind: builtinItem, col: b}) {
			continue
		}
		if f, ok := field(target{kind: builtinItem, col: b.ID}, width-6); ok {
			cursorLine = len(lines)
			lines = append(lines, "› "+widget.Accent.Render(pad(Icon(b.Type), 4))+f)
		} else {
			row(item{kind: builtinItem, col: b}, column(b.Type, b.Name, widget.Fainter.Render(builtIn)))
		}
	}
	for _, c := range m.columns {
		it := item{kind: columnItem, col: c}
		if hidden(it) {
			continue
		}
		if f, ok := field(target{kind: columnItem, col: c.ID}, width-6); ok {
			cursorLine = len(lines)
			lines = append(lines, "› "+widget.Accent.Render(pad(Icon(c.Type), 4))+f)
			continue
		}
		row(it, column(c.Type, c.Name, widget.Faint.Render(typeText(c))))
		if p := m.pick; p != nil && p.col.ID == c.ID {
			list(m.pickerView(p, width), each(p.size()), p.cursor)
		}
		if o := m.opts; o != nil && o.col.ID == c.ID {
			entries, at := m.optionsView(o, width)
			list(entries, each(len(entries)), at)
		}
		if s := m.status; s != nil && s.Column().ID == c.ID {
			ls, at := s.View(width - len(listIndent))
			for i, l := range ls {
				ls[i] = listIndent + l
			}
			list(ls, s.Stops(), at)
		}
	}
	add := "+ New column…"
	if f, ok := field(target{kind: addItem}, width-4); ok {
		add = widget.Accent.Render("+ ") + f
	} else if p := m.pick; p != nil && p.col.ID == 0 {
		add = widget.Accent.Render("+ ") + p.name
	}
	row(item{kind: addItem}, add)
	if p := m.pick; p != nil && p.col.ID == 0 {
		list(m.pickerView(p, width), each(p.size()), p.cursor)
	}

	lines = append(lines, "", "  "+heading.Render("NEW TASKS START WITH"))
	for _, c := range m.columns {
		if hidden(item{kind: defaultItem, col: c}) {
			continue
		}
		if f, ok := field(target{kind: defaultItem, col: c.ID}, width-nameW-8); ok {
			cursorLine = len(lines)
			lines = append(lines, "› "+widget.Accent.Render(pad(Icon(c.Type), 4))+pad(widget.Fit(c.Name, nameW), nameW+2)+f)
			if c.Type == todo.TypeDate {
				lines = append(lines, "      "+widget.Fainter.Render(widget.Fit("Words like today or fri follow each new task's day", width-6)))
			}
			continue
		}
		row(item{kind: defaultItem, col: c}, column(c.Type, c.Name, m.defaultView(c)))
		if v := m.choose; v != nil && v.col.ID == c.ID {
			list(v.view(width))
		}
	}

	body := m.collection.Body()
	if hidden(item{kind: bodyItem, col: body}) {
		return lines, stops, cursorLine, open
	}
	row(item{kind: bodyItem, col: body}, column(body.Type, body.Name, m.bodyDefaultView(width-nameW-8)))
	if m.area != nil {
		const indent = "      "
		cursorLine = len(lines) + m.area.CursorRow()
		text := m.area.View(max(1, width-len(indent)))
		if text[0] == "" {
			text[0] = " "
		}
		for _, l := range text {
			lines = append(lines, indent+l)
		}
	}
	return lines, stops, cursorLine, open
}

// doneWhenView describes the collection's check as View settings does a
// view's, or faint "None".
func (m *Model) doneWhenView() string {
	c := m.collection.Check
	i := slices.IndexFunc(m.columns, func(col todo.Column) bool { return col.ID == c.Column && c.Fits(col) })
	if i < 0 {
		return widget.Faint.Render("None")
	}
	return picker.CheckName(c, m.columns[i])
}

// bodyDefaultView renders the body's default for its row, width cells at
// most: its first line, with " …" after it when more follow (see
// [textfield.FirstLine]), faint "empty" when it has none, and "editing
// below" while it is open.
func (m *Model) bodyDefaultView(width int) string {
	text := m.collection.BodyDefault
	switch {
	case m.area != nil:
		return widget.Fainter.Render("editing below")
	case text == "":
		return widget.Fainter.Render("empty")
	}
	return widget.Fit(textfield.FirstLine(text), max(1, width))
}

// pickerView renders the open type list (or, for a Date, the choice of a time
// or of how past dates look), indented under its row.
func (m *Model) pickerView(p *typePicker, width int) []string {
	var entries []string
	switch {
	case p.past:
		entries = []string{"Past dates look like any other", "Past dates show as overdue until done"}
	case p.timing:
		entries = []string{"Date only", "Date and time"}
	default:
		for _, t := range columnTypes {
			entries = append(entries, widget.Accent.Render(pad(Icon(t), 4))+t.String())
		}
	}
	return listView(entries, p.cursor, width)
}

// optionsView renders the entries of the open option list that show, indented
// under its column, and returns which is under the cursor.
func (m *Model) optionsView(o *optionList, width int) (lines []string, at int) {
	var entries []string
	shown := o.search.Shown(o.rows())
	for _, i := range shown {
		if i == len(o.col.Options) {
			break
		}
		if f, ok := m.optionField(o, i); ok {
			entries = append(entries, f)
			continue
		}
		entries = append(entries, widget.OptionLabel(o.col.Options[i]))
	}
	add := "+ New option…"
	if f, ok := m.optionField(o, -1); ok {
		add = f
	}
	entries = append(entries, add)
	if len(o.col.Options) == 0 && m.edit == nil {
		entries[len(entries)-1] = add + widget.Fainter.Render("  (none to choose from yet)")
	}
	at = max(0, slices.Index(shown, o.cursor))
	marked := at
	if m.edit != nil {
		marked = -1
	}
	return listView(entries, marked, width), at
}

// optionField renders the text field when it edits option i of o (-1: a
// new one).
func (m *Model) optionField(o *optionList, i int) (string, bool) {
	e := m.edit
	if e == nil || e.on.option == nil || e.on.col != o.col.ID || *e.on.option != i {
		return "", false
	}
	return e.field.View(24), true
}

// listIndent is how far a nested list is from its row's start.
const listIndent = "      "

// each lists the lines of n entries of one line each.
func each(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i
	}
	return out
}

// listView renders a nested list, indented under the row it belongs to,
// its cursor entry marked and highlighted.
func listView(entries []string, cursor, width int) []string {
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = listIndent + widget.ListRow(e, i == cursor, width-len(listIndent))
	}
	return out
}
