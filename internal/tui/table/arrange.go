package table

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
)

// Moving, hiding and pinning columns from the column menu. Order,
// visibility and the pin belong to the view (its column entries and
// Pin), so they change for every widget showing it; the service applies
// them, and the table follows the result.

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

// allIndex returns the index of column c in m.all, or -1 for Title.
func (m *Model) allIndex(c column) int {
	if c.kind != customColumn {
		return -1
	}
	return slices.IndexFunc(m.all, func(vc todo.ViewColumn) bool { return vc.ID == c.custom.ID })
}

// movable reports whether column c can move left and right: only custom
// columns move, and not past Title or the last column.
func (m *Model) movable(c column) (left, right bool) {
	return m.neighbour(c, -1) >= 0, m.neighbour(c, 1) >= 0
}

// placeMenu tells the open menu where its column stands: whether it can
// move and whether it is pinned.
func (m *Model) placeMenu() {
	mu := m.menu
	mu.left, mu.right = m.movable(mu.col)
	mu.pinned, mu.pinnable = m.pinnable(mu.col)
	mu.wrap = m.wrap(mu.col)
}

// arrange carries out menu item it (move left, move right or hide) on
// column c by saving the view's new column entries.
func (m *Model) arrange(c column, it item) tea.Cmd {
	if c.kind == titleColumn {
		return nil
	}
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
		// inserting at j puts it after that neighbour, or before a left
		// one.
		moved := cols[i]
		cols = slices.Insert(slices.Delete(cols, i, i+1), j, moved)
	}
	v := m.view.Arrange(cols)
	env := m.env
	return env.Saving(func() (tea.Msg, error) {
		_, err := env.Service.SaveView(env.Ctx, v)
		return columnSavedMsg{err: err}, err
	})
}

// pinned is how many of the columns shown, from Title, the view pins.
func (m *Model) pinned() int {
	n := 0
	for _, c := range m.columns {
		if !m.view.Pinned(m.all, c.custom.ID) {
			break
		}
		n++
	}
	return n
}

// pinnable reports whether column c is pinned, and whether the menu can
// pin or unpin it: the last column shown always scrolls, so pinning it
// would pin nothing more than the column before it does.
func (m *Model) pinnable(c column) (pinned, can bool) {
	pinned = m.view.Pinned(m.all, c.custom.ID)
	last := len(m.columns) > 0 && m.columns[len(m.columns)-1].key() == c.key()
	return pinned, pinned || !last
}

// pin pins the run of columns up to column c, or when c is already
// pinned unpins them all, by saving the view's pin. The column entries
// are saved as the table shows them, so the pin keeps its place when
// columns are deleted (see [todo.View.DropRefs]).
func (m *Model) pin(c column) tea.Cmd {
	v := m.view.Arrange(m.all)
	if v.Pinned(m.all, c.custom.ID) {
		v.Pin = 0
	} else {
		v.Pin = c.custom.ID
	}
	env := m.env
	return env.Saving(func() (tea.Msg, error) {
		_, err := env.Service.SaveView(env.Ctx, v)
		return columnSavedMsg{err: err}, err
	})
}
