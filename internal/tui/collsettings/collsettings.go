// Package collsettings is the collection settings page: the one home for
// a collection's name and columns. It opens with `C` from a widget (for
// the view's collection) or with `enter` on a collection in the manager.
//
// The page renames the collection; opens the collection browser, every
// task of the collection in a fixed table (a "Browse tasks" row under the
// name, which asks the canvas with [widget.BrowseMsg]); lists its columns in creation order,
// after the built-in columns (Title, Created, Updated and the body), which
// can only be renamed; adds
// custom columns (name, then
// type, then a Date's time of day or a Select's options); renames,
// retypes and deletes them, warning before values are lost; edits a
// Select or Multi-select column's options and a Status column's
// categories and statuses (see [statusedit]); and lists the views that show
// the collection and the canvases they are on.
//
// A last section, "New tasks start with", sets the collection's default
// task: what each custom column starts as in a new task, edited as a
// Table cell is (typed, toggled or picked), and last the text the body
// starts as, edited in a text area of several lines as on the task page.
// A Date default typed as words that follow the day ("today", "fri")
// stays relative and is resolved when each task is created; other dates
// are fixed when typed.
//
// Column order belongs to each view, not the collection, so the page has
// no reordering: that stays in View settings. Every change is saved at
// once.
package collsettings

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/statusedit"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// Keymap stacks, without Global: browsing the page, typing in a text
// field, choosing from a list (a type, or a collection), and editing a
// column's options, which borrows View settings' list keys as the
// Table's column menu does.
var (
	contexts        = []keymap.Context{keymap.CollectionForm, keymap.List}
	editingContexts = []keymap.Context{keymap.Editing, keymap.CollectionForm, keymap.List}
	areaContexts    = []keymap.Context{keymap.EditingLines, keymap.CollectionForm, keymap.List}
	pickContexts    = []keymap.Context{keymap.Picker, keymap.List}
	optionContexts  = []keymap.Context{keymap.ViewForm, keymap.List}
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

	collection todo.Collection
	// columns are the collection's custom columns, in creation order.
	columns  []todo.Column
	views    []todo.View
	canvases []todo.Canvas
	loaded   bool

	// cursor is the index of the selected item (see items); viewport is
	// the page's scroll position.
	cursor   int
	viewport widget.Viewport
	// follow is a column the cursor moves to once it is loaded.
	follow todo.ColumnID

	// At most one of these is open.
	edit   *editor
	pick   *typePicker
	opts   *optionList
	status *statusedit.Editor
	choose *valuePicker
	// area is the body's default, open for editing.
	area *textfield.Area
}

// New returns the settings page of the collection with the given ID. It
// loads in Init.
func New(env widget.Env, id todo.CollectionID) *Model {
	return &Model{env: env, id: id}
}

// ForView returns the settings page of the view's collection.
func ForView(env widget.Env, id todo.ViewID) *Model {
	return &Model{env: env, view: id}
}

// itemKind says what a selectable row is.
type itemKind int

const (
	nameItem itemKind = iota
	// browseItem opens the collection browser.
	browseItem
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

// item is a selectable row: the Name row, "Browse tasks", a built-in column, a custom
// column, "+ Add column", a custom column's default, or the body's.
type item struct {
	kind itemKind
	col  todo.Column
}

// columnsStart is the index in items of the first custom column, after
// Name, "Browse tasks" and the four built-in columns.
const columnsStart = 6

// items lists the selectable rows in order.
func (m *Model) items() []item {
	out := []item{{kind: nameItem}, {kind: browseItem}}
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

// addIndex is the index in items of "+ Add column".
func (m *Model) addIndex() int { return columnsStart + len(m.columns) }

// defaultsStart is the index in items of the first column's default.
func (m *Model) defaultsStart() int { return m.addIndex() + 1 }

// selected returns the item under the cursor.
func (m *Model) selected() item {
	items := m.items()
	m.cursor = max(0, min(m.cursor, len(items)-1))
	return items[m.cursor]
}

// target says which row shows a text field.
type target struct {
	kind itemKind
	col  todo.ColumnID
	// option is the index of the option being renamed, -1 for a new one,
	// when the field is in a column's option list.
	option *int
}

// editor is an open text field. done is called with the text when it is
// saved.
type editor struct {
	field textfield.Field
	on    target
	done  func(text string) tea.Cmd
}

// typePicker is the list of types, open under a column to change its
// type, or under "+ Add column" for a new column.
type typePicker struct {
	// col is the column whose type changes; its ID is 0 for a new column
	// named name.
	col  todo.Column
	name string
	// timing is set once Date is chosen, while choosing whether it has a
	// time of day.
	timing bool
	cursor int
}

// size is the number of entries in the picker's list.
func (p *typePicker) size() int {
	if p.timing {
		return 2
	}
	return len(columnTypes)
}

// optionList is a Select or Multi-select column's options, open under
// its row.
type optionList struct {
	col    todo.Column
	cursor int // len(col.Options) is "+ New option…"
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
}

// doneMsg reports the end of a change. col is the column it added or
// changed, if any. A failed change keeps its text field open.
type doneMsg struct {
	col todo.Column
	err error
	// then runs after a success, such as opening a new Select column's
	// options.
	then func(todo.Column)
}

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
	env, id := m.env, m.id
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
		return loadedMsg{collection: collections[i], columns: columns, views: views, canvases: canvases}
	}
}

// Contexts returns the overlay's keymap contexts.
func (m *Model) Contexts() []keymap.Context {
	switch {
	case m.status != nil:
		return m.status.Contexts()
	case m.edit != nil:
		return editingContexts
	case m.area != nil:
		return areaContexts
	case m.pick != nil:
		return pickContexts
	case m.opts != nil:
		return optionContexts
	case m.choose != nil:
		return pickContexts
	}
	return contexts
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
	if ok {
		m.viewport.Follow()
	}
	return cmd, ok
}

// Scroll implements [widget.Scroller]. The key hints pinned below the
// page don't scroll.
func (m *Model) Scroll() widget.Scroll { return m.viewport.Scroll() }

// ScrollTo implements [widget.Scroller].
func (m *Model) ScrollTo(first int) { m.viewport.ScrollTo(first) }

func (m *Model) action(a keymap.Action, count int) (tea.Cmd, bool) {
	switch {
	case m.status != nil:
		if cmd, ok := m.status.Action(a, count); ok {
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
	case m.opts != nil:
		return m.optionAction(a, count)
	case m.choose != nil:
		return m.chooseAction(a, count)
	case !m.loaded:
		return nil, false
	}
	if moved, ok := move(a, count, m.cursor, len(m.items())); ok {
		m.cursor = moved
		return nil, true
	}
	it := m.selected()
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
		case defaultItem:
			return m.editDefault(it.col), true
		case bodyItem:
			a := textfield.NewArea(m.collection.BodyDefault)
			m.area = &a
		}
	case keymap.AddItem:
		m.cursor = m.addIndex()
		m.startAdd()
	case keymap.ChangeType:
		if it.kind != columnItem {
			return nil, false
		}
		m.pick = &typePicker{col: it.col, cursor: slices.Index(columnTypes, it.col.Type)}
	case keymap.EditOptions:
		if it.kind != columnItem || (!hasOptions(it.col.Type) && it.col.Type != todo.TypeStatus) {
			return nil, false
		}
		m.openOptions(it.col)
	case keymap.DeleteItem:
		switch it.kind {
		case columnItem:
			return m.askDelete(it.col), true
		case defaultItem:
			return m.setDefault(it.col.ID, todo.Default{}), true
		case bodyItem:
			return m.setBodyDefault(""), true
		}
		return nil, false
	default:
		return nil, false
	}
	return nil, true
}

// move applies a cursor movement to cursor in a list of n entries,
// reporting whether a was one.
func move(a keymap.Action, count, cursor, n int) (int, bool) {
	steps := max(1, count)
	switch a {
	case keymap.CursorUp:
		cursor -= steps
	case keymap.CursorDown:
		cursor += steps
	case keymap.CursorTop, keymap.CursorPageUp:
		cursor = 0
	case keymap.CursorBottom, keymap.CursorPageDown:
		cursor = n - 1
	default:
		return cursor, false
	}
	return max(0, min(cursor, n-1)), true
}

// editAction handles an action while a text field is open.
func (m *Model) editAction(a keymap.Action) (tea.Cmd, bool) {
	switch a {
	case keymap.SaveEdit, keymap.SaveEditNext:
		return m.edit.done(m.edit.field.Value()), true
	case keymap.CancelEdit:
		m.edit = nil
	case keymap.DeleteWord:
		m.edit.field.DeleteWord()
	default:
		return nil, false
	}
	return nil, true
}

// areaAction handles an action while the body's default is open: as on
// the task page, saving is the only way out, so that esc never loses
// lines typed.
func (m *Model) areaAction(a keymap.Action) (tea.Cmd, bool) {
	switch a {
	case keymap.SaveEdit, keymap.CancelEdit:
		// Line breaks typed at the end show nothing: they are dropped.
		text := strings.TrimRight(m.area.Value(), "\n")
		if strings.TrimSpace(text) == "" {
			text = ""
		}
		m.area = nil
		return m.setBodyDefault(text), true
	case keymap.DeleteWord:
		m.area.DeleteWord()
	default:
		return nil, false
	}
	return nil, true
}

// setBodyDefault saves the text the body of each new task starts as; ""
// clears it.
func (m *Model) setBodyDefault(text string) tea.Cmd {
	if text == m.collection.BodyDefault {
		return nil
	}
	env, id := m.env, m.id
	return func() tea.Msg {
		_, err := env.Service.SetBodyDefault(env.Ctx, id, text)
		return doneMsg{err: err}
	}
}

// renameCollection saves a new name for the collection. A blank name
// keeps the field open; an unchanged one just closes it.
func (m *Model) renameCollection(text string) tea.Cmd {
	name := strings.TrimSpace(text)
	if name == "" {
		return nil
	}
	if name == m.collection.Name {
		m.edit = nil
		return nil
	}
	env, id := m.env, m.id
	return func() tea.Msg {
		_, err := env.Service.RenameCollection(env.Ctx, id, name)
		return doneMsg{err: err}
	}
}

// renameBuiltIn returns the editor's done function saving a new name
// for built-in column c. A blank name keeps the field open; an unchanged
// one just closes it.
func (m *Model) renameBuiltIn(c todo.Column) func(string) tea.Cmd {
	return func(text string) tea.Cmd {
		name := strings.TrimSpace(text)
		if name == "" {
			return nil
		}
		if name == c.Name {
			m.edit = nil
			return nil
		}
		env, id := m.env, m.id
		return func() tea.Msg {
			_, err := env.Service.RenameBuiltIn(env.Ctx, id, c.ID, name)
			return doneMsg{err: err}
		}
	}
}

// renameColumn returns the editor's done function renaming column c.
func (m *Model) renameColumn(c todo.Column) func(string) tea.Cmd {
	return func(text string) tea.Cmd {
		name := strings.TrimSpace(text)
		if name == "" {
			return nil
		}
		if name == c.Name {
			m.edit = nil
			return nil
		}
		env := m.env
		c.Name = name
		return func() tea.Msg {
			col, err := env.Service.UpdateColumn(env.Ctx, c)
			return doneMsg{col: col, err: err}
		}
	}
}

// startAdd opens the name field of a new column, on "+ Add column".
func (m *Model) startAdd() {
	m.startAddWith("")
}

func (m *Model) startAddWith(name string) {
	m.edit = &editor{field: textfield.New(name), on: target{kind: addItem}, done: func(text string) tea.Cmd {
		name := strings.TrimSpace(text)
		if name == "" {
			return nil
		}
		m.edit = nil
		m.pick = &typePicker{name: name}
		return nil
	}}
}

// pickAction handles an action while the type list is open.
func (m *Model) pickAction(a keymap.Action, count int) (tea.Cmd, bool) {
	p := m.pick
	if moved, ok := move(a, count, p.cursor, p.size()); ok {
		p.cursor = moved
		return nil, true
	}
	switch a {
	case keymap.Select, keymap.ToggleItem:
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

// pickType carries out the type chosen in the picker: it adds the new
// column, or changes the column's type after a warning. A Date column
// chosen again with another time setting just changes that. A new or
// retyped Select or Multi-select column then opens its options.
func (m *Model) pickType(t todo.ColumnType, hasTime bool) tea.Cmd {
	p := m.pick
	m.pick = nil
	env := m.env
	openOptions := m.openOptions
	if p.col.ID == 0 {
		c := todo.Column{CollectionID: m.id, Name: p.name, Type: t, HasTime: hasTime}
		return func() tea.Msg {
			col, err := env.Service.AddColumn(env.Ctx, c)
			if err != nil {
				return addFailedMsg{name: c.Name, err: err}
			}
			return doneMsg{col: col, then: openOptions}
		}
	}

	c := p.col
	if t == c.Type {
		if t != todo.TypeDate || hasTime == c.HasTime {
			return nil
		}
		c.HasTime = hasTime
		save := func() tea.Msg {
			col, err := env.Service.UpdateColumn(env.Ctx, c)
			return doneMsg{col: col, err: err}
		}
		if hasTime {
			return save
		}
		return widget.Confirm(fmt.Sprintf("Turn off the time of day in %q? Every task's date in it loses its time.", c.Name), save)
	}
	from := c.Type
	c.Type, c.HasTime, c.Options, c.Categories = t, hasTime, nil, nil
	prompt := fmt.Sprintf("Change %q from %s to %s? Its values go from every task, and filters and sorts on it are removed.", c.Name, from, t)
	return widget.Confirm(prompt, func() tea.Msg {
		col, err := env.Service.ChangeColumnType(env.Ctx, c)
		return doneMsg{col: col, err: err, then: openOptions}
	})
}

// openOptions opens column c's options, or its statuses for a Status
// column; other types have neither.
func (m *Model) openOptions(c todo.Column) {
	switch {
	case hasOptions(c.Type):
		m.opts = &optionList{col: c}
	case c.Type == todo.TypeStatus:
		env := m.env
		m.status = statusedit.New(c, func(c todo.Column) tea.Cmd {
			return func() tea.Msg {
				col, err := env.Service.UpdateColumn(env.Ctx, c)
				return statusSavedMsg{col: col, err: err}
			}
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
// every task.
func (m *Model) askDelete(c todo.Column) tea.Cmd {
	env := m.env
	prompt := fmt.Sprintf("Delete column %q? Its values go from every task in %s.", c.Name, m.collection.Name)
	return widget.Confirm(prompt, func() tea.Msg {
		return doneMsg{err: env.Service.DeleteColumn(env.Ctx, c.ID)}
	})
}

// optionAction handles an action while a column's options are open.
// Every change is saved at once.
func (m *Model) optionAction(a keymap.Action, count int) (tea.Cmd, bool) {
	o := m.opts
	opts := o.col.Options
	if moved, ok := move(a, count, o.cursor, len(opts)+1); ok {
		o.cursor = moved
		return nil, true
	}
	onOption := o.cursor < len(opts)
	switch a {
	case keymap.Select, keymap.ToggleItem:
		if onOption {
			i := o.cursor
			m.edit = &editor{field: textfield.New(opts[i].Label), on: target{kind: columnItem, col: o.col.ID, option: &i}, done: m.optionName(i)}
			return nil, true
		}
		m.newOption()
	case keymap.AddItem:
		o.cursor = len(opts)
		m.newOption()
	case keymap.DeleteItem:
		if !onOption {
			return nil, true
		}
		i := o.cursor
		rest := slices.Delete(slices.Clone(opts), i, i+1)
		return widget.Confirm(fmt.Sprintf("Delete option %q? Tasks that have it lose it.", opts[i].Label), m.saveOptions(rest, i)), true
	case keymap.MoveItemUp, keymap.MoveItemDown:
		i, j := o.cursor, o.cursor+1
		if a == keymap.MoveItemUp {
			j = o.cursor - 1
		}
		if !onOption || j < 0 || j >= len(opts) {
			return nil, true
		}
		moved := slices.Clone(opts)
		moved[i], moved[j] = moved[j], moved[i]
		return m.saveOptions(moved, j), true
	case keymap.Cancel:
		m.opts = nil
	default:
		return nil, false
	}
	return nil, true
}

// newOption opens the name field of a new option.
func (m *Model) newOption() {
	i := -1
	m.edit = &editor{field: textfield.New(""), on: target{kind: columnItem, col: m.opts.col.ID, option: &i}, done: m.optionName(-1)}
}

// optionName returns the editor's done function naming option i of the
// open column, or a new option when i is -1.
func (m *Model) optionName(i int) func(string) tea.Cmd {
	return func(text string) tea.Cmd {
		label := strings.TrimSpace(text)
		if label == "" || m.opts == nil {
			return nil
		}
		opts := slices.Clone(m.opts.col.Options)
		if i < 0 {
			return m.saveOptions(append(opts, todo.Option{Label: label}), len(opts))
		}
		if opts[i].Label == label {
			m.edit = nil
			return nil
		}
		opts[i].Label = label
		return m.saveOptions(opts, i)
	}
}

// optionsSavedMsg reports the end of a change to the open column's
// options; the cursor goes to entry cursor.
type optionsSavedMsg struct {
	col    todo.Column
	cursor int
	err    error
}

// saveOptions stores opts as the open column's options.
func (m *Model) saveOptions(opts []todo.Option, cursor int) tea.Cmd {
	env, c := m.env, m.opts.col
	c.Options = opts
	return func() tea.Msg {
		col, err := env.Service.UpdateColumn(env.Ctx, c)
		return optionsSavedMsg{col: col, cursor: cursor, err: err}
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
	}
	return nil
}

// Update handles the page's own results and service events.
func (m *Model) Update(msg tea.Msg) tea.Cmd {
	if m.status != nil {
		if cmd, ok := m.status.Update(msg); ok {
			return cmd
		}
	}
	switch msg := msg.(type) {
	case statusSavedMsg:
		if m.status == nil || m.status.Column().ID != msg.col.ID && msg.err == nil {
			return m.load()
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
		m.show(msg)
	case doneMsg:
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
			m.opts.cursor = max(0, min(msg.cursor, len(msg.col.Options)))
		}
		return m.load()
	case todo.Event:
		switch {
		case m.id == 0:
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
	m.collection, m.columns, m.views, m.canvases, m.loaded = msg.collection, msg.columns, msg.views, msg.canvases, true
	find := func(id todo.ColumnID) (todo.Column, int, bool) {
		i := slices.IndexFunc(m.columns, func(c todo.Column) bool { return c.ID == id })
		if i < 0 {
			return todo.Column{}, -1, false
		}
		return m.columns[i], i, true
	}
	switch {
	case m.follow != 0:
		if _, i, ok := find(m.follow); ok {
			m.cursor = i + columnsStart
		}
		m.follow = 0
	case on.kind == columnItem:
		if _, i, ok := find(on.col.ID); ok {
			m.cursor = i + columnsStart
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
			m.opts.cursor = min(m.opts.cursor, len(c.Options))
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
		if c, _, ok := find(v.col.ID); ok && (hasOptions(c.Type) || c.Type == todo.TypeStatus) {
			v.col = c
			v.cursor = min(v.cursor, max(0, len(choices(c))-1))
		} else {
			m.choose = nil
		}
	}
	if p := m.pick; p != nil && p.col.ID != 0 {
		if _, _, ok := find(p.col.ID); !ok {
			m.pick = nil
		}
	}
	if e := m.edit; e != nil && (e.on.kind == columnItem || e.on.kind == defaultItem) {
		if _, _, ok := find(e.on.col); !ok || (e.on.option != nil && m.opts == nil) {
			m.edit = nil
		}
	}
}

// Hints is empty: the page shows its hints at the bottom of its box, in
// its own words, so the footer only offers help.
func (m *Model) Hints() []keymap.Action { return nil }

// hint is an action with what it does here, for the page's own hint
// line.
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
		return []hint{{keymap.SaveEdit, "save"}}
	case m.id == 0:
		return []hint{{keymap.Cancel, "close"}}
	case m.pick != nil:
		return []hint{{keymap.Select, "choose"}, {keymap.Cancel, "back"}}
	case m.opts != nil:
		return []hint{{keymap.AddItem, "add"}, {keymap.Select, "rename"}, {keymap.DeleteItem, "delete"},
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
	case nameItem, builtinItem:
		return []hint{{keymap.Select, "rename"}, {keymap.Cancel, "close"}}
	case columnItem:
		out := []hint{{keymap.Select, "rename"}, {keymap.ChangeType, "type"}}
		switch {
		case hasOptions(it.col.Type):
			out = append(out, hint{keymap.EditOptions, "options"})
		case it.col.Type == todo.TypeStatus:
			out = append(out, hint{keymap.EditOptions, "statuses"})
		}
		return append(out, hint{keymap.DeleteItem, "delete"}, hint{keymap.Cancel, "close"})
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
	return []hint{{keymap.Select, "add column"}, {keymap.Cancel, "close"}}
}

// hintLine renders the page's hints as "key desc · key desc", with the
// keys the keymap binds.
func (m *Model) hintLine() string {
	stack := append(slices.Clone(m.Contexts()), keymap.Global)
	var parts []string
	for _, h := range m.hints() {
		if key := m.env.KeyFor(h.action, stack); key != "" {
			parts = append(parts, widget.Accent.Render(key)+" "+widget.Faint.Render(h.desc))
		}
	}
	return strings.Join(parts, widget.Fainter.Render(" · "))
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

// typeText describes a column's type, as in "Date · with time" or
// "Select · 3 options".
func typeText(c todo.Column) string {
	s := c.Type.String()
	switch {
	case c.Type == todo.TypeDate && c.HasTime:
		s += " · with time"
	case hasOptions(c.Type) && len(c.Options) == 1:
		s += " · 1 option"
	case hasOptions(c.Type):
		s += fmt.Sprintf(" · %d options", len(c.Options))
	case c.Type == todo.TypeStatus:
		s += " · " + statusedit.Summary(c)
	}
	return s
}

// pad pads s with spaces to width cells.
func pad(s string, width int) string {
	return s + strings.Repeat(" ", max(0, width-ansi.StringWidth(s)))
}

// heading styles a section heading.
var heading = widget.Faint.Bold(true)

// View renders the page, scrolled so that the cursor row shows, with its
// key hints pinned at the bottom.
func (m *Model) View(width, maxHeight int) string {
	foot := []string{widget.Fainter.Render(strings.Repeat("─", width)), m.hintLine()}
	var lines []string
	cursorLine := 0
	switch {
	case !m.loaded:
		lines = []string{widget.Faint.Render("Loading…")}
	default:
		lines, cursorLine = m.page(width)
	}
	lines = append(lines, "")

	room := max(1, maxHeight-len(foot))
	if maxHeight < len(foot)+2 {
		foot, room = nil, max(1, maxHeight) // too short: drop the hints
	}
	first := m.viewport.Place(cursorLine, len(lines), room, 0)
	out := slices.Concat(lines[first:first+m.viewport.Scroll().Shown], foot)
	return widget.Block(out, width, len(out))
}

// page renders the page's sections, returning the line the cursor is on.
func (m *Model) page(width int) ([]string, int) {
	nameW := min(22, max(8, width-28))
	cur := m.selected()
	browsing := m.pick == nil && m.opts == nil && m.edit == nil && m.choose == nil && m.status == nil && m.area == nil
	var lines []string
	cursorLine := 0
	// row adds a selectable row, marked and highlighted under the cursor.
	row := func(it item, text string) {
		if it.kind == cur.kind && it.col.ID == cur.col.ID {
			cursorLine = len(lines)
			if browsing {
				lines = append(lines, widget.Highlight("› "+text, width))
				return
			}
		}
		lines = append(lines, "  "+text)
	}
	field := func(t target, w int) (string, bool) {
		e := m.edit
		if e == nil || e.on.kind != t.kind || e.on.col != t.col || (e.on.option == nil) != (t.option == nil) ||
			(t.option != nil && *e.on.option != *t.option) {
			return "", false
		}
		return e.field.View(w), true
	}

	lines = append(lines, "")
	name := widget.Bold.Render(m.collection.Name)
	if f, ok := field(target{kind: nameItem}, width-12); ok {
		name = f
	}
	row(item{kind: nameItem}, pad(widget.Faint.Render("Name"), 10)+name)
	row(item{kind: browseItem}, pad(widget.Faint.Render("Tasks"), 10)+"Browse tasks "+widget.Accent.Render("›"))

	lines = append(lines, "", "  "+heading.Render("COLUMNS"))
	column := func(t todo.ColumnType, name, detail string) string {
		return widget.Accent.Render(pad(Icon(t), 4)) + pad(widget.Fit(name, nameW), nameW+2) + detail
	}
	for _, b := range m.collection.BuiltIns() {
		if f, ok := field(target{kind: builtinItem, col: b.ID}, width-6); ok {
			cursorLine = len(lines)
			lines = append(lines, "› "+widget.Accent.Render(pad(Icon(b.Type), 4))+f)
		} else {
			row(item{kind: builtinItem, col: b}, column(b.Type, b.Name, widget.Fainter.Render("built-in")))
		}
	}
	for _, c := range m.columns {
		it := item{kind: columnItem, col: c}
		if f, ok := field(target{kind: columnItem, col: c.ID}, width-6); ok {
			cursorLine = len(lines)
			lines = append(lines, "› "+widget.Accent.Render(pad(Icon(c.Type), 4))+f)
			continue
		}
		row(it, column(c.Type, c.Name, widget.Faint.Render(typeText(c))))
		if p := m.pick; p != nil && p.col.ID == c.ID {
			cursorLine = len(lines) + p.cursor
			lines = append(lines, m.pickerView(p, width)...)
		}
		if o := m.opts; o != nil && o.col.ID == c.ID {
			cursorLine = len(lines) + o.cursor
			lines = append(lines, m.optionsView(o, width)...)
		}
		if s := m.status; s != nil && s.Column().ID == c.ID {
			const indent = "      "
			ls, at := s.View(width - len(indent))
			cursorLine = len(lines) + at
			for _, l := range ls {
				lines = append(lines, indent+l)
			}
		}
	}
	add := widget.Accent.Render("+ ") + widget.Faint.Render("Add column")
	if f, ok := field(target{kind: addItem}, width-4); ok {
		add = widget.Accent.Render("+ ") + f
	} else if p := m.pick; p != nil && p.col.ID == 0 {
		add = widget.Accent.Render("+ ") + p.name
	}
	row(item{kind: addItem}, add)
	if p := m.pick; p != nil && p.col.ID == 0 {
		cursorLine = len(lines) + p.cursor
		lines = append(lines, m.pickerView(p, width)...)
	}

	lines = append(lines, "", "  "+heading.Render("NEW TASKS START WITH"))
	for _, c := range m.columns {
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
			cursorLine = len(lines) + v.line()
			lines = append(lines, m.chooseView(v, width)...)
		}
	}

	body := m.collection.Body()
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

	lines = append(lines, "", "  "+heading.Render("SHOWN IN"))
	shown := 0
	for _, v := range m.views {
		if v.Collection != m.id {
			continue
		}
		shown++
		where := widget.Fainter.Render("not on a canvas")
		if names := showingIn(m.canvases, v.ID); len(names) > 0 {
			where = widget.Faint.Render(strings.Join(names, ", "))
		}
		label := v.Name + widget.Fainter.Render(" · ") + widget.Faint.Render(widget.TypeTag(v.Type))
		lines = append(lines, "  "+pad(widget.Fit(label, nameW+6), nameW+8)+where)
	}
	if shown == 0 {
		lines = append(lines, "  "+widget.Fainter.Render("No views yet"))
	}
	return lines, cursorLine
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

// pickerView renders the open type list (or, for a Date, the time
// choice), indented under its row.
func (m *Model) pickerView(p *typePicker, width int) []string {
	var entries []string
	if p.timing {
		entries = []string{"Date only", "Date and time"}
	} else {
		for _, t := range columnTypes {
			entries = append(entries, widget.Accent.Render(pad(Icon(t), 4))+t.String())
		}
	}
	return listView(entries, p.cursor, width)
}

// optionsView renders the open option list, indented under its column.
func (m *Model) optionsView(o *optionList, width int) []string {
	var entries []string
	for i, opt := range o.col.Options {
		if f, ok := m.optionField(o, i); ok {
			entries = append(entries, f)
			continue
		}
		entries = append(entries, opt.Label)
	}
	add := widget.Faint.Render("+ New option…")
	if f, ok := m.optionField(o, -1); ok {
		add = f
	}
	entries = append(entries, add)
	if len(o.col.Options) == 0 && m.edit == nil {
		entries[len(entries)-1] = add + widget.Fainter.Render("  (a Select needs options to choose from)")
	}
	cursor := o.cursor
	if m.edit != nil {
		cursor = -1
	}
	return listView(entries, cursor, width)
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

// listView renders a nested list, indented under the row it belongs to,
// its cursor entry marked and highlighted.
func listView(entries []string, cursor, width int) []string {
	const indent = "      "
	out := make([]string, len(entries))
	for i, e := range entries {
		if i == cursor {
			out[i] = indent + widget.Highlight("› "+e, width-len(indent))
			continue
		}
		out[i] = indent + "  " + e
	}
	return out
}
