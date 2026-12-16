package table

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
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
// Every change is saved at once. The list is one member's (the cursor
// task's), and each change spreads to the aligned column's other members
// by label: see [spreadOptions].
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
	env, mu := m.env, m.menu
	save := saveOptions(mu.col.custom.Members, mu.member, opts)
	return func() tea.Msg {
		c, err := save(env.Ctx, env.Service)
		return optionsSavedMsg{col: c, cursor: cursor, err: err}
	}
}

// saveOptions returns a function that gives member, one of an aligned
// column's members, the options opts, and spreads the change to the
// other members ([spreadOptions]), all or nothing. It returns member as
// saved.
func saveOptions(members []todo.Column, member todo.Column, opts []todo.Option) func(context.Context, todo.Service) (todo.Column, error) {
	cols := []todo.Column{member}
	cols[0].Options = opts
	for _, mem := range members {
		if mem.ID == member.ID {
			continue
		}
		spread := spreadOptions(member.Options, opts, mem.Options)
		if !slices.Equal(spread, mem.Options) {
			mem.Options = spread
			cols = append(cols, mem)
		}
	}
	return func(ctx context.Context, svc todo.Service) (todo.Column, error) {
		saved, err := svc.UpdateColumns(ctx, cols)
		if err != nil {
			return todo.Column{}, err
		}
		return saved[0], nil
	}
}

// spreadOptions returns other's options with the change that turned one
// member's options from old into new made to them as well. Options of
// different collections match by label, ignoring case: an option deleted
// or renamed in new is deleted or renamed in other, and one added (ID 0)
// is added unless other already has it. Other's options then follow new's
// order, each option only other has staying after the one it followed.
func spreadOptions(old, new, other []todo.Option) []todo.Option {
	fold := strings.ToLower
	renamed := map[string]string{}
	deleted := map[string]bool{}
	for _, o := range old {
		i := slices.IndexFunc(new, func(n todo.Option) bool { return n.ID == o.ID })
		switch {
		case i < 0:
			deleted[fold(o.Label)] = true
		case new[i].Label != o.Label:
			renamed[fold(o.Label)] = new[i].Label
		}
	}

	var out []todo.Option
	for _, o := range other {
		if deleted[fold(o.Label)] {
			continue
		}
		if label, ok := renamed[fold(o.Label)]; ok {
			o.Label = label
		}
		out = append(out, o)
	}
	for _, n := range new {
		if n.ID == 0 && !slices.ContainsFunc(out, func(o todo.Option) bool { return strings.EqualFold(o.Label, n.Label) }) {
			out = append(out, todo.Option{Label: n.Label})
		}
	}

	// Order by position in new; an option new lacks takes the position
	// of the one before it, and the stable sort keeps it after that one.
	type placed struct {
		at int
		o  todo.Option
	}
	ps := make([]placed, len(out))
	prev := -1
	for i, o := range out {
		if j := slices.IndexFunc(new, func(n todo.Option) bool { return strings.EqualFold(n.Label, o.Label) }); j >= 0 {
			prev = j
		}
		ps[i] = placed{prev, o}
	}
	slices.SortStableFunc(ps, func(a, b placed) int { return cmp.Compare(a.at, b.at) })
	for i, p := range ps {
		out[i] = p.o
	}
	return out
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
// how many tasks lose it: in an aligned column, the option with its label
// goes from every member.
func (m *Model) deleteOptionPrompt(o todo.Option) string {
	col := m.menu.col.custom
	n := 0
	for _, t := range m.tasks {
		mem, ok := col.Member(t.CollectionID)
		if !ok {
			continue
		}
		has := func(id todo.OptionID) bool {
			opt, ok := mem.Option(id)
			return ok && strings.EqualFold(opt.Label, o.Label)
		}
		switch v := t.Values[mem.ID].(type) {
		case todo.Select:
			if has(todo.OptionID(v)) {
				n++
			}
		case todo.MultiSelect:
			if slices.ContainsFunc(v, has) {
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

// toggleTime turns the menu Date column's time of day on or off, for
// every member. Turning it off cuts the times of existing dates, so it
// asks first when any task has one.
func (m *Model) toggleTime() tea.Cmd {
	mu := m.menu
	on := !mu.member.HasTime
	var cols []todo.Column
	for _, mem := range mu.col.custom.Members {
		if mem.HasTime != on {
			mem.HasTime = on
			cols = append(cols, mem)
		}
	}
	env := m.env
	cmd := func() tea.Msg {
		_, err := env.Service.UpdateColumns(env.Ctx, cols)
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
	j := slices.IndexFunc(mu.col.custom.Members, func(c todo.Column) bool { return c.ID == mu.member.ID })
	if j < 0 {
		m.menu = nil
		return
	}
	mu.member = mu.col.custom.Members[j]
	if mu.stage == naming && mu.purpose == optionName && mu.cursor >= len(mu.member.Options) {
		mu.stage = options
	}
	if mu.stage == options || mu.stage == choosing {
		mu.cursor = min(mu.cursor, mu.size()-1)
	}
}
