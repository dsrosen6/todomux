package viewsettings

import (
	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/picker"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// check is the Done when row of a Checklist or Table view: what its
// boxes show and space toggles (a Checkbox column, a status or a status
// category), or none. Enter opens the list of them, [picker.DoneWhen].
func (m *Model) check() []row {
	if m.view.Type != todo.ViewChecklist && m.view.Type != todo.ViewTable {
		return nil
	}
	r := row{label: "Done when", value: widget.Faint.Render("None"), hints: []keymap.Action{keymap.Select}}
	if c, ok := m.checkColumn(); ok {
		r.value = picker.CheckName(m.view.Check, c.Column)
	}
	r.act = func(a keymap.Action) (tea.Cmd, bool) {
		if a != keymap.Select && a != keymap.ToggleItem {
			return nil, false
		}
		cols := make([]todo.Column, len(m.columns))
		for i, c := range m.columns {
			cols[i] = c.Column
		}
		m.pick = picker.DoneWhen(cols, m.view.Check, func(c todo.Check) tea.Cmd {
			if c == m.view.Check {
				return nil
			}
			v := m.view
			v.Check = c
			return m.save(v)
		})
		return nil, true
	}
	return []row{r}
}

// checkColumn returns the column the view checks with.
func (m *Model) checkColumn() (todo.ViewColumn, bool) {
	return todo.ViewResult{View: m.view, Columns: m.columns}.CheckColumn()
}
