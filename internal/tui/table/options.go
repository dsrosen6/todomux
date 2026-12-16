package table

import (
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/statusedit"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// optionsSavedMsg reports the end of a change to a column's options made
// from the column menu: col is the column as it now is, and cursor where
// the menu's cursor goes.
type optionsSavedMsg struct {
	col    todo.Column
	cursor int
	err    error
}

// optionAction handles add, delete and move in the menu's option list.
// Every change is saved at once.
func (m *Model) optionAction(a keymap.Action) tea.Cmd {
	mu := m.menu
	if mu.busy {
		return nil
	}
	if a == keymap.AddItem {
		mu.cursor = len(mu.member.Options)
		return m.choose()
	}
	if mu.onNewOption() {
		return nil
	}
	opts, i := slices.Clone(mu.member.Options), mu.cursor
	switch a {
	case keymap.DeleteItem:
		o := opts[i]
		return widget.Confirm(m.deleteOptionPrompt(o), m.saveOptionsCmd(slices.Delete(opts, i, i+1), i))
	case keymap.MoveItemUp:
		if i == 0 {
			return nil
		}
		opts[i-1], opts[i] = opts[i], opts[i-1]
		return m.saveOptions(opts, i-1)
	case keymap.MoveItemDown:
		if i == len(opts)-1 {
			return nil
		}
		opts[i+1], opts[i] = opts[i], opts[i+1]
		return m.saveOptions(opts, i+1)
	}
	return nil
}

// saveOptions stores opts as the menu column's options; the cursor then
// goes to entry cursor.
func (m *Model) saveOptions(opts []todo.Option, cursor int) tea.Cmd {
	m.menu.busy = true
	return m.saveOptionsCmd(opts, cursor)
}

func (m *Model) saveOptionsCmd(opts []todo.Option, cursor int) tea.Cmd {
	env, col := m.env, m.menu.member
	col.Options = opts
	return func() tea.Msg {
		c, err := env.Service.UpdateColumn(env.Ctx, col)
		return optionsSavedMsg{col: c, cursor: cursor, err: err}
	}
}

// optionsSaved handles the end of an option change: the menu goes back to
// the option list. On failure the error shows.
func (m *Model) optionsSaved(msg optionsSavedMsg) tea.Cmd {
	mu := m.menu
	if mu != nil {
		mu.busy = false
		if mu.stage == naming && msg.err != nil {
			return widget.ErrorCmd(msg.err) // the field stays open to fix
		}
		mu.stage = options
		if msg.err == nil && mu.member.ID == msg.col.ID {
			mu.member = msg.col
		}
		mu.cursor = max(0, min(msg.cursor, mu.size()-1))
	}
	return tea.Batch(widget.ErrorCmd(msg.err), m.env.Query(m.view.ID))
}

// deleteOptionPrompt asks to delete option o of the menu's column, saying
// how many tasks lose it.
func (m *Model) deleteOptionPrompt(o todo.Option) string {
	id := m.menu.member.ID
	n := 0
	for _, t := range m.tasks {
		switch v := t.Values[id].(type) {
		case todo.Select:
			if todo.OptionID(v) == o.ID {
				n++
			}
		case todo.MultiSelect:
			if slices.Contains(v, o.ID) {
				n++
			}
		}
	}
	prompt := fmt.Sprintf("Delete option %q?", o.Label)
	switch n {
	case 0:
		return prompt
	case 1:
		return prompt + " 1 task loses it."
	}
	return fmt.Sprintf("%s %d tasks lose it.", prompt, n)
}

// toggleTime turns the menu Date column's time of day on or off. Turning
// it off cuts the times of existing dates, so it asks first when any task
// has one.
func (m *Model) toggleTime() tea.Cmd {
	mu := m.menu
	col := mu.member
	col.HasTime = !col.HasTime
	on := col.HasTime
	env := m.env
	cmd := func() tea.Msg {
		_, err := env.Service.UpdateColumn(env.Ctx, col)
		return columnSavedMsg{err: err}
	}
	m.menu = nil
	n := 0
	for _, t := range m.tasks {
		if d, ok := mu.col.custom.Value(t); ok && d.(todo.Date).HasTime {
			n++
		}
	}
	if on || n == 0 {
		return cmd
	}
	if n == 1 {
		return widget.Confirm(fmt.Sprintf("Turn off the time of day in %q? 1 task loses its time.", mu.col.name()), cmd)
	}
	return widget.Confirm(fmt.Sprintf("Turn off the time of day in %q? %d tasks lose their time.", mu.col.name(), n), cmd)
}

// statusSavedMsg reports the end of a change made in the menu's status
// editor.
type statusSavedMsg struct {
	col todo.Column
	err error
}

// statusEditor returns the status editor of Status column c.
func (m *Model) statusEditor(c todo.Column) *statusedit.Editor {
	env := m.env
	return statusedit.New(c, func(c todo.Column) tea.Cmd {
		return func() tea.Msg {
			col, err := env.Service.UpdateColumn(env.Ctx, c)
			return statusSavedMsg{col: col, err: err}
		}
	})
}

// statusSaved handles the end of a change made in the status editor.
func (m *Model) statusSaved(msg statusSavedMsg) tea.Cmd {
	if mu := m.menu; mu != nil && mu.stage == statuses {
		if msg.err != nil {
			mu.status.Failed()
		} else if mu.status.Column().ID == msg.col.ID {
			mu.status.Saved(msg.col)
			mu.member = msg.col
		}
	}
	return tea.Batch(widget.ErrorCmd(msg.err), m.env.Query(m.view.ID))
}

// reloadMenu keeps the menu in step with a fresh result: it closes if its
// column has gone, and otherwise takes the column's current state.
func (m *Model) reloadMenu() {
	mu := m.menu
	i := m.columnIndex(mu.col.key())
	if i < 0 {
		m.menu = nil
		return
	}
	mu.col = m.columns[i]
	mu.left, mu.right = m.movable(mu.col)
	if mu.col.builtin() {
		return
	}
	mu.member = mu.col.custom.Column
	if mu.stage == statuses {
		if mu.member.Type != todo.TypeStatus {
			m.menu = nil
			return
		}
		mu.status.Reload(mu.member)
	}
	if mu.stage == naming && mu.purpose == optionName && mu.cursor >= len(mu.member.Options) {
		mu.stage = options
	}
	if mu.stage == options || mu.stage == choosing {
		mu.cursor = min(mu.cursor, mu.size()-1)
	}
}
