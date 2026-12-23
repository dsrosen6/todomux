package viewsettings

import (
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/picker"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// columnRows is the Columns section of a Table view: every column with a
// box ticked when it is shown, and the pinned ones marked. Title is always
// shown, first; the others (custom columns, Created and Updated) can be
// hidden and reordered. It is the only place to bring back a hidden
// column, since a Table's cursor can't reach one. Pinning a column pins
// the run up to it, and pinning one already pinned unpins them all. Title,
// Text and Multi-select columns also choose how they wrap (see
// [Model.openWrapPicker]), marked when they do. Columns are the collection's,
// so they are added, renamed and deleted in Collection settings, not here.
func (m *Model) columnRows() []row {
	if m.view.Type != todo.ViewTable {
		return nil
	}
	title := m.title()
	rows := []row{{
		label: "Columns",
		value: widget.Faint.Render(box(true)+title.Name) + m.pinMark(todo.TitleColumnID) + m.wrapMark(todo.TitleColumnID),
		hints: []keymap.Action{keymap.ColumnPin, keymap.ColumnWrap},
		act: func(a keymap.Action) (tea.Cmd, bool) {
			switch a {
			case keymap.ColumnPin:
				return m.pin(todo.TitleColumnID), true
			case keymap.ColumnWrap:
				m.openWrapPicker(title.Name, todo.TitleColumnID)
				return nil, true
			}
			return nil, false
		},
	}}

	for i, c := range m.columns {
		hints := []keymap.Action{keymap.ToggleItem, keymap.MoveItemUp, keymap.MoveItemDown, keymap.ColumnPin}
		if c.Type.Wraps() {
			hints = append(hints, keymap.ColumnWrap)
		}
		r := row{value: box(!c.Hidden) + c.Name + m.pinMark(c.ID) + m.wrapMark(c.ID), hints: hints}
		r.act = func(a keymap.Action) (tea.Cmd, bool) {
			if a == keymap.ColumnWrap && c.Type.Wraps() {
				m.openWrapPicker(c.Name, c.ID)
				return nil, true
			}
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

// wrapMark marks a wrapped column's row: "wraps", or "wraps up to 3".
func (m *Model) wrapMark(id todo.ColumnID) string {
	switch w := m.view.Wrap(id); w {
	case todo.WrapOff:
		return ""
	case todo.WrapFull:
		return widget.Faint.Render("  wraps")
	default:
		return widget.Faint.Render(fmt.Sprintf("  wraps up to %d", w.Lines()))
	}
}

// titleWrap is a Checklist view's Wrap row: how its titles wrap,
// which is Title's column entry's wrap, so a Table of the view wraps its
// Title the same way.
func (m *Model) titleWrap() []row {
	if m.view.Type != todo.ViewChecklist {
		return nil
	}
	r := row{label: "Wrap", value: m.view.Wrap(todo.TitleColumnID).String(), hints: []keymap.Action{keymap.Select}}
	if m.view.Wrap(todo.TitleColumnID) == todo.WrapOff {
		r.value = widget.Faint.Render(r.value)
	}
	r.act = func(a keymap.Action) (tea.Cmd, bool) {
		if by := choiceStep(a); by != 0 {
			return m.stepWrap(todo.TitleColumnID, by), true
		}
		if a != keymap.Select && a != keymap.ToggleItem && a != keymap.ColumnWrap {
			return nil, false
		}
		m.openWrapPicker(m.title().Name, todo.TitleColumnID)
		return nil, true
	}
	return []row{r}
}

// stepWrap moves the column with the given ID by choices along Off,
// Full and Up to N lines, going round at the ends. Up to N lines opens
// the field for N, as choosing it in the picker does.
func (m *Model) stepWrap(id todo.ColumnID, by int) tea.Cmd {
	cur := m.view.Wrap(id)
	choices, i := widget.WrapChoices(cur)
	if cur == todo.WrapOff {
		i = 0
	}
	next := stepIndex(i, by, len(choices))
	if w, ok := widget.WrapChosen(next); ok {
		return m.setWrap(id, w)
	}
	m.askWrapLines(id, cur)
	return nil
}

// askWrapLines opens the field for the number of lines the column with
// the given ID wraps onto, starting with cur's.
func (m *Model) askWrapLines(id todo.ColumnID, cur todo.Wrap) {
	m.edit = &editor{field: textfield.New(widget.WrapLinesText(cur)), done: func(text string) tea.Cmd {
		w, err := widget.ParseWrapLines(text)
		if err != nil {
			return widget.ErrorCmd(err) // the field stays open
		}
		m.edit = nil
		return m.setWrap(id, w)
	}}
}

// openWrapPicker lists Off, Full and "Up to N lines…" for the column with
// the given ID and name; the last opens a field for N.
func (m *Model) openWrapPicker(name string, id todo.ColumnID) {
	cur := m.view.Wrap(id)
	choices, cursor := widget.WrapChoices(cur)
	m.pick = &picker.Picker{Title: "Wrap " + name, Choices: choices, Cursor: cursor, Chosen: func(i int) tea.Cmd {
		if w, ok := widget.WrapChosen(i); ok {
			return m.setWrap(id, w)
		}
		m.askWrapLines(id, cur)
		return nil
	}}
}

// setWrap saves the column with the given ID wrapped as w. The column
// entries are saved as the form shows them first, so a new entry doesn't
// move an unlisted column.
func (m *Model) setWrap(id todo.ColumnID, w todo.Wrap) tea.Cmd {
	if w == m.view.Wrap(id) {
		return nil
	}
	return m.save(m.view.Arrange(m.columns).WithWrap(id, w))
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
