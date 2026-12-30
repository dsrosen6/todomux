package table

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	colors "github.com/dsrosen6/todomux/internal/tui/picker"
	"github.com/dsrosen6/todomux/internal/tui/search"
	"github.com/dsrosen6/todomux/internal/tui/statusedit"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// menu is the column menu: a small list drawn over the table at the
// column under the cursor. Adding a column asks for its name and then its
// type, and adds it to the view's collection; renaming asks for the new
// name; deleting asks to confirm. A Date column can turn its time of day
// on and off, a Select or Multi-select column opens its option list,
// where options are added, renamed, colored, moved and deleted, and a Status
// column opens its status editor (see [statusedit]). A Title, Text or
// Multi-select column chooses how it wraps: off, full, or up to a number
// of lines, typed.
//
// It lives inside the widget rather than as a canvas overlay: everything
// it does is about this table, and it closes before anything else happens.
type menu struct {
	col column // the column the menu was opened on
	// member is the custom column whose options and time setting the menu
	// edits, as last saved.
	member todo.Column
	stage  stage
	cursor int
	field  textfield.Field
	// purpose is what the typed name is for, while naming.
	purpose purpose
	// name is the new column's name while its type is chosen.
	name string
	// busy is set while a change runs; the menu closes when it succeeds.
	busy bool
	// left and right report whether the column can move that way: see
	// [Model.movable]. pinned and pinnable report whether it is pinned
	// and whether it can be pinned or unpinned: see [Model.pinnable].
	left, right      bool
	pinned, pinnable bool
	// wrap is how the view wraps the column.
	wrap todo.Wrap
	// status edits a Status column's statuses, in the statuses stage.
	status *statusedit.Editor
	// color is the list of an option's colors, in the coloring stage, and
	// option the option's ID.
	color  *colors.Picker
	option todo.OptionID
	// search is that of the options stage; status has its own.
	search search.List
	// viewport is where the stage's list is scrolled to when it is longer
	// than the table's body has room for.
	viewport widget.Viewport
	// box is where the menu was last drawn over the body.
	box widget.Box
	// fixed leaves out the items that change the view, in the
	// collection browser: only the collection's own remain.
	fixed bool
}

type stage int

const (
	choosing stage = iota // the menu's items
	naming                // typing a column or option name
	typing                // choosing a new column's type
	options               // the column's options
	statuses              // a Status column's categories and statuses
	wrapping              // how the column wraps
	coloring              // an option's color
)

type purpose int

const (
	newColumn purpose = iota
	columnName
	newOption
	optionName
	wrapLines
)

// item is an entry of the choosing stage: first those that change the
// collection, then, from sortAscItem, those that change the view.
type item int

const (
	addItem item = iota
	renameItem
	optionsItem
	timeItem
	deleteItem
	sortAscItem
	sortDescItem
	pinItem
	wrapItem
	leftItem
	rightItem
	hideItem
)

// ofView reports whether the entry changes the view, rather than its
// collection.
func (it item) ofView() bool { return it >= sortAscItem }

// items lists the menu's entries for its column.
func (mu *menu) items() []item {
	items := []item{addItem, renameItem}
	switch {
	case mu.col.builtin(), mu.col.stamp():
	case hasOptions(mu.col.typ()), mu.col.typ() == todo.TypeStatus:
		items = append(items, optionsItem)
	case mu.col.typ() == todo.TypeDate:
		items = append(items, timeItem)
	}
	items = append(items, deleteItem)
	if mu.fixed {
		return items
	}
	if mu.col.sortable() {
		items = append(items, sortAscItem, sortDescItem)
	}
	items = append(items, pinItem)
	if mu.col.typ().Wraps() {
		items = append(items, wrapItem)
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
		if mu.col.typ() == todo.TypeStatus {
			return "Edit statuses…"
		}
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
	case pinItem:
		if mu.pinned {
			return "Unpin columns"
		}
		return "Pin up to here"
	case wrapItem:
		return "Wrap: " + strings.ToLower(mu.wrap.String())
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
	todo.TypeText, todo.TypeNumber, todo.TypeCheckbox, todo.TypeDate, todo.TypeSelect, todo.TypeMultiSelect, todo.TypeStatus,
}

// Keymap stacks for the menu, above Canvas and Global.
var (
	menuContexts    = []keymap.Context{keymap.Choosing, keymap.List}
	namingContexts  = []keymap.Context{keymap.Editing, keymap.Choosing, keymap.List}
	askingContexts  = []keymap.Context{keymap.Prompt, keymap.Choosing, keymap.List}
	optionsContexts = []keymap.Context{keymap.OptionEditor, keymap.OptionColor, keymap.List}

	optionsSearchingContexts = append([]keymap.Context{keymap.Searching}, optionsContexts...)
)

func newMenu(c column) *menu {
	return &menu{col: c, member: c.custom.Column}
}

func (mu *menu) naming() bool { return mu.stage == naming }

func (mu *menu) contexts() []keymap.Context {
	switch mu.stage {
	case statuses:
		return mu.status.Contexts()
	case naming:
		if mu.purpose == newColumn || mu.purpose == newOption {
			return askingContexts
		}
		return namingContexts
	case options:
		if mu.search.Typing() {
			return optionsSearchingContexts
		}
		return optionsContexts
	}
	return menuContexts
}

func (mu *menu) hints() []keymap.Action {
	switch mu.stage {
	case statuses:
		return mu.status.Actions()
	case naming:
		return []keymap.Action{keymap.SaveEdit, keymap.CancelEdit}
	case options:
		if mu.onNewOption() {
			return mu.search.Hints([]keymap.Action{keymap.Select, keymap.Cancel})
		}
		return mu.search.Hints([]keymap.Action{keymap.AddItem, keymap.Select, keymap.SetColor, keymap.DeleteItem, keymap.MoveItemUp, keymap.Cancel})
	}
	return []keymap.Action{keymap.Select, keymap.Cancel}
}

// hintLabel words a hint as the list open in the menu means it, or returns ""
// for the action's own description.
func (mu *menu) hintLabel(a keymap.Action) string {
	switch {
	case mu.stage == statuses:
		for _, h := range mu.status.Hints() {
			if h.Action == a {
				return h.Desc
			}
		}
	case mu.stage == options && mu.onNewOption() && a == keymap.Select:
		return "new option"
	case mu.stage == options:
		return mu.search.HintLabel(a)
	}
	return ""
}

// enabled reports whether entry i of the choosing stage can be chosen:
// Title can be renamed but not deleted, moved or hidden, and Created and
// Updated not deleted. A column at the edge can't move past it, and the
// last column can't be pinned. Every column sorts.
func (mu *menu) enabled(i int) bool { return mu.can(mu.items()[i]) }

// can is [menu.enabled] for item it.
func (mu *menu) can(it item) bool {
	switch it {
	case pinItem:
		return mu.pinnable
	case leftItem:
		return mu.left
	case rightItem:
		return mu.right
	case hideItem:
		return !mu.col.builtin()
	case deleteItem:
		return !mu.col.fixed()
	}
	return true
}

// optionRows are the entries of the options stage as a search reads them.
func (mu *menu) optionRows() []search.Row {
	return append(search.OptionRows(mu.member.Options), search.Row{}) // and "+ New option…"
}

// settle puts the cursor of the options stage on an entry that shows.
func (mu *menu) settle() { mu.cursor = mu.search.Settle(mu.optionRows(), mu.cursor) }

// text types into the search of the options stage.
func (mu *menu) text(msg tea.KeyPressMsg) {
	mu.search.Key(msg)
	mu.settle()
	mu.viewport.Follow()
}

// paste types pasted text into it.
func (mu *menu) paste(text string) {
	mu.search.Paste(text)
	mu.settle()
	mu.viewport.Follow()
}

// stops lists the entries of the current list that the cursor can be on: those
// that can be chosen.
func (mu *menu) stops() []int {
	var stops []int
	for i := range mu.size() {
		if mu.stage != choosing || mu.enabled(i) {
			stops = append(stops, i)
		}
	}
	return stops
}

// moveCursor applies a cursor movement to the current list, reporting whether
// a is one. Entries that can't be chosen don't count.
func (mu *menu) moveCursor(a keymap.Action, count int) (ok bool) {
	if mu.stage == options {
		mu.cursor, ok = mu.search.Move(a, count, mu.optionRows(), mu.cursor, mu.viewport.RowsShown())
		return ok
	}
	stops := mu.stops()
	at, _ := slices.BinarySearch(stops, mu.cursor)
	at, ok = widget.MoveCursor(a, count, at, len(stops), mu.viewport.RowsShown())
	if ok {
		mu.cursor = stops[at]
	}
	return ok
}

// size is the number of entries in the current list.
func (mu *menu) size() int {
	switch mu.stage {
	case typing:
		return len(columnTypes)
	case options:
		return len(mu.member.Options) + 1 // and "+ New option…"
	case wrapping:
		choices, _ := widget.WrapChoices(mu.wrap)
		return len(choices)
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
func (m *Model) menuAction(a keymap.Action, count int) (tea.Cmd, bool) {
	mu := m.menu
	mu.viewport.Follow()
	if mu.stage == statuses {
		if cmd, ok := mu.status.Action(a, count, mu.viewport.RowsShown()); ok {
			return cmd, true
		}
		if a == keymap.Cancel {
			m.menu = nil
			return nil, true
		}
		return nil, false
	}
	if mu.stage == coloring {
		cmd, open, ok := mu.color.Action(a, count)
		if !open {
			mu.stage, mu.color = options, nil
		}
		return cmd, ok
	}
	if mu.naming() {
		switch a = widget.LeaveNamed(a, mu.field.Value()); a {
		case keymap.SaveEdit, keymap.SaveEditNext:
			return m.submitName(), true
		case keymap.CancelEdit:
			switch mu.purpose {
			case newOption, optionName:
				mu.stage = options
			case wrapLines:
				mu.stage, mu.cursor = wrapping, 2
			default:
				m.menu = nil
			}
		case keymap.DeleteWord, keymap.DeleteToStart:
			mu.field.Delete(a)
		default:
			return nil, false
		}
		return nil, true
	}
	if mu.stage == options && mu.search.Action(a) {
		mu.settle()
		return nil, true
	}
	switch a {
	case keymap.Select:
		return m.choose(), true
	case keymap.AddItem, keymap.RenameItem, keymap.DeleteItem, keymap.MoveItemUp, keymap.MoveItemDown, keymap.SetColor:
		if mu.stage != options {
			return nil, false
		}
		return m.optionAction(a), true
	case keymap.Cancel:
		m.menu = nil
	default:
		return nil, mu.moveCursor(a, count)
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
		mu.busy = true
		return m.addColumn(mu.name, columnTypes[mu.cursor])
	case wrapping:
		if w, ok := widget.WrapChosen(mu.cursor); ok {
			return m.setWrap(mu.col, w)
		}
		mu.stage, mu.purpose, mu.field = naming, wrapLines, textfield.New(widget.WrapLinesText(mu.wrap))
		return nil
	case options:
		if mu.onNewOption() {
			mu.search.Stop() // as it does when a task is added
			mu.stage, mu.purpose, mu.field = naming, newOption, textfield.Field{}
		} else {
			mu.search.Hold(mu.member.Options[mu.cursor].ID) // whatever it is changed to
			mu.stage, mu.purpose, mu.field = naming, optionName, textfield.New(mu.member.Options[mu.cursor].Label)
		}
		return nil
	}
	if !mu.enabled(mu.cursor) {
		return nil
	}
	it := mu.items()[mu.cursor]
	if m.view.Locked && it.ofView() {
		return widget.ErrorCmd(m.env.ViewLocked(m.view))
	}
	switch it {
	case addItem:
		mu.stage, mu.purpose, mu.field = naming, newColumn, textfield.Field{}
	case renameItem:
		mu.stage, mu.purpose, mu.field = naming, columnName, textfield.New(mu.col.name())
	case optionsItem:
		if mu.col.typ() == todo.TypeStatus {
			mu.stage, mu.status = statuses, m.statusEditor(mu.member)
			return nil
		}
		mu.stage, mu.cursor, mu.search = options, 0, search.List{}
	case timeItem:
		return m.toggleTime()
	case deleteItem:
		m.menu = nil
		return m.confirmDelete(mu.col)
	case sortAscItem, sortDescItem:
		mu.busy = true
		return m.sortBy(mu.col, it == sortDescItem)
	case pinItem:
		mu.busy = true
		return m.pin(mu.col)
	case wrapItem:
		_, mu.cursor = widget.WrapChoices(mu.wrap)
		mu.stage = wrapping
	case leftItem, rightItem, hideItem:
		cmd := m.arrange(mu.col, it)
		mu.busy = cmd != nil
		return cmd
	}
	return nil
}

// submitName takes the typed name: a column rename or an option's name is
// saved, and an add goes on to choose the type. A blank name leaves the
// field open and says so.
func (m *Model) submitName() tea.Cmd {
	mu := m.menu
	name := strings.TrimSpace(mu.field.Value())
	switch {
	case mu.busy:
		return nil
	case name == "" && mu.purpose != wrapLines:
		return widget.EmptyCmd("the name")
	}
	switch mu.purpose {
	case newColumn:
		mu.stage, mu.name, mu.cursor = typing, name, 0
		return nil
	case wrapLines:
		w, err := widget.ParseWrapLines(name)
		if err != nil {
			return widget.ErrorCmd(err) // the field stays open
		}
		return m.setWrap(mu.col, w)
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
	mu.busy = true
	return m.renameColumn(mu.col, name)
}

// columnSaved handles the end of a column change: on success the menu
// closes; on failure the error shows and the menu stays, back at the name
// for an add, so the user can fix it.
func (m *Model) columnSaved(msg columnSavedMsg) tea.Cmd {
	if msg.err != nil {
		if mu := m.menu; mu != nil {
			mu.busy = false
			if mu.stage == typing {
				mu.stage, mu.purpose, mu.field = naming, newColumn, textfield.New(mu.name)
			}
		}
		return tea.Batch(widget.ErrorCmd(msg.err), m.query())
	}
	m.menu = nil
	m.followCol = msg.id
	return m.query()
}

// addColumn adds a column named name of type t to the view's collection.
func (m *Model) addColumn(name string, t todo.ColumnType) tea.Cmd {
	env, c := m.env, todo.Column{CollectionID: m.view.Collection, Name: name, Type: t}
	return env.Saving(func() (tea.Msg, error) {
		c, err := env.Service.AddColumn(env.Ctx, c)
		return columnSavedMsg{id: c.ID, err: err}, err
	})
}

// renameColumn renames column c: for a built-in column, the
// collection's name for it.
func (m *Model) renameColumn(c column, name string) tea.Cmd {
	env, col := m.env, c.custom.Column
	col.Name = name
	if todo.IsBuiltIn(col.ID) {
		id := m.view.Collection
		return env.Saving(func() (tea.Msg, error) {
			_, err := env.Service.RenameBuiltIn(env.Ctx, id, col.ID, name)
			return columnSavedMsg{err: err}, err
		})
	}
	return env.Saving(func() (tea.Msg, error) {
		_, err := env.Service.UpdateColumn(env.Ctx, col)
		return columnSavedMsg{err: err}, err
	})
}

// deleteColumn moves column c to the Trash, with its values.
func (m *Model) deleteColumn(c column) tea.Cmd {
	return widget.Delete(todo.InTrash(c.custom.ID), c.name(), func(err error) tea.Msg { return columnSavedMsg{err: err} })
}

// sortBy makes column c the view's first sort key, in the given
// direction. Its other sorts stay, after it, to break ties; an earlier
// sort by c is dropped.
func (m *Model) sortBy(c column, desc bool) tea.Cmd {
	env, v := m.env, m.view
	v.Sorts = todo.SortFirst(v.Sorts, c.sortID(), desc)
	return env.Saving(func() (tea.Msg, error) {
		_, err := env.Service.SaveView(env.Ctx, v)
		return columnSavedMsg{err: err}, err
	})
}

// setWrap wraps column c as w, saving the view's column entries as the
// table shows them so a new entry doesn't move an unlisted column. The
// menu closes once it is saved.
func (m *Model) setWrap(c column, w todo.Wrap) tea.Cmd {
	m.menu.busy = true
	if w == m.view.Wrap(c.custom.ID) {
		m.menu = nil
		return nil
	}
	env, v := m.env, m.view.Arrange(m.all).WithWrap(c.custom.ID, w)
	return env.Saving(func() (tea.Msg, error) {
		_, err := env.Service.SaveView(env.Ctx, v)
		return columnSavedMsg{err: err}, err
	})
}

// confirmDelete asks to delete column c, then deletes it. The column
// goes from the whole collection, so the question counts the tasks of
// the collection, not only the ones the view shows, that have a value
// in it.
func (m *Model) confirmDelete(c column) tea.Cmd {
	name, coll := c.name(), m.collection.Name
	prompt := func(n int) string { return widget.DeleteColumnPrompt(name, coll, n) }
	return widget.ConfirmLoss(m.env, m.collection.ID, c.custom.ID, nil, prompt, m.deleteColumn(c))
}

// menuStyle draws the menu's frame.
func menuStyle() lipgloss.Style {
	accent := widget.Accent.Style().GetForeground()
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(accent).Padding(0, 1)
}

// menuWidth is the width inside the menu's frame.
const menuWidth = 22

// colors is the list of colors open in place of the menu, or nil.
func (mu *menu) colors() *colors.Picker {
	if mu.stage == statuses {
		return mu.status.Colors()
	}
	return mu.color
}

// menuHead is how many lines are above the list inside the menu's box: the
// title, and the search line of options and statuses.
func (mu *menu) menuHead() int {
	if mu.stage == options || mu.stage == statuses && !mu.status.Choosing() {
		return 2
	}
	return 1
}

// minHeight is the least the menu takes, in lines: its frame, what is above the
// list and one entry, or the field.
func (mu *menu) minHeight() int { return mu.menuHead() + 3 }

// list is what scrolls in the menu, or nil while it is a text field.
func (mu *menu) list() widget.Scroller {
	switch {
	case mu.colors() != nil:
		return mu.colors()
	case mu.naming():
		return nil
	}
	return &mu.viewport
}

// click puts the cursor on the entry drawn at (x, y) of the table's body, if
// there is one there that can be chosen. It returns what to do then: see
// [widget.Viewport.Click].
func (mu *menu) click(x, y int) keymap.Action {
	y, ok := inBox(mu.box, x, y)
	switch {
	case !ok, mu.busy, mu.naming(), mu.stage == statuses && mu.status.Naming():
		return ""
	case mu.colors() != nil:
		return mu.colors().Click(y)
	}
	if mu.stage == statuses {
		return mu.status.Click(&mu.viewport, y)
	}
	if mu.stage == options {
		return mu.search.Click(&mu.viewport, y, mu.optionRows(), &mu.cursor, keymap.Select)
	}
	stops := mu.stops()
	at, _ := slices.BinarySearch(stops, mu.cursor)
	act := mu.viewport.Click(y, &at, keymap.Select)
	mu.cursor = stops[at]
	return act
}

// inBox turns line y of the table's body into one of the inside of box, a menu
// or picker drawn over it, reporting whether (x, y) is inside.
func inBox(box widget.Box, x, y int) (int, bool) {
	inside := x > box.X && x < box.X+box.W-1 && y > box.Y && y < box.Y+box.H-1
	return y - box.Y - 1, inside
}

// view renders the menu in height lines, or [menu.minHeight] if that is more:
// a framed box of lines, the title above the list, with the search line of
// options or statuses between them. A list too long for that
// scrolls under the title.
func (mu *menu) view(env widget.Env, height int) string {
	room := max(mu.minHeight(), height) - menuStyle().GetVerticalFrameSize()
	if list := mu.colors(); list != nil {
		return menuStyle().Render(list.View(env, menuWidth, room))
	}
	var title string
	var entries []string
	at := mu.cursor // the cursor's among entries
	head := make([]string, mu.menuHead())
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
		case wrapLines:
			title = fmt.Sprintf("Lines, %d–%d", todo.MinWrapLines, todo.MaxWrapLines)
		}
	case typing:
		title = fmt.Sprintf("Type of %q", mu.name)
		for _, t := range columnTypes {
			entries = append(entries, t.String())
		}
	case wrapping:
		title = fmt.Sprintf("Wrap %q", mu.col.name())
		entries, _ = widget.WrapChoices(mu.wrap)
	case statuses:
		title = fmt.Sprintf("Statuses of %q", mu.col.name())
		if len(head) > 1 {
			head[1] = mu.status.SearchLine(env, menuWidth)
		}
	case options:
		title = fmt.Sprintf("Options of %q", mu.col.name())
		head[1] = mu.search.Line(env.KeyFor(keymap.FilterItems, optionsContexts), menuWidth)
		shown := mu.search.Shown(mu.optionRows())
		for _, i := range shown {
			if i < len(mu.member.Options) {
				entries = append(entries, widget.OptionLabel(mu.member.Options[i]))
			}
		}
		entries = append(entries, "+ New option…")
		at = max(0, slices.Index(shown, mu.cursor))
	}

	title = widget.Bold.Render(widget.Fit(title, menuWidth))
	if mu.naming() {
		return menuStyle().Render(title + "\n" + mu.field.View(menuWidth))
	}
	var list []string
	lead, cursor := at, at
	if mu.stage == statuses {
		list, cursor = mu.status.View(menuWidth)
		lead = cursor
		if mu.status.Choosing() && cursor == 1 {
			lead = 0 // the first choice shows with the question
		}
	}
	for i, e := range entries {
		s := widget.Fit(e, menuWidth)
		switch {
		case mu.stage == choosing && !mu.enabled(i):
			s = widget.Faint.Render(s)
		case i == at:
			s = widget.Highlight(s, menuWidth)
		}
		list = append(list, s)
	}
	if mu.stage == choosing && !slices.ContainsFunc(mu.items()[mu.cursor+1:], mu.can) {
		// The cursor goes no further, so what can't be chosen after it shows
		// with it.
		cursor = min(len(list)-1, mu.cursor+room-len(head)-1)
	}
	first := mu.viewport.PlaceWith(lead, cursor, len(list), room-len(head), len(head))
	switch mu.stage {
	case choosing:
		mu.viewport.SetStops(mu.stops())
	case statuses:
		mu.viewport.SetStops(mu.status.Stops())
	}
	head[0] = title
	lines := append(head, list[first:first+mu.viewport.Scroll().Shown]...)
	return menuStyle().Render(strings.Join(lines, "\n"))
}
