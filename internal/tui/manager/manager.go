// Package manager is the manager overlay (`M`): every collection, to
// find and tidy them. Each row is a collection with its task and view
// counts. Collections are renamed, deleted and created here, and `enter`
// on one opens its settings page over the manager, where its views are
// listed. Finding a view by name across collections is the command
// palette's job.
//
// Deletes confirm first, stating their consequences with counts. Deleting
// a collection that has tasks needs its name typed; an empty one gets a
// plain yes/no.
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

// Keymap stacks, without Global: browsing the list, and typing in a text
// field.
var (
	contexts        = []keymap.Context{keymap.ManagerList, keymap.List}
	editingContexts = []keymap.Context{keymap.Editing, keymap.ManagerList, keymap.List}
)

// Model is the manager overlay.
type Model struct {
	env widget.Env

	views       []todo.View
	collections []todo.Collection
	canvases    []todo.Canvas
	loaded      bool

	// cursor is the index of the selected item (see items); viewport is
	// the list's scroll position.
	cursor   int
	viewport widget.Viewport

	// edit is the open text field, if any: a rename, or a new
	// collection's name.
	edit *editor
	// typed is the open typed-name confirm, if any.
	typed *typedConfirm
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
)

// An item is one selectable row: a collection, or the "+ New
// collection…" row.
type item struct {
	kind       itemKind
	collection todo.Collection
}

// id identifies the item across reloads.
func (it item) id() [2]int64 {
	return [2]int64{int64(it.kind), int64(it.collection.ID)}
}

// items lists the rows in order: each collection, in the collections'
// order, then the new-collection row.
func (m *Model) items() []item {
	out := make([]item, 0, len(m.collections)+1)
	for _, c := range m.collections {
		out = append(out, item{kind: collectionItem, collection: c})
	}
	return append(out, item{kind: newCollectionItem})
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

// typedConfirm asks for a collection's name before deleting it.
type typedConfirm struct {
	collection todo.Collection
	prompt     string
	field      textfield.Field
}

// loadedMsg carries everything the manager shows.
type loadedMsg struct {
	views       []todo.View
	collections []todo.Collection
	canvases    []todo.Canvas
}

// doneMsg reports the end of a change. A failed rename or create keeps
// its field open.
type doneMsg struct {
	err error
}

// Init loads the views, collections and canvases: the views for their
// counts and for what deleting a collection takes with it.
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
		return loadedMsg{views: views, collections: collections, canvases: canvases}
	}
}

// Contexts returns the overlay's keymap contexts.
func (m *Model) Contexts() []keymap.Context {
	if m.edit != nil || m.typed != nil {
		return editingContexts
	}
	return contexts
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

// Scroll implements [widget.Scroller]: the list's, or nothing while the
// typed-name confirm shows.
func (m *Model) Scroll() widget.Scroll {
	if m.typed != nil || !m.loaded {
		return widget.Scroll{}
	}
	return m.viewport.Scroll()
}

// ScrollTo implements [widget.Scroller].
func (m *Model) ScrollTo(first int) { m.viewport.ScrollTo(first) }

func (m *Model) action(a keymap.Action, count int) (tea.Cmd, bool) {
	switch {
	case m.typed != nil:
		return m.typedAction(a)
	case m.edit != nil:
		return m.editAction(a)
	case !m.loaded:
		return nil, false
	}
	it := m.selected()
	n := len(m.items())
	steps := max(1, count)
	switch a {
	case keymap.CursorUp:
		m.cursor = max(0, m.cursor-steps)
	case keymap.CursorDown:
		m.cursor = min(n-1, m.cursor+steps)
	case keymap.CursorTop, keymap.CursorPageUp:
		m.cursor = 0
	case keymap.CursorBottom, keymap.CursorPageDown:
		m.cursor = n - 1
	case keymap.Select:
		return m.choose(it), true
	case keymap.RenameItem:
		return nil, m.startRename(it)
	case keymap.DeleteItem:
		return m.askDelete(it), true
	default:
		return nil, false
	}
	return nil, true
}

// choose acts on `enter`: a collection opens its settings page, and the
// new-collection row asks for a name.
func (m *Model) choose(it item) tea.Cmd {
	switch it.kind {
	case collectionItem:
		id := it.collection.ID
		return func() tea.Msg { return widget.CollectionSettingsMsg{Collection: id} }
	case newCollectionItem:
		env := m.env
		m.edit = &editor{field: textfield.New(""), on: it.id(), done: func(name string) tea.Cmd {
			return func() tea.Msg {
				_, err := env.Service.CreateCollection(env.Ctx, name)
				return doneMsg{err: err}
			}
		}}
	}
	return nil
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
	switch a {
	case keymap.SaveEdit, keymap.SaveEditNext:
		name := strings.TrimSpace(m.edit.field.Value())
		if name == "" {
			return nil, true // a blank name keeps the field open
		}
		return m.edit.done(name), true
	case keymap.CancelEdit:
		m.edit = nil
	case keymap.DeleteWord:
		m.edit.field.DeleteWord()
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
	prompt := deleteCollectionPrompt(c, m.views, m.canvases)
	if c.TaskCount > 0 {
		m.typed = &typedConfirm{collection: c, prompt: prompt}
		return nil
	}
	return widget.Confirm(prompt, deleteCollection(m.env, c.ID))
}

// deleteCollection returns a command deleting the collection.
func deleteCollection(env widget.Env, id todo.CollectionID) tea.Cmd {
	return func() tea.Msg {
		return doneMsg{err: env.Service.DeleteCollection(env.Ctx, id)}
	}
}

// typedAction handles an action while the typed-name confirm is open:
// saving with the collection's name (ignoring case and surrounding
// spaces) deletes it.
func (m *Model) typedAction(a keymap.Action) (tea.Cmd, bool) {
	t := m.typed
	switch a {
	case keymap.SaveEdit, keymap.SaveEditNext:
		if !strings.EqualFold(strings.TrimSpace(t.field.Value()), t.collection.Name) {
			return widget.ErrorCmd(fmt.Errorf("type %q to delete the collection", t.collection.Name)), true
		}
		m.typed = nil
		return deleteCollection(m.env, t.collection.ID), true
	case keymap.CancelEdit:
		m.typed = nil
	case keymap.DeleteWord:
		t.field.DeleteWord()
	default:
		return nil, false
	}
	return nil, true
}

// Text types into the open text field.
func (m *Model) Text(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case m.typed != nil:
		m.typed.field.Key(msg)
	case m.edit != nil:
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
		switch {
		case m.typed != nil:
			m.typed.field.Paste(msg.Content)
		case m.edit != nil:
			m.edit.field.Paste(msg.Content)
		}
	}
	return nil
}

// load shows freshly loaded lists, keeping the cursor on the item it was
// on if that is still there. A typed confirm for a collection that has
// gone closes, and one that remains gets the latest consequences.
func (m *Model) load(msg loadedMsg) {
	var on [2]int64
	if m.loaded {
		on = m.selected().id()
	}
	m.views, m.collections, m.canvases, m.loaded = msg.views, msg.collections, msg.canvases, true
	if i := slices.IndexFunc(m.items(), func(it item) bool { return it.id() == on }); i >= 0 {
		m.cursor = i
	}
	m.selected() // clamps the cursor
	if m.typed != nil {
		i := slices.IndexFunc(m.collections, func(c todo.Collection) bool { return c.ID == m.typed.collection.ID })
		if i < 0 {
			m.typed = nil
		} else {
			m.typed.collection = m.collections[i]
			m.typed.prompt = deleteCollectionPrompt(m.collections[i], m.views, m.canvases)
		}
	}
}

// Hints lists what the keys do on the selected row, then Cancel.
func (m *Model) Hints() []keymap.Action {
	if m.edit != nil || m.typed != nil {
		return []keymap.Action{keymap.SaveEdit, keymap.CancelEdit}
	}
	if !m.loaded {
		return []keymap.Action{keymap.Cancel}
	}
	if m.selected().kind == newCollectionItem {
		return []keymap.Action{keymap.Select, keymap.Cancel}
	}
	return []keymap.Action{keymap.Select, keymap.RenameItem, keymap.DeleteItem, keymap.Cancel}
}

// HintLabel implements [widget.HintLabeler]: enter on a collection opens
// its settings, and on the last row makes one.
func (m *Model) HintLabel(a keymap.Action) string {
	if a != keymap.Select || m.edit != nil || m.typed != nil || !m.loaded {
		return ""
	}
	if m.selected().kind == newCollectionItem {
		return "new collection"
	}
	return "settings"
}

// View renders the list, scrolled so that the cursor row shows; or the
// typed-name confirm.
func (m *Model) View(width, maxHeight int) string {
	if !m.loaded {
		return widget.Block([]string{widget.Faint.Render("Loading…")}, width, 1)
	}
	if m.typed != nil {
		return m.typedView(width, maxHeight)
	}

	// The name column fits the longest name.
	nameW := 0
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
			detail := widget.Faint.Render(count(c.TaskCount, "task")) + widget.Fainter.Render(" · ") +
				widget.Faint.Render(count(m.viewCount(c.ID), "view"))
			lines = append(lines, m.line(it, c.Name, detail, nameW, width, cursor))
		case newCollectionItem:
			lines = append(lines, m.line(it, "+ New collection…", "", nameW, width, cursor))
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

// typedView renders the typed-name confirm: the consequences, wrapped,
// then the field.
func (m *Model) typedView(width, maxHeight int) string {
	t := m.typed
	lines := strings.Split(ansi.Wordwrap(t.prompt, width, ""), "\n")
	lines = append(lines, "", fmt.Sprintf("Type %q to delete it:", t.collection.Name), t.field.View(width))
	if len(lines) > maxHeight {
		lines = lines[len(lines)-max(1, maxHeight):] // keep the field
	}
	return widget.Block(lines, width, min(len(lines), max(1, maxHeight)))
}

// deleteCollectionPrompt asks whether to delete c, stating what goes with
// it: its tasks, its views and the widgets emptied, as in `Delete
// collection "Work"? 42 tasks deleted · views deleted: Work, Work table ·
// 3 widgets emptied.`
func deleteCollectionPrompt(c todo.Collection, views []todo.View, canvases []todo.Canvas) string {
	var deleted []string
	emptied := 0
	for _, v := range views {
		if v.Collection != c.ID {
			continue
		}
		deleted = append(deleted, v.Name)
		n, _ := todo.Usage(canvases, v.ID)
		emptied += n
	}
	var parts []string
	if c.TaskCount > 0 {
		parts = append(parts, count(c.TaskCount, "task")+" deleted")
	}
	if len(deleted) > 0 {
		parts = append(parts, "views deleted: "+strings.Join(deleted, ", "))
	}
	if emptied > 0 {
		parts = append(parts, count(emptied, "widget")+" emptied")
	}
	prompt := fmt.Sprintf("Delete collection %q?", c.Name)
	if len(parts) > 0 {
		prompt += " " + strings.Join(parts, " · ") + "."
	}
	return prompt
}

// count is n with its noun, plural unless n is 1: "2 widgets".
func count(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	if strings.HasSuffix(noun, "s") {
		return fmt.Sprintf("%d %ses", n, noun)
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
