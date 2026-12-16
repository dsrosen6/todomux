package taskpage

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/values"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// picker chooses a Select, Multi-select or Status field's value from the
// column's options (a Status's statuses, under their category names),
// open under the field. As in a Table cell's picker, enter chooses a
// Select's option or a status and space toggles it (clearing the field
// when it is the one chosen); a Multi-select's options are toggled with
// space and saved with enter. esc closes it without saving.
type picker struct {
	col    todo.Column
	chosen []todo.OptionID
	cursor int
}

// choices are column c's options, or its statuses in order.
func choices(c todo.Column) []todo.Option {
	if c.Type == todo.TypeStatus {
		return c.Statuses()
	}
	return c.Options
}

// newPicker opens a picker on column c, whose value is v.
func newPicker(c todo.Column, v todo.Value) *picker {
	p := &picker{col: c}
	switch v := v.(type) {
	case todo.Select:
		p.chosen = []todo.OptionID{todo.OptionID(v)}
	case todo.Status:
		p.chosen = []todo.OptionID{todo.OptionID(v)}
	case todo.MultiSelect:
		p.chosen = slices.Clone(v)
	}
	if len(p.chosen) > 0 {
		p.cursor = max(0, slices.IndexFunc(choices(c), func(o todo.Option) bool { return o.ID == p.chosen[0] }))
	}
	return p
}

func (p *picker) multi() bool { return p.col.Type == todo.TypeMultiSelect }

// reload keeps the picker in step with column c as it now is, dropping
// options deleted meanwhile from the choice.
func (p *picker) reload(c todo.Column) {
	p.col = c
	p.chosen = slices.DeleteFunc(p.chosen, func(id todo.OptionID) bool {
		_, ok := c.Option(id)
		return !ok
	})
	p.cursor = max(0, min(p.cursor, len(choices(c))-1))
}

// toggle flips option id in the choice. A Select or Status holds at
// most one.
func (p *picker) toggle(id todo.OptionID) {
	switch {
	case slices.Contains(p.chosen, id):
		p.chosen = slices.DeleteFunc(p.chosen, func(c todo.OptionID) bool { return c == id })
	case p.multi():
		p.chosen = append(p.chosen, id)
	default:
		p.chosen = []todo.OptionID{id}
	}
}

// value is the field's value for the choice, in option order; nil when
// nothing is chosen.
func (p *picker) value() todo.Value {
	var ids []todo.OptionID
	for _, o := range choices(p.col) {
		if slices.Contains(p.chosen, o.ID) {
			ids = append(ids, o.ID)
		}
	}
	switch {
	case len(ids) == 0:
		return nil
	case p.multi():
		return todo.MultiSelect(ids)
	case p.col.Type == todo.TypeStatus:
		return todo.Status(ids[0])
	}
	return todo.Select(ids[0])
}

// pickAction handles an action while the picker is open.
func (m *Model) pickAction(a keymap.Action, count int) (tea.Cmd, bool) {
	p := m.pick
	opts := choices(p.col)
	steps := max(1, count)
	switch a {
	case keymap.CursorUp:
		p.cursor = max(0, p.cursor-steps)
	case keymap.CursorDown:
		p.cursor = min(len(opts)-1, p.cursor+steps)
	case keymap.CursorTop, keymap.CursorPageUp:
		p.cursor = 0
	case keymap.CursorBottom, keymap.CursorPageDown:
		p.cursor = len(opts) - 1
	case keymap.Cancel:
		m.pick = nil
	case keymap.Select, keymap.ToggleItem:
		if p.cursor < 0 || p.cursor >= len(opts) {
			m.pick = nil // its options have all gone
			return nil, true
		}
		id := opts[p.cursor].ID
		switch {
		case p.multi() && a == keymap.ToggleItem:
			p.toggle(id)
			return nil, true
		case !p.multi() && a == keymap.Select:
			p.chosen = nil // enter always chooses
			p.toggle(id)
		case !p.multi():
			p.toggle(id)
		}
		m.pick = nil
		return m.patch(values.Patch(p.col.ID, p.value())), true
	default:
		return nil, false
	}
	return nil, true
}

// view renders the picker's entries width cells wide, marking those
// chosen, and returns the line the cursor is on. A Status's statuses come
// under faint category headings.
func (p *picker) view(width int) ([]string, int) {
	entry := func(i int, o todo.Option, indent string) string {
		mark := "  "
		if slices.Contains(p.chosen, o.ID) {
			mark = widget.Accent.Render("✓ ")
		}
		if i == p.cursor {
			return widget.Highlight(indent+"› "+mark+o.Label, width)
		}
		return widget.Fit(indent+"  "+mark+o.Label, width)
	}
	var lines []string
	cursor := 0
	if p.col.Type != todo.TypeStatus {
		for i, o := range p.col.Options {
			if i == p.cursor {
				cursor = len(lines)
			}
			lines = append(lines, entry(i, o, ""))
		}
		return lines, cursor
	}
	i := 0
	for _, k := range p.col.Categories {
		lines = append(lines, widget.Faint.Render(widget.Fit(k.Name, width)))
		for _, s := range k.Statuses {
			if i == p.cursor {
				cursor = len(lines)
			}
			lines = append(lines, entry(i, s, "  "))
			i++
		}
	}
	return lines, cursor
}
