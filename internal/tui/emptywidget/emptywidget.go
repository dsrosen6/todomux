// Package emptywidget is the empty widget: a widget with no view yet. It
// asks how to show something before what to show: it lists the existing
// views to assign, grouped under their collections' names (headings the
// cursor skips), then "+ New view…", which asks for a view type and then
// its collection. "+ New collection…" ends the list of collections: it
// asks for a name, creates the collection, and makes the view of it.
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
	// naming a new collection, from the list of collections.
	naming
	// choosingType of a new view.
	choosingType
	// choosingCollection of a new view.
	choosingCollection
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
	// menuCursor, typeCursor and collectionCursor keep the cursor of
	// earlier steps, for going back.
	menuCursor, typeCursor, collectionCursor int
	// viewport is the current step's list's scroll position.
	viewport widget.Viewport

	// name is the new collection's name while naming.
	name textfield.Field
	// busy is set while a collection or view is being created.
	busy bool
}

var (
	_ widget.Widget   = (*Model)(nil)
	_ widget.Scroller = (*Model)(nil)
)

// New returns an empty widget. Its menu loads in Init.
func New(env widget.Env) *Model {
	return &Model{env: env}
}

// item is one menu entry: a view, a collection's heading (which the
// cursor skips), or one of the create entries.
type item struct {
	view    *todo.View
	heading *todo.Collection
	label   string // for create entries
}

// items lists the menu: each collection that has views, in the
// collections' order, as a heading with its views under it in creation
// order, then "+ New view…".
func (m *Model) items() []item {
	items := make([]item, 0, len(m.views)+len(m.collections)+1)
	for c := range m.collections {
		headed := false
		for i := range m.views {
			if m.views[i].Collection != m.collections[c].ID {
				continue
			}
			if !headed {
				items = append(items, item{heading: &m.collections[c]})
				headed = true
			}
			items = append(items, item{view: &m.views[i]})
		}
	}
	return append(items, item{label: newViewLabel})
}

// selectable reports whether row i of the current step's list can take
// the cursor: any row but a collection's heading in the menu.
func (m *Model) selectable(i int) bool {
	if i < 0 || i >= m.rows() {
		return false
	}
	return m.step != choosing || m.items()[i].heading == nil
}

// next returns the first row from `from` by steps of dir (1 or -1) that
// can take the cursor, starting at from itself; ok is false when there is
// none that way.
func (m *Model) next(from, dir int) (int, bool) {
	for i := from; i >= 0 && i < m.rows(); i += dir {
		if m.selectable(i) {
			return i, true
		}
	}
	return 0, false
}

// moveTo puts the cursor on row i, or the nearest row after it that can
// take it, or else before it; the cursor stays put if there is none.
func (m *Model) moveTo(i, dir int) {
	i = max(0, min(i, m.rows()-1))
	if j, ok := m.next(i, dir); ok {
		m.cursor = j
	} else if j, ok := m.next(i, -dir); ok {
		m.cursor = j
	}
}

// rows is the number of rows in the current step's list. The list of
// collections ends with "+ New collection…".
func (m *Model) rows() int {
	switch m.step {
	case choosingType:
		return len(viewTypes)
	case choosingCollection:
		return len(m.collections) + 1
	case naming:
		return 0
	}
	return len(m.items())
}

// onNewCollection reports whether the cursor is on "+ New collection…" in
// the list of collections.
func (m *Model) onNewCollection() bool {
	return m.step == choosingCollection && m.cursor == len(m.collections)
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
	if m.step == naming {
		return []keymap.Context{keymap.Editing, keymap.List}
	}
	return []keymap.Context{keymap.List}
}

// Action implements [widget.Widget]. An action it handles shows the
// cursor row again if the list was scrolled away from it.
func (m *Model) Action(a keymap.Action, count int) (tea.Cmd, bool) {
	cmd, ok := m.action(a, count)
	if ok {
		m.viewport.Follow()
	}
	return cmd, ok
}

// Scroll implements [widget.Scroller]: the current step's list, if it
// has one.
func (m *Model) Scroll() widget.Scroll {
	if m.step == naming || !m.loaded {
		return widget.Scroll{}
	}
	return m.viewport.Scroll()
}

// ScrollTo implements [widget.Scroller].
func (m *Model) ScrollTo(first int) { m.viewport.ScrollTo(first) }

func (m *Model) action(a keymap.Action, _ int) (tea.Cmd, bool) {
	if m.step == naming {
		return m.namingAction(a)
	}
	n := m.rows()
	switch a {
	case keymap.CursorUp:
		if i, ok := m.next(m.cursor-1, -1); ok {
			m.cursor = i
		}
	case keymap.CursorDown:
		if i, ok := m.next(m.cursor+1, 1); ok {
			m.cursor = i
		}
	case keymap.CursorTop, keymap.CursorPageUp:
		m.moveTo(0, 1)
	case keymap.CursorBottom, keymap.CursorPageDown:
		m.moveTo(n-1, -1)
	case keymap.Select:
		if !m.loaded || m.busy {
			return nil, true
		}
		return m.selectRow(), true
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
		m.step, m.cursor = choosingCollection, 0
		return nil
	case choosingCollection:
		if m.onNewCollection() {
			m.collectionCursor = m.cursor
			m.step, m.name = naming, textfield.Field{}
			return nil
		}
		return m.createView(m.collections[m.cursor])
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
	case choosingCollection:
		m.step, m.cursor = choosingType, m.typeCursor
	default:
		return false
	}
	return true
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
			m.step, m.cursor = choosingCollection, m.collectionCursor
		}
	case keymap.DeleteWord:
		m.name.DeleteWord()
	default:
		return nil, false
	}
	return nil, true
}

// createCollection makes the collection, then the new view of it.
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
// collections; the view of it is made next.
type collectionCreatedMsg struct {
	collection todo.Collection
}

// createView makes a view of the chosen type of collection c. It is
// named after c, plus its type unless it is a Checklist: "Work Table".
func (m *Model) createView(c todo.Collection) tea.Cmd {
	typ := viewTypes[m.typeCursor]
	name := c.Name
	if typ != todo.ViewChecklist {
		name += " " + widget.TypeName(typ)
	}
	m.busy = true
	env := m.env
	return func() tea.Msg {
		v, err := saveNew(env, todo.View{Name: name, Type: typ, Collection: c.ID})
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
// to it; a click on a collection's heading does nothing.
func (m *Model) Click(_, y int) tea.Cmd {
	if m.step == naming || !m.loaded {
		return nil
	}
	if i := m.viewport.First() + y - menuTop; y >= menuTop && m.selectable(i) {
		m.cursor = i
	}
	return nil
}

// Update implements [widget.Widget].
func (m *Model) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case loadedMsg:
		m.views, m.collections, m.loaded = msg.views, msg.collections, true
		m.moveTo(m.cursor, 1)
	case todo.Event:
		switch msg.Kind {
		case todo.TaskCreated, todo.TaskUpdated, todo.TaskDeleted, todo.CanvasCreated, todo.CanvasUpdated:
			// The menu doesn't show tasks or canvases.
		default:
			return m.Init()
		}
	case collectionCreatedMsg:
		// Should making the view fail, the list of collections shows
		// with the cursor on the new one.
		c := msg.collection
		m.collections = append(m.collections, c)
		m.step, m.cursor = choosingCollection, len(m.collections)-1
		return m.createView(c)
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
	case choosingType, choosingCollection:
		return []keymap.Action{keymap.Select, keymap.Cancel}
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
		var rows []string
		for i, t := range viewTypes {
			rows = append(rows, menuRow(widget.TypeName(t), "", i == m.cursor, focused, width))
		}
		return m.menu("New view: choose a type", rows, width, height)
	case choosingCollection:
		var rows []string
		for i, c := range m.collections {
			rows = append(rows, menuRow(c.Name, "", i == m.cursor, focused, width))
		}
		rows = append(rows, menuRow(newCollectionLabel, "", m.onNewCollection(), focused, width))
		return m.menu("New "+widget.TypeName(viewTypes[m.typeCursor])+" view: choose a collection", rows, width, height)
	}

	heading := "Choose a view"
	if len(m.views) == 0 {
		heading = "No views yet"
	}
	var rows []string
	nameWidth := 0
	for _, v := range m.views {
		nameWidth = max(nameWidth, ansi.StringWidth(v.Name))
	}
	for i, it := range m.items() {
		switch {
		case it.heading != nil:
			rows = append(rows, " "+widget.Faint.Render(widget.Fit(it.heading.Name, max(0, width-1))))
		case it.view != nil:
			label := it.view.Name + strings.Repeat(" ", nameWidth-ansi.StringWidth(it.view.Name))
			rows = append(rows, "  "+menuRow(label, widget.TypeName(it.view.Type), i == m.cursor, focused, width-2))
		default:
			rows = append(rows, menuRow(it.label, "", i == m.cursor, focused, width))
		}
	}
	return m.menu(heading, rows, width, height)
}

// menu draws a list under its heading and a blank line (menuTop rows),
// scrolled so the cursor row shows.
func (m *Model) menu(heading string, rows []string, width, height int) string {
	lines := []string{" " + widget.Bold.Render(heading), ""}
	first := m.viewport.Place(m.cursor, len(rows), height-menuTop, menuTop)
	lines = append(lines, rows[first:first+m.viewport.Scroll().Shown]...)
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
