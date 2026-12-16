package viewsettings

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// check is the Check with row of a Checklist or Table view: what its
// boxes show and space toggles (a Checkbox column, a status or a status
// category), or none. Enter opens a list of None, the view's Checkbox
// columns, and each Status column's categories and statuses.
func (m *Model) check() []row {
	if m.view.Type != todo.ViewChecklist && m.view.Type != todo.ViewTable {
		return nil
	}
	r := row{label: "Check with", value: widget.Faint.Render("none"), hints: []keymap.Action{keymap.Select}}
	if c, ok := m.checkColumn(); ok {
		r.value = checkName(m.view.Check, c.Column)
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

// checkName describes check c with column col, as in "Done" (a
// Checkbox), "Status is Done" or "Status is in Complete".
func checkName(c todo.Check, col todo.Column) string {
	switch {
	case c.Status != 0:
		return col.Name + " is " + c.Label(col)
	case c.Category != 0:
		return col.Name + " is in " + c.Label(col)
	}
	return col.Name
}

// openCheckPicker lists None, the view's Checkbox columns, and for each
// Status column its categories, then its statuses; the cursor on the
// view's check.
func (m *Model) openCheckPicker() {
	checks := []todo.Check{{}}
	names := []string{"None"}
	add := func(c todo.Check, col todo.Column) {
		checks = append(checks, c)
		names = append(names, checkName(c, col))
	}
	for _, c := range m.columns {
		switch c.Type {
		case todo.TypeCheckbox:
			add(todo.Check{Column: c.ID}, c.Column)
		case todo.TypeStatus:
			for _, k := range c.Categories {
				add(todo.Check{Column: c.ID, Category: k.ID}, c.Column)
			}
			for _, s := range c.Statuses() {
				add(todo.Check{Column: c.ID, Status: s.ID}, c.Column)
			}
		}
	}
	cursor := max(0, slices.Index(checks, m.view.Check))
	m.pick = &picker{title: "Check with", choices: names, cursor: cursor, chosen: func(i int) tea.Cmd {
		if checks[i] == m.view.Check {
			return nil
		}
		v := m.view
		v.Check = checks[i]
		return m.save(v)
	}}
}
