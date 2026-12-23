// Package manager is the manager overlay (`M`): every collection, in
// creation order (they have none of the user's own, so none can be moved), to
// find and tidy them. Each row is a collection with its task and view
// counts. Collections are renamed, deleted and created here (`a` on any row
// does what "+ New collection…" does), and `enter` on one opens its settings page over the manager, where its views are
// listed. Finding a view by name across collections is the command
// palette's job. The last row opens the Trash.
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
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// Keymap stacks, without Global: browsing the list, renaming, and
// naming a new collection.
var (
	contexts        = []keymap.Context{keymap.ManagerList, keymap.List}
	editingContexts = []keymap.Context{keymap.Editing, keymap.ManagerList, keymap.List}
	askingContexts  = []keymap.Context{keymap.Prompt, keymap.ManagerList, keymap.List}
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

	// edit is the open text field, if any: a rename, or a new
	// collection's name.
	edit *editor
}

// New returns the manager. It loads in Init.
func New(env widget.Env) *Model {
	return &Model{env: env}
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

// items lists the rows in order: each collection, in creation order, then the new-collection row and the Trash.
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
	m.cursor = max(0, min(m.cursor, len(items)-1))
	return items[m.cursor]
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
}

// doneMsg reports the end of a change. A failed rename or create keeps
// its field open.
type doneMsg struct {
	err error
}

// Reconfigure implements [widget.Reconfigurer].
func (m *Model) Reconfigure(env widget.Env) { m.env = env }

// Init loads the views, collections and canvases, the views for their
// counts and for what deleting a collection takes with it, and counts
// what is in the Trash.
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
		canvases, err := env.Service.ListCanvases(env.Ctx)
		if err != nil {
			return widget.ErrorMsg{Err: err}
		}
		trash, err := env.Service.ListTrash(env.Ctx)
		if err != nil {
			return widget.ErrorMsg{Err: err}
		}
		return loadedMsg{views: views, collections: collections, canvases: canvases, trashed: len(trash)}
	}
}

// Contexts returns the overlay's keymap contexts.
func (m *Model) Contexts() []keymap.Context {
	switch {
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
	return nil, m.viewport.Click(y, &m.cursor, keymap.Select)
}

func (m *Model) action(a keymap.Action, count int) (tea.Cmd, bool) {
	switch {
	case m.edit != nil:
		return m.editAction(a)
	case !m.loaded:
		return nil, false
	}
	it := m.selected()
	switch a {
	case keymap.Select:
		return m.choose(it), true
	case keymap.AddItem:
		m.cursor = len(m.collections)
		m.startNew()
		return nil, true
	case keymap.RenameItem:
		return nil, m.startRename(it)
	case keymap.DeleteItem:
		return m.askDelete(it), true
	}
	i, ok := widget.MoveCursor(a, count, m.cursor, len(m.items()), m.viewport.RowsShown())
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

// startNew opens the field naming a new collection, on its row.
func (m *Model) startNew() {
	env := m.env
	m.edit = &editor{field: textfield.New(""), on: item{kind: newCollectionItem}.id(), done: func(name string) tea.Cmd {
		return func() tea.Msg {
			_, err := env.Service.CreateCollection(env.Ctx, name)
			return doneMsg{err: err}
		}
	}}
}

// startRename opens a field to rename a collection, reporting whether
// the item can be renamed.
func (m *Model) startRename(it item) bool {
	if it.kind != collectionItem {
		return false
	}
	env, id := m.env, it.collection.ID
	m.edit = &editor{field: textfield.New(it.collection.Name), on: it.id(), done: func(name string) tea.Cmd {
		return func() tea.Msg {
			_, err := env.Service.RenameCollection(env.Ctx, id, name)
			return doneMsg{err: err}
		}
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
	done := func(err error) tea.Msg { return doneMsg{err: err} }
	return widget.Confirm(deleteCollectionPrompt(c, m.views, m.canvases), widget.Delete(todo.InTrash(c.ID), c.Name, done))
}

// Text types into the open text field.
func (m *Model) Text(msg tea.KeyPressMsg) tea.Cmd {
	if m.edit != nil {
		m.edit.field.Key(msg)
	}
	return nil
}

// Update handles the manager's own results and service events.
func (m *Model) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case loadedMsg:
		m.load(msg)
	case doneMsg:
		if msg.err != nil {
			return widget.ErrorCmd(msg.err)
		}
		m.edit = nil
		// The change's events reload the list.
	case todo.Event:
		if msg.Kind != todo.TaskUpdated {
			return m.Init()
		}
	case tea.PasteMsg:
		if m.edit != nil {
			m.edit.field.Paste(msg.Content)
		}
	}
	return nil
}

// load shows freshly loaded lists, keeping the cursor on the item it was
// on if that is still there.
func (m *Model) load(msg loadedMsg) {
	var on [2]int64
	if m.loaded {
		on = m.selected().id()
	}
	m.views, m.collections, m.canvases, m.trashed, m.loaded = msg.views, msg.collections, msg.canvases, msg.trashed, true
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
		return []keymap.Action{keymap.Select, keymap.Cancel}
	}
	return []keymap.Action{keymap.Select, keymap.RenameItem, keymap.DeleteItem, keymap.AddItem, keymap.Cancel}
}

// HintLabel implements [widget.HintLabeler]: enter on a collection opens
// its settings, on the row below them makes one, and on the last row opens
// the Trash.
func (m *Model) HintLabel(a keymap.Action) string {
	if a != keymap.Select || m.edit != nil || !m.loaded {
		return ""
	}
	switch m.selected().kind {
	case newCollectionItem:
		return "new collection"
	case trashItem:
		return "open"
	}
	return "settings"
}

// View renders the list, scrolled so that the cursor row shows.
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

	var lines []string
	for i, it := range m.items() {
		cursor := i == m.cursor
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

	room := max(1, maxHeight)
	first := m.viewport.Place(min(m.cursor, len(lines)-1), len(lines), room, 0)
	shown := m.viewport.Scroll().Shown
	return widget.Block(lines[first:first+shown], width, shown)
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
	marker := "  "
	if cursor {
		marker = "› "
	}
	if m.edit != nil && m.edit.on == it.id() {
		return marker + m.edit.field.View(width-ansi.StringWidth(marker))
	}
	text := marker + name
	if detail != "" {
		text = marker + widget.Fit(name, nameW) + "   "
	}
	switch {
	case cursor:
		return widget.Highlight(text+detail, width)
	case detail == "":
		return text
	}
	return text + detail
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
