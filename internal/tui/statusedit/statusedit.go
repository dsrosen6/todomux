// Package statusedit edits a Status column's categories and statuses. It
// is a list embedded by its hosts, the collection settings page and the
// Table's column menu: each category, its statuses indented under it,
// then "+ New category…".
//
// enter, or r, renames the entry under the cursor (and enter on the last row
// adds a category); a adds a status to the cursor's category, not what the last
// row adds, as each category has statuses of its own and one more row for each
// would crowd the list; c chooses a
// status's color from a list; d deletes; the move keys reorder. Moving a
// status past the first or last place in its category moves it into the
// neighbouring category, so a status can change category. Deleting a
// category that still has statuses first asks whether to move them to
// another category or delete them too. What a delete takes from tasks, and
// whose Done when it turns off, is confirmed. Every change is saved at once,
// through the host's save function.
//
// The entries are searched by name. A category that matches shows with all its
// statuses, and a status that matches under its category. Moving an entry then
// takes it past the next one that shows, a status still only within its
// category: past the last that shows there it goes to the neighbouring one.
package statusedit

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/picker"
	"github.com/dsrosen6/todomux/internal/tui/search"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// Keymap stacks, above Global: browsing, on a status or not, typing a search,
// naming an entry, naming a new one, and choosing from a list.
var (
	browseContexts    = []keymap.Context{keymap.OptionEditor, keymap.List}
	statusContexts    = []keymap.Context{keymap.OptionEditor, keymap.OptionColor, keymap.List}
	searchingContexts = []keymap.Context{keymap.Searching, keymap.OptionEditor, keymap.List}
	namingContexts    = []keymap.Context{keymap.Editing, keymap.OptionEditor, keymap.List}
	askingContexts    = []keymap.Context{keymap.Prompt, keymap.OptionEditor, keymap.List}
	choiceContexts    = []keymap.Context{keymap.Choosing, keymap.List}
)

// Editor is the list of a Status column's categories and statuses.
type Editor struct {
	env  widget.Env
	col  todo.Column
	save func(todo.Column) tea.Cmd

	cursor int
	search search.List
	// rowAt is the entry on each line last drawn, or -1.
	rowAt []int
	// name is an open text field, if any.
	name *naming
	// choice is open while choosing what becomes of a deleted category's
	// statuses.
	choice *choice
	// color is the open list of colors, if any, for the status colored.
	color   *picker.Picker
	colored todo.OptionID
	// busy is set while a change is saved.
	busy bool
	// follow is the entry the cursor goes to once the change being saved
	// is back.
	follow followed
}

// New returns an editor of Status column col. save
// stores a changed column (with [todo.Service.UpdateColumn]); the host
// reports how that went with [Editor.Saved] or [Editor.Failed]. env
// reads the collection's tasks and views to count what a delete takes from
// them.
func New(env widget.Env, col todo.Column, save func(todo.Column) tea.Cmd) *Editor {
	return &Editor{env: env, col: col, save: save}
}

// Column is the column being edited, as last saved or loaded.
func (e *Editor) Column() todo.Column { return e.col }

type rowKind int

const (
	categoryRow rowKind = iota
	statusRow
	newCategoryRow
)

// row is one selectable entry: a category, one of its statuses, or "+ New
// category…".
type row struct {
	kind   rowKind
	cat    int // index into the column's categories
	status int // index into the category's statuses
}

func rowsOf(col todo.Column) []row {
	var out []row
	for i, k := range col.Categories {
		out = append(out, row{kind: categoryRow, cat: i})
		for j := range k.Statuses {
			out = append(out, row{kind: statusRow, cat: i, status: j})
		}
	}
	return append(out, row{kind: newCategoryRow})
}

func (e *Editor) rows() []row { return rowsOf(e.col) }

func (e *Editor) current() row {
	e.cursor = e.search.Settle(e.found(), e.cursor)
	return e.rows()[e.cursor]
}

// found are the entries as a search reads them.
func (e *Editor) found() []search.Row {
	rows := e.rows()
	out := make([]search.Row, len(rows))
	for i, r := range rows {
		switch r.kind {
		case categoryRow:
			k := e.col.Categories[r.cat]
			out[i] = search.Row{Key: k.ID, Texts: []string{k.Name}}
		case statusRow:
			k := e.col.Categories[r.cat]
			s := k.Statuses[r.status]
			out[i] = search.Row{Key: s.ID, Texts: []string{s.Label}, Under: k.ID}
		}
	}
	return out
}

// hold keeps the entry under the cursor in the list, whatever it is changed
// to, a category with those of its statuses that show.
func (e *Editor) hold() {
	rows := e.found()
	on := rows[e.cursor].Key
	if on == nil {
		return // "+ New category…"
	}
	keys := []any{on}
	for _, i := range e.search.Shown(rows) {
		if rows[i].Under == on {
			keys = append(keys, rows[i].Key)
		}
	}
	e.search.Hold(keys...)
}

// naming is an open text field: renaming the entry at on, or, when
// adding, naming a new status of category on.cat (on is that category's
// row) or a new category (on is the newCategoryRow).
type naming struct {
	field  textfield.Field
	on     row
	adding bool
}

// choice is the list offered when deleting a category that has statuses:
// move them to one of the other categories, or delete them too.
type choice struct {
	cat    int
	cursor int // len(targets) is "delete them too"
	// targets are the indexes of the other categories.
	targets []int
}

// followed names an entry by its category name or status label: a new
// entry has no ID until it is saved.
type followed struct {
	category bool
	name     string
}

// Contexts returns the editor's keymap contexts.
func (e *Editor) Contexts() []keymap.Context {
	switch {
	case e.name != nil && e.name.adding:
		return askingContexts
	case e.name != nil:
		return namingContexts
	case e.choice != nil, e.color != nil:
		return choiceContexts
	case e.search.Typing():
		return searchingContexts
	case e.current().kind == statusRow:
		return statusContexts
	}
	return browseContexts
}

// Colors is the open list of a status's colors, or nil. The host shows it in
// place of the editor; its actions still go through [Editor.Action].
func (e *Editor) Colors() *picker.Picker { return e.color }

// Choosing reports whether the editor asks what becomes of a deleted
// category's statuses. The question is then the first line of its view.
func (e *Editor) Choosing() bool { return e.choice != nil }

// Click is [widget.Viewport.Click] on the entries, drawn with v, whose stops
// are [Editor.Stops]. The host calls it while no text field or list of colors is
// open.
func (e *Editor) Click(v *widget.Viewport, y int) keymap.Action {
	if e.choice != nil {
		return v.Click(y, &e.choice.cursor, keymap.Select)
	}
	return e.search.Click(v, y, e.found(), &e.cursor, keymap.Select)
}

// SearchLine draws the search line, which the host shows above the entries. It
// names env's key for searching, but not while a choice is open, where it does
// nothing.
func (e *Editor) SearchLine(env widget.Env, width int) string {
	key := ""
	if e.choice == nil {
		key = env.KeyFor(keymap.FilterItems, browseContexts)
	}
	return e.search.Line(key, width)
}

// Stops lists the lines of the last [Editor.View] the cursor can be on.
func (e *Editor) Stops() []int {
	stops := []int{}
	for line, entry := range e.rowAt {
		if entry >= 0 {
			stops = append(stops, line)
		}
	}
	return stops
}

// Naming reports whether a text field is open.
func (e *Editor) Naming() bool { return e.name != nil }

// A Hint is an action with what it does in the editor.
type Hint struct {
	Action keymap.Action
	Desc   string
}

// Hints lists what the keys do now.
func (e *Editor) Hints() []Hint {
	switch {
	case e.name != nil:
		return []Hint{{keymap.SaveEdit, "save"}, {keymap.CancelEdit, "cancel"}}
	case e.choice != nil, e.color != nil:
		return []Hint{{keymap.Select, "choose"}, {keymap.Cancel, "back"}}
	}
	hints := []Hint{{keymap.Select, "rename"}, {keymap.AddItem, "new status"}}
	switch e.current().kind {
	case newCategoryRow:
		return e.searchHints([]Hint{{keymap.Select, "new category"}, {keymap.Cancel, "done"}})
	case statusRow:
		hints = append(hints, Hint{keymap.SetColor, "color"})
	}
	return e.searchHints(append(hints, Hint{keymap.DeleteItem, "delete"}, Hint{keymap.MoveItemUp, "move"}, Hint{keymap.Cancel, "done"}))
}

// searchHints adds searching to the hints of an entry, or returns those of the
// search while it is typed. One without a description has the action's own.
func (e *Editor) searchHints(hints []Hint) []Hint {
	var actions []keymap.Action
	descs := map[keymap.Action]string{}
	for _, h := range hints {
		actions = append(actions, h.Action)
		descs[h.Action] = h.Desc
	}
	var out []Hint
	for _, a := range e.search.Hints(actions) {
		out = append(out, Hint{a, cmp.Or(e.search.HintLabel(a), descs[a])})
	}
	return out
}

// Actions is Hints without their descriptions.
func (e *Editor) Actions() []keymap.Action {
	var out []keymap.Action
	for _, h := range e.Hints() {
		out = append(out, h.Action)
	}
	return out
}

// Action handles an action. Cancel while browsing, with no search to clear, is
// left to the host, which closes the editor. shown is how many entries the host last showed.
func (e *Editor) Action(a keymap.Action, count, shown int) (tea.Cmd, bool) {
	switch {
	case e.name != nil:
		return e.namingAction(a)
	case e.choice != nil:
		return e.choiceAction(a, count, shown)
	case e.color != nil:
		cmd, open, ok := e.color.Action(a, count)
		if !open {
			e.color = nil
		}
		return cmd, ok
	}
	if e.search.Action(a) {
		e.current() // moves the cursor to a match
		return nil, true
	}
	if moved, ok := e.search.Move(a, count, e.found(), e.cursor, shown); ok {
		e.cursor = moved
		return nil, true
	}
	switch a {
	case keymap.Select, keymap.RenameItem, keymap.AddItem, keymap.DeleteItem, keymap.MoveItemUp, keymap.MoveItemDown, keymap.SetColor:
		if e.busy {
			return nil, true
		}
	default:
		return nil, false
	}
	r := e.current()
	if a != keymap.DeleteItem {
		e.hold()
	}
	if a == keymap.RenameItem {
		if r.kind == newCategoryRow {
			return nil, true
		}
		a = keymap.Select
	}
	switch a {
	case keymap.Select:
		switch r.kind {
		case categoryRow:
			e.name = &naming{field: textfield.New(e.col.Categories[r.cat].Name), on: r}
		case statusRow:
			e.name = &naming{field: textfield.New(e.col.Categories[r.cat].Statuses[r.status].Label), on: r}
		default:
			e.search.Stop()
			e.name = &naming{on: r, adding: true}
		}
	case keymap.AddItem:
		e.search.Stop()
		on := r
		if r.kind == statusRow {
			on = row{kind: categoryRow, cat: r.cat}
		}
		e.name = &naming{on: on, adding: true}
	case keymap.SetColor:
		if r.kind == statusRow {
			s := e.col.Categories[r.cat].Statuses[r.status]
			e.colored, e.color = s.ID, picker.Color(s, e.setColor)
		}
	case keymap.DeleteItem:
		return e.delete(r), true
	case keymap.MoveItemUp:
		return e.move(r, -1), true
	case keymap.MoveItemDown:
		return e.move(r, 1), true
	}
	return nil, true
}

// setColor saves the color chosen for the status whose colors are listed.
func (e *Editor) setColor(c todo.Color) tea.Cmd {
	cats := e.cats()
	for i := range cats {
		if statuses, j, ok := picker.Recolor(cats[i].Statuses, e.colored, c); ok {
			cats[i].Statuses = statuses
			return e.commit(cats, followed{name: statuses[j].Label})
		}
	}
	return nil
}

func (e *Editor) namingAction(a keymap.Action) (tea.Cmd, bool) {
	switch a = widget.LeaveNamed(a, e.name.field.Value()); a {
	case keymap.SaveEdit, keymap.SaveEditNext:
		return e.submit(), true
	case keymap.CancelEdit:
		e.name = nil
	case keymap.DeleteWord, keymap.DeleteToStart:
		e.name.field.Delete(a)
	default:
		return nil, false
	}
	return nil, true
}

// Text types into the open text field, or the search.
func (e *Editor) Text(msg tea.KeyPressMsg) {
	switch {
	case e.name != nil:
		e.name.field.Key(msg)
	case e.choice == nil && e.color == nil:
		e.search.Key(msg)
		e.current() // moves the cursor to a match
	}
}

// OpenField implements [textfield.Owner].
func (e *Editor) OpenField() textfield.Editor {
	if e.name == nil {
		return nil
	}
	return &e.name.field
}

// Paste pastes into the open text field, or the search.
func (e *Editor) Paste(s string) {
	switch {
	case e.name != nil:
		e.name.field.Paste(s)
	case e.choice == nil && e.color == nil:
		e.search.Paste(s)
		e.current() // moves the cursor to a match
	}
}

// cats returns a deep copy of the column's categories, to change.
func (e *Editor) cats() []todo.Category {
	out := slices.Clone(e.col.Categories)
	for i := range out {
		out[i].Statuses = slices.Clone(out[i].Statuses)
	}
	return out
}

// submit saves the open field's text. A blank one keeps it open and
// says so; an unchanged one just closes it.
func (e *Editor) submit() tea.Cmd {
	n := e.name
	text := strings.TrimSpace(n.field.Value())
	switch {
	case e.busy:
		return nil
	case text == "":
		return widget.EmptyCmd("the name")
	}
	cats := e.cats()
	switch {
	case n.adding && n.on.kind == newCategoryRow:
		cats = append(cats, todo.Category{Name: text})
		return e.commit(cats, followed{category: true, name: text})
	case n.adding:
		k := &cats[n.on.cat]
		k.Statuses = append(k.Statuses, todo.Option{Label: text})
		return e.commit(cats, followed{name: text})
	case n.on.kind == categoryRow:
		if cats[n.on.cat].Name == text {
			e.name = nil
			return nil
		}
		cats[n.on.cat].Name = text
		return e.commit(cats, followed{category: true, name: text})
	}
	s := &cats[n.on.cat].Statuses[n.on.status]
	if s.Label == text {
		e.name = nil
		return nil
	}
	s.Label = text
	return e.commit(cats, followed{name: text})
}

// commit saves cats as the column's categories; the cursor then goes to
// f.
func (e *Editor) commit(cats []todo.Category, f followed) tea.Cmd {
	e.busy, e.follow = true, f
	return e.save(e.with(cats))
}

// with is the column with cats as its categories.
func (e *Editor) with(cats []todo.Category) todo.Column {
	col := e.col
	col.Categories = cats
	return col
}

// delete deletes the entry under the cursor, after a warning. Deleting a
// status counts the collection's tasks that have it (all of them, not
// only a view's). A category with statuses first asks what becomes of
// them; the last category can't go.
func (e *Editor) delete(r row) tea.Cmd {
	cats := e.cats()
	switch r.kind {
	case statusRow:
		k := &cats[r.cat]
		s := k.Statuses[r.status]
		k.Statuses = slices.Delete(k.Statuses, r.status, r.status+1)
		prompt := func(n int, done widget.DoneWhenLoss) string { return widget.DeleteStatusPrompt(s.Label, n, done) }
		return widget.ConfirmStatusLoss(e.env, e.with(cats), []todo.OptionID{s.ID}, prompt, e.commitLater(cats, e.near(r)))
	case categoryRow:
		if len(cats) == 1 {
			return widget.ErrorCmd(errors.New("A Status column needs at least one category"))
		}
		k := cats[r.cat]
		if len(k.Statuses) == 0 {
			cats = slices.Delete(cats, r.cat, r.cat+1)
			prompt := func(_ int, done widget.DoneWhenLoss) string { return widget.DeleteEmptyCategoryPrompt(k.Name, done) }
			return widget.ConfirmStatusLoss(e.env, e.with(cats), nil, prompt, e.commitLater(cats, e.near(r)))
		}
		c := &choice{cat: r.cat}
		for i := range cats {
			if i != r.cat {
				c.targets = append(c.targets, i)
			}
		}
		e.choice = c
	}
	return nil
}

// near is where the cursor goes after deleting the entry at r: the entry
// before it. For a status that is one that shows, never a category that shows
// only for its statuses, which deleting again would then be about: when its
// own category shows none before it, the next one there, or else the next
// status anywhere.
func (e *Editor) near(r row) followed {
	if r.kind == categoryRow {
		if r.cat > 0 {
			return followed{category: true, name: e.col.Categories[r.cat-1].Name}
		}
		return followed{}
	}
	rows, found := e.rows(), e.found()
	at := slices.Index(rows, r)
	shows := func(i int) bool { return rows[i].kind == statusRow && e.search.Shows(found, i) }
	label := func(i int) followed {
		return followed{name: e.col.Categories[rows[i].cat].Statuses[rows[i].status].Label}
	}
	top := at - r.status - 1 // its category
	for i := at - 1; i > top; i-- {
		if shows(i) {
			return label(i)
		}
	}
	if e.search.Finds(found, top) {
		return followed{category: true, name: e.col.Categories[r.cat].Name}
	}
	for i := at + 1; i < len(rows); i++ {
		if shows(i) {
			return label(i)
		}
	}
	for i := top - 1; i >= 0; i-- {
		if shows(i) {
			return label(i)
		}
	}
	return followed{}
}

// commitLater is commit, run when a confirm is answered yes: the host
// passes the message it returns to [Update].
func (e *Editor) commitLater(cats []todo.Category, f followed) tea.Cmd {
	return func() tea.Msg {
		return commitMsg{editor: e, cats: cats, follow: f}
	}
}

// commitMsg carries a confirmed change back to the editor that asked.
type commitMsg struct {
	editor *Editor
	cats   []todo.Category
	follow followed
}

// merge deletes category from, its statuses moved to category to, both
// indexes. It first reads whose Done when that turns off (see
// [Editor.merged]).
func (e *Editor) merge(from, to int) tea.Cmd {
	cats := e.cats()
	k, name := cats[from], cats[to].Name
	cats[to].Statuses = append(cats[to].Statuses, k.Statuses...)
	m := mergeMsg{commitMsg: commitMsg{editor: e, cats: slices.Delete(cats, from, from+1), follow: followed{category: true, name: name}}}
	env, changed := e.env, e.with(m.cats)
	e.busy = true
	return env.Saving(func() (tea.Msg, error) {
		var done widget.DoneWhenLoss
		done, m.err = widget.LosesDoneWhen(env, changed)
		if !done.IsZero() {
			m.prompt = widget.MergeCategoryPrompt(k.Name, len(k.Statuses), name, done)
		}
		return m, m.err
	})
}

// mergeMsg is a merge of categories ready to be saved, once prompt is
// answered yes if it isn't "".
type mergeMsg struct {
	commitMsg
	prompt string
	err    error
}

// merged goes on with a merge: it asks only when a Done when goes.
func (e *Editor) merged(m mergeMsg) tea.Cmd {
	e.busy = false
	switch {
	case m.err != nil:
		return widget.ErrorCmd(m.err)
	case m.prompt != "":
		return e.env.Asking(widget.Confirm(m.prompt, e.commitLater(m.cats, m.follow)))
	}
	return e.commit(m.cats, m.follow)
}

// Update handles the editors' own messages, reporting whether msg was
// one. An editor's are handled even if it has closed since: its question may be
// answered only then.
func Update(msg tea.Msg) (tea.Cmd, bool) {
	switch m := msg.(type) {
	case commitMsg:
		return m.editor.commit(m.cats, m.follow), true
	case mergeMsg:
		return m.editor.merged(m), true
	}
	return nil, false
}

func (e *Editor) choiceAction(a keymap.Action, count, shown int) (tea.Cmd, bool) {
	c := e.choice
	if moved, ok := widget.MoveCursor(a, count, c.cursor, len(c.targets)+1, shown); ok {
		c.cursor = moved
		return nil, true
	}
	switch a {
	case keymap.Select:
		if e.busy {
			return nil, true
		}
		e.choice = nil
		if c.cursor == len(c.targets) {
			cats := e.cats()
			k := cats[c.cat]
			var ids []todo.OptionID
			for _, s := range k.Statuses {
				ids = append(ids, s.ID)
			}
			cats = slices.Delete(cats, c.cat, c.cat+1)
			prompt := func(n int, done widget.DoneWhenLoss) string { return widget.DeleteCategoryPrompt(k.Name, n, done) }
			return widget.ConfirmStatusLoss(e.env, e.with(cats), ids, prompt, e.commitLater(cats, e.near(row{kind: categoryRow, cat: c.cat}))), true
		}
		return e.merge(c.cat, c.targets[c.cursor]), true
	case keymap.Cancel:
		e.choice = nil
		return nil, true
	}
	return nil, false
}

// move moves the entry at r one place in direction step (-1 up, 1 down).
// A category moves past the next that shows; a status past the next that shows
// in its category, or past the last of those into the neighbouring category.
func (e *Editor) move(r row, step int) tea.Cmd {
	cats := e.cats()
	// The next entry like r that shows.
	next, ok := r, false
	rows, shown := e.rows(), e.search.Shown(e.found())
	for i := slices.Index(shown, e.cursor) + step; i >= 0 && i < len(shown) && !ok; i += step {
		next = rows[shown[i]]
		ok = next.kind == r.kind && (r.kind == categoryRow || next.cat == r.cat)
	}
	switch r.kind {
	case categoryRow:
		if !ok {
			return nil
		}
		k := cats[r.cat]
		cats = slices.Insert(slices.Delete(cats, r.cat, r.cat+1), next.cat, k)
		return e.commit(cats, followed{category: true, name: k.Name})
	case statusRow:
		k := &cats[r.cat]
		s := k.Statuses[r.status]
		switch {
		case ok:
			k.Statuses = slices.Insert(slices.Delete(k.Statuses, r.status, r.status+1), next.status, s)
		case r.cat+step < 0 || r.cat+step >= len(cats):
			return nil
		default:
			k.Statuses = slices.Delete(k.Statuses, r.status, r.status+1)
			to := &cats[r.cat+step]
			if step < 0 {
				to.Statuses = append(to.Statuses, s)
			} else {
				to.Statuses = slices.Insert(to.Statuses, 0, s)
			}
		}
		return e.commit(cats, followed{name: s.Label})
	}
	return nil
}

// Saved takes the column as saved after a change: the field closes and
// the cursor goes where the change put it.
func (e *Editor) Saved(col todo.Column) {
	e.busy, e.name = false, nil
	e.col = col
	if i := slices.IndexFunc(e.rows(), func(r row) bool { return e.is(r, e.follow) }); i >= 0 {
		e.cursor = i
	}
	e.follow = followed{}
	e.current()
}

// Failed reports a failed change: a text field stays open to fix it.
func (e *Editor) Failed() {
	e.busy, e.follow = false, followed{}
}

// is reports whether row r is the entry f names.
func (e *Editor) is(r row, f followed) bool {
	if f.name == "" {
		return false
	}
	switch r.kind {
	case categoryRow:
		return f.category && strings.EqualFold(e.col.Categories[r.cat].Name, f.name)
	case statusRow:
		return !f.category && strings.EqualFold(e.col.Categories[r.cat].Statuses[r.status].Label, f.name)
	}
	return false
}

// Reload takes the column as it now is, after a change made elsewhere,
// keeping the cursor on its entry (by ID) when it is still there. A
// field renaming an entry that has gone closes, and so do a choice and the
// colors of a status that has gone.
func (e *Editor) Reload(col todo.Column) {
	old := e.current()
	var catID todo.CategoryID
	var statusID todo.OptionID
	switch old.kind {
	case categoryRow:
		catID = e.col.Categories[old.cat].ID
	case statusRow:
		statusID = e.col.Categories[old.cat].Statuses[old.status].ID
	}
	e.col = col
	for i, r := range e.rows() {
		switch {
		case r.kind == categoryRow && catID != 0 && col.Categories[r.cat].ID == catID,
			r.kind == statusRow && statusID != 0 && col.Categories[r.cat].Statuses[r.status].ID == statusID,
			r.kind == newCategoryRow && old.kind == newCategoryRow:
			e.cursor = i
		}
	}
	e.current()
	if n := e.name; n != nil && n.on.kind != newCategoryRow &&
		(n.on.cat >= len(col.Categories) || n.on.kind == statusRow && n.on.status >= len(col.Categories[n.on.cat].Statuses)) {
		e.name = nil
	}
	e.choice = nil
	if _, ok := col.Option(e.colored); !ok {
		e.color = nil
	}
}

// View renders the editor as lines width wide, statuses indented under
// their category; the cursor's line is marked and highlighted unless a
// field is open. It also returns the cursor's line.
func (e *Editor) View(width int) (lines []string, cursorLine int) {
	if e.choice != nil {
		return e.choiceView(width)
	}
	e.rowAt = nil
	fieldW := max(4, width-6)
	line := func(i int, text string) {
		e.rowAt = append(e.rowAt, i)
		if i == e.cursor {
			cursorLine = len(lines)
		}
		lines = append(lines, widget.ListRow(text, i == e.cursor && e.name == nil, width))
	}
	field := func(r row, adding bool) (string, bool) {
		n := e.name
		if n == nil || n.adding != adding || n.on != r {
			return "", false
		}
		return n.field.View(fieldW), true
	}
	rows := e.rows()
	for _, i := range e.search.Shown(e.found()) {
		r := rows[i]
		var text string
		switch r.kind {
		case categoryRow:
			text = widget.Bold.Render(e.col.Categories[r.cat].Name)
		case statusRow:
			text = "  " + widget.OptionLabel(e.col.Categories[r.cat].Statuses[r.status])
		case newCategoryRow:
			text = "+ New category…"
			if f, ok := field(r, true); ok {
				text = f
				cursorLine = len(lines)
			}
			line(i, text)
			continue
		}
		if f, ok := field(r, false); ok {
			text = f
			if r.kind == statusRow {
				text = "  " + f
			}
			cursorLine = len(lines)
		}
		line(i, text)
		// A new status's field goes after its category's last status.
		n := len(e.col.Categories[r.cat].Statuses)
		last := r.kind == categoryRow && n == 0 || r.kind == statusRow && r.status == n-1
		if f, ok := field(row{kind: categoryRow, cat: r.cat}, true); ok && last {
			cursorLine = len(lines)
			lines = append(lines, "    "+f)
			e.rowAt = append(e.rowAt, -1)
		}
	}
	return lines, cursorLine
}

// choiceView renders the choice offered when deleting a category with
// statuses.
func (e *Editor) choiceView(width int) ([]string, int) {
	c := e.choice
	k := e.col.Categories[c.cat]
	what := widget.ItsStatuses(len(k.Statuses))
	lines := []string{widget.Bold.Render(widget.Fit(fmt.Sprintf("Delete %q:", k.Name), width))}
	var entries []string
	for _, t := range c.targets {
		entries = append(entries, fmt.Sprintf("Move %s to %s", what, e.col.Categories[t].Name))
	}
	entries = append(entries, fmt.Sprintf("Delete %s too", what))
	e.rowAt = []int{-1}
	for i, s := range entries {
		e.rowAt = append(e.rowAt, i)
		lines = append(lines, widget.ListRow(s, i == c.cursor, width))
	}
	return lines, c.cursor + 1
}

// Summary counts a Status column's statuses, as in "4 statuses". It leaves out
// the categories, which Collection settings has no room for.
func Summary(c todo.Column) string {
	if n := len(c.Statuses()); n != 1 {
		return fmt.Sprintf("%d statuses", n)
	}
	return "1 status"
}
