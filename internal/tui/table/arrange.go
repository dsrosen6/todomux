package table

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
)

// Moving and hiding columns from the column menu. Order and visibility
// belong to the view (its column entries), so they change for every
// widget showing it; the service applies them, and the table follows the
// result.

// neighbour returns the index in m.all of the shown custom column next to
// c in direction step (-1 or 1), or -1. Hidden columns are skipped: moving
// passes over them.
func (m *Model) neighbour(c column, step int) int {
	i := m.allIndex(c)
	if i < 0 {
		return -1
	}
	for j := i + step; j >= 0 && j < len(m.all); j += step {
		if !m.all[j].Hidden {
			return j
		}
	}
	return -1
}

// allIndex returns the index of custom column c in m.all, or -1.
func (m *Model) allIndex(c column) int {
	if c.kind != customColumn {
		return -1
	}
	k := c.key()
	return slices.IndexFunc(m.all, func(vc todo.ViewColumn) bool {
		return column{kind: customColumn, custom: vc}.key() == k
	})
}

// movable reports whether column c can move left and right: only custom
// columns move, and not past the pinned ones or the last column.
func (m *Model) movable(c column) (left, right bool) {
	return m.neighbour(c, -1) >= 0, m.neighbour(c, 1) >= 0
}

// arrange carries out menu item it (move left, move right or hide) on
// column c by saving the view's new column entries.
func (m *Model) arrange(c column, it item) tea.Cmd {
	v := m.view
	switch {
	case c.kind == doneColumn && it == hideItem:
		v = v.WithHidden(todo.DoneColumnID, true)
	case c.kind != customColumn:
		return nil
	default:
		cols := slices.Clone(m.all)
		i := m.allIndex(c)
		switch it {
		case hideItem:
			cols[i].Hidden = true
		case leftItem, rightItem:
			step := 1
			if it == leftItem {
				step = -1
			}
			j := m.neighbour(c, step)
			if j < 0 {
				return nil
			}
			// Taking the column out shifts a right neighbour left, so
			// inserting at j puts it after that neighbour, or before a
			// left one.
			moved := cols[i]
			cols = slices.Insert(slices.Delete(cols, i, i+1), j, moved)
		}
		v = v.Arrange(cols)
	}
	env := m.env
	return func() tea.Msg {
		_, err := env.Service.SaveView(env.Ctx, v)
		return columnSavedMsg{err: err}
	}
}
