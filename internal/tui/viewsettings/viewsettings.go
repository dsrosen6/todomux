// Package viewsettings is the View settings overlay: a form for one view,
// opened with `v` from any widget showing it. It renames the view, changes
// its type and its sources, says how many widgets on how many canvases
// show it, and duplicates or deletes it.
//
// Every change is saved at once, so every widget showing the view follows
// it. The form is a list of sections (see [Model.sections]); each section
// is a method returning its rows, and each row carries out the actions
// pressed on it. Filter, Sort, Number settings and Columns are later
// sections.
package viewsettings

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

// Keymap stacks, without Global: browsing the form, and typing in one of
// its text fields.
var (
	contexts        = []keymap.Context{keymap.ViewForm, keymap.List}
	editingContexts = []keymap.Context{keymap.Editing, keymap.ViewForm, keymap.List}
)

// viewTypes are the view types in the order the Type row cycles through.
var viewTypes = []todo.ViewType{todo.ViewChecklist, todo.ViewTable, todo.ViewNumber}

// labelWidth is the width of the label column, padding included.
const labelWidth = 10

// Model is the View settings overlay for one view.
type Model struct {
	env widget.Env
	id  todo.ViewID

	view        todo.View
	collections []todo.Collection
	canvases    []todo.Canvas
	loaded      bool

	// cursor is the index of the row under the cursor among the rows
	// that take actions. offset is the first line shown, as last drawn.
	cursor, offset int

	// edit is the open text field, if any.
	edit *editor
}

// editor is a text field open in the form. done is called with the text
// when it is saved.
type editor struct {
	field textfield.Field
	done  func(text string) tea.Cmd
}

// A row is one line of the form.
type row struct {
	// label is shown in the label column, "" under a section's first row.
	label string
	// value is the rest of the line.
	value string
	// act carries out an action with the cursor on the row, reporting
	// whether it handled it. It is nil for a line the cursor skips, such
	// as a note.
	act func(a keymap.Action) (tea.Cmd, bool)
	// hints are the actions the row takes, for the status bar.
	hints []keymap.Action
}

// New returns View settings for the view with the given ID. It loads in
// Init.
func New(env widget.Env, id todo.ViewID) *Model {
	return &Model{env: env, id: id}
}

// loadedMsg carries everything the form shows.
type loadedMsg struct {
	view        todo.View
	collections []todo.Collection
	canvases    []todo.Canvas
}

// savedMsg reports the end of a change to the view.
type savedMsg struct {
	err error
}

// Init loads the view, the collections it may draw from, and the canvases
// that may show it.
func (m *Model) Init() tea.Cmd {
	env, id := m.env, m.id
	return func() tea.Msg {
		v, err := env.Service.GetView(env.Ctx, id)
		if errors.Is(err, todo.ErrNotFound) {
			return widget.CloseMsg{} // deleted meanwhile
		}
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
		return loadedMsg{view: v, collections: collections, canvases: canvases}
	}
}

// Contexts returns the overlay's keymap contexts.
func (m *Model) Contexts() []keymap.Context {
	if m.edit != nil {
		return editingContexts
	}
	return contexts
}

// Title is the overlay's title.
func (m *Model) Title() string { return "View settings" }

// sections returns the form's sections, in order. A section is a method
// returning its rows; a blank line separates sections.
func (m *Model) sections() [][]row {
	return [][]row{
		m.general(),
		m.sources(),
		// Later sections go here, each a method like sources:
		//   Filter (ticket 15), Sort (ticket 17), Number settings for
		//   Number views (ticket 14) and Columns (ticket 12).
		m.usage(),
		m.manage(),
	}
}

// general is the Name and Type rows.
func (m *Model) general() []row {
	name := row{label: "Name", value: m.view.Name, hints: []keymap.Action{keymap.Select}}
	name.act = func(a keymap.Action) (tea.Cmd, bool) {
		if a != keymap.Select {
			return nil, false
		}
		m.edit = &editor{field: textfield.New(m.view.Name), done: m.rename}
		return nil, true
	}
	typ := row{label: "Type", value: widget.TypeName(m.view.Type), hints: []keymap.Action{keymap.ToggleItem}}
	typ.act = func(a keymap.Action) (tea.Cmd, bool) {
		if a != keymap.Select && a != keymap.ToggleItem {
			return nil, false
		}
		v := m.view
		i := slices.Index(viewTypes, v.Type)
		v.Type = viewTypes[(i+1)%len(viewTypes)]
		return m.save(v), true
	}
	return []row{name, typ}
}

// rename saves a new name. A blank name keeps the field open; an
// unchanged one just closes it.
func (m *Model) rename(text string) tea.Cmd {
	name := strings.TrimSpace(text)
	if name == "" {
		return nil
	}
	m.edit = nil
	if name == m.view.Name {
		return nil
	}
	v := m.view
	v.Name = name
	return m.save(v)
}

// sources lists every collection with a box ticked for the view's sources.
// The last source can't be removed: the view would have none.
func (m *Model) sources() []row {
	rows := make([]row, 0, len(m.collections))
	for i, c := range m.collections {
		r := row{value: "[ ] " + c.Name, hints: []keymap.Action{keymap.ToggleItem}}
		if i == 0 {
			r.label = "Sources"
		}
		if slices.Contains(m.view.Sources, c.ID) {
			r.value = "[x] " + c.Name
		}
		r.act = func(a keymap.Action) (tea.Cmd, bool) {
			if a != keymap.Select && a != keymap.ToggleItem {
				return nil, false
			}
			return m.toggleSource(c.ID), true
		}
		rows = append(rows, r)
	}
	return rows
}

// toggleSource adds a collection to the view's sources, at the end, or
// removes it.
func (m *Model) toggleSource(id todo.CollectionID) tea.Cmd {
	v := m.view
	i := slices.Index(v.Sources, id)
	if i < 0 {
		v.Sources = append(slices.Clone(v.Sources), id)
		return m.save(v)
	}
	if len(v.Sources) == 1 {
		return widget.ErrorCmd(errors.New("a view needs at least one source: delete the view instead"))
	}
	v.Sources = slices.Delete(slices.Clone(v.Sources), i, i+1)
	return m.save(v)
}

// usage says where the view is shown.
func (m *Model) usage() []row {
	widgets, canvases := todo.Usage(m.canvases, m.view.ID)
	note := "Not shown in any widget"
	if widgets > 0 {
		note = "Shown in " + count(widgets, "widget") + " on " + count(canvases, "canvas")
	}
	return []row{{value: widget.Faint.Render(note)}}
}

// manage is Duplicate view and Delete view….
func (m *Model) manage() []row {
	dup := row{value: "Duplicate view", hints: []keymap.Action{keymap.Select}}
	dup.act = func(a keymap.Action) (tea.Cmd, bool) {
		if a != keymap.Select {
			return nil, false
		}
		return m.duplicate(), true
	}
	del := row{value: "Delete view…", hints: []keymap.Action{keymap.Select}}
	del.act = func(a keymap.Action) (tea.Cmd, bool) {
		if a != keymap.Select {
			return nil, false
		}
		return m.askDelete(), true
	}
	return []row{dup, del}
}

// duplicatedMsg carries the copy Duplicate view made.
type duplicatedMsg struct {
	view todo.View
}

// duplicate copies the view. The widget the overlay was opened from then
// shows the copy, and the form edits it: the original is left as it is
// everywhere else.
func (m *Model) duplicate() tea.Cmd {
	env, id := m.env, m.view.ID
	return func() tea.Msg {
		v, err := env.Service.DuplicateView(env.Ctx, id)
		if err != nil {
			return widget.ErrorMsg{Err: err}
		}
		return duplicatedMsg{view: v}
	}
}

// askDelete asks before deleting the view, saying how many widgets that
// empties.
func (m *Model) askDelete() tea.Cmd {
	widgets, canvases := todo.Usage(m.canvases, m.view.ID)
	prompt := fmt.Sprintf("Delete view %q?", m.view.Name)
	if widgets > 0 {
		prompt += fmt.Sprintf(" %s on %s will be emptied.", count(widgets, "widget"), count(canvases, "canvas"))
	}
	env, id := m.env, m.view.ID
	return widget.Confirm(prompt, func() tea.Msg {
		if err := env.Service.DeleteView(env.Ctx, id); err != nil {
			return widget.ErrorMsg{Err: err}
		}
		return widget.CloseMsg{}
	})
}

// save stores v as the view. The form shows it at once; if the save fails,
// the error shows and the form reloads.
func (m *Model) save(v todo.View) tea.Cmd {
	m.view = v
	env := m.env
	return func() tea.Msg {
		_, err := env.Service.SaveView(env.Ctx, v)
		return savedMsg{err: err}
	}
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

// active returns the rows that take actions, in order.
func (m *Model) active() []row {
	var out []row
	for _, sec := range m.sections() {
		for _, r := range sec {
			if r.act != nil {
				out = append(out, r)
			}
		}
	}
	return out
}

// Action handles an action: the row under the cursor gets it first, then
// the form moves the cursor. Cancel is left to the canvas, which closes
// the overlay.
func (m *Model) Action(a keymap.Action, count int) (tea.Cmd, bool) {
	if m.edit != nil {
		return m.editAction(a)
	}
	if !m.loaded {
		return nil, false
	}
	rows := m.active()
	if m.cursor < len(rows) {
		if cmd, ok := rows[m.cursor].act(a); ok {
			return cmd, true
		}
	}
	steps := max(1, count)
	switch a {
	case keymap.CursorUp:
		m.moveTo(m.cursor-steps, len(rows))
	case keymap.CursorDown:
		m.moveTo(m.cursor+steps, len(rows))
	case keymap.CursorTop, keymap.CursorPageUp:
		m.moveTo(0, len(rows))
	case keymap.CursorBottom, keymap.CursorPageDown:
		m.moveTo(len(rows)-1, len(rows))
	default:
		return nil, false
	}
	return nil, true
}

func (m *Model) moveTo(i, n int) {
	m.cursor = max(0, min(i, n-1))
}

// editAction handles an action while a text field is open.
func (m *Model) editAction(a keymap.Action) (tea.Cmd, bool) {
	switch a {
	case keymap.SaveEdit, keymap.SaveEditNext:
		return m.edit.done(m.edit.field.Value()), true
	case keymap.CancelEdit:
		m.edit = nil
	case keymap.DeleteWord:
		m.edit.field.DeleteWord()
	default:
		return nil, false
	}
	return nil, true
}

// Text types into the open text field.
func (m *Model) Text(msg tea.KeyPressMsg) tea.Cmd {
	if m.edit != nil {
		m.edit.field.Key(msg)
	}
	return nil
}

// Update handles the form's own results and service events.
func (m *Model) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case loadedMsg:
		m.view, m.collections, m.canvases, m.loaded = msg.view, msg.collections, msg.canvases, true
		m.moveTo(m.cursor, len(m.active()))
	case savedMsg:
		if msg.err != nil {
			return tea.Batch(widget.ErrorCmd(msg.err), m.Init())
		}
	case duplicatedMsg:
		m.id, m.view, m.edit = msg.view.ID, msg.view, nil
		return func() tea.Msg { return widget.AssignViewMsg{View: msg.view} }
	case todo.Event:
		switch {
		case msg.Kind == todo.ViewDeleted && msg.ViewID == m.id:
			return widget.Close
		case msg.Kind == todo.TaskCreated, msg.Kind == todo.TaskUpdated, msg.Kind == todo.TaskDeleted:
			// The form doesn't show tasks.
		default:
			return m.Init()
		}
	case tea.PasteMsg:
		if m.edit != nil {
			m.edit.field.Paste(msg.Content)
		}
	}
	return nil
}

// Hints lists the actions of the row under the cursor, then Cancel.
func (m *Model) Hints() []keymap.Action {
	if m.edit != nil {
		return []keymap.Action{keymap.SaveEdit, keymap.CancelEdit}
	}
	var hints []keymap.Action
	if rows := m.active(); m.cursor < len(rows) {
		hints = rows[m.cursor].hints
	}
	return append(slices.Clone(hints), keymap.Cancel)
}

// View renders the form, scrolled so that the cursor row shows.
func (m *Model) View(width, maxHeight int) string {
	if !m.loaded {
		return widget.Block([]string{widget.Faint.Render("Loading…")}, width, 1)
	}
	var lines []string
	cursorLine, n := 0, 0
	for i, sec := range m.sections() {
		if len(sec) == 0 {
			continue
		}
		if i > 0 {
			lines = append(lines, "")
		}
		for _, r := range sec {
			cursor := r.act != nil && n == m.cursor
			if cursor {
				cursorLine = len(lines)
			}
			if r.act != nil {
				n++
			}
			lines = append(lines, m.line(r, cursor, width))
		}
	}

	height := min(len(lines), max(1, maxHeight))
	m.offset = max(0, min(m.offset, len(lines)-height))
	if cursorLine < m.offset {
		m.offset = cursorLine
	} else if cursorLine >= m.offset+height {
		m.offset = cursorLine - height + 1
	}
	return widget.Block(lines[m.offset:m.offset+height], width, height)
}

// line renders one row: the cursor marker, the label column, then the
// value or, on the row being edited, the text field. The cursor row is
// also reversed.
func (m *Model) line(r row, cursor bool, width int) string {
	marker := "  "
	if cursor {
		marker = "› "
	}
	label := marker + r.label + strings.Repeat(" ", max(0, labelWidth-ansi.StringWidth(r.label)))
	if cursor && m.edit != nil {
		return label + m.edit.field.View(width-ansi.StringWidth(label))
	}
	if cursor {
		return widget.Cursor.Render(widget.Fit(label+ansi.Strip(r.value), width))
	}
	return label + r.value
}
