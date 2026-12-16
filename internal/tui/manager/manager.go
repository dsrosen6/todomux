// Package manager is the manager overlay (`ctrl+w m`): every view and
// every collection, to find and tidy them. A view row shows the view's
// type, its collection and how many widgets show it ("unused" when none);
// a collection row shows its task count. Views and collections are
// renamed and deleted here, a collection can be created, a view can be
// put in the widget the manager was opened from, and `enter` on a
// collection opens its settings page.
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

// Keymap stacks, without Global: browsing the lists, and typing in a
// text field.
var (
	contexts        = []keymap.Context{keymap.ManagerList, keymap.List}
	editingContexts = []keymap.Context{keymap.Editing, keymap.ManagerList, keymap.List}
)

// Model is the manager overlay.
type Model struct {
	env widget.Env
	// canAssign is set when the manager was opened from a widget, which
	// `enter` on a view fills.
	canAssign bool

	views       []todo.View
	collections []todo.Collection
	canvases    []todo.Canvas
	loaded      bool

	// cursor is the index of the selected item (see items); viewport is
	// the lists' scroll position.
	cursor   int
	viewport widget.Viewport

	// edit is the open text field, if any: a rename, or a new
	// collection's name.
	edit *editor
	// typed is the open typed-name confirm, if any.
	typed *typedConfirm
}

// New returns the manager. canAssign says whether there is a widget to
// assign views to. It loads in Init.
func New(env widget.Env, canAssign bool) *Model {
	return &Model{env: env, canAssign: canAssign}
}

// itemKind says what an item is.
type itemKind int

const (
	viewItem itemKind = iota
	collectionItem
	newCollectionItem
)

// An item is one selectable row: a view, a collection, or the "+ New
// collection…" row.
type item struct {
	kind       itemKind
	view       todo.View
	collection todo.Collection
}

// id identifies the item across reloads.
func (it item) id() [2]int64 {
	switch it.kind {
	case viewItem:
		return [2]int64{int64(it.kind), int64(it.view.ID)}
	case collectionItem:
		return [2]int64{int64(it.kind), int64(it.collection.ID)}
	}
	return [2]int64{int64(it.kind), 0}
}

// items lists the selectable rows in order: views, then collections, then
// the new-collection row.
func (m *Model) items() []item {
	out := make([]item, 0, len(m.views)+len(m.collections)+1)
	for _, v := range m.views {
		out = append(out, item{kind: viewItem, view: v})
	}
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

// Init loads the views, collections and canvases.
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
func (m *Model) Title() string { return "Views and collections" }

// Action handles an action. Cancel with nothing open is left to the
// canvas, which closes the overlay.
//
// An action it handles shows the cursor row again if the lists were
// scrolled away from it.
func (m *Model) Action(a keymap.Action, count int) (tea.Cmd, bool) {
	cmd, ok := m.action(a, count)
	if ok {
		m.viewport.Follow()
	}
	return cmd, ok
}

// Scroll implements [widget.Scroller]: the lists', or nothing while the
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
		return m.choose(m.selected()), true
	case keymap.RenameItem:
		return nil, m.startRename(m.selected())
	case keymap.DeleteItem:
		return m.askDelete(m.selected()), true
	default:
		return nil, false
	}
	return nil, true
}

// choose acts on `enter`: a view goes in the widget the manager was
// opened from, a collection opens its settings page, and the
// new-collection row asks for a name.
func (m *Model) choose(it item) tea.Cmd {
	switch it.kind {
	case viewItem:
		if !m.canAssign {
			return nil
		}
		v := it.view
		return func() tea.Msg { return widget.AssignViewMsg{View: v} }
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

// startRename opens a field to rename a view or collection, reporting
// whether the item can be renamed.
func (m *Model) startRename(it item) bool {
	env := m.env
	switch it.kind {
	case viewItem:
		id := it.view.ID
		m.edit = &editor{field: textfield.New(it.view.Name), on: it.id(), done: func(name string) tea.Cmd {
			return func() tea.Msg {
				v, err := env.Service.GetView(env.Ctx, id)
				if err == nil {
					v.Name = name
					_, err = env.Service.SaveView(env.Ctx, v)
				}
				return doneMsg{err: err}
			}
		}}
	case collectionItem:
		id := it.collection.ID
		m.edit = &editor{field: textfield.New(it.collection.Name), on: it.id(), done: func(name string) tea.Cmd {
			return func() tea.Msg {
				_, err := env.Service.RenameCollection(env.Ctx, id, name)
				return doneMsg{err: err}
			}
		}}
	default:
		return false
	}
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

// askDelete confirms deleting a view or collection, stating what goes
// with it.
func (m *Model) askDelete(it item) tea.Cmd {
	env := m.env
	switch it.kind {
	case viewItem:
		id := it.view.ID
		return widget.Confirm(deleteViewPrompt(it.view, m.canvases), func() tea.Msg {
			return doneMsg{err: env.Service.DeleteView(env.Ctx, id)}
		})
	case collectionItem:
		c := it.collection
		prompt := deleteCollectionPrompt(c, m.views, m.canvases)
		if c.TaskCount > 0 {
			m.typed = &typedConfirm{collection: c, prompt: prompt}
			return nil
		}
		return widget.Confirm(prompt, deleteCollection(env, c.ID))
	}
	return nil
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
		// The change's events reload the lists.
	case widget.AssignViewMsg:
		// The view is in the widget: the manager's work is done.
		return widget.Close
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
	var hints []keymap.Action
	switch m.selected().kind {
	case viewItem:
		if m.canAssign {
			hints = append(hints, keymap.Select)
		}
		hints = append(hints, keymap.RenameItem, keymap.DeleteItem)
	case collectionItem:
		hints = append(hints, keymap.Select, keymap.RenameItem, keymap.DeleteItem)
	case newCollectionItem:
		hints = append(hints, keymap.Select)
	}
	return append(hints, keymap.Cancel)
}

// View renders the lists, scrolled so that the cursor row shows, or the
// typed-name confirm.
func (m *Model) View(width, maxHeight int) string {
	if !m.loaded {
		return widget.Block([]string{widget.Faint.Render("Loading…")}, width, 1)
	}
	if m.typed != nil {
		return m.typedView(width, maxHeight)
	}

	nameW := 0
	for _, v := range m.views {
		nameW = max(nameW, ansi.StringWidth(v.Name))
	}
	for _, c := range m.collections {
		nameW = max(nameW, ansi.StringWidth(c.Name))
	}
	nameW = min(nameW, max(8, width/2))

	var lines []string
	cursorLine := 0
	row := func(i int, it item, name, detail string) {
		cursor := i == m.cursor
		if cursor {
			cursorLine = len(lines)
		}
		lines = append(lines, m.line(it, name, detail, nameW, width, cursor))
	}
	items := m.items()
	lines = append(lines, widget.Bold.Render("Views"))
	if len(m.views) == 0 {
		lines = append(lines, "  "+widget.Faint.Render("No views"))
	}
	for i, it := range items {
		switch it.kind {
		case viewItem:
			row(i, it, it.view.Name, m.viewDetail(it.view))
		case collectionItem:
			if i == len(m.views) {
				lines = append(lines, "", widget.Bold.Render("Collections"))
			}
			row(i, it, it.collection.Name, count(it.collection.TaskCount, "task"))
		case newCollectionItem:
			if len(m.collections) == 0 {
				lines = append(lines, "", widget.Bold.Render("Collections"))
			}
			row(i, it, "+ New collection…", "")
		}
	}

	first := m.viewport.Place(cursorLine, len(lines), maxHeight, 0)
	shown := m.viewport.Scroll().Shown
	return widget.Block(lines[first:first+shown], width, shown)
}

// line renders one item's row: its name in a column nameW wide and its
// detail, faint. The cursor row is marked and reversed, and the row being
// edited shows the text field in place of both.
func (m *Model) line(it item, name, detail string, nameW, width int, cursor bool) string {
	marker := "  "
	if cursor {
		marker = "› "
	}
	if m.edit != nil && m.edit.on == it.id() {
		return marker + m.edit.field.View(width-len("  "))
	}
	text := marker + name
	if detail != "" {
		text = marker + widget.Fit(name, nameW) + "  "
	}
	switch {
	case cursor:
		return widget.Highlight(text+widget.Faint.Render(detail), width)
	case detail == "":
		return text
	}
	return text + widget.Faint.Render(widget.Fit(detail, width-ansi.StringWidth(text)))
}

// viewDetail is what a view row says about the view: its type, its
// collection and how many widgets show it, as in "Table · Work · unused".
func (m *Model) viewDetail(v todo.View) string {
	collection := ""
	if i := slices.IndexFunc(m.collections, func(c todo.Collection) bool { return c.ID == v.Collection }); i >= 0 {
		collection = m.collections[i].Name
	}
	use := "unused"
	if widgets, _ := todo.Usage(m.canvases, v.ID); widgets > 0 {
		use = count(widgets, "widget")
	}
	return widget.TypeName(v.Type) + " · " + collection + " · " + use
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

// deleteViewPrompt asks whether to delete v, saying how many widgets that
// empties, as in `Delete view "Today"? 2 widgets on 2 canvases will be
// emptied.`
func deleteViewPrompt(v todo.View, canvases []todo.Canvas) string {
	prompt := fmt.Sprintf("Delete view %q?", v.Name)
	if widgets, on := todo.Usage(canvases, v.ID); widgets > 0 {
		prompt += fmt.Sprintf(" %s on %s will be emptied.", count(widgets, "widget"), count(on, "canvas"))
	}
	return prompt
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
