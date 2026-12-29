// Package viewsettings is the View settings overlay: a form for one view,
// opened with `v` from any widget showing it. It switches how the view
// shows (its type), renames it, changes its collection, shows, hides,
// orders, pins and wraps a Table's columns, wraps a Checklist's titles,
// and duplicates it or moves it to the Trash.
//
// Every change is saved at once, so every widget showing the view follows
// it. The form is a list of sections (see [Model.sections]); each section
// is a method returning its rows, and each row carries out the actions
// pressed on it. Table views also get their Columns and Number views
// their Number settings. Filter is a later section.
package viewsettings

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/connection"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/picker"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// Keymap stacks, without Global: browsing the form, typing in one of its text
// fields, and choosing a filter condition's column, operator and options, the
// first and last of which can be searched.
var (
	contexts        = []keymap.Context{keymap.ViewForm, keymap.List}
	editingContexts = []keymap.Context{keymap.Editing, keymap.ViewForm, keymap.List}

	filterColumnContexts = []keymap.Context{keymap.Choosing, keymap.Searchable, keymap.List}
	filterLabelContexts  = []keymap.Context{keymap.Picker, keymap.Searchable, keymap.List}
)

// viewTypes are the view types in the order the Show as row cycles
// through.
var viewTypes = []todo.ViewType{todo.ViewChecklist, todo.ViewTable, todo.ViewNumber}

// labelWidth is the width of the label column, padding included.
const labelWidth = 12

// Model is the View settings overlay for one view.
type Model struct {
	env widget.Env
	id  todo.ViewID

	view        todo.View
	collections []todo.Collection
	// columns are the view's columns, hidden ones included, in the
	// view's order, as its last query gave them.
	columns []todo.ViewColumn
	loaded  bool
	// last is the view and its columns as the service last gave them,
	// with the changes saved since: what a change lost with the
	// connection goes back to.
	last loadedMsg

	// cursor is the index of the row under the cursor among the rows
	// that take actions. viewport is the form's scroll position.
	cursor   int
	viewport widget.Viewport

	// edit is the open text field, if any.
	edit *editor
	// draft is the filter condition being added or edited, if any.
	draft *filterDraft
	// pick is the open picker, if any.
	pick *picker.Picker
	// collectionPick is the last opened list of collections, which follows
	// changes made elsewhere while it is open.
	collectionPick *picker.Picker
	// unsaved are texts that couldn't be saved because the connection was
	// lost, to open again once nothing else is open.
	unsaved []*typed
	// deleting is set once the view is being deleted.
	deleting bool
}

// typed is an open text field or filter condition as it was when saved,
// and the row it was on.
type typed struct {
	edit   *editor
	draft  *filterDraft
	cursor int
}

// editor is a text field open in the form. done is called with the text
// when it is saved.
type editor struct {
	field textfield.Field
	done  func(text string) tea.Cmd
	// names is set for a name, which can't be blank.
	names bool
}

// A row is one line of the form.
type row struct {
	// label is shown in the label column, "" under a section's first row.
	label string
	// value is the rest of the line.
	value string
	// act carries out an action with the cursor on the row, reporting
	// whether it handled it. It is nil for a line the cursor skips, such
	// as a note.
	act func(a keymap.Action) (tea.Cmd, bool)
	// hints are the actions the row takes, for the footer.
	hints []keymap.Action
	// enter is what enter does on the row, for the footer, or "" for the
	// action's own description.
	enter string
	// free is set for a row that a locked view leaves working.
	free bool
	// found is what a search reads of a filter condition's column or option.
	found []string
}

// New returns View settings for the view with the given ID. It loads in
// Init.
func New(env widget.Env, id todo.ViewID) *Model {
	return &Model{env: env, id: id}
}

// loadedMsg carries everything the form shows.
type loadedMsg struct {
	view        todo.View
	collections []todo.Collection
	columns     []todo.ViewColumn
}

// savedMsg reports the end of a change to the view: the view as saved, and
// what was typed or chosen for it, if anything was.
type savedMsg struct {
	view  todo.View
	typed *typed
	err   error
}

// LostText implements [widget.LostText].
func (s savedMsg) LostText() string {
	if s.typed == nil || s.typed.edit == nil || !connection.Lost(s.err) {
		return ""
	}
	return s.typed.edit.field.Value()
}

// Reconfigure implements [widget.Reconfigurer].
func (m *Model) Reconfigure(env widget.Env) { m.env = env }

// Init loads the view and its columns, and the collections it may show.
func (m *Model) Init() tea.Cmd {
	env, id := m.env, m.id
	return func() tea.Msg {
		r, err := env.Service.QueryView(env.Ctx, id, env.QueryOptions)
		if errors.Is(err, todo.ErrNotFound) {
			return widget.CloseMsg{} // deleted meanwhile
		}
		if err != nil {
			return widget.ErrorMsg{Err: err}
		}
		collections, err := env.Service.ListCollections(env.Ctx)
		if err != nil {
			return widget.ErrorMsg{Err: err}
		}
		return loadedMsg{view: r.View, collections: collections, columns: r.Columns}
	}
}

// Contexts returns the overlay's keymap contexts.
func (m *Model) Contexts() []keymap.Context {
	switch {
	case m.edit != nil:
		return editingContexts
	case m.pick != nil:
		return m.pick.Contexts()
	case m.draft != nil:
		return m.draftContexts()
	}
	return contexts
}

// Title is the overlay's title.
func (m *Model) Title() string { return "View settings" }

// sections returns the form's sections, in order. A section is a method
// returning its rows; a blank line separates sections.
func (m *Model) sections() [][]row {
	if m.draft != nil {
		return m.draftSections()
	}
	secs := [][]row{
		m.lock(),
		m.showAs(),
		m.general(),
		m.collection(),
		m.filter(),
		m.sorts(),
		append(m.check(), m.titleWrap()...),
		m.columnRows(),
		m.number(),
		m.manage(),
	}
	if m.view.Locked {
		for _, sec := range secs {
			for i, r := range sec {
				if r.act != nil && !r.free {
					sec[i].act, sec[i].hints, sec[i].enter = m.refuse, nil, ""
				}
			}
		}
	}
	return secs
}

// lock is, for a locked view, the note that it is and how to unlock it: the
// form opens all the same, to be read.
func (m *Model) lock() []row {
	if !m.view.Locked {
		return nil
	}
	return []row{{label: "Locked", value: widget.Faint.Render(m.env.HowToUnlock())}}
}

// changing are the actions with which a row changes the view, or begins to.
var changing = []keymap.Action{
	keymap.Select, keymap.ToggleItem, keymap.PrevChoice, keymap.NextChoice, keymap.AddItem, keymap.DeleteItem,
	keymap.MoveItemUp, keymap.MoveItemDown, keymap.ColumnPin, keymap.ColumnWrap,
}

// refuse is what a row of a locked view does in place of changing it.
func (m *Model) refuse(a keymap.Action) (tea.Cmd, bool) {
	if !slices.Contains(changing, a) {
		return nil, false
	}
	return widget.ErrorCmd(m.env.ViewLocked(m.view)), true
}

// showAs is the Show as row: the view's type among every type, which
// enter and space switch to the next type in place (← and → to the type
// before or after), keeping its collection, filter
// and sorts. A view switched to Number for the first time counts its tasks
// (the zero Number settings).
func (m *Model) showAs() []row {
	names := make([]string, len(viewTypes))
	for i, t := range viewTypes {
		names[i] = widget.Faint.Render(widget.TypeName(t))
		if t == m.view.Type {
			names[i] = widget.Accent.Render("● " + widget.TypeName(t))
		}
	}
	r := row{label: "Show as", value: strings.Join(names, "  "), hints: []keymap.Action{keymap.ToggleItem}}
	r.act = func(a keymap.Action) (tea.Cmd, bool) {
		by := choiceStep(a)
		if a == keymap.Select || a == keymap.ToggleItem {
			by = 1
		}
		if by == 0 {
			return nil, false
		}
		v := m.view
		v.Type = viewTypes[stepIndex(slices.Index(viewTypes, v.Type), by, len(viewTypes))]
		return m.save(v), true
	}
	return []row{r}
}

// choiceStep is how far an action moves a row that picks one of several
// choices: 1 for the next choice, -1 for the one before, 0 for an
// action that doesn't step it. enter and space step forward too, but each
// row says which of them it takes.
func choiceStep(a keymap.Action) int {
	switch a {
	case keymap.NextChoice:
		return 1
	case keymap.PrevChoice:
		return -1
	}
	return 0
}

// stepIndex moves index i of n choices by steps, going round at either
// end.
func stepIndex(i, by, n int) int {
	return ((i+by)%n + n) % n
}

// general is the Name row.
func (m *Model) general() []row {
	name := row{label: "Name", value: m.view.Name, hints: []keymap.Action{keymap.Select}}
	name.act = func(a keymap.Action) (tea.Cmd, bool) {
		if a != keymap.Select {
			return nil, false
		}
		m.edit = &editor{field: textfield.New(m.view.Name), done: m.rename, names: true}
		return nil, true
	}
	return []row{name}
}

// rename saves a new name. A blank name keeps the field open and
// says so; an unchanged one just closes it.
func (m *Model) rename(text string) tea.Cmd {
	name := strings.TrimSpace(text)
	if name == "" {
		return widget.EmptyCmd("the name")
	}
	m.edit = nil
	if name == m.view.Name {
		return nil
	}
	v := m.view
	v.Name = name
	return m.save(v)
}

// collection is the Collection row: the collection the view shows. Enter
// opens a list of collections to show instead.
func (m *Model) collection() []row {
	r := row{label: "Collection", value: widget.Faint.Render("missing"), hints: []keymap.Action{keymap.Select}}
	if c, ok := m.collectionOf(m.view.Collection); ok {
		r.value = c.Name
	}
	r.act = func(a keymap.Action) (tea.Cmd, bool) {
		if a != keymap.Select && a != keymap.ToggleItem {
			return nil, false
		}
		m.openCollectionPicker()
		return nil, true
	}
	return []row{r}
}

// title is the view's Title column, named as its collection names it.
func (m *Model) title() todo.Column {
	c, _ := m.collectionOf(m.view.Collection)
	return c.Title()
}

// findColumn returns the view's column with the given ID, Title included
// (see [todo.FindColumn]).
func (m *Model) findColumn(id todo.ColumnID) (todo.ViewColumn, bool) {
	if id == todo.TitleColumnID {
		return todo.ViewColumn{Column: m.title()}, true
	}
	return todo.FindColumn(m.columns, id)
}

func (m *Model) collectionOf(id todo.CollectionID) (todo.Collection, bool) {
	i := slices.IndexFunc(m.collections, func(c todo.Collection) bool { return c.ID == id })
	if i < 0 {
		return todo.Collection{}, false
	}
	return m.collections[i], true
}

// openCollectionPicker lists every collection, the cursor on the view's.
func (m *Model) openCollectionPicker() {
	names, ids := m.collectionChoices()
	cursor := max(0, slices.Index(ids, any(m.view.Collection)))
	m.pick = &picker.Picker{Title: "Collection", Choices: names, Keys: ids, Searched: true, Things: "collections", Cursor: cursor, Chosen: func(i int) tea.Cmd {
		if m.collections[i].ID == m.view.Collection {
			return nil
		}
		return m.retarget(m.collections[i])
	}}
	m.collectionPick = m.pick
}

// collectionChoices are the collections' names and IDs, in their order.
func (m *Model) collectionChoices() (names []string, ids []any) {
	for _, c := range m.collections {
		names, ids = append(names, c.Name), append(ids, c.ID)
	}
	return names, ids
}

// retargetMsg carries the view moved to another collection, and how many
// of its filter conditions, sorts, column entries and Number column refer
// to columns of the old one and so go.
type retargetMsg struct {
	view    todo.View
	to      todo.Collection
	dropped int
}

// retarget moves the view to collection c. When anything that refers to
// the old collection's columns would go, it asks first.
func (m *Model) retarget(c todo.Collection) tea.Cmd {
	env, v := m.env, m.view
	return func() tea.Msg {
		cols, err := env.Service.ListColumns(env.Ctx, c.ID)
		if err != nil {
			return widget.ErrorMsg{Err: err}
		}
		v.Collection = c.ID
		checked := !v.Check.IsZero()
		v, n := v.DropRefs(todo.Strays(cols))
		// The check doesn't count as lost: the new collection's own, if
		// it has one, takes its place.
		v.Check = c.Check
		if checked {
			n--
		}
		return retargetMsg{view: v, to: c, dropped: n}
	}
}

// retargeted saves the view moved by msg, asking first when that drops
// settings.
func (m *Model) retargeted(msg retargetMsg) tea.Cmd {
	if msg.dropped == 0 {
		return m.save(msg.view)
	}
	from := "its collection"
	if c, ok := m.collectionOf(m.view.Collection); ok {
		from = strconv.Quote(c.Name)
	}
	prompt := fmt.Sprintf("Switch this view to %q? Its filters, sorts and column settings on %s's columns go.", msg.to.Name, from)
	env, v := m.env, msg.view
	return widget.Confirm(prompt, env.SavingLater(func() (tea.Msg, error) {
		v, err := env.Service.SaveView(env.Ctx, v)
		return savedMsg{view: v, err: err}, err
	}))
}

// number is a Number view's settings: the aggregate, the column it
// reduces (except for a count), the title, prefix and suffix, and the style. Other
// view types have none.
func (m *Model) number() []row {
	if m.view.Type != todo.ViewNumber {
		return nil
	}
	s := m.view.Number
	agg := row{label: "Aggregate", value: s.Aggregate.String(), hints: []keymap.Action{keymap.ToggleItem}}
	agg.act = func(a keymap.Action) (tea.Cmd, bool) {
		if by := choiceStep(a); by != 0 {
			return m.stepAggregate(by), true
		}
		if a != keymap.Select && a != keymap.ToggleItem {
			return nil, false
		}
		return m.stepAggregate(1), true
	}
	rows := []row{agg}
	if s.Aggregate.NeedsColumn() {
		col := row{label: "Column", value: widget.Faint.Render("None"), hints: []keymap.Action{keymap.ToggleItem}}
		if c, ok := m.numberColumn(s.Column); ok {
			col.value = c.Name
		}
		col.act = func(a keymap.Action) (tea.Cmd, bool) {
			if by := choiceStep(a); by != 0 {
				return m.stepColumn(by), true
			}
			if a != keymap.Select && a != keymap.ToggleItem {
				return nil, false
			}
			return m.stepColumn(1), true
		}
		rows = append(rows, col)
	}
	text := func(label, value string, set func(*todo.NumberSettings, string)) row {
		r := row{label: label, value: widget.Faint.Render("None"), hints: []keymap.Action{keymap.Select}}
		if value != "" {
			r.value = strconv.Quote(value)
		}
		r.act = func(a keymap.Action) (tea.Cmd, bool) {
			if a != keymap.Select {
				return nil, false
			}
			m.edit = &editor{field: textfield.New(value), done: func(text string) tea.Cmd {
				m.edit = nil
				if text == value {
					return nil
				}
				v := m.view
				set(&v.Number, text)
				return m.save(v)
			}}
			return nil, true
		}
		return r
	}
	return append(rows,
		text("Title", s.Title, func(n *todo.NumberSettings, t string) { n.Title = strings.TrimSpace(t) }),
		// Spaces in a prefix or suffix are kept: "14 h" has its suffix
		// " h", "$120" its prefix "$".
		text("Prefix", s.Prefix, func(n *todo.NumberSettings, t string) { n.Prefix = t }),
		text("Suffix", s.Suffix, func(n *todo.NumberSettings, t string) { n.Suffix = t }),
		m.numberStyle(),
	)
}

// numberStyle is the row choosing how the number is drawn: the default,
// naming the style the number_style setting makes that, or one of its own.
func (m *Model) numberStyle() row {
	styles := append([]todo.NumberStyle{""}, todo.NumberStyles...)
	style := m.view.Number.Style
	r := row{label: "Style", value: string(style), hints: []keymap.Action{keymap.ToggleItem}}
	if style == "" {
		r.value = "default " + widget.Faint.Render("("+string(cmp.Or(m.env.NumberStyle, todo.NumberSolid))+", from Settings)")
	}
	r.act = func(a keymap.Action) (tea.Cmd, bool) {
		by := choiceStep(a)
		if a == keymap.Select || a == keymap.ToggleItem {
			by = 1
		}
		if by == 0 {
			return nil, false
		}
		v := m.view
		v.Number.Style = styles[stepIndex(slices.Index(styles, style), by, len(styles))]
		return m.save(v), true
	}
	return r
}

// numberColumns returns the view's Number columns.
func (m *Model) numberColumns() []todo.ViewColumn {
	var out []todo.ViewColumn
	for _, c := range m.columns {
		if c.Type == todo.TypeNumber {
			out = append(out, c)
		}
	}
	return out
}

// numberColumn returns the view's Number column with the given ID.
func (m *Model) numberColumn(id todo.ColumnID) (todo.ViewColumn, bool) {
	cols := m.numberColumns()
	i := slices.IndexFunc(cols, func(c todo.ViewColumn) bool { return c.ID == id })
	if i < 0 {
		return todo.ViewColumn{}, false
	}
	return cols[i], true
}

// stepAggregate moves by aggregates, 1 to the next and -1 to the one
// before, going round at the ends. One that reduces a column starts on
// the view's first Number column when it has none chosen.
func (m *Model) stepAggregate(by int) tea.Cmd {
	v := m.view
	i := slices.Index(todo.Aggregates, cmp.Or(v.Number.Aggregate, todo.AggCount))
	v.Number.Aggregate = todo.Aggregates[stepIndex(i, by, len(todo.Aggregates))]
	if _, ok := m.numberColumn(v.Number.Column); v.Number.Aggregate.NeedsColumn() && !ok {
		if cols := m.numberColumns(); len(cols) > 0 {
			v.Number.Column = cols[0].ID
		}
	}
	return m.save(v)
}

// stepColumn moves by the view's Number columns, 1 to the next and -1
// to the one before, going round at the ends.
func (m *Model) stepColumn(by int) tea.Cmd {
	cols := m.numberColumns()
	if len(cols) == 0 {
		return widget.ErrorCmd(errors.New("This view's collection has no Number column"))
	}
	v := m.view
	i := slices.IndexFunc(cols, func(c todo.ViewColumn) bool { return c.ID == v.Number.Column })
	if i < 0 && by < 0 {
		i = 0 // none chosen: back to the last
	}
	v.Number.Column = cols[stepIndex(i, by, len(cols))].ID
	return m.save(v)
}

// manage is Duplicate view and Delete view.
func (m *Model) manage() []row {
	dup := row{value: "Duplicate view", hints: []keymap.Action{keymap.Select}, free: true}
	dup.act = func(a keymap.Action) (tea.Cmd, bool) {
		if a != keymap.Select {
			return nil, false
		}
		return m.duplicate(), true
	}
	del := row{value: "Delete view", hints: []keymap.Action{keymap.Select}}
	del.act = func(a keymap.Action) (tea.Cmd, bool) {
		if a != keymap.Select {
			return nil, false
		}
		return m.delete(), true
	}
	return []row{dup, del}
}

// duplicatedMsg carries the copy Duplicate view made.
type duplicatedMsg struct {
	view todo.View
}

// duplicate copies the view. The widget the overlay was opened from then
// shows the copy, and the form edits it: the original is left as it is
// everywhere else.
func (m *Model) duplicate() tea.Cmd {
	env, id := m.env, m.view.ID
	return env.Saving(func() (tea.Msg, error) {
		v, err := env.Service.DuplicateView(env.Ctx, id)
		if err != nil {
			return widget.ErrorMsg{Err: err}, err
		}
		return duplicatedMsg{view: v}, nil
	})
}

// deletedMsg reports the end of deleting the view.
type deletedMsg struct {
	err error
}

// delete moves the view to the Trash, once however often it is asked to.
// The form then closes.
func (m *Model) delete() tea.Cmd {
	if m.deleting {
		return nil
	}
	m.deleting = true
	return m.env.Asking(widget.Delete(todo.InTrash(m.view.ID), m.view.Name, func(err error) tea.Msg { return deletedMsg{err} }))
}

// save stores v as the view. The form shows it at once; if the save fails,
// the error shows and the form reloads.
func (m *Model) save(v todo.View) tea.Cmd {
	m.view = v
	env := m.env
	return env.Saving(func() (tea.Msg, error) {
		v, err := env.Service.SaveView(env.Ctx, v)
		return savedMsg{view: v, err: err}, err
	})
}

// keepTyped has cmd's save say what was open in the form before, if that
// closed as it was saved.
func (m *Model) keepTyped(before typed, cmd tea.Cmd) tea.Cmd {
	if cmd == nil || before.edit == m.edit && before.draft == m.draft {
		return cmd
	}
	return widget.Tag(cmd, func(msg tea.Msg) tea.Msg {
		if saved, ok := msg.(savedMsg); ok {
			saved.typed = &before
			return saved
		}
		return msg
	})
}

// lost takes back a change the connection was lost under: the form goes
// back to the view as last read, and what was typed opens again to be
// saved again.
func (m *Model) lost(msg savedMsg) {
	m.view, m.columns = m.last.view, m.last.columns
	m.moveTo(m.cursor, len(m.active()))
	if msg.typed != nil {
		m.unsaved = append(m.unsaved, msg.typed)
	}
	m.reopen()
}

// reopen opens the next text that couldn't be saved, unless something is
// open.
func (m *Model) reopen() {
	if len(m.unsaved) == 0 || m.edit != nil || m.draft != nil || m.pick != nil {
		return
	}
	t := m.unsaved[0]
	m.unsaved = m.unsaved[1:]
	m.edit, m.draft, m.cursor = t.edit, t.draft, t.cursor
	m.viewport.Follow()
}

// active returns the rows that take actions, in order.
func (m *Model) active() []row {
	var out []row
	for _, sec := range m.sections() {
		for _, r := range sec {
			if r.act != nil {
				out = append(out, r)
			}
		}
	}
	return out
}

// Action handles an action: the row under the cursor gets it first, then
// the form moves the cursor. Cancel is left to the canvas, which closes
// the overlay. An action it handles shows the cursor row again if the
// form or picker was scrolled away from it.
func (m *Model) Action(a keymap.Action, count int) (tea.Cmd, bool) {
	before := typed{edit: m.edit, draft: m.draft, cursor: m.cursor}
	cmd, ok := m.action(a, count)
	cmd = m.keepTyped(before, cmd)
	m.reopen()
	if ok {
		m.viewport.Follow()
	}
	return cmd, ok
}

// Scroll implements [widget.Scroller]: the open picker's, or the form's.
func (m *Model) Scroll() widget.Scroll {
	switch {
	case !m.loaded:
		return widget.Scroll{}
	case m.pick != nil:
		return m.pick.Scroll()
	}
	return m.viewport.Scroll()
}

// ScrollTo implements [widget.Scroller].
func (m *Model) ScrollTo(first int) {
	if m.pick != nil {
		m.pick.ScrollTo(first)
		return
	}
	m.viewport.ScrollTo(first)
}

// Click handles a left click on line y of the body: it moves the cursor to the
// row there, of the open picker or else of the form, and a double click does
// what enter does on it. While a text field is open it does nothing.
func (m *Model) Click(_, y int) (tea.Cmd, keymap.Action) {
	switch {
	case !m.loaded, m.edit != nil:
		return nil, ""
	case m.pick != nil:
		return nil, m.pick.Click(y)
	}
	if m.searchable() {
		return nil, m.draft.search.Click(&m.viewport, y, m.found(), &m.cursor, keymap.Select)
	}
	return nil, m.viewport.Click(y, &m.cursor, keymap.Select)
}

func (m *Model) action(a keymap.Action, count int) (tea.Cmd, bool) {
	if m.edit != nil {
		return m.editAction(a)
	}
	if m.pick != nil {
		return m.pickAction(a, count)
	}
	if !m.loaded {
		return nil, false
	}
	if m.searchable() && m.draft.search.Action(a) {
		m.settle()
		return nil, true
	}
	if m.draft != nil && a == keymap.Cancel {
		m.filterBack()
		return nil, true
	}
	rows := m.active()
	if m.searchable() {
		if i, ok := m.draft.search.Move(a, count, m.found(), m.cursor, m.viewport.RowsShown()); ok {
			m.cursor = i
			return nil, true
		}
		if !m.draft.search.Shows(m.found(), m.cursor) {
			return nil, true // nothing matches
		}
	}
	if m.cursor < len(rows) {
		if cmd, ok := rows[m.cursor].act(a); ok {
			return cmd, true
		}
	}
	i, ok := widget.MoveCursor(a, count, m.cursor, len(rows), m.viewport.RowsShown())
	m.cursor = i
	return nil, ok
}

func (m *Model) moveTo(i, n int) {
	m.cursor = max(0, min(i, n-1))
}

// editAction handles an action while a text field is open.
func (m *Model) editAction(a keymap.Action) (tea.Cmd, bool) {
	if m.edit.names {
		a = widget.LeaveNamed(a, m.edit.field.Value())
	}
	switch a {
	case keymap.SaveEdit, keymap.SaveEditNext:
		return m.edit.done(m.edit.field.Value()), true
	case keymap.LeaveEdit:
		text := m.edit.field.Value()
		cmd := m.edit.done(text)
		if cmd == nil && strings.TrimSpace(text) == "" {
			m.edit = nil // a filter's value can't be blank: leaving keeps what there was
		}
		return cmd, true
	case keymap.CancelEdit:
		m.edit = nil
	case keymap.DeleteWord, keymap.DeleteToStart:
		m.edit.field.Delete(a)
	default:
		return nil, false
	}
	return nil, true
}

// Text types into the open text field, or the search.
func (m *Model) Text(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case m.edit != nil:
		m.edit.field.Key(msg)
	case m.pick != nil:
		m.pick.Text(msg)
	case m.searchable():
		m.draft.search.Key(msg)
		m.settle()
		m.viewport.Follow()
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

// Update handles the form's own results and service events.
func (m *Model) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case loadedMsg:
		if msg.view.ID != m.id {
			return nil // asked for before the form went on to a copy
		}
		m.view, m.collections, m.columns, m.loaded = msg.view, msg.collections, msg.columns, true
		m.last = msg
		if m.pick != nil && m.pick == m.collectionPick {
			m.pick.Relist(m.collectionChoices())
		}
		m.moveTo(m.cursor, len(m.active()))
		m.settle()
	case retargetMsg:
		return m.retargeted(msg)
	case savedMsg:
		if connection.Lost(msg.err) {
			m.lost(msg)
			return tea.Batch(widget.ErrorCmd(msg.err), m.Init())
		}
		if msg.err == nil && msg.view.ID == m.id {
			m.last.view = msg.view
		}
		if msg.err != nil {
			return tea.Batch(widget.ErrorCmd(msg.err), m.Init())
		}
	case deletedMsg:
		if msg.err != nil {
			m.deleting = false
			return widget.ErrorCmd(msg.err)
		}
		return widget.Close
	case duplicatedMsg:
		m.last.view, m.unsaved = msg.view, nil
		m.id, m.view, m.edit, m.draft, m.pick = msg.view.ID, msg.view, nil, nil, nil
		return m.env.Asking(func() tea.Msg { return widget.AssignViewMsg{View: msg.view} })
	case todo.Event:
		switch {
		case msg.Kind == todo.ViewDeleted && msg.ViewID == m.id:
			return widget.Close
		case msg.Kind == todo.TaskCreated, msg.Kind == todo.TaskUpdated, msg.Kind == todo.TaskDeleted:
			// The form doesn't show tasks.
		default:
			return m.Init()
		}
	case tea.PasteMsg:
		switch {
		case m.edit != nil:
			m.edit.field.Paste(msg.Content)
		case m.pick != nil:
			m.pick.Paste(msg.Content)
		case m.searchable():
			m.draft.search.Paste(msg.Content)
			m.settle()
		}
	}
	return nil
}

// Hints lists the actions of the row under the cursor, then Cancel.
func (m *Model) Hints() []keymap.Action {
	if m.edit != nil {
		return []keymap.Action{keymap.SaveEdit, keymap.CancelEdit}
	}
	if m.pick != nil {
		return m.pick.Hints()
	}
	var hints []keymap.Action
	if rows := m.active(); m.cursor < len(rows) {
		hints = rows[m.cursor].hints
	}
	hints = append(slices.Clone(hints), keymap.Cancel)
	if m.searchable() {
		return m.draft.search.Hints(hints)
	}
	return hints
}

// HintLabel implements [widget.HintLabeler]: what enter does on the row
// under the cursor.
func (m *Model) HintLabel(a keymap.Action) string {
	switch {
	case m.edit != nil:
		return ""
	case m.pick != nil:
		return m.pick.HintLabel(a)
	case a != keymap.Select && m.searchable():
		return m.draft.search.HintLabel(a)
	case a != keymap.Select:
		return ""
	}
	if rows := m.active(); m.cursor < len(rows) {
		return rows[m.cursor].enter
	}
	return ""
}

// View renders the form, scrolled so that the cursor row shows.
func (m *Model) View(width, maxHeight int) string {
	if !m.loaded {
		return widget.Block([]string{widget.Faint.Render("Loading…")}, width, 1)
	}
	if m.pick != nil {
		return m.pick.View(m.env, width, maxHeight)
	}
	if m.draft != nil {
		return m.draftView(width, maxHeight)
	}
	var lines []string
	var stops []int
	cursorLine, n := 0, 0
	for _, sec := range m.sections() {
		if len(sec) == 0 {
			continue
		}
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		for _, r := range sec {
			cursor := r.act != nil && n == m.cursor
			if cursor {
				cursorLine = len(lines)
			}
			if r.act != nil {
				stops = append(stops, len(lines))
				n++
			}
			lines = append(lines, m.line(r, cursor, width))
		}
	}

	lead := cursorLine
	if m.cursor == 0 {
		lead = 0 // the note above the first row shows with it
	}
	first := m.viewport.PlaceWith(lead, cursorLine, len(lines), maxHeight, 0)
	m.viewport.SetStops(stops)
	shown := m.viewport.Scroll().Shown
	return widget.Block(lines[first:first+shown], width, shown)
}

// line renders one row: the cursor marker, the label column, then the
// value or, on the row being edited, the text field. The cursor row is
// also highlighted.
func (m *Model) line(r row, cursor bool, width int) string {
	label := r.label + strings.Repeat(" ", max(0, labelWidth-ansi.StringWidth(r.label)))
	if cursor && m.edit != nil {
		label = "› " + label
		return label + m.edit.field.View(width-ansi.StringWidth(label))
	}
	return widget.ListRow(label+r.value, cursor, width)
}
