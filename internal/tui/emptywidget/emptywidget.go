// Package emptywidget is the empty widget: a widget with no view yet. It
// asks how to show something before what to show: it lists the existing
// views to assign, then "+ New view…", which asks for a view type and then
// its source collections. "+ New collection…" is one of the sources: it
// asks for a name, creates the collection, and makes the view from it
// (with any other collections ticked).
package emptywidget

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// Labels of the menu's create items.
const (
	newViewLabel       = "+ New view…"
	newCollectionLabel = "+ New collection…"
)

// viewTypes are the types offered for a new view, in order.
var viewTypes = []todo.ViewType{todo.ViewChecklist, todo.ViewTable, todo.ViewNumber}

// step is where the user is in the widget.
type step int

const (
	// choosing from the menu.
	choosing step = iota
	// naming a new collection, from the list of sources.
	naming
	// choosingType of a new view.
	choosingType
	// choosingSources of a new view.
	choosingSources
)

// Model is an empty widget. It implements [widget.Widget].
type Model struct {
	env         widget.Env
	views       []todo.View
	collections []todo.Collection
	loaded      bool

	step step
	// cursor is the row under the cursor in the current step's list.
	cursor int
	// menuCursor, typeCursor and sourceCursor keep the cursor of earlier
	// steps, for going back.
	menuCursor, typeCursor, sourceCursor int

	// name is the new collection's name while naming.
	name textfield.Field
	// sources are the collections chosen for a new view.
	sources map[todo.CollectionID]bool
	// busy is set while a collection or view is being created.
	busy bool
}

var _ widget.Widget = (*Model)(nil)

// New returns an empty widget. Its menu loads in Init.
func New(env widget.Env) *Model {
	return &Model{env: env}
}

// item is one menu entry: a view, or one of the create entries.
type item struct {
	view  *todo.View
	label string // for create entries
}

func (m *Model) items() []item {
	items := make([]item, 0, len(m.views)+1)
	for i := range m.views {
		items = append(items, item{view: &m.views[i]})
	}
	return append(items, item{label: newViewLabel})
}

// rows is the number of rows in the current step's list. The list of
// sources ends with "+ New collection…".
func (m *Model) rows() int {
	switch m.step {
	case choosingType:
		return len(viewTypes)
	case choosingSources:
		return len(m.collections) + 1
	case naming:
		return 0
	}
	return len(m.items())
}

// onNewCollection reports whether the cursor is on "+ New collection…" in
// the list of sources.
func (m *Model) onNewCollection() bool {
	return m.step == choosingSources && m.cursor == len(m.collections)
}

type loadedMsg struct {
	views       []todo.View
	collections []todo.Collection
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
		collections, err := env.Service.ListCollections(env.Ctx)
		if err != nil {
			return widget.ErrorMsg{Err: err}
		}
		return loadedMsg{views: views, collections: collections}
	}
}

// Contexts implements [widget.Widget].
func (m *Model) Contexts() []keymap.Context {
	switch m.step {
	case naming:
		return []keymap.Context{keymap.Editing, keymap.List}
	case choosingSources:
		return []keymap.Context{keymap.Picker, keymap.List}
	}
	return []keymap.Context{keymap.List}
}

// Action implements [widget.Widget].
func (m *Model) Action(a keymap.Action, _ int) (tea.Cmd, bool) {
	if m.step == naming {
		return m.namingAction(a)
	}
	n := m.rows()
	switch a {
	case keymap.CursorUp:
		m.cursor = max(0, m.cursor-1)
	case keymap.CursorDown:
		m.cursor = max(0, min(n-1, m.cursor+1))
	case keymap.CursorTop, keymap.CursorPageUp:
		m.cursor = 0
	case keymap.CursorBottom, keymap.CursorPageDown:
		m.cursor = max(0, n-1)
	case keymap.Select:
		if !m.loaded || m.busy {
			return nil, true
		}
		return m.selectRow(), true
	case keymap.ToggleItem:
		if m.step != choosingSources {
			return nil, false
		}
		m.toggleSource()
	case keymap.Cancel:
		return nil, m.back()
	default:
		return nil, false
	}
	return nil, true
}

// selectRow acts on the row under the cursor.
func (m *Model) selectRow() tea.Cmd {
	switch m.step {
	case choosingType:
		m.typeCursor = m.cursor
		m.step, m.cursor, m.sources = choosingSources, 0, map[todo.CollectionID]bool{}
		return nil
	case choosingSources:
		if m.onNewCollection() {
			m.sourceCursor = m.cursor
			m.step, m.name = naming, textfield.Field{}
			return nil
		}
		return m.createView(nil)
	}
	it := m.items()[m.cursor]
	if it.view != nil {
		view := *it.view
		return func() tea.Msg { return widget.AssignViewMsg{View: view} }
	}
	m.menuCursor = m.cursor
	m.step, m.cursor = choosingType, 0
	return nil
}

// back goes back a step, reporting whether there was one to go back to.
func (m *Model) back() bool {
	switch m.step {
	case choosingType:
		m.step, m.cursor = choosing, m.menuCursor
	case choosingSources:
		m.step, m.cursor = choosingType, m.typeCursor
	default:
		return false
	}
	return true
}

func (m *Model) toggleSource() {
	if m.onNewCollection() {
		m.sourceCursor = m.cursor
		m.step, m.name = naming, textfield.Field{}
		return
	}
	if m.cursor < len(m.collections) {
		id := m.collections[m.cursor].ID
		m.sources[id] = !m.sources[id]
	}
}

func (m *Model) namingAction(a keymap.Action) (tea.Cmd, bool) {
	switch a {
	case keymap.SaveEdit, keymap.SaveEditNext:
		name := strings.TrimSpace(m.name.Value())
		if name == "" || m.busy {
			return nil, true
		}
		m.busy = true
		return m.createCollection(name), true
	case keymap.CancelEdit:
		if !m.busy {
			m.step, m.cursor = choosingSources, m.sourceCursor
		}
	case keymap.DeleteWord:
		m.name.DeleteWord()
	default:
		return nil, false
	}
	return nil, true
}

// createCollection makes the collection, then the new view over it and
// the other ticked collections.
func (m *Model) createCollection(name string) tea.Cmd {
	env := m.env
	return func() tea.Msg {
		c, err := env.Service.CreateCollection(env.Ctx, name)
		if err != nil {
			return createFailedMsg{err: err}
		}
		return collectionCreatedMsg{collection: c}
	}
}

// collectionCreatedMsg reports a collection made from the list of
// sources; the view over it is made next.
type collectionCreatedMsg struct {
	collection todo.Collection
}

// createView makes a view of the chosen type over the ticked collections
// and extra, if any, or else the one under the cursor. It is named after
// its sources, plus its type unless it is a Checklist: "Home & Work
// Table".
func (m *Model) createView(extra *todo.Collection) tea.Cmd {
	var sources []todo.CollectionID
	var names []string
	none := extra == nil && !slices.ContainsFunc(m.collections, func(c todo.Collection) bool { return m.sources[c.ID] })
	for i, c := range m.collections {
		if m.sources[c.ID] || (none && i == m.cursor) {
			sources = append(sources, c.ID)
			names = append(names, c.Name)
		}
	}
	if extra != nil && !slices.Contains(sources, extra.ID) {
		sources = append(sources, extra.ID)
		names = append(names, extra.Name)
	}
	if len(sources) == 0 {
		return nil
	}
	typ := viewTypes[m.typeCursor]
	name := strings.Join(names, " & ")
	if typ != todo.ViewChecklist {
		name += " " + widget.TypeName(typ)
	}
	m.busy = true
	env := m.env
	return func() tea.Msg {
		v, err := saveNew(env, todo.View{Name: name, Type: typ, Sources: sources})
		if err != nil {
			return createFailedMsg{err: err}
		}
		return createdMsg{view: v}
	}
}

// saveNew saves v as a new view. If a view already has its name, it tries
// "<name> 2", "<name> 3" and so on.
func saveNew(env widget.Env, v todo.View) (todo.View, error) {
	base := v.Name
	for n := 2; ; n++ {
		saved, err := env.Service.SaveView(env.Ctx, v)
		if !errors.Is(err, todo.ErrConflict) || n > 100 {
			return saved, err
		}
		v.Name = fmt.Sprintf("%s %d", base, n)
	}
}

// Text implements [widget.Widget].
func (m *Model) Text(msg tea.KeyPressMsg) tea.Cmd {
	if m.step == naming && !m.busy {
		m.name.Key(msg)
	}
	return nil
}

// menuTop is the body row of a list's first entry, below the heading and
// a blank line.
const menuTop = 2

// Click implements [widget.Widget]. Clicking a list entry moves the cursor
// to it.
func (m *Model) Click(_, y int) tea.Cmd {
	if m.step == naming || !m.loaded {
		return nil
	}
	if i := y - menuTop; i >= 0 && i < m.rows() {
		m.cursor = i
	}
	return nil
}

// Update implements [widget.Widget].
func (m *Model) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case loadedMsg:
		m.views, m.collections, m.loaded = msg.views, msg.collections, true
		m.cursor = max(0, min(m.cursor, m.rows()-1))
	case todo.Event:
		switch msg.Kind {
		case todo.TaskCreated, todo.TaskUpdated, todo.TaskDeleted, todo.CanvasCreated, todo.CanvasUpdated:
			// The menu doesn't show tasks or canvases.
		default:
			return m.Init()
		}
	case collectionCreatedMsg:
		// Should making the view fail, the list of sources shows with
		// the new collection ticked.
		c := msg.collection
		m.step, m.cursor, m.sources[c.ID] = choosingSources, m.sourceCursor, true
		return m.createView(&c)
	case createdMsg:
		m.busy, m.step = false, choosing
		return func() tea.Msg { return widget.AssignViewMsg{View: msg.view} }
	case createFailedMsg:
		m.busy = false
		return widget.ErrorCmd(msg.err)
	case tea.PasteMsg:
		if m.step == naming && !m.busy {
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
	switch m.step {
	case naming:
		return []keymap.Action{keymap.SaveEdit, keymap.CancelEdit}
	case choosingType:
		return []keymap.Action{keymap.Select, keymap.Cancel}
	case choosingSources:
		if m.onNewCollection() {
			return []keymap.Action{keymap.Select, keymap.Cancel}
		}
		return []keymap.Action{keymap.ToggleItem, keymap.Select, keymap.Cancel}
	}
	return []keymap.Action{keymap.Select}
}

// View implements [widget.Widget].
func (m *Model) View(width, height int, focused bool) string {
	if !m.loaded {
		return widget.Block(nil, width, height)
	}
	switch m.step {
	case naming:
		const label = " Name: "
		return widget.Block([]string{
			" " + widget.Bold.Render("New collection") + widget.Faint.Render(" for the new "+widget.TypeName(viewTypes[m.typeCursor])+" view"),
			"",
			label + m.name.View(width-len(label)-1),
		}, width, height)
	case choosingType:
		lines := []string{" " + widget.Bold.Render("New view: choose a type"), ""}
		for i, t := range viewTypes {
			lines = append(lines, menuRow(widget.TypeName(t), "", i == m.cursor, focused, width))
		}
		return widget.Block(lines, width, height)
	case choosingSources:
		lines := []string{" " + widget.Bold.Render("New "+widget.TypeName(viewTypes[m.typeCursor])+" view: choose collections"), ""}
		for i, c := range m.collections {
			box := "[ ] "
			if m.sources[c.ID] {
				box = "[x] "
			}
			lines = append(lines, menuRow(box+c.Name, "", i == m.cursor, focused, width))
		}
		lines = append(lines, menuRow(newCollectionLabel, "", m.onNewCollection(), focused, width))
		return widget.Block(lines, width, height)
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
		label, detail := it.label, ""
		if it.view != nil {
			label = it.view.Name + strings.Repeat(" ", nameWidth-ansi.StringWidth(it.view.Name))
			detail = widget.TypeName(it.view.Type)
		}
		lines = append(lines, menuRow(label, detail, i == m.cursor, focused, width))
	}
	return widget.Block(lines, width, height)
}

// menuRow renders a list entry. The cursor row is marked with › and, when
// the widget is focused, highlighted.
func menuRow(label, detail string, cursor, focused bool, width int) string {
	marker := "  "
	if cursor {
		marker = "› "
	}
	if detail != "" {
		detail = "  " + detail
	}
	if cursor && focused {
		return widget.Highlight(" "+marker+label+widget.Faint.Render(detail), width)
	}
	return " " + marker + label + widget.Faint.Render(detail)
}
