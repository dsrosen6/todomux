package table

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// menu is the column menu: a small list drawn over the table at the
// column under the cursor. Adding a column asks for its name and then its
// type, and in a multi-source view which source gets it, or all of them;
// renaming asks for the new name; deleting asks to confirm. Renaming and
// deleting an aligned column change every member, all or nothing, after a
// confirm naming the collections. A Date
// column can turn its time of day on and off, and a Select or Multi-select
// column opens its option list, where options are added, renamed, moved
// and deleted.
//
// It lives inside the widget rather than as a canvas overlay: everything
// it does is about this table, and it closes before anything else happens.
type menu struct {
	col column // the column the menu was opened on
	// member is the column whose options and time setting the menu edits:
	// the aligned column's member in the cursor task's collection, or its
	// first.
	member todo.Column
	stage  stage
	cursor int
	field  textfield.Field
	// purpose is what the typed name is for, while naming.
	purpose purpose
	// name is the new column's name while its type is chosen, and typ
	// its type while its source is chosen.
	name string
	typ  todo.ColumnType
	// sources are the collections a new column can go to, while its
	// source is chosen; "All sources" comes before them.
	sources []todo.Collection
	// busy is set while a change runs; the menu closes when it succeeds.
	busy bool
	// left and right report whether the column can move that way: see
	// [Model.movable].
	left, right bool
}

type stage int

const (
	choosing stage = iota // the menu's items
	naming                // typing a column or option name
	typing                // choosing a new column's type
	sourcing              // choosing a new column's source collection
	options               // the column's options
)

type purpose int

const (
	newColumn purpose = iota
	columnName
	newOption
	optionName
)

// item is an entry of the choosing stage.
type item int

const (
	addItem item = iota
	renameItem
	optionsItem
	timeItem
	deleteItem
	sortAscItem
	sortDescItem
	leftItem
	rightItem
	hideItem
)

// items lists the menu's entries for its column.
func (mu *menu) items() []item {
	items := []item{addItem, renameItem}
	switch {
	case mu.col.builtin():
	case hasOptions(mu.col.typ()):
		items = append(items, optionsItem)
	case mu.col.typ() == todo.TypeDate:
		items = append(items, timeItem)
	}
	items = append(items, deleteItem)
	if mu.col.sortable() {
		items = append(items, sortAscItem, sortDescItem)
	}
	return append(items, leftItem, rightItem, hideItem)
}

func (mu *menu) label(it item) string {
	switch it {
	case addItem:
		return "Add column"
	case renameItem:
		return "Rename column"
	case optionsItem:
		return "Edit options…"
	case timeItem:
		if mu.member.HasTime {
			return "Time of day: on"
		}
		return "Time of day: off"
	case sortAscItem:
		return "Sort ascending"
	case sortDescItem:
		return "Sort descending"
	case leftItem:
		return "Move left"
	case rightItem:
		return "Move right"
	case hideItem:
		return "Hide column"
	}
	return "Delete column"
}

func hasOptions(t todo.ColumnType) bool {
	return t == todo.TypeSelect || t == todo.TypeMultiSelect
}

// columnTypes are the types offered for a new column.
var columnTypes = []todo.ColumnType{
	todo.TypeText, todo.TypeNumber, todo.TypeCheckbox, todo.TypeDate, todo.TypeSelect, todo.TypeMultiSelect,
}

// Keymap stacks for the menu, above Canvas and Global. The option list
// borrows the View settings form's list keys (add, delete, move).
var (
	menuContexts    = []keymap.Context{keymap.Picker, keymap.List}
	namingContexts  = []keymap.Context{keymap.Editing, keymap.Picker, keymap.List}
	optionsContexts = []keymap.Context{keymap.ViewForm, keymap.List}
)

func newMenu(c column, t todo.Task, ok bool) *menu {
	mu := &menu{col: c}
	if !c.builtin() {
		mu.member = c.custom.Members[0]
		if mem, found := c.member(t); ok && found {
			mu.member = mem
		}
	}
	return mu
}

func (mu *menu) naming() bool { return mu.stage == naming }

func (mu *menu) contexts() []keymap.Context {
	switch mu.stage {
	case naming:
		return namingContexts
	case options:
		return optionsContexts
	}
	return menuContexts
}

func (mu *menu) hints() []keymap.Action {
	switch mu.stage {
	case naming:
		return []keymap.Action{keymap.SaveEdit, keymap.CancelEdit}
	case options:
		return []keymap.Action{keymap.AddItem, keymap.Select, keymap.DeleteItem, keymap.MoveItemUp, keymap.Cancel}
	}
	return []keymap.Action{keymap.Select, keymap.Cancel}
}

// enabled reports whether entry i of the choosing stage can be chosen:
// Done and Title can't be renamed, deleted or moved, and Title can't be
// hidden. A column at the edge can't move past it. Every column sorts.
func (mu *menu) enabled(i int) bool {
	switch mu.items()[i] {
	case leftItem:
		return mu.left
	case rightItem:
		return mu.right
	case hideItem:
		return mu.col.kind != titleColumn
	case renameItem, deleteItem:
		return !mu.col.builtin()
	}
	return true
}

// move puts the cursor on the first enabled entry after from in the
// direction step (1 or -1), leaving it alone when there is none.
func (mu *menu) move(from, step int) {
	for i := from + step; i >= 0 && i < mu.size(); i += step {
		if mu.stage != choosing || mu.enabled(i) {
			mu.cursor = i
			return
		}
	}
}

// size is the number of entries in the current list.
func (mu *menu) size() int {
	switch mu.stage {
	case typing:
		return len(columnTypes)
	case sourcing:
		return len(mu.sources) + 1 // and "All sources"
	case options:
		return len(mu.member.Options) + 1 // and "+ New option…"
	}
	return len(mu.items())
}

// onNewOption reports whether the cursor is on "+ New option…".
func (mu *menu) onNewOption() bool { return mu.cursor == len(mu.member.Options) }

// columnSavedMsg reports the end of a change made from the column menu. id
// is the column added, if any.
type columnSavedMsg struct {
	id  todo.ColumnID
	err error
}

// menuAction handles an action while the column menu is open.
func (m *Model) menuAction(a keymap.Action) (tea.Cmd, bool) {
	mu := m.menu
	if mu.naming() {
		switch a {
		case keymap.SaveEdit, keymap.SaveEditNext:
			return m.submitName(), true
		case keymap.CancelEdit:
			if mu.purpose == newOption || mu.purpose == optionName {
				mu.stage = options
			} else {
				m.menu = nil
			}
		case keymap.DeleteWord:
			mu.field.DeleteWord()
		default:
			return nil, false
		}
		return nil, true
	}
	switch a {
	case keymap.CursorUp:
		mu.move(mu.cursor, -1)
	case keymap.CursorDown:
		mu.move(mu.cursor, 1)
	case keymap.CursorTop:
		mu.move(-1, 1)
	case keymap.CursorBottom:
		mu.move(mu.size(), -1)
	case keymap.Select, keymap.ToggleItem:
		return m.choose(), true
	case keymap.AddItem, keymap.DeleteItem, keymap.MoveItemUp, keymap.MoveItemDown:
		if mu.stage != options {
			return nil, false
		}
		return m.optionAction(a), true
	case keymap.Cancel:
		m.menu = nil
	default:
		return nil, false
	}
	return nil, true
}

// choose carries out the entry under the menu's cursor.
func (m *Model) choose() tea.Cmd {
	mu := m.menu
	if mu.busy {
		return nil
	}
	switch mu.stage {
	case typing:
		mu.typ = columnTypes[mu.cursor]
		if len(m.sources) > 1 {
			mu.stage, mu.sources, mu.cursor = sourcing, m.sources, 0
			return nil
		}
		mu.busy = true
		return m.addColumn(mu.name, mu.typ, m.view.Sources[:1])
	case sourcing:
		var to []todo.CollectionID
		for i, c := range mu.sources {
			if mu.cursor == 0 || mu.cursor == i+1 { // "All sources", or this one
				to = append(to, c.ID)
			}
		}
		mu.busy = true
		return m.addColumn(mu.name, mu.typ, to)
	case options:
		if mu.onNewOption() {
			mu.stage, mu.purpose, mu.field = naming, newOption, textfield.Field{}
		} else {
			mu.stage, mu.purpose, mu.field = naming, optionName, textfield.New(mu.member.Options[mu.cursor].Label)
		}
		return nil
	}
	if !mu.enabled(mu.cursor) {
		return nil
	}
	switch mu.items()[mu.cursor] {
	case addItem:
		mu.stage, mu.purpose, mu.field = naming, newColumn, textfield.Field{}
	case renameItem:
		mu.stage, mu.purpose, mu.field = naming, columnName, textfield.New(mu.col.name())
	case optionsItem:
		mu.stage, mu.cursor = options, 0
	case timeItem:
		return m.toggleTime()
	case deleteItem:
		m.menu = nil
		return widget.Confirm(m.deletePrompt(mu.col), m.deleteColumn(mu.col))
	case sortAscItem, sortDescItem:
		mu.busy = true
		return m.sortBy(mu.col, mu.items()[mu.cursor] == sortDescItem)
	case leftItem, rightItem, hideItem:
		cmd := m.arrange(mu.col, mu.items()[mu.cursor])
		mu.busy = cmd != nil
		return cmd
	}
	return nil
}

// submitName takes the typed name: a column rename or an option's name is
// saved, and an add goes on to choose the type. A blank name leaves the
// field open.
func (m *Model) submitName() tea.Cmd {
	mu := m.menu
	name := strings.TrimSpace(mu.field.Value())
	if name == "" || mu.busy {
		return nil
	}
	switch mu.purpose {
	case newColumn:
		mu.stage, mu.name, mu.cursor = typing, name, 0
		return nil
	case newOption:
		opts := append(slices.Clone(mu.member.Options), todo.Option{Label: name})
		return m.saveOptions(opts, len(opts)-1)
	case optionName:
		opts := slices.Clone(mu.member.Options)
		if opts[mu.cursor].Label == name {
			mu.stage = options
			return nil
		}
		opts[mu.cursor].Label = name
		return m.saveOptions(opts, mu.cursor)
	}
	if name == mu.col.name() {
		m.menu = nil
		return nil
	}
	if len(mu.col.custom.Members) > 1 {
		m.menu = nil
		prompt := fmt.Sprintf("Rename %q to %q in %s?", mu.col.name(), name, m.collectionNames(mu.col.custom.Members))
		return widget.Confirm(prompt, m.renameColumn(mu.col, name))
	}
	mu.busy = true
	return m.renameColumn(mu.col, name)
}

// collectionNames lists the collections of an aligned column's members,
// as "Home", "Home and Work" or "Home, Work and Errands".
func (m *Model) collectionNames(members []todo.Column) string {
	var names []string
	for _, mem := range members {
		i := slices.IndexFunc(m.sources, func(c todo.Collection) bool { return c.ID == mem.CollectionID })
		if i >= 0 {
			names = append(names, m.sources[i].Name)
		}
	}
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// columnSaved handles the end of a column change: on success the menu
// closes; on failure the error shows and the menu stays, back at the name
// for an add, so the user can fix it.
func (m *Model) columnSaved(msg columnSavedMsg) tea.Cmd {
	if msg.err != nil {
		if mu := m.menu; mu != nil {
			mu.busy = false
			if mu.stage == typing || mu.stage == sourcing {
				mu.stage, mu.purpose, mu.field = naming, newColumn, textfield.New(mu.name)
			}
		}
		return tea.Batch(widget.ErrorCmd(msg.err), m.env.Query(m.view.ID))
	}
	m.menu = nil
	m.followCol = msg.id
	return m.env.Query(m.view.ID)
}

// addColumn adds a column named name of type t to the given collections:
// to one with AddColumn, or to several (the "All sources" choice) with
// AddAlignedColumn, which skips those that already have it.
func (m *Model) addColumn(name string, t todo.ColumnType, to []todo.CollectionID) tea.Cmd {
	env, c := m.env, todo.Column{Name: name, Type: t}
	return func() tea.Msg {
		if len(to) == 1 {
			c.CollectionID = to[0]
			c, err := env.Service.AddColumn(env.Ctx, c)
			return columnSavedMsg{id: c.ID, err: err}
		}
		added, err := env.Service.AddAlignedColumn(env.Ctx, c, to)
		if err != nil {
			return columnSavedMsg{err: err}
		}
		return columnSavedMsg{id: added[0].ID}
	}
}

// renameColumn renames every member of column c, all or nothing.
func (m *Model) renameColumn(c column, name string) tea.Cmd {
	env, members := m.env, slices.Clone(c.custom.Members)
	for i := range members {
		members[i].Name = name
	}
	return func() tea.Msg {
		_, err := env.Service.UpdateColumns(env.Ctx, members)
		return columnSavedMsg{err: err}
	}
}

// deleteColumn deletes every member of column c, with their values, all
// or nothing.
func (m *Model) deleteColumn(c column) tea.Cmd {
	env := m.env
	var ids []todo.ColumnID
	for _, mem := range c.custom.Members {
		ids = append(ids, mem.ID)
	}
	return func() tea.Msg {
		return columnSavedMsg{err: env.Service.DeleteColumns(env.Ctx, ids)}
	}
}

// sortBy makes column c the view's first sort key, in the given
// direction. Its other sorts stay, after it, to break ties; an earlier
// sort by c is dropped.
func (m *Model) sortBy(c column, desc bool) tea.Cmd {
	env, v := m.env, m.view
	v.Sorts = todo.SortFirst(v.Sorts, c.sortID(), desc, c.custom.Members)
	return func() tea.Msg {
		_, err := env.Service.SaveView(env.Ctx, v)
		return columnSavedMsg{err: err}
	}
}

// deletePrompt asks to delete column c, saying how many values go with it.
func (m *Model) deletePrompt(c column) string {
	n := 0
	for _, t := range m.tasks {
		if _, ok := c.custom.Value(t); ok {
			n++
		}
	}
	prompt := fmt.Sprintf("Delete column %q?", c.name())
	if len(c.custom.Members) > 1 {
		prompt = fmt.Sprintf("Delete column %q from %s?", c.name(), m.collectionNames(c.custom.Members))
	}
	switch n {
	case 0:
		return prompt
	case 1:
		return prompt + " 1 task loses its value."
	}
	return fmt.Sprintf("%s %d tasks lose their value.", prompt, n)
}

// menuStyle draws the menu's frame.
var menuStyle = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(widget.ColorAccent).Padding(0, 1)

// menuWidth is the width inside the menu's frame.
const menuWidth = 22

// view renders the menu: a framed box of lines.
func (mu *menu) view() string {
	var title string
	var entries []string
	switch mu.stage {
	case choosing:
		title = mu.col.name()
		for _, it := range mu.items() {
			entries = append(entries, mu.label(it))
		}
	case naming:
		switch mu.purpose {
		case newColumn:
			title = "New column name"
		case columnName:
			title = fmt.Sprintf("Rename %q", mu.col.name())
		case newOption:
			title = fmt.Sprintf("New option for %q", mu.col.name())
		case optionName:
			title = fmt.Sprintf("Rename %q", mu.member.Options[mu.cursor].Label)
		}
	case typing:
		title = fmt.Sprintf("Type of %q", mu.name)
		for _, t := range columnTypes {
			entries = append(entries, t.String())
		}
	case sourcing:
		title = fmt.Sprintf("Add %q to", mu.name)
		entries = append(entries, "All sources")
		for _, c := range mu.sources {
			entries = append(entries, c.Name)
		}
	case options:
		title = fmt.Sprintf("Options of %q", mu.col.name())
		for _, o := range mu.member.Options {
			entries = append(entries, o.Label)
		}
		entries = append(entries, "+ New option…")
	}

	lines := []string{widget.Bold.Render(widget.Fit(title, menuWidth))}
	if mu.naming() {
		lines = append(lines, mu.field.View(menuWidth))
	}
	for i, e := range entries {
		s := widget.Fit(e, menuWidth)
		switch {
		case mu.stage == choosing && !mu.enabled(i):
			s = widget.Faint.Render(s)
		case i == mu.cursor:
			s = widget.Highlight(s, menuWidth)
		}
		lines = append(lines, s)
	}
	return menuStyle.Render(strings.Join(lines, "\n"))
}
