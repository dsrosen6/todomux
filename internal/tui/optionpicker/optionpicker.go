// Package optionpicker chooses a Select, Multi-select or Status value
// from its column's options, the same way wherever one is picked: in a
// Table cell and on the task page. It holds the choice, the cursor and
// the field that names a new option; its owner draws it and saves the
// value.
//
// Typing filters the options, matching as a search of tasks does
// ([search.Query]): they keep the column's order, and the cursor goes to the
// best match.
//
// With nothing typed, enter chooses a Select's or a Status's option under
// the cursor and space toggles it (choosing it, or clearing the value when
// it is the one chosen); either saves. For a Multi-select, space toggles
// options and enter saves the choice. esc closes without saving. With text
// typed, space is text, enter chooses as before but toggles a
// Multi-select's option and clears the text, and esc clears the text.
//
// The entries end in "+ New option…", which asks for a label and adds it
// to the column, or with text typed that no option is labelled,
// "+ New option "text"", which adds that. A Status has no such entry:
// statuses are added in the column's status editor, which needs a category
// for each.
package optionpicker

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/search"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// newOption is the entry that adds an option with nothing typed.
const newOption = "+ New option…"

// Keymap stacks: choosing with nothing typed, when Picker's toggle key
// isn't text; choosing with text typed; and naming a new option.
var (
	contexts       = []keymap.Context{keymap.Picker, keymap.OptionFilter}
	typedContexts  = []keymap.Context{keymap.OptionFilter}
	namingContexts = []keymap.Context{keymap.Prompt, keymap.Picker, keymap.List}
)

// Picker is an open option picker.
type Picker struct {
	// Column is the column, as last loaded.
	Column todo.Column
	// Naming is set while a new option's label is typed in Field.
	Naming bool
	Field  textfield.Field

	// filter is the text typed to filter the options; text that is only
	// spaces is dropped, so it is empty when nothing is typed.
	filter textfield.Field
	// cursor is the entry under the cursor: an index into matches, or one
	// past them on the entry that adds an option.
	cursor int
	// last is the option the cursor was last on, to go back to when the
	// text is cleared; 0 for none.
	last todo.OptionID
	// chosen is the choice so far. It may hold options the filter hides,
	// and options deleted meanwhile, which Value leaves out.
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
		p.cursor = max(0, p.index(p.chosen[0]))
	}
	p.note()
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

// typed reports whether there is text filtering the options.
func (p *Picker) typed() bool { return p.filter.Value() != "" }

// text is what is typed, as the label of a new option.
func (p *Picker) text() string { return strings.TrimSpace(p.filter.Value()) }

// matches are the options the filter leaves, in the column's order.
func (p *Picker) matches() []todo.Option {
	opts := p.Options()
	if !p.typed() {
		return opts
	}
	q := search.NewQuery(p.filter.Value())
	var out []todo.Option
	for _, o := range opts {
		if _, ok := q.Score(o.Label); ok {
			out = append(out, o)
		}
	}
	return out
}

// best returns the position among matches of the best one, the first of
// equals; with none, 0 is the entry that adds an option, if there is one.
func (p *Picker) best() int {
	q := search.NewQuery(p.filter.Value())
	at, high := 0, -1
	for i, o := range p.matches() {
		if n, _ := q.Score(o.Label); n > high {
			at, high = i, n
		}
	}
	return at
}

// Contexts returns the picker's keymap contexts. Keys they leave unbound
// go to [Picker.Key].
func (p *Picker) Contexts() []keymap.Context {
	switch {
	case p.Naming:
		return namingContexts
	case p.typed():
		return typedContexts
	}
	return contexts
}

// Hints lists the actions worth showing in the footer now.
func (p *Picker) Hints() []keymap.Action {
	switch {
	case p.Naming:
		return []keymap.Action{keymap.SaveEdit, keymap.CancelEdit}
	case p.typed() && p.size() == 0:
		return []keymap.Action{keymap.Cancel}
	case p.typed():
		return []keymap.Action{keymap.Select, keymap.Cancel}
	case p.Multi():
		return []keymap.Action{keymap.ToggleItem, keymap.Select, keymap.Cancel}
	}
	return []keymap.Action{keymap.Select, keymap.ToggleItem, keymap.Cancel}
}

// HintLabel words a hint by what its key does now, or returns "" for the
// action's own description.
func (p *Picker) HintLabel(a keymap.Action) string {
	switch {
	case p.Naming:
		return ""
	case a == keymap.Cancel && p.typed():
		return "clear text"
	case a != keymap.Select:
		return ""
	case p.onNew():
		return "new option"
	case p.Multi() && p.typed():
		return "toggle"
	case p.Multi():
		return "save"
	}
	return ""
}

// Key types a key into the filter, or into the new option's label while
// one is named.
func (p *Picker) Key(msg tea.KeyPressMsg) {
	p.edit(func(f *textfield.Field) { f.Key(msg) })
}

// Paste pastes s where [Picker.Key] types.
func (p *Picker) Paste(s string) {
	p.edit(func(f *textfield.Field) { f.Paste(s) })
}

// edit applies fn to the text being typed: the new option's label, or the
// filter. When the filter's words change, the cursor goes to the best
// match; when they go, it goes back to the option it was last on.
func (p *Picker) edit(fn func(*textfield.Field)) {
	if p.Naming {
		fn(&p.Field)
		return
	}
	before := strings.Fields(p.filter.Value())
	p.note()
	fn(&p.filter)
	now := strings.Fields(p.filter.Value())
	if len(now) == 0 {
		p.filter = textfield.Field{}
	}
	switch {
	case slices.Equal(now, before):
	case len(now) == 0:
		p.cursor = max(0, p.index(p.last))
	default:
		p.cursor = p.best()
	}
	p.cursor = max(0, min(p.cursor, p.size()-1))
}

// clear empties the filter, the cursor staying on its option.
func (p *Picker) clear() {
	p.edit(func(f *textfield.Field) { *f = textfield.Field{} })
}

// note remembers the option under the cursor, if it is on one.
func (p *Picker) note() {
	if o, ok := p.under(); ok {
		p.last = o.ID
	}
}

// under returns the option under the cursor, if it is on one.
func (p *Picker) under() (todo.Option, bool) {
	if opts := p.matches(); p.cursor < len(opts) {
		return opts[p.cursor], true
	}
	return todo.Option{}, false
}

// Action handles an action, with the count typed before it. shown is how
// many entries its owner last showed.
// The command, if any, adds an option and ends in an [AddedMsg].
func (p *Picker) Action(env widget.Env, a keymap.Action, count, shown int) (tea.Cmd, Outcome) {
	if p.Naming {
		switch a {
		case keymap.SaveEdit, keymap.SaveEditNext:
			return p.add(env, p.Field.Value())
		case keymap.CancelEdit:
			p.Naming = false
		case keymap.DeleteWord, keymap.DeleteToStart:
			p.Field.Delete(a)
		default:
			return nil, Unhandled
		}
		return nil, Open
	}
	switch a {
	case keymap.Select, keymap.ToggleItem:
		return p.pick(env, a == keymap.ToggleItem)
	case keymap.DeleteWord, keymap.DeleteToStart:
		p.edit(func(f *textfield.Field) { f.Delete(a) })
	case keymap.Cancel:
		if !p.typed() {
			return nil, Close
		}
		p.clear()
	default:
		i, ok := widget.MoveCursor(a, count, p.cursor, p.size(), shown)
		if !ok {
			return nil, Unhandled
		}
		p.cursor = i
	}
	return nil, Open
}

// Click handles a left click on line y of the body of its owner, whose list v
// is and has [Stops] set. It works while text is typed to filter the options,
// but not while a new option is named.
func (p *Picker) Click(v *widget.Viewport, y int) keymap.Action {
	if p.Naming {
		return ""
	}
	return v.Click(y, &p.cursor, keymap.Select)
}

// pick acts on the entry under the cursor: toggling it, or choosing it. A
// Multi-select's choosing saves the choice, unless text is typed: then it
// toggles the option and clears the text, for the next one.
func (p *Picker) pick(env widget.Env, toggle bool) (tea.Cmd, Outcome) {
	o, ok := p.under()
	switch {
	case p.busy:
		return nil, Open
	case p.onNew() && p.typed():
		return p.add(env, p.filter.Value())
	case p.onNew():
		p.Naming, p.Field = true, textfield.Field{}
		return nil, Open
	case !ok:
		return nil, Open
	case p.Multi() && !toggle && !p.typed():
		return nil, Save
	}
	if (toggle || p.Multi()) && p.Chosen(o.ID) {
		p.chosen = slices.DeleteFunc(p.chosen, func(c todo.OptionID) bool { return c == o.ID })
	} else {
		p.choose(o.ID)
	}
	if p.Multi() {
		p.clear()
		return nil, Open
	}
	return nil, Save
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

// add adds text as a new option of the column. A label the column already
// has is chosen instead; a blank one is refused.
func (p *Picker) add(env widget.Env, text string) (tea.Cmd, Outcome) {
	label := strings.TrimSpace(text)
	switch {
	case p.busy:
		return nil, Open
	case label == "":
		return widget.EmptyCmd("the name"), Open
	}
	if i := labelled(p.Column, label); i >= 0 {
		return nil, p.named(p.Column.Options[i])
	}
	p.busy = true
	col := p.Column
	return env.Saving(func() (tea.Msg, error) {
		c, err := addOption(env, col, label)
		return AddedMsg{Err: err, picker: p, column: c, label: label}, err
	}), Open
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
		return todo.Column{}, todo.NotFoundf("column %q isn't there anymore", col.Name)
	}
	c := columns[i]
	if labelled(c, label) >= 0 {
		return c, nil
	}
	c.Options = append(slices.Clone(c.Options), todo.Option{Label: label})
	return env.Service.UpdateColumn(env.Ctx, c)
}

// Added handles the end of adding an option: the new option is chosen. On
// failure its label stays as typed. A result for another picker, closed
// since, is ignored.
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
		p.load(msg.column)
	}
	i := labelled(p.Column, msg.label)
	if i < 0 {
		return Open
	}
	return p.named(p.Column.Options[i])
}

// named chooses option o after its label was typed: a Select is saved; a
// Multi-select takes it into the choice and stays open, its label cleared
// from the filter. Text typed there since is kept, with the cursor on its
// matches.
func (p *Picker) named(o todo.Option) Outcome {
	p.choose(o.ID)
	if !p.Multi() {
		return Save
	}
	p.Naming = false
	if strings.EqualFold(p.text(), o.Label) {
		p.filter = textfield.Field{}
	}
	if !p.typed() {
		p.cursor = max(0, p.index(o.ID))
	}
	return Open
}

// Reload keeps the picker in step with its column as it now is, c: the
// text typed stays, and the cursor stays on its entry, or goes to the best
// match when that has gone. It reports false when the column has changed
// type, and the picker should close.
func (p *Picker) Reload(c todo.Column) bool {
	if c.Type != p.Column.Type {
		return false
	}
	p.load(c)
	return true
}

// load takes c as the column: see [Picker.Reload].
func (p *Picker) load(c todo.Column) {
	o, onOption := p.under()
	onNew := p.onNew()
	p.Column = c
	i := slices.IndexFunc(p.matches(), func(m todo.Option) bool { return m.ID == o.ID })
	switch {
	case onOption && i >= 0:
		p.cursor = i
	case onNew && p.hasNew():
		p.cursor = p.size() - 1
	case p.typed():
		p.cursor = p.best()
	}
	p.cursor = max(0, min(p.cursor, p.size()-1))
}

// size is the number of entries: the options that match, and the one that
// adds an option.
func (p *Picker) size() int {
	n := len(p.matches())
	if p.hasNew() {
		n++
	}
	return n
}

// hasNew reports whether the last entry adds an option: not for a Status,
// nor when an option is labelled as typed.
func (p *Picker) hasNew() bool {
	return !p.Status() && (!p.typed() || labelled(p.Column, p.text()) < 0)
}

// onNew reports whether the cursor is on the entry that adds an option.
func (p *Picker) onNew() bool { return p.hasNew() && p.cursor == len(p.matches()) }

// index returns the position of option id among all the options, or -1.
func (p *Picker) index(id todo.OptionID) int {
	return slices.IndexFunc(p.Options(), func(o todo.Option) bool { return o.ID == id })
}

// labelled returns the position of column c's option labelled label,
// ignoring case, or -1.
func labelled(c todo.Column, label string) int {
	return slices.IndexFunc(c.Options, func(o todo.Option) bool { return strings.EqualFold(o.Label, label) })
}
