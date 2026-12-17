// Package manager is the manager overlay (`M`): every view and
// every collection, to find and tidy them, as one tree. Each collection is
// a heading with its task count, its views nested under it; a view row
// shows the view's type, and "unused" when no widget shows it. A
// collection folds and unfolds (for the session, see [Folds]), and a
// filter narrows the tree to views whose names match. Views and
// collections are renamed and deleted here, a collection can be created,
// a view can be put in the widget the manager was opened from, and
// `enter` on a collection opens its settings page.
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

// Folds holds which collections are folded in the tree. The canvas keeps
// one for the session and hands it to every manager it opens, so a fold
// lasts across openings; it is never saved.
type Folds map[todo.CollectionID]bool

// Model is the manager overlay.
type Model struct {
	env widget.Env
	// canAssign is set when the manager was opened from a widget, which
	// `enter` on a view fills.
	canAssign bool
	// folds is which collections are folded.
	folds Folds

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

	// filter is the filter's field while it is typed into; query is the
	// filter applied, "" for none.
	filter *textfield.Field
	query  string
}

// New returns the manager. canAssign says whether there is a widget to
// assign views to; folds is which collections are folded, and keeps the
// folds made here. It loads in Init.
func New(env widget.Env, canAssign bool, folds Folds) *Model {
	if folds == nil {
		folds = Folds{}
	}
	return &Model{env: env, canAssign: canAssign, folds: folds}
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

// items lists the rows in order: each collection, in the collections'
// order, followed by its views in creation order unless it is folded,
// then the new-collection row.
//
// While a filter is applied, only views whose names contain it (ignoring
// case) show, under their collections, and a collection whose name
// contains it shows with all its views; nothing is folded, and the
// new-collection row is hidden.
func (m *Model) items() []item {
	out := make([]item, 0, len(m.views)+len(m.collections)+1)
	for _, c := range m.collections {
		whole := m.query == "" || matches(c.Name, m.query)
		var views []item
		for _, v := range m.views {
			if v.Collection == c.ID && (whole || matches(v.Name, m.query)) {
				views = append(views, item{kind: viewItem, view: v})
			}
		}
		if !whole && len(views) == 0 {
			continue
		}
		out = append(out, item{kind: collectionItem, collection: c})
		if !m.folded(c.ID) {
			out = append(out, views...)
		}
	}
	if m.query != "" {
		return out
	}
	return append(out, item{kind: newCollectionItem})
}

// matches reports whether name contains query, ignoring case.
func matches(name, query string) bool {
	return strings.Contains(strings.ToLower(name), strings.ToLower(query))
}

// folded reports whether collection c's views are hidden: it is folded,
// and no filter is applied.
func (m *Model) folded(c todo.CollectionID) bool {
	return m.query == "" && m.folds[c]
}

// selected returns the item under the cursor, false when there is none
// (a filter matching nothing).
func (m *Model) selected() (item, bool) {
	items := m.items()
	if len(items) == 0 {
		m.cursor = 0
		return item{}, false
	}
	m.cursor = max(0, min(m.cursor, len(items)-1))
	return items[m.cursor], true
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
	if m.edit != nil || m.typed != nil || m.filter != nil {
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
	case m.filter != nil:
		return m.filterAction(a)
	case !m.loaded:
		return nil, false
	}
	switch a {
	case keymap.FilterItems:
		f := textfield.New(m.query)
		m.filter = &f
		return nil, true
	case keymap.Cancel:
		if m.query == "" {
			return nil, false // the canvas closes the manager
		}
		m.clearFilter()
		return nil, true
	}
	it, ok := m.selected()
	if !ok {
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
	case keymap.ToggleItem:
		if it.kind == collectionItem {
			m.fold(it.collection.ID, !m.folds[it.collection.ID])
		}
	case keymap.FoldItem:
		switch it.kind {
		case viewItem:
			m.cursor = m.heading(m.cursor)
		case collectionItem:
			m.fold(it.collection.ID, true)
		}
	case keymap.UnfoldItem:
		if it.kind == collectionItem {
			m.fold(it.collection.ID, false)
		}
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

// fold folds or unfolds collection c. While a filter is applied
// everything shows unfolded, and folding does nothing.
func (m *Model) fold(c todo.CollectionID, folded bool) {
	if m.query != "" {
		return
	}
	if folded {
		m.folds[c] = true
	} else {
		delete(m.folds, c)
	}
}

// heading returns the row of the collection heading above row i.
func (m *Model) heading(i int) int {
	items := m.items()
	for ; i > 0; i-- {
		if items[i].kind == collectionItem {
			return i
		}
	}
	return 0
}

// filterAction handles an action while the filter is typed into: enter
// keeps the filter and esc clears it, both closing the field. The tree
// follows every key.
func (m *Model) filterAction(a keymap.Action) (tea.Cmd, bool) {
	switch a {
	case keymap.SaveEdit, keymap.SaveEditNext:
		m.filter = nil
	case keymap.CancelEdit:
		m.clearFilter()
	case keymap.DeleteWord:
		m.filter.DeleteWord()
		m.refilter()
	default:
		return nil, false
	}
	return nil, true
}

// clearFilter closes the filter's field and clears the filter, keeping
// the cursor on the row it was on, or on its collection when that is
// folded.
func (m *Model) clearFilter() {
	it, ok := m.selected()
	m.filter, m.query = nil, ""
	m.cursor = 0
	if !ok {
		return
	}
	on := it.id()
	if it.kind == viewItem && m.folds[it.view.Collection] {
		on = item{kind: collectionItem, collection: todo.Collection{ID: it.view.Collection}}.id()
	}
	m.cursor = max(0, slices.IndexFunc(m.items(), func(x item) bool { return x.id() == on }))
}

// refilter applies the filter field's text, putting the cursor on the
// first matching view, or else the first row.
func (m *Model) refilter() {
	m.query = strings.TrimSpace(m.filter.Value())
	m.cursor = 0
	if m.query == "" {
		return
	}
	if i := slices.IndexFunc(m.items(), func(it item) bool {
		return it.kind == viewItem && matches(it.view.Name, m.query)
	}); i >= 0 {
		m.cursor = i
	}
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
	case m.filter != nil:
		m.filter.Key(msg)
		m.refilter()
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
		case m.filter != nil:
			m.filter.Paste(msg.Content)
			m.refilter()
		}
	}
	return nil
}

// load shows freshly loaded lists, keeping the cursor on the item it was
// on if that is still there. A typed confirm for a collection that has
// gone closes, and one that remains gets the latest consequences.
func (m *Model) load(msg loadedMsg) {
	var on [2]int64
	if it, ok := m.selected(); m.loaded && ok {
		on = it.id()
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

// Hints lists what the keys do on the selected row, then the filter and
// Cancel.
func (m *Model) Hints() []keymap.Action {
	if m.edit != nil || m.typed != nil || m.filter != nil {
		return []keymap.Action{keymap.SaveEdit, keymap.CancelEdit}
	}
	if !m.loaded {
		return []keymap.Action{keymap.Cancel}
	}
	var hints []keymap.Action
	it, ok := m.selected()
	switch {
	case !ok:
	case it.kind == viewItem:
		if m.canAssign {
			hints = append(hints, keymap.Select)
		}
		hints = append(hints, keymap.RenameItem, keymap.DeleteItem)
	case it.kind == collectionItem:
		hints = append(hints, keymap.Select)
		if m.query == "" {
			hints = append(hints, keymap.ToggleItem)
		}
		hints = append(hints, keymap.RenameItem, keymap.DeleteItem)
	case it.kind == newCollectionItem:
		hints = append(hints, keymap.Select)
	}
	return append(hints, keymap.FilterItems, keymap.Cancel)
}

// HintLabel implements [widget.HintLabeler]: the filter's keys say what
// they do to it.
func (m *Model) HintLabel(a keymap.Action) string {
	switch {
	case m.filter != nil && a == keymap.SaveEdit:
		return "keep filter"
	case m.filter != nil && a == keymap.CancelEdit:
		return "clear filter"
	case m.filter == nil && m.edit == nil && m.typed == nil && m.query != "" && a == keymap.Cancel:
		return "clear filter"
	}
	return ""
}

// Indents of a tree's rows, after the cursor marker: a collection's
// heading starts with its fold arrow, and its views are nested under its
// name.
const (
	headingIndent = "▾ "
	viewIndent    = "    "
	createIndent  = "  "
)

// typeWidth is the width of the widest view type's name, which "unused"
// follows.
const typeWidth = len("Checklist")

// View renders the filter, when there is one, above the tree, scrolled
// so that the cursor row shows; or the typed-name confirm.
func (m *Model) View(width, maxHeight int) string {
	if !m.loaded {
		return widget.Block([]string{widget.Faint.Render("Loading…")}, width, 1)
	}
	if m.typed != nil {
		return m.typedView(width, maxHeight)
	}

	// The name column fits the longest name, a view's nested deeper than
	// a collection's.
	nameW := 0
	for _, v := range m.views {
		nameW = max(nameW, len(viewIndent)+ansi.StringWidth(v.Name))
	}
	for _, c := range m.collections {
		nameW = max(nameW, len(headingIndent)+ansi.StringWidth(c.Name))
	}
	nameW = min(nameW, max(12, width/2))

	var head []string
	switch {
	case m.filter != nil:
		head = []string{widget.Accent.Render("/ ") + m.filter.View(width-2)}
	case m.query != "":
		head = []string{widget.Accent.Render("/ ") + widget.Fit(m.query, width-2)}
	}

	var lines []string
	items := m.items()
	if len(items) == 0 {
		lines = append(lines, "  "+widget.Faint.Render("No views or collections match"))
	}
	for i, it := range items {
		cursor := i == m.cursor && m.filter == nil
		switch it.kind {
		case viewItem:
			detail := widget.TypeName(it.view.Type)
			if widgets, _ := todo.Usage(m.canvases, it.view.ID); widgets == 0 {
				detail += strings.Repeat(" ", typeWidth-len(detail)) + "  " + widget.Fainter.Render("unused")
			}
			lines = append(lines, m.line(it, viewIndent, it.view.Name, detail, nameW, width, cursor))
		case collectionItem:
			c := it.collection
			arrow, detail := headingIndent, count(c.TaskCount, "task")
			if m.folded(c.ID) {
				arrow = "▸ "
				detail += widget.Fainter.Render(" · ") + widget.Faint.Render(count(m.viewCount(c.ID), "view"))
			}
			lines = append(lines, m.line(it, arrow, widget.Bold.Render(c.Name), detail, nameW, width, cursor))
		case newCollectionItem:
			lines = append(lines, m.line(it, createIndent, "+ New collection…", "", nameW, width, cursor))
		}
	}

	room := max(1, maxHeight-len(head))
	first := m.viewport.Place(min(m.cursor, len(lines)-1), len(lines), room, len(head))
	shown := m.viewport.Scroll().Shown
	return widget.Block(append(head, lines[first:first+shown]...), width, len(head)+shown)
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

// line renders one item's row: its indent and name in a column nameW
// wide, and its detail, faint. The cursor row is marked and reversed, and
// the row being edited shows the text field after the indent in place of
// both.
func (m *Model) line(it item, indent, name, detail string, nameW, width int, cursor bool) string {
	marker := "  "
	if cursor {
		marker = "› "
	}
	if m.edit != nil && m.edit.on == it.id() {
		lead := marker + strings.Repeat(" ", ansi.StringWidth(indent))
		return lead + m.edit.field.View(width-ansi.StringWidth(lead))
	}
	text := marker + indent + name
	if detail != "" {
		text = marker + widget.Fit(indent+name, nameW) + "  "
	}
	switch {
	case cursor:
		return widget.Highlight(text+widget.Faint.Render(detail), width)
	case detail == "":
		return text
	}
	return text + widget.Faint.Render(widget.Fit(detail, width-ansi.StringWidth(text)))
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
