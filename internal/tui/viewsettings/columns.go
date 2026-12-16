package viewsettings

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// columnRows is the Columns section of a Table view: every column with a
// box ticked when it is shown, and the pinned ones marked. Title is always
// shown, first; the others (custom columns, Created and Updated) can be
// hidden and reordered. It is the only place to bring back a hidden
// column, since a Table's cursor can't reach one. Pinning a column pins
// the run up to it, and pinning one already pinned unpins them all.
func (m *Model) columnRows() []row {
	if m.view.Type != todo.ViewTable {
		return nil
	}
	title := m.title()
	rows := []row{{
		label: "Columns",
		value: widget.Faint.Render(box(true)+title.Name) + m.pinMark(todo.TitleColumnID),
		hints: []keymap.Action{keymap.ColumnPin},
		act: func(a keymap.Action) (tea.Cmd, bool) {
			if a != keymap.ColumnPin {
				return nil, false
			}
			return m.pin(todo.TitleColumnID), true
		},
	}}

	hints := []keymap.Action{keymap.ToggleItem, keymap.MoveItemUp, keymap.MoveItemDown, keymap.ColumnPin}
	for i, c := range m.columns {
		r := row{value: box(!c.Hidden) + c.Name + m.pinMark(c.ID), hints: hints}
		r.act = func(a keymap.Action) (tea.Cmd, bool) {
			switch a {
			case keymap.Select, keymap.ToggleItem:
				cols := slices.Clone(m.columns)
				cols[i].Hidden = !cols[i].Hidden
				return m.arrange(cols), true
			case keymap.MoveItemUp:
				return m.moveColumn(i, -1), true
			case keymap.MoveItemDown:
				return m.moveColumn(i, 1), true
			case keymap.ColumnPin:
				return m.pin(c.ID), true
			}
			return nil, false
		}
		rows = append(rows, r)
	}
	return rows
}

// pinMark marks a pinned column's row.
func (m *Model) pinMark(id todo.ColumnID) string {
	if !m.view.Pinned(m.columns, id) {
		return ""
	}
	return widget.Faint.Render("  pinned")
}

// pin pins the run of columns up to the one with the given ID, or unpins
// them all when it is already pinned. The column entries are saved as
// the form shows them, so the pin keeps its place when columns are
// deleted (see [todo.View.DropRefs]).
func (m *Model) pin(id todo.ColumnID) tea.Cmd {
	v := m.view.Arrange(m.columns)
	if v.Pinned(m.columns, id) {
		v.Pin = 0
	} else {
		v.Pin = id
	}
	return m.save(v)
}

// moveColumn moves column i one place up (step -1) or down (1).
// The cursor goes with it. A column at the end stays put.
func (m *Model) moveColumn(i, step int) tea.Cmd {
	j := i + step
	if j < 0 || j >= len(m.columns) {
		return nil
	}
	cols := slices.Clone(m.columns)
	cols[i], cols[j] = cols[j], cols[i]
	m.cursor += step
	return m.arrange(cols)
}

// arrange saves the view with its custom columns in the order and with
// the visibility of cols, showing them at once.
func (m *Model) arrange(cols []todo.ViewColumn) tea.Cmd {
	m.columns = cols
	return m.save(m.view.Arrange(cols))
}

func box(checked bool) string {
	if checked {
		return "[x] "
	}
	return "[ ] "
}
