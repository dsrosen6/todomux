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
// [optionpicker.Picker] drawn as a list below the cell, ending in an
// entry that adds a new option. A Status cell lists the column's statuses
// under their category names (faint headings, not selectable), with no
// entry to add one.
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

// pickerWidth is the width inside the picker's frame.
const pickerWidth = 22

// view renders the picker: a framed box of lines.
func (p *picker) view() string {
	title := p.Column.Name
	if p.Naming {
		title = "New option"
	}
	lines := []string{widget.Bold.Render(widget.Fit(title, pickerWidth))}
	if p.Naming {
		lines = append(lines, p.Field.View(pickerWidth))
		return menuStyle.Render(strings.Join(lines, "\n"))
	}
	if p.Status() {
		return menuStyle.Render(strings.Join(append(lines, p.statusLines()...), "\n"))
	}
	for i, o := range p.Column.Options {
		mark := "( ) "
		if p.Multi() {
			mark = "[ ] "
		}
		if p.Chosen(o.ID) {
			mark = "(•) "
			if p.Multi() {
				mark = "[x] "
			}
		}
		lines = append(lines, p.entry(i, mark+o.Label))
	}
	lines = append(lines, p.entry(len(p.Column.Options), optionpicker.NewOption))
	return menuStyle.Render(strings.Join(lines, "\n"))
}

// statusLines are a Status picker's entries: each category's name as a
// faint heading, then its statuses.
func (p *picker) statusLines() []string {
	var lines []string
	i := 0
	for _, k := range p.Column.Categories {
		lines = append(lines, widget.Faint.Render(widget.Fit(k.Name, pickerWidth)))
		for _, s := range k.Statuses {
			mark := "( ) "
			if p.Chosen(s.ID) {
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
	if i == p.Cursor {
		return widget.Highlight(s, pickerWidth)
	}
	return widget.Fit(s, pickerWidth)
}
