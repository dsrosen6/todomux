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
package statusedit

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/picker"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// Keymap stacks, above Global: browsing, on a status or not, naming an
// entry, naming a new one, and choosing from a list.
var (
	browseContexts = []keymap.Context{keymap.OptionEditor, keymap.List}
	statusContexts = []keymap.Context{keymap.OptionEditor, keymap.OptionColor, keymap.List}
	namingContexts = []keymap.Context{keymap.Editing, keymap.OptionEditor, keymap.List}
	askingContexts = []keymap.Context{keymap.Prompt, keymap.OptionEditor, keymap.List}
	choiceContexts = []keymap.Context{keymap.Choosing, keymap.List}
)

// Editor is the list of a Status column's categories and statuses.
type Editor struct {
	env  widget.Env
	col  todo.Column
	save func(todo.Column) tea.Cmd

	cursor int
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
	rows := e.rows()
	e.cursor = max(0, min(e.cursor, len(rows)-1))
	return rows[e.cursor]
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

// Click moves the cursor to the entry last drawn on line line of
// [Editor.View], if there is one and no text field is open.
func (e *Editor) Click(line int) {
	if e.name != nil || line < 0 || line >= len(e.rowAt) || e.rowAt[line] < 0 {
		return
	}
	if e.choice != nil {
		e.choice.cursor = e.rowAt[line]
		return
	}
	e.cursor = e.rowAt[line]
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
	hints := []Hint{{keymap.Select, "rename"}, {keymap.AddItem, "add status"}}
	switch e.current().kind {
	case newCategoryRow:
		return []Hint{{keymap.Select, "add category"}, {keymap.Cancel, "done"}}
	case statusRow:
		hints = append(hints, Hint{keymap.SetColor, "color"})
	}
	return append(hints, Hint{keymap.DeleteItem, "delete"}, Hint{keymap.MoveItemUp, "move"}, Hint{keymap.Cancel, "done"})
}

// Actions is Hints without their descriptions.
func (e *Editor) Actions() []keymap.Action {
	var out []keymap.Action
	for _, h := range e.Hints() {
		out = append(out, h.Action)
	}
	return out
}

// Action handles an action. Cancel while browsing is left to the host,
// which closes the editor. shown is how many entries the host last showed.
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
	if moved, ok := widget.MoveCursor(a, count, e.cursor, len(e.rows()), shown); ok {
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
			e.name = &naming{on: r, adding: true}
		}
	case keymap.AddItem:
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

// Text types into the open text field.
func (e *Editor) Text(msg tea.KeyPressMsg) {
	if e.name != nil {
		e.name.field.Key(msg)
	}
}

// Paste pastes into the open text field.
func (e *Editor) Paste(s string) {
	if e.name != nil {
		e.name.field.Paste(s)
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
			return widget.ErrorCmd(errors.New("a Status column needs at least one category"))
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
// before it.
func (e *Editor) near(r row) followed {
	k := e.col.Categories[r.cat]
	switch {
	case r.kind == statusRow && r.status > 0:
		return followed{name: k.Statuses[r.status-1].Label}
	case r.kind == statusRow:
		return followed{category: true, name: k.Name}
	case r.cat > 0:
		return followed{category: true, name: e.col.Categories[r.cat-1].Name}
	}
	return followed{}
}

// commitLater is commit, run when a confirm is answered yes: the host
// passes the message it returns to [Editor.Update].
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
	return func() tea.Msg {
		var done widget.DoneWhenLoss
		done, m.err = widget.LosesDoneWhen(env, changed)
		if !done.IsZero() {
			m.prompt = widget.MergeCategoryPrompt(k.Name, len(k.Statuses), name, done)
		}
		return m
	}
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
		return widget.Confirm(m.prompt, e.commitLater(m.cats, m.follow))
	}
	return e.commit(m.cats, m.follow)
}

// Update handles the editor's own messages, reporting whether msg was
// one.
func (e *Editor) Update(msg tea.Msg) (tea.Cmd, bool) {
	switch m := msg.(type) {
	case commitMsg:
		if m.editor == e {
			return e.commit(m.cats, m.follow), true
		}
	case mergeMsg:
		if m.editor == e {
			return e.merged(m), true
		}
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
// A category swaps with its neighbour; a status moves within its
// category, or past its edge into the neighbouring category.
func (e *Editor) move(r row, step int) tea.Cmd {
	cats := e.cats()
	switch r.kind {
	case categoryRow:
		j := r.cat + step
		if j < 0 || j >= len(cats) {
			return nil
		}
		cats[r.cat], cats[j] = cats[j], cats[r.cat]
		return e.commit(cats, followed{category: true, name: cats[j].Name})
	case statusRow:
		k := &cats[r.cat]
		s := k.Statuses[r.status]
		j := r.status + step
		switch {
		case j >= 0 && j < len(k.Statuses):
			k.Statuses[r.status], k.Statuses[j] = k.Statuses[j], k.Statuses[r.status]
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
			if e.name == nil {
				lines = append(lines, widget.Highlight("› "+text, width))
				return
			}
		}
		lines = append(lines, "  "+text)
	}
	field := func(r row, adding bool) (string, bool) {
		n := e.name
		if n == nil || n.adding != adding || n.on != r {
			return "", false
		}
		return n.field.View(fieldW), true
	}
	for i, r := range e.rows() {
		var text string
		switch r.kind {
		case categoryRow:
			text = widget.Bold.Render(e.col.Categories[r.cat].Name)
		case statusRow:
			text = "  " + widget.OptionLabel(e.col.Categories[r.cat].Statuses[r.status])
		case newCategoryRow:
			text = widget.Faint.Render("+ New category…")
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
		if i == c.cursor {
			lines = append(lines, widget.Highlight("› "+s, width))
			continue
		}
		lines = append(lines, "  "+widget.Fit(s, width-2))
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
