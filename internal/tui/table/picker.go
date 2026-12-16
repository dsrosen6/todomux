package table

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/values"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// picker edits a Select, Multi-select or Status cell: a list of the
// column's options, drawn below the cell, ending in an entry that adds a
// new one. A Status cell lists the column's statuses under their category
// names (faint headings, not selectable), with no entry to add one:
// statuses are added in the column's status editor, which needs a
// category for each.
//
// For a Select, enter chooses the option under the cursor and space
// toggles it (choosing it, or clearing the cell if it is the one chosen);
// either closes the picker. A Status works like a Select. For a Multi-select, space toggles options and
// enter saves the choice. esc closes without saving.
type picker struct {
	task todo.TaskID
	col  int // index into columns
	key  key // the column's key, to find it again after a reload
	// member is the column, as last loaded.
	member todo.Column
	multi  bool
	status bool
	// chosen is the choice so far.
	chosen []todo.OptionID
	cursor int
	// naming is set while typing a new option's label.
	naming bool
	field  textfield.Field
	// busy is set while a new option is saved.
	busy bool
}

// Keymap stacks for the picker, above Canvas and Global.
var (
	pickerContexts       = []keymap.Context{keymap.Picker, keymap.List}
	pickerNamingContexts = []keymap.Context{keymap.Editing, keymap.Picker, keymap.List}
)

// newPicker opens a picker on column col (c) of task t.
func newPicker(c column, col int, t todo.Task) *picker {
	mem := c.custom.Column
	p := &picker{task: t.ID, col: col, key: c.key(), member: mem,
		multi: c.custom.Type == todo.TypeMultiSelect, status: c.custom.Type == todo.TypeStatus}
	switch v := t.Values[mem.ID].(type) {
	case todo.Select:
		p.chosen = []todo.OptionID{todo.OptionID(v)}
	case todo.Status:
		p.chosen = []todo.OptionID{todo.OptionID(v)}
	case todo.MultiSelect:
		p.chosen = slices.Clone(v)
	}
	if len(p.chosen) > 0 {
		p.cursor = max(0, slices.IndexFunc(p.options(), func(o todo.Option) bool { return o.ID == p.chosen[0] }))
	}
	return p
}

func (p *picker) contexts() []keymap.Context {
	if p.naming {
		return pickerNamingContexts
	}
	return pickerContexts
}

func (p *picker) hints() []keymap.Action {
	switch {
	case p.naming:
		return []keymap.Action{keymap.SaveEdit, keymap.CancelEdit}
	case p.multi:
		return []keymap.Action{keymap.ToggleItem, keymap.Select, keymap.Cancel}
	}
	return []keymap.Action{keymap.Select, keymap.ToggleItem, keymap.Cancel}
}

// options are the entries to choose from: the column's options, or its
// statuses in order.
func (p *picker) options() []todo.Option {
	if p.status {
		return p.member.Statuses()
	}
	return p.member.Options
}

// size is the number of entries: the options and "+ New option…" (but
// for a Status).
func (p *picker) size() int {
	if p.status {
		return len(p.options())
	}
	return len(p.options()) + 1
}

// onNew reports whether the cursor is on "+ New option…".
func (p *picker) onNew() bool { return !p.status && p.cursor == len(p.options()) }

// toggle flips option id in the choice. A Select holds at most one.
func (p *picker) toggle(id todo.OptionID) {
	switch {
	case slices.Contains(p.chosen, id):
		p.chosen = slices.DeleteFunc(p.chosen, func(c todo.OptionID) bool { return c == id })
	case p.multi:
		p.chosen = append(p.chosen, id)
	default:
		p.chosen = []todo.OptionID{id}
	}
}

// value is the cell's value for the choice, in option order; nil when
// nothing is chosen.
func (p *picker) value() todo.Value {
	var ids []todo.OptionID
	for _, o := range p.options() {
		if slices.Contains(p.chosen, o.ID) {
			ids = append(ids, o.ID)
		}
	}
	switch {
	case len(ids) == 0:
		return nil
	case p.multi:
		return todo.MultiSelect(ids)
	case p.status:
		return todo.Status(ids[0])
	}
	return todo.Select(ids[0])
}

// optionAddedMsg reports the end of adding an option from the picker:
// col is the column as it now is, label the new option's.
type optionAddedMsg struct {
	col   todo.Column
	label string
	err   error
}

// pickerAction handles an action while the picker is open.
func (m *Model) pickerAction(a keymap.Action) (tea.Cmd, bool) {
	p := m.picker
	if p.naming {
		switch a {
		case keymap.SaveEdit, keymap.SaveEditNext:
			return m.addPickedOption(), true
		case keymap.CancelEdit:
			p.naming = false
		case keymap.DeleteWord:
			p.field.DeleteWord()
		default:
			return nil, false
		}
		return nil, true
	}
	switch a {
	case keymap.CursorUp:
		p.cursor = max(0, p.cursor-1)
	case keymap.CursorDown:
		p.cursor = min(p.size()-1, p.cursor+1)
	case keymap.CursorTop:
		p.cursor = 0
	case keymap.CursorBottom:
		p.cursor = max(0, p.size()-1)
	case keymap.Select, keymap.ToggleItem:
		switch {
		case p.busy, p.cursor >= p.size():
		case p.onNew():
			p.naming, p.field = true, textfield.Field{}
		case p.multi && a == keymap.ToggleItem:
			p.toggle(p.options()[p.cursor].ID)
		case p.multi:
			return m.savePick(), true
		default:
			id := p.options()[p.cursor].ID
			if a == keymap.Select {
				p.chosen = nil // enter always chooses
			}
			p.toggle(id)
			return m.savePick(), true
		}
	case keymap.Cancel:
		m.picker = nil
	default:
		return nil, false
	}
	return nil, true
}

// savePick closes the picker and stores its choice, if it changed.
func (m *Model) savePick() tea.Cmd {
	p := m.picker
	m.picker = nil
	i := m.index(p.task)
	if i < 0 {
		return nil
	}
	t := m.tasks[i]
	var patch todo.TaskPatch
	if v := p.value(); v == nil {
		patch.Clear = []todo.ColumnID{p.member.ID}
	} else {
		patch.Set = map[todo.ColumnID]todo.Value{p.member.ID: v}
	}
	if !values.Changes(t, patch) {
		return nil
	}
	return m.patch(t.ID, patch)
}

// addPickedOption adds the typed label as a new option of the column. A
// label the column already has (ignoring case) is chosen instead; a blank
// one leaves the field open.
func (m *Model) addPickedOption() tea.Cmd {
	p := m.picker
	label := strings.TrimSpace(p.field.Value())
	if label == "" || p.busy {
		return nil
	}
	if i := slices.IndexFunc(p.member.Options, func(o todo.Option) bool { return strings.EqualFold(o.Label, label) }); i >= 0 {
		p.naming, p.cursor = false, i
		return m.pickAdded(p.member.Options[i].ID)
	}
	p.busy = true
	env, col := m.env, p.member
	col.Options = append(slices.Clone(col.Options), todo.Option{Label: label})
	return func() tea.Msg {
		c, err := env.Service.UpdateColumn(env.Ctx, col)
		return optionAddedMsg{col: c, label: label, err: err}
	}
}

// optionAdded handles the end of adding an option from the picker: the
// new option is chosen. On failure the error shows and the field stays.
func (m *Model) optionAdded(msg optionAddedMsg) tea.Cmd {
	p := m.picker
	if msg.err != nil {
		if p != nil {
			p.busy = false
		}
		return widget.ErrorCmd(msg.err)
	}
	if p == nil || p.member.ID != msg.col.ID {
		return nil
	}
	p.busy, p.naming, p.member = false, false, msg.col
	i := slices.IndexFunc(p.member.Options, func(o todo.Option) bool { return strings.EqualFold(o.Label, msg.label) })
	if i < 0 {
		return nil
	}
	p.cursor = i
	return m.pickAdded(p.member.Options[i].ID)
}

// pickAdded chooses option id after it was typed in: a Select saves it
// and closes; a Multi-select adds it to the choice and stays open.
func (m *Model) pickAdded(id todo.OptionID) tea.Cmd {
	p := m.picker
	if p.multi {
		if !slices.Contains(p.chosen, id) {
			p.chosen = append(p.chosen, id)
		}
		return nil
	}
	p.chosen = []todo.OptionID{id}
	return m.savePick()
}

// reloadPicker keeps the picker in step with a fresh result: it closes if
// its task or column has gone, and otherwise takes the column's current
// options, dropping deleted ones from the choice.
func (m *Model) reloadPicker() {
	p := m.picker
	i, col := m.index(p.task), m.columnIndex(p.key)
	if i < 0 || col < 0 {
		m.picker = nil
		return
	}
	p.col = col
	mem := m.columns[col].custom.Column
	p.member = mem
	p.chosen = slices.DeleteFunc(p.chosen, func(id todo.OptionID) bool {
		_, ok := mem.Option(id)
		return !ok
	})
	p.cursor = max(0, min(p.cursor, p.size()-1))
}

// pickerWidth is the width inside the picker's frame.
const pickerWidth = 22

// view renders the picker: a framed box of lines.
func (p *picker) view() string {
	title := p.member.Name
	if p.naming {
		title = "New option"
	}
	lines := []string{widget.Bold.Render(widget.Fit(title, pickerWidth))}
	if p.naming {
		lines = append(lines, p.field.View(pickerWidth))
		return menuStyle.Render(strings.Join(lines, "\n"))
	}
	if p.status {
		return menuStyle.Render(strings.Join(append(lines, p.statusLines()...), "\n"))
	}
	for i, o := range p.member.Options {
		mark := "( ) "
		if p.multi {
			mark = "[ ] "
		}
		if slices.Contains(p.chosen, o.ID) {
			mark = "(•) "
			if p.multi {
				mark = "[x] "
			}
		}
		lines = append(lines, p.entry(i, mark+o.Label))
	}
	lines = append(lines, p.entry(len(p.member.Options), "+ New option…"))
	return menuStyle.Render(strings.Join(lines, "\n"))
}

// statusLines are a Status picker's entries: each category's name as a
// faint heading, then its statuses.
func (p *picker) statusLines() []string {
	var lines []string
	i := 0
	for _, k := range p.member.Categories {
		lines = append(lines, widget.Faint.Render(widget.Fit(k.Name, pickerWidth)))
		for _, s := range k.Statuses {
			mark := "( ) "
			if slices.Contains(p.chosen, s.ID) {
				mark = "(•) "
			}
			lines = append(lines, p.entry(i, "  "+mark+s.Label))
			i++
		}
	}
	if i == 0 {
		lines = append(lines, widget.Faint.Render(widget.Fit("No statuses yet", pickerWidth)))
	}
	return lines
}

func (p *picker) entry(i int, s string) string {
	if i == p.cursor {
		return widget.Highlight(s, pickerWidth)
	}
	return widget.Fit(s, pickerWidth)
}
