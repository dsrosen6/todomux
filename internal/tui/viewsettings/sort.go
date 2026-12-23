package viewsettings

import (
	"errors"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/picker"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// sorts is the Sort section: one row per sort key, first key first, then
// "+ New sort…". On a sort's row, enter or space flips its direction, d
// deletes it, shift+up/down moves it up or down the priority order and a
// adds a sort after it. A sort has no name of its own to change. A Number
// view, whose number no order changes, has no such section, but keeps its
// sorts for when it is another type again.
func (m *Model) sorts() []row {
	if m.view.Type == todo.ViewNumber {
		return nil
	}
	sorts := m.view.Sorts
	rows := make([]row, 0, len(sorts)+1)
	for i, s := range sorts {
		r := row{
			value: m.sortName(s.Column) + widget.Faint.Render(" · "+direction(s.Desc)),
			hints: []keymap.Action{keymap.Select, keymap.DeleteItem, keymap.MoveItemUp, keymap.AddItem},
			enter: "reverse",
		}
		r.act = func(a keymap.Action) (tea.Cmd, bool) {
			switch a {
			case keymap.Select, keymap.ToggleItem:
				v := m.view
				v.Sorts = slices.Clone(sorts)
				v.Sorts[i].Desc = !v.Sorts[i].Desc
				return m.save(v), true
			case keymap.DeleteItem:
				v := m.view
				v.Sorts = slices.Delete(slices.Clone(sorts), i, i+1)
				return m.save(v), true
			case keymap.MoveItemUp:
				return m.moveSort(i, i-1), true
			case keymap.MoveItemDown:
				return m.moveSort(i, i+1), true
			case keymap.AddItem:
				return m.openSortPicker(i+1, m.cursor+1), true
			}
			return nil, false
		}
		rows = append(rows, r)
	}
	add := row{value: "+ New sort…", hints: []keymap.Action{keymap.Select}, enter: "new sort"}
	add.act = func(a keymap.Action) (tea.Cmd, bool) {
		if a != keymap.Select && a != keymap.ToggleItem && a != keymap.AddItem {
			return nil, false
		}
		return m.openSortPicker(len(sorts), m.cursor), true
	}
	rows = append(rows, add)
	rows[0].label = "Sort"
	return rows
}

func direction(desc bool) string {
	if desc {
		return "descending"
	}
	return "ascending"
}

// sortName is the name of the column a sort uses, or a faint note when
// the view's collection no longer has it.
func (m *Model) sortName(id todo.ColumnID) string {
	if c, ok := m.findColumn(id); ok {
		return c.Name
	}
	return widget.Faint.Render("missing column")
}

// moveSort moves the sort at i to j, and the cursor with it. Moving past
// either end does nothing.
func (m *Model) moveSort(i, j int) tea.Cmd {
	sorts := m.view.Sorts
	if j < 0 || j >= len(sorts) {
		return nil
	}
	v := m.view
	v.Sorts = slices.Clone(sorts)
	v.Sorts[i], v.Sorts[j] = v.Sorts[j], v.Sorts[i]
	m.cursor += j - i
	return m.save(v)
}

// openSortPicker lists the columns a new sort can use: Title, then the
// view's sortable columns, leaving out those already sorted by. The
// new sort goes in at position at of the view's sorts, and the cursor then
// lands on form row row.
func (m *Model) openSortPicker(at, row int) tea.Cmd {
	taken := func(id todo.ColumnID) bool {
		return slices.ContainsFunc(m.view.Sorts, func(s todo.Sort) bool { return s.Column == id })
	}
	var ids []todo.ColumnID
	var names []string
	if title := m.title(); !taken(title.ID) {
		ids, names = append(ids, title.ID), append(names, title.Name)
	}
	for _, c := range m.columns {
		if c.Sortable() && !taken(c.ID) {
			ids, names = append(ids, c.ID), append(names, c.Name)
		}
	}
	if len(ids) == 0 {
		return widget.ErrorCmd(errors.New("The view already sorts by every column"))
	}
	m.pick = &picker.Picker{Title: "Sort by", Choices: names, Searched: true, Things: "columns", Chosen: func(i int) tea.Cmd {
		v := m.view
		v.Sorts = slices.Insert(slices.Clone(v.Sorts), at, todo.Sort{Column: ids[i]})
		m.cursor = row
		return m.save(v)
	}}
	return nil
}

// pickAction handles an action while a picker is open.
func (m *Model) pickAction(a keymap.Action, count int) (tea.Cmd, bool) {
	cmd, open, ok := m.pick.Action(a, count)
	if !open {
		m.pick = nil
	}
	return cmd, ok
}
