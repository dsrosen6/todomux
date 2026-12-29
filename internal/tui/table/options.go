package table

import (
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	colors "github.com/dsrosen6/todomux/internal/tui/picker"
	"github.com/dsrosen6/todomux/internal/tui/search"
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

// optionAction handles add, rename, color, delete and move in the menu's option list.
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
	if a != keymap.DeleteItem {
		mu.search.Hold(opts[i].ID) // whatever it is changed to
	}
	switch a {
	case keymap.RenameItem:
		return m.choose()
	case keymap.SetColor:
		mu.stage, mu.option, mu.color = coloring, opts[i].ID, colors.Color(opts[i], m.setColor)
	case keymap.DeleteItem:
		o := opts[i]
		prompt := func(n int) string { return widget.DeleteOptionPrompt(fmt.Sprintf("option %q", o.Label), n) }
		return widget.ConfirmLoss(m.env, m.collection.ID, mu.member.ID, widget.HasOption(o.ID), prompt, m.env.SavingLater(m.optionsSave(slices.Delete(opts, i, i+1), i)))
	case keymap.MoveItemUp, keymap.MoveItemDown:
		moved, to, ok := search.Shift(&mu.search, a, opts, mu.optionRows(), i)
		if !ok {
			return nil
		}
		return m.saveOptions(moved, to)
	}
	return nil
}

// setColor saves the color chosen for the option whose colors are listed.
func (m *Model) setColor(c todo.Color) tea.Cmd {
	opts, i, ok := colors.Recolor(m.menu.member.Options, m.menu.option, c)
	if !ok {
		return nil
	}
	return m.saveOptions(opts, i)
}

// saveOptions stores opts as the menu column's options; the cursor then
// goes to entry cursor.
func (m *Model) saveOptions(opts []todo.Option, cursor int) tea.Cmd {
	m.menu.busy = true
	return m.env.Saving(m.optionsSave(opts, cursor))
}

// optionsSave is what saves opts as the menu column's options, for
// [widget.Env.Saving].
func (m *Model) optionsSave(opts []todo.Option, cursor int) widget.Save {
	env, col := m.env, m.menu.member
	col.Options = opts
	return func() (tea.Msg, error) {
		c, err := env.Service.UpdateColumn(env.Ctx, col)
		return optionsSavedMsg{col: c, cursor: cursor, err: err}, err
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
		mu.cursor = msg.cursor
		mu.settle()
	}
	return tea.Batch(widget.ErrorCmd(msg.err), m.query())
}

// toggleTime turns the menu Date column's time of day on or off. Turning
// it off cuts the times of existing dates, so it first asks, counting the
// tasks of the whole collection (not only the view's) whose date in it
// has a time, when any does.
func (m *Model) toggleTime() tea.Cmd {
	mu := m.menu
	col := mu.member
	col.HasTime = !col.HasTime
	env := m.env
	save := func() (tea.Msg, error) {
		_, err := env.Service.UpdateColumn(env.Ctx, col)
		return columnSavedMsg{err: err}, err
	}
	m.menu = nil
	if col.HasTime {
		return env.Saving(save)
	}
	name := mu.col.name()
	prompt := func(n int) string {
		if n == 0 {
			return ""
		}
		return widget.TimeOffPrompt(name, n)
	}
	return widget.ConfirmLoss(env, m.collection.ID, col.ID, widget.HasTime, prompt, env.SavingLater(save))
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
	return statusedit.New(env, c, func(c todo.Column) tea.Cmd {
		return env.Saving(func() (tea.Msg, error) {
			col, err := env.Service.UpdateColumn(env.Ctx, c)
			return statusSavedMsg{col: col, err: err}, err
		})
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
	return tea.Batch(widget.ErrorCmd(msg.err), m.query())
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
	m.placeMenu()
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
	if _, ok := mu.member.Option(mu.option); mu.stage == coloring && !ok {
		mu.stage, mu.color = options, nil
	}
	switch mu.stage {
	case options:
		mu.settle()
	case choosing:
		mu.cursor = min(mu.cursor, mu.size()-1)
	}
}
