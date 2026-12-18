package taskpage

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/optionpicker"
	"github.com/dsrosen6/todomux/internal/tui/values"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// pickAction handles an action while the picker is open under the field
// under the cursor.
func (m *Model) pickAction(a keymap.Action, count int) (tea.Cmd, bool) {
	switch a {
	case keymap.CursorPageUp:
		a = keymap.CursorTop
	case keymap.CursorPageDown:
		a = keymap.CursorBottom
	}
	cmd, outcome := m.pick.Action(m.env, a, count)
	switch outcome {
	case optionpicker.Unhandled:
		return nil, false
	case optionpicker.Save:
		return m.savePick(), true
	case optionpicker.Close:
		m.pick = nil
	}
	return cmd, true
}

// savePick closes the picker and stores its choice, if it changed.
func (m *Model) savePick() tea.Cmd {
	p := m.pick
	m.pick = nil
	return m.patch(values.Patch(p.Column.ID, p.Value()))
}

// optionAdded handles the end of adding an option from a picker.
func (m *Model) optionAdded(msg optionpicker.AddedMsg) tea.Cmd {
	if msg.Err != nil {
		if m.pick != nil {
			m.pick.Added(msg)
		}
		return widget.ErrorCmd(msg.Err)
	}
	if m.pick == nil {
		return nil
	}
	outcome := m.pick.Added(msg)
	// The page names the new option before its columns are next loaded.
	if i := slices.IndexFunc(m.columns, func(c todo.Column) bool { return c.ID == m.pick.Column.ID }); i >= 0 {
		m.columns[i] = m.pick.Column
	}
	m.viewport.Follow()
	if outcome == optionpicker.Save {
		return m.savePick()
	}
	return nil
}

// pickerLines renders picker p's entries width cells wide, marking those
// chosen, and returns the line the cursor is on. A Status's statuses come
// under faint category headings. A new option is named in place of the
// entry that adds one.
func pickerLines(p *optionpicker.Picker, width int) ([]string, int) {
	var lines []string
	cursor := 0
	// add adds entry i, marked when the cursor is on it.
	add := func(i int, indent, s string) {
		if i != p.Cursor {
			lines = append(lines, widget.Fit(indent+"  "+s, width))
			return
		}
		cursor = len(lines)
		lines = append(lines, widget.Highlight(indent+"› "+s, width))
	}
	option := func(o todo.Option) string {
		if p.Chosen(o.ID) {
			return widget.Accent.Render("✓ ") + o.Label
		}
		return "  " + o.Label
	}
	if !p.Status() {
		for i, o := range p.Column.Options {
			add(i, "", option(o))
		}
		if p.Naming {
			return append(lines, "› + "+p.Field.View(width-4)), len(lines)
		}
		add(len(p.Column.Options), "", optionpicker.NewOption)
		return lines, cursor
	}
	i := 0
	for _, k := range p.Column.Categories {
		lines = append(lines, widget.Faint.Render(widget.Fit(k.Name, width)))
		for _, s := range k.Statuses {
			add(i, "  ", option(s))
			i++
		}
	}
	if i == 0 {
		lines = append(lines, widget.Faint.Render(widget.Fit("No statuses yet", width)))
	}
	return lines, cursor
}
