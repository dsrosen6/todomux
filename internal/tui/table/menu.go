package table

import (
	"fmt"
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
// type; renaming asks for the new name; deleting asks to confirm.
//
// It lives inside the widget rather than as a canvas overlay: everything
// it does is about this table, and it closes before anything else happens.
type menu struct {
	col    column // the column the menu was opened on
	stage  stage
	cursor int
	field  textfield.Field
	// renaming is set while naming for a rename rather than an add.
	renaming bool
	// name is the new column's name while its type is chosen.
	name string
	// busy is set while a change runs; the menu closes when it succeeds.
	busy bool
}

type stage int

const (
	choosing stage = iota // the menu's items
	naming                // typing a column name
	typing                // choosing a new column's type
)

// Menu items, in order.
const (
	addItem = iota
	renameItem
	deleteItem
)

var itemLabels = []string{"Add column", "Rename column", "Delete column"}

// columnTypes are the types offered for a new column.
//
// yagni: Date, Select and Multi-select arrive with ticket 11.
var columnTypes = []todo.ColumnType{todo.TypeText, todo.TypeNumber, todo.TypeCheckbox}

// Keymap stacks for the menu, above Canvas and Global.
var (
	menuContexts   = []keymap.Context{keymap.Picker, keymap.List}
	namingContexts = []keymap.Context{keymap.Editing, keymap.Picker, keymap.List}
)

func newMenu(c column) *menu { return &menu{col: c} }

func (mu *menu) naming() bool { return mu.stage == naming }

func (mu *menu) contexts() []keymap.Context {
	if mu.naming() {
		return namingContexts
	}
	return menuContexts
}

func (mu *menu) hints() []keymap.Action {
	if mu.naming() {
		return []keymap.Action{keymap.SaveEdit, keymap.CancelEdit}
	}
	return []keymap.Action{keymap.Select, keymap.Cancel}
}

// enabled reports whether item i of the choosing stage can be chosen:
// Done and Title can't be renamed or deleted.
func (mu *menu) enabled(i int) bool {
	return i == addItem || !mu.col.builtin()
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
	if mu.stage == typing {
		return len(columnTypes)
	}
	return len(itemLabels)
}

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
			m.menu = nil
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
	if mu.stage == typing {
		mu.busy = true
		return m.addColumn(mu.name, columnTypes[mu.cursor])
	}
	if !mu.enabled(mu.cursor) {
		return nil
	}
	switch mu.cursor {
	case addItem:
		mu.stage, mu.renaming, mu.field = naming, false, textfield.Field{}
	case renameItem:
		mu.stage, mu.renaming, mu.field = naming, true, textfield.New(mu.col.name())
	case deleteItem:
		m.menu = nil
		return widget.Confirm(m.deletePrompt(mu.col), m.deleteColumn(mu.col))
	}
	return nil
}

// submitName takes the typed name: a rename is saved, and an add goes on
// to choose the type. A blank name leaves the field open.
func (m *Model) submitName() tea.Cmd {
	mu := m.menu
	name := strings.TrimSpace(mu.field.Value())
	if name == "" || mu.busy {
		return nil
	}
	if !mu.renaming {
		mu.stage, mu.name, mu.cursor = typing, name, 0
		return nil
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
				mu.stage, mu.field = naming, textfield.New(mu.name)
			}
		}
		return tea.Batch(widget.ErrorCmd(msg.err), m.env.Query(m.view.ID))
	}
	m.menu = nil
	m.followCol = msg.id
	return m.env.Query(m.view.ID)
}

// addColumn adds a column named name of type t.
//
// yagni: a multi-source view adds to its first source until ticket 13
// asks which.
func (m *Model) addColumn(name string, t todo.ColumnType) tea.Cmd {
	env, c := m.env, todo.Column{CollectionID: m.view.Sources[0], Name: name, Type: t}
	return func() tea.Msg {
		c, err := env.Service.AddColumn(env.Ctx, c)
		return columnSavedMsg{id: c.ID, err: err}
	}
}

// renameColumn renames every member of column c.
//
// yagni: an aligned column's members are renamed one by one; ticket 13
// makes it all-or-nothing, after a confirm naming the collections.
func (m *Model) renameColumn(c column, name string) tea.Cmd {
	env, members := m.env, c.custom.Members
	return func() tea.Msg {
		for _, mem := range members {
			mem.Name = name
			if _, err := env.Service.UpdateColumn(env.Ctx, mem); err != nil {
				return columnSavedMsg{err: err}
			}
		}
		return columnSavedMsg{}
	}
}

// deleteColumn deletes every member of column c, with their values.
func (m *Model) deleteColumn(c column) tea.Cmd {
	env, members := m.env, c.custom.Members
	return func() tea.Msg {
		for _, mem := range members {
			if err := env.Service.DeleteColumn(env.Ctx, mem.ID); err != nil {
				return columnSavedMsg{err: err}
			}
		}
		return columnSavedMsg{}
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
	switch n {
	case 0:
		return prompt
	case 1:
		return prompt + " 1 task loses its value."
	}
	return fmt.Sprintf("%s %d tasks lose their value.", prompt, n)
}

// menuStyle draws the menu's frame.
var menuStyle = lipgloss.NewStyle().Border(lipgloss.NormalBorder()).Padding(0, 1)

// menuWidth is the width inside the menu's frame.
const menuWidth = 22

// view renders the menu: a framed box of lines.
func (mu *menu) view() string {
	var title string
	var entries []string
	switch mu.stage {
	case choosing:
		title = mu.col.name()
		entries = itemLabels
	case naming:
		title = "New column name"
		if mu.renaming {
			title = fmt.Sprintf("Rename %q", mu.col.name())
		}
	case typing:
		title = fmt.Sprintf("Type of %q", mu.name)
		for _, t := range columnTypes {
			entries = append(entries, t.String())
		}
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
			s = widget.Cursor.Render(s)
		}
		lines = append(lines, s)
	}
	return menuStyle.Render(strings.Join(lines, "\n"))
}
