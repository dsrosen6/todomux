package viewsettings

import (
	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// check is the Check with row of a Checklist or Table view: the Checkbox
// column its boxes show and space toggles, or none. Enter opens a list
// of None and the view's Checkbox columns.
//
// yagni: ticket 08 adds a Status column's statuses and status categories
// to the list.
func (m *Model) check() []row {
	if m.view.Type != todo.ViewChecklist && m.view.Type != todo.ViewTable {
		return nil
	}
	r := row{label: "Check with", value: widget.Faint.Render("none"), hints: []keymap.Action{keymap.Select}}
	if c, ok := m.checkColumn(); ok {
		r.value = c.Name
	}
	r.act = func(a keymap.Action) (tea.Cmd, bool) {
		if a != keymap.Select && a != keymap.ToggleItem {
			return nil, false
		}
		m.openCheckPicker()
		return nil, true
	}
	return []row{r}
}

// checkColumn returns the column the view checks with.
func (m *Model) checkColumn() (todo.ViewColumn, bool) {
	return todo.ViewResult{View: m.view, Columns: m.columns}.CheckColumn()
}

// openCheckPicker lists None and the view's Checkbox columns, the cursor
// on the view's check.
func (m *Model) openCheckPicker() {
	checks := []todo.Check{{}}
	names := []string{"None"}
	cursor := 0
	for _, c := range m.columns {
		if c.Type != todo.TypeCheckbox {
			continue
		}
		if c.ID == m.view.Check.Column {
			cursor = len(checks)
		}
		checks = append(checks, todo.Check{Column: c.ID})
		names = append(names, c.Name)
	}
	m.pick = &picker{title: "Check with", choices: names, cursor: cursor, chosen: func(i int) tea.Cmd {
		if checks[i] == m.view.Check {
			return nil
		}
		v := m.view
		v.Check = checks[i]
		return m.save(v)
	}}
}
