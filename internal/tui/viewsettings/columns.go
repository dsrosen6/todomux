package viewsettings

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// columnRows is the Columns section of a Table view: every column with a
// box ticked when it is shown. Title is always shown, first, and is
// listed only for completeness; the others (custom columns, Created and
// Updated) can be hidden and reordered. It is the only place to bring back a hidden column, since a
// Table's cursor can't reach one.
func (m *Model) columnRows() []row {
	if m.view.Type != todo.ViewTable {
		return nil
	}
	rows := []row{{label: "Columns", value: widget.Faint.Render(box(true) + m.title().Name)}}

	hints := []keymap.Action{keymap.ToggleItem, keymap.MoveItemUp, keymap.MoveItemDown}
	for i, c := range m.columns {
		r := row{value: box(!c.Hidden) + c.Name, hints: hints}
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
			}
			return nil, false
		}
		rows = append(rows, r)
	}
	return rows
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
