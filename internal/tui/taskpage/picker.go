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
	cmd, outcome := m.pick.Action(m.env, a, count, m.viewport.RowsShown())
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
	return m.patch(values.Patch(p.Column.ID, p.Value()), nil)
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

// pickerLines renders picker p width cells wide: its filter line, then its
// entries, marking those chosen. It also returns the lines the cursor stops
// on, and the one it is on. A new option is named in place of the entry that
// adds one.
func pickerLines(p *optionpicker.Picker, width int) (lines []string, stops []int, cursor int) {
	lines = []string{"  " + p.FilterLine(width-2)}
	list := p.Lines(width - 2)
	for _, i := range optionpicker.Stops(list) {
		stops = append(stops, len(lines)+i)
	}
	for _, l := range list {
		if l.Cursor {
			cursor = len(lines)
		}
		if l.Kind == optionpicker.AddLine && p.Naming {
			lines = append(lines, "› + "+p.Field.View(width-4))
			continue
		}
		lines = append(lines, pickerLine(l, p.Status(), width))
	}
	return lines, stops, cursor
}

// pickerLine draws one line of a picker's list, a Status's statuses
// indented under their categories.
func pickerLine(l optionpicker.Line, status bool, width int) string {
	s, indent := l.Text, ""
	switch l.Kind {
	case optionpicker.CategoryLine, optionpicker.NoteLine, optionpicker.BlankLine:
		return widget.Faint.Render(widget.Fit(s, width))
	case optionpicker.OptionLine:
		s = widget.OptionLook(l.Color).Render(s)
		if l.Chosen {
			s = widget.Accent.Render("✓ ") + s
		} else {
			s = "  " + s
		}
		if status {
			indent = "  "
		}
	}
	if l.Cursor {
		return widget.Highlight(indent+"› "+s, width)
	}
	return widget.Fit(indent+"  "+s, width)
}
