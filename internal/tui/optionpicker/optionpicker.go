// Package optionpicker chooses a Select, Multi-select or Status value
// from its column's options, the same way wherever one is picked: in a
// Table cell and on the task page. It holds the choice, the cursor and
// the field that names a new option; its owner draws it and saves the
// value.
//
// For a Select or a Status, enter chooses the option under the cursor and
// space toggles it (choosing it, or clearing the value when it is the one
// chosen); either saves. For a Multi-select, space toggles options and
// enter saves the choice. esc closes without saving.
//
// The entries end in "+ New option…", which asks for a label and adds it
// to the column. A Status has no such entry: statuses are added in the
// column's status editor, which needs a category for each.
package optionpicker

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// NewOption is the entry that adds an option.
const NewOption = "+ New option…"

// Keymap stacks: choosing, and naming a new option.
var (
	contexts       = []keymap.Context{keymap.Picker, keymap.List}
	namingContexts = []keymap.Context{keymap.Editing, keymap.Picker, keymap.List}
)

// Picker is an open option picker.
type Picker struct {
	// Column is the column, as last loaded.
	Column todo.Column
	// Cursor is the entry under the cursor: an index into Options, or
	// one past them on NewOption.
	Cursor int
	// Naming is set while a new option's label is typed in Field.
	Naming bool
	Field  textfield.Field

	// chosen is the choice so far. It may hold options deleted
	// meanwhile, which Value leaves out.
	chosen []todo.OptionID
	// busy is set while a new option is saved.
	busy bool
}

// An Outcome is what an action did, and so what the owner does next.
type Outcome int

const (
	// Unhandled means the picker has no use for the action.
	Unhandled Outcome = iota
	// Open means the picker stays open.
	Open
	// Save means the owner closes the picker and saves its Value.
	Save
	// Close means the owner closes the picker, saving nothing.
	Close
)

// AddedMsg reports the end of adding an option: pass it to the open
// picker's [Picker.Added], and show Err if it is set.
type AddedMsg struct {
	Err    error
	picker *Picker
	column todo.Column // as it now is
	label  string
}

// New returns a picker on column c, whose value is v (nil when empty),
// with the cursor on the first option chosen.
func New(c todo.Column, v todo.Value) *Picker {
	p := &Picker{Column: c}
	switch v := v.(type) {
	case todo.Select:
		p.chosen = []todo.OptionID{todo.OptionID(v)}
	case todo.Status:
		p.chosen = []todo.OptionID{todo.OptionID(v)}
	case todo.MultiSelect:
		p.chosen = slices.Clone(v)
	}
	if len(p.chosen) > 0 {
		p.Cursor = max(0, p.index(p.chosen[0]))
	}
	return p
}

// Multi reports whether several options can be chosen.
func (p *Picker) Multi() bool { return p.Column.Type == todo.TypeMultiSelect }

// Status reports whether the options are a Status column's statuses.
func (p *Picker) Status() bool { return p.Column.Type == todo.TypeStatus }

// Options are the options to choose from: the column's, or its statuses
// in order.
func (p *Picker) Options() []todo.Option {
	if p.Status() {
		return p.Column.Statuses()
	}
	return p.Column.Options
}

// Chosen reports whether option id is in the choice.
func (p *Picker) Chosen(id todo.OptionID) bool { return slices.Contains(p.chosen, id) }

// Value is the choice as a value, in option order; nil when nothing is
// chosen.
func (p *Picker) Value() todo.Value {
	var ids []todo.OptionID
	for _, o := range p.Options() {
		if p.Chosen(o.ID) {
			ids = append(ids, o.ID)
		}
	}
	switch {
	case len(ids) == 0:
		return nil
	case p.Multi():
		return todo.MultiSelect(ids)
	case p.Status():
		return todo.Status(ids[0])
	}
	return todo.Select(ids[0])
}

// Contexts returns the picker's keymap contexts. While a new option is
// named, keys they leave unbound go to [Picker.Key].
func (p *Picker) Contexts() []keymap.Context {
	if p.Naming {
		return namingContexts
	}
	return contexts
}

// Hints lists the actions worth showing in the footer now.
func (p *Picker) Hints() []keymap.Action {
	switch {
	case p.Naming:
		return []keymap.Action{keymap.SaveEdit, keymap.CancelEdit}
	case p.Multi():
		return []keymap.Action{keymap.ToggleItem, keymap.Select, keymap.Cancel}
	}
	return []keymap.Action{keymap.Select, keymap.ToggleItem, keymap.Cancel}
}

// Key applies a key to the new option's label, if one is being typed.
func (p *Picker) Key(msg tea.KeyPressMsg) {
	if p.Naming {
		p.Field.Key(msg)
	}
}

// Paste pastes s into the new option's label, if one is being typed.
func (p *Picker) Paste(s string) {
	if p.Naming {
		p.Field.Paste(s)
	}
}

// Action handles an action, moving the cursor count entries at a time.
// The command, if any, adds an option and ends in an [AddedMsg].
func (p *Picker) Action(env widget.Env, a keymap.Action, count int) (tea.Cmd, Outcome) {
	if p.Naming {
		switch a {
		case keymap.SaveEdit, keymap.SaveEditNext:
			return p.add(env)
		case keymap.CancelEdit:
			p.Naming = false
		case keymap.DeleteWord:
			p.Field.DeleteWord()
		default:
			return nil, Unhandled
		}
		return nil, Open
	}
	steps := max(1, count)
	switch a {
	case keymap.CursorUp:
		p.Cursor = max(0, p.Cursor-steps)
	case keymap.CursorDown:
		p.Cursor = max(0, min(p.size()-1, p.Cursor+steps))
	case keymap.CursorTop:
		p.Cursor = 0
	case keymap.CursorBottom:
		p.Cursor = max(0, p.size()-1)
	case keymap.Select, keymap.ToggleItem:
		return nil, p.pick(a == keymap.ToggleItem)
	case keymap.Cancel:
		return nil, Close
	default:
		return nil, Unhandled
	}
	return nil, Open
}

// pick acts on the entry under the cursor: toggling it, or choosing it.
func (p *Picker) pick(toggle bool) Outcome {
	switch {
	case p.busy, p.Cursor >= p.size():
		return Open
	case p.onNew():
		p.Naming, p.Field = true, textfield.Field{}
		return Open
	case p.Multi() && !toggle:
		return Save
	}
	id := p.Options()[p.Cursor].ID
	if toggle && p.Chosen(id) {
		p.chosen = slices.DeleteFunc(p.chosen, func(c todo.OptionID) bool { return c == id })
	} else {
		p.choose(id)
	}
	if p.Multi() {
		return Open
	}
	return Save
}

// choose puts option id in the choice, in place of any other unless
// several can be chosen.
func (p *Picker) choose(id todo.OptionID) {
	switch {
	case !p.Multi():
		p.chosen = []todo.OptionID{id}
	case !p.Chosen(id):
		p.chosen = append(p.chosen, id)
	}
}

// add adds the typed label as a new option of the column. A label the
// column already has is chosen instead; a blank one leaves the field
// open.
func (p *Picker) add(env widget.Env) (tea.Cmd, Outcome) {
	label := strings.TrimSpace(p.Field.Value())
	if label == "" || p.busy {
		return nil, Open
	}
	if i := labelled(p.Column, label); i >= 0 {
		return nil, p.named(i)
	}
	p.busy = true
	col := p.Column
	return func() tea.Msg {
		c, err := addOption(env, col, label)
		return AddedMsg{Err: err, picker: p, column: c, label: label}
	}, Open
}

// addOption adds an option to column col as the service has it now, so
// that a change made elsewhere meanwhile isn't undone, and returns the
// column. It changes nothing if the column has the label by now.
func addOption(env widget.Env, col todo.Column, label string) (todo.Column, error) {
	columns, err := env.Service.ListColumns(env.Ctx, col.CollectionID)
	if err != nil {
		return todo.Column{}, err
	}
	i := slices.IndexFunc(columns, func(c todo.Column) bool { return c.ID == col.ID })
	if i < 0 {
		return todo.Column{}, fmt.Errorf("column %q: %w", col.Name, todo.ErrNotFound)
	}
	c := columns[i]
	if labelled(c, label) >= 0 {
		return c, nil
	}
	c.Options = append(slices.Clone(c.Options), todo.Option{Label: label})
	return env.Service.UpdateColumn(env.Ctx, c)
}

// Added handles the end of adding an option: the new option is chosen.
// On failure the field stays open as typed. A result for another picker,
// closed since, is ignored.
func (p *Picker) Added(msg AddedMsg) Outcome {
	if msg.picker != p {
		return Open
	}
	p.busy = false
	if msg.Err != nil {
		return Open
	}
	// A reload may have brought the option already, and later changes.
	if labelled(p.Column, msg.label) < 0 {
		p.Column = msg.column
	}
	i := labelled(p.Column, msg.label)
	if i < 0 {
		return Open
	}
	return p.named(i)
}

// named chooses option i after its label was typed: a Select is saved; a
// Multi-select takes it into the choice and stays open.
func (p *Picker) named(i int) Outcome {
	p.Naming, p.Cursor = false, i
	p.choose(p.Column.Options[i].ID)
	if p.Multi() {
		return Open
	}
	return Save
}

// Reload keeps the picker in step with its column as it now is, c, the
// cursor staying on its entry. It reports false when the column has
// changed type, and the picker should close.
func (p *Picker) Reload(c todo.Column) bool {
	if c.Type != p.Column.Type {
		return false
	}
	onNew := p.onNew()
	var at todo.OptionID
	if opts := p.Options(); p.Cursor < len(opts) {
		at = opts[p.Cursor].ID
	}
	p.Column = c
	if i := p.index(at); i >= 0 {
		p.Cursor = i
	} else if onNew {
		p.Cursor = p.size() - 1
	}
	p.Cursor = max(0, min(p.Cursor, p.size()-1))
	return true
}

// size is the number of entries: the options and NewOption (but for a
// Status).
func (p *Picker) size() int {
	n := len(p.Options())
	if p.Status() {
		return n
	}
	return n + 1
}

// onNew reports whether the cursor is on NewOption.
func (p *Picker) onNew() bool { return !p.Status() && p.Cursor == len(p.Column.Options) }

// index returns the position of option id, or -1.
func (p *Picker) index(id todo.OptionID) int {
	return slices.IndexFunc(p.Options(), func(o todo.Option) bool { return o.ID == id })
}

// labelled returns the position of column c's option labelled label,
// ignoring case, or -1.
func labelled(c todo.Column, label string) int {
	return slices.IndexFunc(c.Options, func(o todo.Option) bool { return strings.EqualFold(o.Label, label) })
}
