// Package emptywidget is the empty widget: a widget with no view yet. It
// lists the existing views to assign and offers "+ New collection…", which
// asks for a name and creates the collection with a same-named Checklist
// view.
package emptywidget

import (
	"errors"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// Labels of the menu's create items.
const newCollectionLabel = "+ New collection…"

// Model is an empty widget. It implements [widget.Widget].
type Model struct {
	env    widget.Env
	views  []todo.View
	loaded bool
	cursor int // index into items()

	// naming is set while the user types a new collection's name.
	naming bool
	name   textfield.Field
	// busy is set while the collection is being created.
	busy bool
}

var _ widget.Widget = (*Model)(nil)

// New returns an empty widget. Its menu loads in Init.
func New(env widget.Env) *Model {
	return &Model{env: env}
}

// item is one menu entry: a view, or the new-collection entry when view is
// nil.
type item struct {
	view *todo.View
}

func (m *Model) items() []item {
	items := make([]item, 0, len(m.views)+1)
	for i := range m.views {
		items = append(items, item{view: &m.views[i]})
	}
	// yagni: "+ New view…" arrives with splits.
	return append(items, item{})
}

type loadedMsg struct {
	views []todo.View
}

type createdMsg struct {
	view todo.View
}

type createFailedMsg struct {
	err error
}

// Init implements [widget.Widget].
func (m *Model) Init() tea.Cmd {
	env := m.env
	return func() tea.Msg {
		views, err := env.Service.ListViews(env.Ctx)
		if err != nil {
			return widget.ErrorMsg{Err: err}
		}
		return loadedMsg{views: views}
	}
}

// Contexts implements [widget.Widget].
func (m *Model) Contexts() []keymap.Context {
	if m.naming {
		return []keymap.Context{keymap.Editing, keymap.List}
	}
	return []keymap.Context{keymap.List}
}

// Action implements [widget.Widget].
func (m *Model) Action(a keymap.Action, _ int) (tea.Cmd, bool) {
	if m.naming {
		return m.namingAction(a)
	}
	n := len(m.items())
	switch a {
	case keymap.CursorUp:
		m.cursor = max(0, m.cursor-1)
	case keymap.CursorDown:
		m.cursor = min(n-1, m.cursor+1)
	case keymap.CursorTop, keymap.CursorPageUp:
		m.cursor = 0
	case keymap.CursorBottom, keymap.CursorPageDown:
		m.cursor = n - 1
	case keymap.Select:
		if !m.loaded {
			return nil, true
		}
		if v := m.items()[m.cursor].view; v != nil {
			view := *v
			return func() tea.Msg { return widget.AssignViewMsg{View: view} }, true
		}
		m.naming, m.name = true, textfield.Field{}
	default:
		return nil, false
	}
	return nil, true
}

func (m *Model) namingAction(a keymap.Action) (tea.Cmd, bool) {
	switch a {
	case keymap.SaveEdit, keymap.SaveEditNext:
		name := strings.TrimSpace(m.name.Value())
		if name == "" || m.busy {
			return nil, true
		}
		m.busy = true
		return m.create(name), true
	case keymap.CancelEdit:
		if !m.busy {
			m.naming = false
		}
	case keymap.DeleteWord:
		m.name.DeleteWord()
	default:
		return nil, false
	}
	return nil, true
}

// create makes the collection and its same-named Checklist view.
func (m *Model) create(name string) tea.Cmd {
	env := m.env
	return func() tea.Msg {
		c, err := env.Service.CreateCollection(env.Ctx, name)
		if err != nil {
			return createFailedMsg{err: err}
		}
		v, err := saveChecklist(env, c)
		if err != nil {
			return createFailedMsg{err: err}
		}
		return createdMsg{view: v}
	}
}

// saveChecklist saves a Checklist view of c named after it. If a view
// already has that name, it tries "<name> 2", "<name> 3" and so on.
func saveChecklist(env widget.Env, c todo.Collection) (todo.View, error) {
	v := todo.View{Name: c.Name, Type: todo.ViewChecklist, Sources: []todo.CollectionID{c.ID}}
	for n := 2; ; n++ {
		saved, err := env.Service.SaveView(env.Ctx, v)
		if !errors.Is(err, todo.ErrConflict) || n > 100 {
			return saved, err
		}
		v.Name = fmt.Sprintf("%s %d", c.Name, n)
	}
}

// Text implements [widget.Widget].
func (m *Model) Text(msg tea.KeyPressMsg) tea.Cmd {
	if m.naming && !m.busy {
		m.name.Key(msg)
	}
	return nil
}

// menuTop is the body row of the menu's first entry, below the heading
// and a blank line.
const menuTop = 2

// Click implements [widget.Widget]. Clicking a menu entry moves the cursor
// to it.
func (m *Model) Click(_, y int) tea.Cmd {
	if m.naming || !m.loaded {
		return nil
	}
	if i := y - menuTop; i >= 0 && i < len(m.items()) {
		m.cursor = i
	}
	return nil
}

// Update implements [widget.Widget].
func (m *Model) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case loadedMsg:
		m.views, m.loaded = msg.views, true
		m.cursor = min(m.cursor, len(m.items())-1)
	case createdMsg:
		m.busy, m.naming = false, false
		return func() tea.Msg { return widget.AssignViewMsg{View: msg.view} }
	case createFailedMsg:
		m.busy = false
		return widget.ErrorCmd(msg.err)
	case tea.PasteMsg:
		if m.naming && !m.busy {
			m.name.Paste(msg.Content)
		}
	}
	return nil
}

// Title implements [widget.Widget].
func (m *Model) Title() widget.Title {
	return widget.Title{Name: "Empty widget"}
}

// Hints implements [widget.Widget].
func (m *Model) Hints() []keymap.Action {
	if m.naming {
		return []keymap.Action{keymap.SaveEdit, keymap.CancelEdit}
	}
	return []keymap.Action{keymap.Select}
}

// View implements [widget.Widget].
func (m *Model) View(width, height int, focused bool) string {
	if !m.loaded {
		return widget.Block(nil, width, height)
	}
	if m.naming {
		const label = " Name: "
		return widget.Block([]string{
			" " + widget.Bold.Render("New collection"),
			"",
			label + m.name.View(width-len(label)-1),
		}, width, height)
	}

	heading := "Choose a view"
	if len(m.views) == 0 {
		heading = "No views yet"
	}
	lines := []string{" " + widget.Bold.Render(heading), ""} // menuTop rows
	nameWidth := 0
	for _, v := range m.views {
		nameWidth = max(nameWidth, ansi.StringWidth(v.Name))
	}
	for i, it := range m.items() {
		label, detail := newCollectionLabel, ""
		if it.view != nil {
			label = it.view.Name + strings.Repeat(" ", nameWidth-ansi.StringWidth(it.view.Name))
			detail = widget.TypeName(it.view.Type)
		}
		lines = append(lines, menuRow(label, detail, i == m.cursor, focused, width))
	}
	return widget.Block(lines, width, height)
}

// menuRow renders a menu entry. The cursor row is marked with › and, when
// the widget is focused, reversed.
func menuRow(label, detail string, cursor, focused bool, width int) string {
	marker := "  "
	if cursor {
		marker = "› "
	}
	if detail != "" {
		detail = "  " + detail
	}
	if cursor && focused {
		return widget.Cursor.Render(widget.Fit(" "+marker+label+detail, width))
	}
	return " " + marker + label + widget.Faint.Render(detail)
}
