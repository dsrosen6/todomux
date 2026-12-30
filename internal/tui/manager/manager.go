// Package manager is the manager overlay (`M`): every collection, in the
// user's order, to find and tidy them. Each row is a collection with its task
// and view counts. Collections are moved up and down, renamed, deleted and
// created here (`a` on any row does what "+ New collection…" does), and
// `enter` on one opens its settings page over the manager, where its views are
// listed. Finding a view by name across collections is the command palette's
// job; here they are searched by theirs. The last row opens the Trash.
//
// Deleting a collection moves it to the Trash, and asks first, with what
// goes with it.
package manager

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/connection"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/reorder"
	"github.com/dsrosen6/todomux/internal/tui/search"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// Keymap stacks, without Global: browsing the list, typing a search,
// renaming, and naming a new collection.
var (
	contexts          = []keymap.Context{keymap.ManagerList, keymap.List}
	searchingContexts = []keymap.Context{keymap.Searching, keymap.ManagerList, keymap.List}
	editingContexts   = []keymap.Context{keymap.Editing, keymap.ManagerList, keymap.List}
	askingContexts    = []keymap.Context{keymap.Prompt, keymap.ManagerList, keymap.List}
)

// Model is the manager overlay.
type Model struct {
	env widget.Env

	views       []todo.View
	collections []todo.Collection
	canvases    []todo.Canvas
	// trashed is how many things are in the Trash.
	trashed int
	loaded  bool

	// cursor is the index of the selected item (see items); viewport is
	// the list's scroll position.
	cursor   int
	viewport widget.Viewport
	search   search.List

	// edit is the open text field, if any: a rename, or a new
	// collection's name.
	edit *editor

	moves reorder.Moves[todo.Collection]
}

// New returns the manager. It loads in Init.
func New(env widget.Env) *Model {
	return &Model{env: env, moves: reorder.New(func(c todo.Collection) int64 { return int64(c.ID) })}
}

// itemKind says what an item is.
type itemKind int

const (
	collectionItem itemKind = iota
	newCollectionItem
	trashItem
)

// An item is one selectable row: a collection, the "+ New collection…"
// row or the Trash.
type item struct {
	kind       itemKind
	collection todo.Collection
}

// id identifies the item across reloads.
func (it item) id() [2]int64 {
	return [2]int64{int64(it.kind), int64(it.collection.ID)}
}

// items lists the rows in order: each collection, then the new-collection
// row and the Trash.
func (m *Model) items() []item {
	out := make([]item, 0, len(m.collections)+2)
	for _, c := range m.collections {
		out = append(out, item{kind: collectionItem, collection: c})
	}
	return append(out, item{kind: newCollectionItem}, item{kind: trashItem})
}

// selected returns the item under the cursor.
func (m *Model) selected() item {
	items := m.items()
	m.cursor = m.search.Settle(m.rows(), m.cursor)
	return items[m.cursor]
}

// rows are the items as a search reads them.
func (m *Model) rows() []search.Row {
	items := m.items()
	out := make([]search.Row, len(items))
	for i, it := range items {
		out[i].Key = it.id()
		if it.kind == collectionItem {
			out[i].Texts = []string{it.collection.Name}
		}
	}
	return out
}

// editor is the open text field. done is called with the trimmed text,
// which is never empty.
type editor struct {
	field textfield.Field
	// on is the item whose row shows the field.
	on   [2]int64
	done func(name string) tea.Cmd
}

// loadedMsg carries everything the manager shows.
type loadedMsg struct {
	views       []todo.View
	collections []todo.Collection
	canvases    []todo.Canvas
	trashed     int
	// moves is how many moves had been made before they were read.
	moves int
}

// doneMsg reports the end of a change. A failed rename or create keeps
// its field open.
type doneMsg struct {
	err error
	// deleted is the collection deleted, if one was.
	deleted todo.CollectionID
}

// Reconfigure implements [widget.Reconfigurer].
func (m *Model) Reconfigure(env widget.Env) { m.env = env }

// Init loads the views, collections and canvases, the views for their
// counts and for what deleting a collection takes with it, and counts
// what is in the Trash.
func (m *Model) Init() tea.Cmd {
	env, moves := m.env, m.moves.Count()
	return func() tea.Msg {
		views, err := env.Service.ListViews(env.Ctx)
		if err != nil {
			return widget.ErrorMsg{Err: err}
		}
		collections, err := env.Service.ListCollections(env.Ctx)
		if err != nil {
			return widget.ErrorMsg{Err: err}
		}
		canvases, err := env.Service.ListCanvases(env.Ctx)
		if err != nil {
			return widget.ErrorMsg{Err: err}
		}
		trash, err := env.Service.ListTrash(env.Ctx)
		if err != nil {
			return widget.ErrorMsg{Err: err}
		}
		return loadedMsg{views: views, collections: collections, canvases: canvases, trashed: len(trash), moves: moves}
	}
}

// Contexts returns the overlay's keymap contexts.
func (m *Model) Contexts() []keymap.Context {
	switch {
	case m.search.Typing():
		return searchingContexts
	case m.edit == nil:
		return contexts
	case m.edit.on == (item{kind: newCollectionItem}).id():
		return askingContexts
	}
	return editingContexts
}

// Title is the overlay's title.
func (m *Model) Title() string { return "Collections" }

// Action handles an action. Cancel with nothing open is left to the
// canvas, which closes the overlay.
//
// An action it handles shows the cursor row again if the list was
// scrolled away from it.
func (m *Model) Action(a keymap.Action, count int) (tea.Cmd, bool) {
	cmd, ok := m.action(a, count)
	if ok {
		m.viewport.Follow()
	}
	return cmd, ok
}

// Scroll implements [widget.Scroller].
func (m *Model) Scroll() widget.Scroll {
	if !m.loaded {
		return widget.Scroll{}
	}
	return m.viewport.Scroll()
}

// ScrollTo implements [widget.Scroller].
func (m *Model) ScrollTo(first int) { m.viewport.ScrollTo(first) }

// Click handles a left click on line y of the body: it moves the cursor to the
// row there, and a double click does what enter does on it.
func (m *Model) Click(_, y int) (tea.Cmd, keymap.Action) {
	if m.edit != nil {
		return nil, ""
	}
	return nil, m.search.Click(&m.viewport, y, m.rows(), &m.cursor, keymap.Select)
}

func (m *Model) action(a keymap.Action, count int) (tea.Cmd, bool) {
	switch {
	case m.edit != nil:
		return m.editAction(a)
	case !m.loaded:
		return nil, false
	case m.search.Action(a):
		m.selected() // moves the cursor to a match
		return nil, true
	}
	it := m.selected()
	switch a {
	case keymap.Select:
		return m.choose(it), true
	case keymap.AddItem:
		m.startNew()
		return nil, true
	case keymap.RenameItem:
		return nil, m.startRename(it)
	case keymap.DeleteItem:
		return m.askDelete(it), true
	case keymap.MoveItemUp:
		return m.move(it, -1), true
	case keymap.MoveItemDown:
		return m.move(it, 1), true
	}
	i, ok := m.search.Move(a, count, m.rows(), m.cursor, m.viewport.RowsShown())
	m.cursor = i
	return nil, ok
}

// choose acts on `enter`: a collection opens its settings page, the
// new-collection row asks for a name, and the last row opens the Trash.
func (m *Model) choose(it item) tea.Cmd {
	switch it.kind {
	case collectionItem:
		id := it.collection.ID
		return func() tea.Msg { return widget.CollectionSettingsMsg{Collection: id} }
	case trashItem:
		return func() tea.Msg { return widget.TrashMsg{} }
	case newCollectionItem:
		m.startNew()
	}
	return nil
}

// move moves a collection past the one before it, for a step of -1, or after
// it, for 1, of those that show, and the cursor with it. At either end, and on
// the rows below the collections, it does nothing.
func (m *Model) move(it item, step int) tea.Cmd {
	shown := m.search.Shown(m.rows())
	i := slices.Index(shown, m.cursor) + step
	if it.kind != collectionItem || i < 0 {
		return nil
	}
	list, cmd := m.moves.Move(m.collections, m.cursor, shown[i], m.saveMove())
	m.list(list)
	return m.env.Saving(cmd)
}

// saveMove returns what saves a move.
func (m *Model) saveMove() reorder.Save {
	env := m.env
	return func(id, before int64) error {
		if err := env.Service.MoveCollection(env.Ctx, todo.CollectionID(id), todo.CollectionID(before)); err != nil {
			return fmt.Errorf("moving collection: %w", err)
		}
		return nil
	}
}

// moved handles the end of saving a move, and saves the next. After the last
// the list is read again.
func (m *Model) moved(msg reorder.SavedMsg) tea.Cmd {
	list, next := m.moves.Saved(msg, m.collections, m.saveMove())
	m.list(list)
	if next != nil || connection.Lost(msg.Err) { // then it is read again after reconnecting
		return m.env.Saving(next)
	}
	return m.Init()
}

// startNew opens the field naming a new collection, on its row. The search
// ends, as it does when a task is added.
func (m *Model) startNew() {
	m.search.Stop()
	m.cursor = len(m.collections)
	m.selected() // settles the cursor there
	env := m.env
	m.edit = &editor{field: textfield.New(""), on: item{kind: newCollectionItem}.id(), done: func(name string) tea.Cmd {
		return env.Saving(func() (tea.Msg, error) {
			_, err := env.Service.CreateCollection(env.Ctx, name)
			return doneMsg{err: err}, err
		})
	}}
}

// startRename opens a field to rename a collection, reporting whether
// the item can be renamed.
func (m *Model) startRename(it item) bool {
	if it.kind != collectionItem {
		return false
	}
	env, id := m.env, it.collection.ID
	m.search.Hold(it.id())
	m.edit = &editor{field: textfield.New(it.collection.Name), on: it.id(), done: func(name string) tea.Cmd {
		return env.Saving(func() (tea.Msg, error) {
			_, err := env.Service.RenameCollection(env.Ctx, id, name)
			return doneMsg{err: err}, err
		})
	}}
	return true
}

// editAction handles an action while a text field is open.
func (m *Model) editAction(a keymap.Action) (tea.Cmd, bool) {
	switch a = widget.LeaveNamed(a, m.edit.field.Value()); a {
	case keymap.SaveEdit, keymap.SaveEditNext:
		name := strings.TrimSpace(m.edit.field.Value())
		if name == "" {
			return widget.EmptyCmd("the name"), true // the field stays open
		}
		return m.edit.done(name), true
	case keymap.CancelEdit:
		m.edit = nil
	case keymap.DeleteWord, keymap.DeleteToStart:
		m.edit.field.Delete(a)
	default:
		return nil, false
	}
	return nil, true
}

// askDelete confirms deleting a collection, stating what goes with it.
func (m *Model) askDelete(it item) tea.Cmd {
	if it.kind != collectionItem {
		return nil
	}
	c := it.collection
	done := func(err error) tea.Msg { return doneMsg{err: err, deleted: c.ID} }
	return widget.Confirm(deleteCollectionPrompt(c, m.views, m.canvases), widget.Delete(todo.InTrash(c.ID), c.Name, done))
}

// Text types into the open text field, or the search.
func (m *Model) Text(msg tea.KeyPressMsg) tea.Cmd {
	if m.edit != nil {
		m.edit.field.Key(msg)
		return nil
	}
	m.search.Key(msg)
	m.selected() // moves the cursor to a match
	m.viewport.Follow()
	return nil
}

// OpenField implements [textfield.Owner].
func (m *Model) OpenField() textfield.Editor {
	if m.edit == nil {
		return nil
	}
	return &m.edit.field
}

// Update handles the manager's own results and service events.
func (m *Model) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case loadedMsg:
		m.load(msg)
	case reorder.SavedMsg:
		return m.moved(msg)
	case doneMsg:
		if msg.err != nil {
			return widget.ErrorCmd(msg.err)
		}
		m.edit = nil
		if msg.deleted != 0 && m.loaded {
			// A move still to be saved can't go before it.
			m.list(slices.DeleteFunc(slices.Clone(m.collections), func(c todo.Collection) bool { return c.ID == msg.deleted }))
		}
		// The change's events reload the list.
	case todo.Event:
		if msg.Kind != todo.TaskUpdated {
			return m.Init()
		}
	case tea.PasteMsg:
		if m.edit != nil {
			m.edit.field.Paste(msg.Content)
			return nil
		}
		m.search.Paste(msg.Content)
		m.selected() // moves the cursor to a match
	}
	return nil
}

// load shows freshly loaded lists, unless a collection was moved here since
// they were read or a move is still to be saved: they are read again after the
// last move.
func (m *Model) load(msg loadedMsg) {
	if m.moves.Outdated(msg.moves) {
		return
	}
	m.views, m.canvases, m.trashed = msg.views, msg.canvases, msg.trashed
	m.list(msg.collections)
}

// list shows collections, keeping the cursor on the item it was on if that is
// still there.
func (m *Model) list(collections []todo.Collection) {
	var on [2]int64
	if m.loaded {
		on = m.selected().id()
	}
	m.collections, m.loaded = collections, true
	if i := slices.IndexFunc(m.items(), func(it item) bool { return it.id() == on }); i >= 0 {
		m.cursor = i
	}
	m.selected() // clamps the cursor
}

// Hints lists what the keys do on the selected row, then Cancel.
func (m *Model) Hints() []keymap.Action {
	if m.edit != nil {
		return []keymap.Action{keymap.SaveEdit, keymap.CancelEdit}
	}
	if !m.loaded {
		return []keymap.Action{keymap.Cancel}
	}
	if m.selected().kind != collectionItem {
		return m.search.Hints([]keymap.Action{keymap.Select, keymap.Cancel})
	}
	hints := m.search.Hints([]keymap.Action{keymap.Select, keymap.RenameItem, keymap.DeleteItem, keymap.AddItem, keymap.Cancel})
	if i := slices.Index(hints, keymap.Cancel); i >= 0 { // not while a search is typed
		hints = slices.Insert(hints, i, keymap.MoveItemUp)
	}
	return hints
}

// HintLabel implements [widget.HintLabeler]: enter on a collection opens
// its settings, on the row below them makes one, and on the last row opens
// the Trash.
func (m *Model) HintLabel(a keymap.Action) string {
	if m.edit != nil || !m.loaded {
		return ""
	}
	switch {
	case a == keymap.MoveItemUp:
		return "move"
	case a != keymap.Select:
		return m.search.HintLabel(a)
	}
	switch m.selected().kind {
	case newCollectionItem:
		return "new collection"
	case trashItem:
		return "open"
	}
	return "settings"
}

// View renders the list under the search line, scrolled so that the cursor row
// shows.
func (m *Model) View(width, maxHeight int) string {
	if !m.loaded {
		return widget.Block([]string{widget.Faint.Render("Loading…")}, width, 1)
	}

	// The name column fits the longest name.
	nameW := len("Trash")
	for _, c := range m.collections {
		nameW = max(nameW, ansi.StringWidth(c.Name))
	}
	nameW = min(nameW, max(12, width/2))

	m.selected() // clamps the cursor
	var lines []string
	at, items := 0, m.items()
	for _, i := range m.search.Shown(m.rows()) {
		it, cursor := items[i], i == m.cursor
		if cursor {
			at = len(lines)
		}
		switch it.kind {
		case collectionItem:
			c := it.collection
			detail := widget.Faint.Render(widget.Tasks(c.TaskCount)) + widget.Fainter.Render(" · ") +
				widget.Faint.Render(widget.Count(m.viewCount(c.ID), "view"))
			lines = append(lines, m.line(it, c.Name, detail, nameW, width, cursor))
		case newCollectionItem:
			lines = append(lines, m.line(it, "+ New collection…", "", nameW, width, cursor))
		case trashItem:
			detail := "empty"
			if m.trashed > 0 {
				detail = widget.Count(m.trashed, "thing")
			}
			lines = append(lines, m.line(it, "Trash", widget.Faint.Render(detail), nameW, width, cursor))
		}
	}

	head := m.search.Line(m.env.KeyFor(keymap.FilterItems, contexts), width)
	first := m.viewport.Place(at, len(lines), max(1, maxHeight-1), 1)
	shown := m.viewport.Scroll().Shown
	return widget.Block(append([]string{head}, lines[first:first+shown]...), width, 1+shown)
}

// viewCount is the number of views of collection c.
func (m *Model) viewCount(c todo.CollectionID) int {
	n := 0
	for _, v := range m.views {
		if v.Collection == c {
			n++
		}
	}
	return n
}

// line renders one item's row: its name in a column nameW wide, and its
// detail, already styled. The cursor row is marked and reversed, and the
// row being edited shows the text field in place of both.
func (m *Model) line(it item, name, detail string, nameW, width int, cursor bool) string {
	if m.edit != nil && m.edit.on == it.id() {
		return "› " + m.edit.field.View(width-2)
	}
	if detail != "" {
		name = widget.Fit(name, nameW) + "   " + detail
	}
	return widget.ListRow(name, cursor, width)
}

// deleteCollectionPrompt asks whether to delete c, stating what goes with
// it, its tasks and views, and the widgets that empties, as in `Delete
// collection "Work"? It goes to the Trash with its 42 tasks and 2 views,
// emptying 3 widgets.`
func deleteCollectionPrompt(c todo.Collection, views []todo.View, canvases []todo.Canvas) string {
	with, emptied := 0, 0
	for _, v := range views {
		if v.Collection == c.ID {
			with++
			n, _ := todo.Usage(canvases, v.ID)
			emptied += n
		}
	}
	var parts []string
	if c.TaskCount > 0 {
		parts = append(parts, widget.Tasks(c.TaskCount))
	}
	if with > 0 {
		parts = append(parts, widget.Count(with, "view"))
	}
	prompt := fmt.Sprintf("Delete collection %q? It goes to the Trash", c.Name)
	if len(parts) > 0 {
		prompt += " with its " + strings.Join(parts, " and ")
	}
	if emptied > 0 {
		prompt += ", emptying " + widget.Count(emptied, "widget")
	}
	return prompt + "."
}
