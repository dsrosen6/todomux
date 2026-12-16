package viewsettings

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// columnRows is the Columns section of a Table view: every column with a
// box ticked when it is shown. Done can be hidden; Title is always shown
// and is listed only for completeness; custom columns can also be
// reordered. It is the only place to bring back a hidden column, since a
// Table's cursor can't reach one.
//
// yagni: ticket 13's virtual Collection column becomes a row here, like a
// custom column.
func (m *Model) columnRows() []row {
	if m.view.Type != todo.ViewTable {
		return nil
	}
	toggle := []keymap.Action{keymap.ToggleItem}
	done := row{label: "Columns", value: box(!m.view.Hidden(todo.DoneColumnID)) + todo.DoneColumn, hints: toggle}
	done.act = func(a keymap.Action) (tea.Cmd, bool) {
		if a != keymap.Select && a != keymap.ToggleItem {
			return nil, false
		}
		return m.save(m.view.WithHidden(todo.DoneColumnID, !m.view.Hidden(todo.DoneColumnID))), true
	}
	rows := []row{done, {value: widget.Faint.Render(box(true) + todo.TitleColumn)}}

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

// moveColumn moves custom column i one place up (step -1) or down (1).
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
