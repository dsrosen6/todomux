package table

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/optionpicker"
	"github.com/dsrosen6/todomux/internal/tui/values"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// picker edits a Select, Multi-select or Status cell: an
// [optionpicker.Picker] drawn as a list below the cell.
type picker struct {
	*optionpicker.Picker
	task todo.TaskID
	col  int // index into columns
	key  key // the column's key, to find it again after a reload
}

// newPicker opens a picker on column col (c) of task t.
func newPicker(c column, col int, t todo.Task) *picker {
	mem := c.custom.Column
	return &picker{Picker: optionpicker.New(mem, t.Values[mem.ID]), task: t.ID, col: col, key: c.key()}
}

// pickerAction handles an action while the picker is open.
func (m *Model) pickerAction(a keymap.Action) (tea.Cmd, bool) {
	cmd, outcome := m.picker.Action(m.env, a, 1)
	switch outcome {
	case optionpicker.Unhandled:
		return nil, false
	case optionpicker.Save:
		return m.savePick(), true
	case optionpicker.Close:
		m.picker = nil
	}
	return cmd, true
}

// savePick closes the picker and stores its choice, if it changed.
func (m *Model) savePick() tea.Cmd {
	p := m.picker
	m.picker = nil
	i := m.index(p.task)
	if i < 0 {
		return nil
	}
	patch := values.Patch(p.Column.ID, p.Value())
	if !values.Changes(m.tasks[i], patch) {
		return nil
	}
	return m.patch(p.task, patch)
}

// optionAdded handles the end of adding an option from a picker.
func (m *Model) optionAdded(msg optionpicker.AddedMsg) tea.Cmd {
	if m.picker != nil && m.picker.Added(msg) == optionpicker.Save {
		return m.savePick()
	}
	if msg.Err != nil {
		return widget.ErrorCmd(msg.Err)
	}
	return nil
}

// reloadPicker keeps the picker in step with a fresh result: it closes if
// its task or column has gone, or the column has changed type.
func (m *Model) reloadPicker() {
	p := m.picker
	i, col := m.index(p.task), m.columnIndex(p.key)
	if i < 0 || col < 0 || !p.Reload(m.columns[col].custom.Column) {
		m.picker = nil
		return
	}
	p.col = col
}

// pickerWidth is the most the picker takes inside its frame.
const pickerWidth = 28

// view renders the picker in a body width cells wide: a framed box of
// lines, the filter line under the title.
func (p *picker) view(width int) string {
	width = max(1, min(pickerWidth, width-menuStyle.GetHorizontalFrameSize()))
	title := func(s string) string { return widget.Bold.Render(widget.Fit(s, width)) }
	if p.Naming {
		return menuStyle.Render(title("New option") + "\n" + p.Field.View(width))
	}
	lines := []string{title(p.Column.Name), p.FilterLine(width)}
	for _, l := range p.Lines(width) {
		lines = append(lines, p.line(l, width))
	}
	return menuStyle.Render(strings.Join(lines, "\n"))
}

// line draws one line of the list.
func (p *picker) line(l optionpicker.Line, width int) string {
	s := l.Text
	switch l.Kind {
	case optionpicker.CategoryLine, optionpicker.NoteLine:
		return widget.Faint.Render(widget.Fit(s, width))
	case optionpicker.OptionLine:
		s = p.mark(l.Chosen) + s
		if p.Status() {
			s = "  " + s
		}
	}
	if l.Cursor {
		return widget.Highlight(s, width)
	}
	return widget.Fit(s, width)
}

// mark is the box before an option: a check box when several can be
// chosen, else a radio button.
func (p *picker) mark(chosen bool) string {
	switch {
	case p.Multi() && chosen:
		return "[x] "
	case p.Multi():
		return "[ ] "
	case chosen:
		return "(•) "
	}
	return "( ) "
}
