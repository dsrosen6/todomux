// Package emptywidget is the empty widget: a widget with no view yet. It
// asks for a collection first, then a view of it. Step one lists the
// collections, each with its view count (those with no views too), then
// "+ New collection…", which asks for a name, creates the collection and
// goes straight to choosing its first view's type. Step two lists the
// chosen collection's views with their types, then "+ New view…", which
// asks only for the type. `esc` goes back a step. Collections are searched by
// name, and views by name and type.
//
// The lists are for choosing what the widget shows, so they have no keys to
// rename, delete or move what is in them, nor one to add beside their last row:
// the manager and Collection settings do.
package emptywidget

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/search"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// Labels of the lists' create items.
const (
	newViewLabel       = "+ New view…"
	newCollectionLabel = "+ New collection…"
)

// step is where the user is in the widget.
type step int

const (
	// choosingCollection is step one: the list of collections.
	choosingCollection step = iota
	// naming a new collection, from the list of collections.
	naming
	// choosingView is step two: the chosen collection's views.
	choosingView
	// choosingType of a new view of the chosen collection.
	choosingType
)

// Model is an empty widget. It implements [widget.Widget].
type Model struct {
	env         widget.Env
	views       []todo.View
	collections []todo.Collection
	loaded      bool

	step step
	// chosen is the collection whose views step two lists.
	chosen todo.CollectionID
	// cursor is the row under the cursor in the current step's list.
	cursor int
	// collectionCursor and viewCursor keep the cursor of earlier steps,
	// for going back.
	collectionCursor, viewCursor int
	// viewport is the current step's list's scroll position.
	viewport widget.Viewport
	// search is of the collections or views the current step lists.
	search search.List

	// name is the new collection's name while naming.
	name textfield.Field
	// busy is set while a collection or view is being created.
	busy bool
}

var (
	_ widget.Widget      = (*Model)(nil)
	_ widget.Scroller    = (*Model)(nil)
	_ widget.HintLabeler = (*Model)(nil)
)

// New returns an empty widget. Its lists load in Init.
func New(env widget.Env) *Model {
	return &Model{env: env}
}

// Reconfigure implements [widget.Reconfigurer].
func (m *Model) Reconfigure(env widget.Env) { m.env = env }

// collection returns the chosen collection, false when it has gone.
func (m *Model) collection() (todo.Collection, bool) {
	i := slices.IndexFunc(m.collections, func(c todo.Collection) bool { return c.ID == m.chosen })
	if i < 0 {
		return todo.Collection{}, false
	}
	return m.collections[i], true
}

// viewsOf lists collection c's views, in their order.
func (m *Model) viewsOf(c todo.CollectionID) []todo.View {
	var out []todo.View
	for _, v := range m.views {
		if v.Collection == c {
			out = append(out, v)
		}
	}
	return out
}

// rows are the rows of the current step's list, as a search reads them. The
// list of collections ends with "+ New collection…", and a collection's views
// with "+ New view…".
func (m *Model) rows() []search.Row {
	var out []search.Row
	switch m.step {
	case choosingType:
		return make([]search.Row, len(widget.ViewTypes)) // fixed choices
	case naming:
		return nil
	case choosingView:
		for _, v := range m.viewsOf(m.chosen) {
			out = append(out, search.Row{Key: v.ID, Texts: []string{v.Name, widget.TypeName(v.Type)}})
		}
	default:
		for _, c := range m.collections {
			out = append(out, search.Row{Key: c.ID, Texts: []string{c.Name}})
		}
	}
	return append(out, search.Row{})
}

// goTo goes to step s with the cursor on row cursor, and nothing searched for.
func (m *Model) goTo(s step, cursor int) {
	m.step, m.cursor, m.search = s, cursor, search.List{}
}

// settle puts the cursor on a row that shows.
func (m *Model) settle() { m.cursor = m.search.Settle(m.rows(), m.cursor) }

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

// collectionCreatedMsg reports a collection made from the list of
// collections; its first view's type is chosen next.
type collectionCreatedMsg struct {
	collection todo.Collection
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
	switch {
	case m.step == naming:
		return []keymap.Context{keymap.Prompt, keymap.List}
	case m.step == choosingType:
		return []keymap.Context{keymap.List}
	case m.search.Typing():
		return []keymap.Context{keymap.Searching, keymap.Searchable, keymap.List}
	}
	return []keymap.Context{keymap.Searchable, keymap.List}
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

func (m *Model) action(a keymap.Action, count int) (tea.Cmd, bool) {
	if m.step == naming {
		return m.namingAction(a)
	}
	if m.step != choosingType && m.search.Action(a) {
		m.settle()
		return nil, true
	}
	switch a {
	case keymap.Select:
		if !m.loaded || m.busy {
			return nil, true
		}
		return m.selectRow(), true
	case keymap.Cancel:
		return nil, m.back()
	}
	i, ok := m.search.Move(a, count, m.rows(), m.cursor, m.viewport.RowsShown())
	m.cursor = i
	return nil, ok
}

// selectRow acts on the row under the cursor.
func (m *Model) selectRow() tea.Cmd {
	switch m.step {
	case choosingCollection:
		m.collectionCursor = m.cursor
		if m.cursor == len(m.collections) {
			m.goTo(naming, 0)
			m.name = textfield.Field{}
			return nil
		}
		m.chosen = m.collections[m.cursor].ID
		m.goTo(choosingView, 0)
	case choosingView:
		m.viewCursor = m.cursor
		views := m.viewsOf(m.chosen)
		if m.cursor < len(views) {
			view := views[m.cursor]
			return m.env.Asking(func() tea.Msg { return widget.AssignViewMsg{View: view} })
		}
		m.goTo(choosingType, 0)
	case choosingType:
		c, ok := m.collection()
		if !ok {
			return nil
		}
		return m.createView(c, widget.ViewTypes[m.cursor])
	}
	return nil
}

// back goes back a step, reporting whether there was one to go back to.
func (m *Model) back() bool {
	switch m.step {
	case choosingView:
		m.goTo(choosingCollection, m.collectionCursor)
	case choosingType:
		m.goTo(choosingView, m.viewCursor)
	default:
		return false
	}
	return true
}

func (m *Model) namingAction(a keymap.Action) (tea.Cmd, bool) {
	switch a {
	case keymap.SaveEdit, keymap.SaveEditNext:
		name := strings.TrimSpace(m.name.Value())
		switch {
		case m.busy:
			return nil, true
		case name == "":
			return widget.EmptyCmd("the name"), true
		}
		m.busy = true
		return m.createCollection(name), true
	case keymap.CancelEdit:
		if !m.busy {
			m.goTo(choosingCollection, m.collectionCursor)
		}
	case keymap.DeleteWord, keymap.DeleteToStart:
		m.name.Delete(a)
	default:
		return nil, false
	}
	return nil, true
}

// createCollection makes the collection; its first view's type is chosen
// next.
func (m *Model) createCollection(name string) tea.Cmd {
	env := m.env
	return env.Saving(func() (tea.Msg, error) {
		c, err := env.Service.CreateCollection(env.Ctx, name)
		if err != nil {
			return createFailedMsg{err: err}, err
		}
		return collectionCreatedMsg{collection: c}, nil
	})
}

// createView makes a view of type typ of collection c (see
// [widget.NewView]), which then fills the widget.
func (m *Model) createView(c todo.Collection, typ todo.ViewType) tea.Cmd {
	m.busy = true
	env := m.env
	return env.Saving(func() (tea.Msg, error) {
		v, err := widget.NewView(env, c, typ)
		if err != nil {
			return createFailedMsg{err: err}, err
		}
		return createdMsg{view: v}, nil
	})
}

// Text implements [widget.Widget].
func (m *Model) Text(msg tea.KeyPressMsg) tea.Cmd {
	if m.step == naming {
		if !m.busy {
			m.name.Key(msg)
		}
		return nil
	}
	m.search.Key(msg)
	m.settle()
	m.viewport.Follow()
	return nil
}

// menuTop is the body row of a list's first entry, below the heading and
// a line that is blank, or the search while there is one.
const menuTop = 2

// Click implements [widget.Widget]. Clicking a list entry moves the cursor
// to it, and a double click chooses it.
func (m *Model) Click(_, y int) (tea.Cmd, keymap.Action) {
	if m.step == naming || !m.loaded {
		return nil, ""
	}
	return nil, m.search.Click(&m.viewport, y, m.rows(), &m.cursor, keymap.Select)
}

// Update implements [widget.Widget].
func (m *Model) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case loadedMsg:
		// Their order may have changed: the cursor stays on its row, and going
		// back goes to the collection chosen.
		var on any
		if rows := m.rows(); m.cursor < len(rows) {
			on = rows[m.cursor].Key
		}
		m.views, m.collections, m.loaded = msg.views, msg.collections, true
		if i := slices.IndexFunc(m.rows(), func(r search.Row) bool { return r.Key == on }); on != nil && i >= 0 {
			m.cursor = i
		}
		if i := slices.IndexFunc(m.collections, func(c todo.Collection) bool { return c.ID == m.chosen }); i >= 0 {
			m.collectionCursor = i
		}
		if _, ok := m.collection(); !ok && (m.step == choosingView || m.step == choosingType) {
			// The chosen collection has gone.
			m.goTo(choosingCollection, m.collectionCursor)
		}
		m.settle()
	case todo.Event:
		switch msg.Kind {
		case todo.TaskCreated, todo.TaskUpdated, todo.TaskDeleted, todo.CanvasCreated, todo.CanvasUpdated:
			// The lists don't show tasks or canvases.
		default:
			return m.Init()
		}
	case collectionCreatedMsg:
		// Its first view's type comes next; going back from there finds
		// it in the lists.
		c := msg.collection
		m.busy = false
		m.collections = append(m.collections, c)
		m.chosen, m.collectionCursor, m.viewCursor = c.ID, len(m.collections)-1, 0
		m.goTo(choosingType, 0)
	case createdMsg:
		m.busy = false
		m.goTo(choosingCollection, m.collectionCursor)
		return m.env.Asking(func() tea.Msg { return widget.AssignViewMsg{View: msg.view} })
	case createFailedMsg:
		m.busy = false
		return widget.ErrorCmd(msg.err)
	case tea.PasteMsg:
		if m.step == naming {
			if !m.busy {
				m.name.Paste(msg.Content)
			}
			return nil
		}
		m.search.Paste(msg.Content)
		m.settle()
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
	case choosingView:
		return m.search.Hints([]keymap.Action{keymap.Select, keymap.Cancel})
	}
	return m.search.Hints([]keymap.Action{keymap.Select})
}

// HintLabel implements [widget.HintLabeler]: esc goes back a step, once there
// is no search to clear, and enter makes something on the last row.
func (m *Model) HintLabel(a keymap.Action) string {
	if l := m.search.HintLabel(a); l != "" {
		return l
	}
	if a == keymap.Cancel && (m.step == choosingView || m.step == choosingType) {
		return "back"
	}
	if a == keymap.Select {
		switch {
		case m.step == choosingView && m.cursor == len(m.viewsOf(m.chosen)):
			return "new view"
		case m.step == choosingCollection && m.cursor == len(m.collections):
			return "new collection"
		}
	}
	return ""
}

// View implements [widget.Widget].
func (m *Model) View(width, height int, focused bool) string {
	if !m.loaded {
		return widget.Block(nil, width, height)
	}
	c, _ := m.collection()
	switch m.step {
	case naming:
		const label = " Name: "
		return widget.Block([]string{
			" " + widget.Bold.Render("New collection"),
			"",
			label + m.name.View(width-len(label)-1),
		}, width, height)
	case choosingType:
		var rows []string
		for i, t := range widget.ViewTypes {
			rows = append(rows, menuRow(widget.TypeName(t), "", i == m.cursor, focused, width))
		}
		return m.menu("New view", " of "+c.Name+": choose a type", rows, width, height)
	case choosingView:
		views := m.viewsOf(m.chosen)
		var names, types []string
		for _, v := range views {
			names, types = append(names, v.Name), append(types, widget.TypeName(v.Type))
		}
		rows := m.menuRows(names, types, focused, width)
		rows = append(rows, menuRow(newViewLabel, "", m.cursor == len(views), focused, width))
		return m.menu("Choose a view", " of "+c.Name, rows, width, height)
	}

	var names, counts []string
	for _, c := range m.collections {
		names, counts = append(names, c.Name), append(counts, viewCount(len(m.viewsOf(c.ID))))
	}
	rows := m.menuRows(names, counts, focused, width)
	rows = append(rows, menuRow(newCollectionLabel, "", m.cursor == len(m.collections), focused, width))
	return m.menu("Choose a collection", "", rows, width, height)
}

// viewCount is "1 view" or "n views".
func viewCount(n int) string {
	if n == 1 {
		return "1 view"
	}
	return fmt.Sprintf("%d views", n)
}

// menuRows renders a list's entries: names, each with its detail in a column
// after the longest. Names too long for that are cut short, so that every
// detail shows.
func (m *Model) menuRows(names, details []string, focused bool, width int) []string {
	nameWidth, detailWidth := 0, 0
	for i, name := range names {
		nameWidth = max(nameWidth, ansi.StringWidth(name))
		detailWidth = max(detailWidth, ansi.StringWidth(details[i]))
	}
	nameWidth = min(nameWidth, max(1, width-ansi.StringWidth(" › "+detailGap)-detailWidth))
	var rows []string
	for i, name := range names {
		rows = append(rows, menuRow(widget.Fit(name, nameWidth), details[i], i == m.cursor, focused, width))
	}
	return rows
}

// detailGap is between a list entry's name and its detail.
const detailGap = "   "

// menu draws a list under its heading (bold, then faint more) and a line that
// is blank, or the search while there is one (menuTop rows), scrolled so the
// cursor row shows. rows are all the list's; the search leaves some.
func (m *Model) menu(heading, more string, rows []string, width, height int) string {
	lines := []string{widget.Fit(" "+widget.Bold.Render(heading)+widget.Faint.Render(more), width), ""}
	if m.search.Active() {
		lines[1] = " " + m.search.Line("", width-1)
	}
	shown := m.search.Shown(m.rows())
	first := m.viewport.Place(slices.Index(shown, m.cursor), len(shown), height-menuTop, menuTop)
	for _, i := range shown[first : first+m.viewport.Scroll().Shown] {
		lines = append(lines, rows[i])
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
		detail = detailGap + detail
	}
	if cursor && focused {
		return widget.Highlight(" "+marker+label+widget.Faint.Render(detail), width)
	}
	return " " + marker + label + widget.Faint.Render(detail)
}
