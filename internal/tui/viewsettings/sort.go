package viewsettings

import (
	"errors"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// pickContexts is the keymap stack while a sort's column is chosen.
var pickContexts = []keymap.Context{keymap.Picker, keymap.List}

// sortPicker is the list of columns a new sort can use, shown in place
// of the form while open.
type sortPicker struct {
	choices []sortChoice
	cursor  int
	// at is where the new sort goes in the view's sorts, and row the form
	// row its cursor lands on afterwards.
	at, row int
}

// sortChoice is a column a sort can use: its ID as a sort names it, and
// its name.
type sortChoice struct {
	id   todo.ColumnID
	name string
}

// sorts is the Sort section: one row per sort key, first key first, then
// "+ Add sort…". On a sort's row, enter or space flips its direction, d
// deletes it, shift+up/down moves it up or down the priority order and a
// adds a sort after it.
func (m *Model) sorts() []row {
	sorts := m.view.Sorts
	rows := make([]row, 0, len(sorts)+1)
	for i, s := range sorts {
		r := row{
			value: m.sortName(s.Column) + widget.Faint.Render(" · "+direction(s.Desc)),
			hints: []keymap.Action{keymap.ToggleItem, keymap.DeleteItem, keymap.MoveItemUp, keymap.AddItem},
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
	add := row{value: "+ Add sort…", hints: []keymap.Action{keymap.Select}}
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
// the view's sources no longer have it.
func (m *Model) sortName(id todo.ColumnID) string {
	if c, ok := todo.FindColumn(m.columns, id); ok {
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

// openSortPicker lists the columns a new sort can use: Title, Done, then
// the view's sortable columns, leaving out those already sorted by. The
// new sort goes in at position at of the view's sorts, and the cursor then
// lands on form row row.
func (m *Model) openSortPicker(at, row int) tea.Cmd {
	taken := func(id todo.ColumnID) bool {
		want, _ := todo.FindColumn(m.columns, id)
		return slices.ContainsFunc(m.view.Sorts, func(s todo.Sort) bool {
			if s.Column == id {
				return true
			}
			got, ok := todo.FindColumn(m.columns, s.Column)
			return ok && len(got.Members) > 0 && len(want.Members) > 0 && got.Members[0].ID == want.Members[0].ID
		})
	}
	var choices []sortChoice
	for _, id := range []todo.ColumnID{todo.TitleColumnID, todo.DoneColumnID} {
		if c, _ := todo.FindColumn(nil, id); !taken(id) {
			choices = append(choices, sortChoice{id: id, name: c.Name})
		}
	}
	for _, c := range m.columns {
		if id := c.Members[0].ID; c.Type.Sortable() && !taken(id) {
			choices = append(choices, sortChoice{id: id, name: c.Name})
		}
	}
	if len(choices) == 0 {
		return widget.ErrorCmd(errors.New("the view already sorts by every column"))
	}
	m.sortPick = &sortPicker{choices: choices, at: at, row: row}
	return nil
}

// sortPickAction handles an action while a sort's column is chosen.
func (m *Model) sortPickAction(a keymap.Action) (tea.Cmd, bool) {
	p := m.sortPick
	switch a {
	case keymap.CursorUp:
		p.cursor = max(0, p.cursor-1)
	case keymap.CursorDown:
		p.cursor = min(len(p.choices)-1, p.cursor+1)
	case keymap.CursorTop, keymap.CursorPageUp:
		p.cursor = 0
	case keymap.CursorBottom, keymap.CursorPageDown:
		p.cursor = len(p.choices) - 1
	case keymap.Select, keymap.ToggleItem:
		m.sortPick = nil
		v := m.view
		v.Sorts = slices.Insert(slices.Clone(v.Sorts), p.at, todo.Sort{Column: p.choices[p.cursor].id})
		m.cursor = p.row
		return m.save(v), true
	case keymap.Cancel:
		m.sortPick = nil
	default:
		return nil, false
	}
	return nil, true
}

// view renders the column list, scrolled so that the cursor shows.
func (p *sortPicker) view(width, maxHeight int) string {
	lines := []string{widget.Bold.Render(widget.Fit("Sort by", width))}
	height := max(1, maxHeight-1)
	offset := max(0, p.cursor-height+1)
	for i, c := range p.choices[offset:min(len(p.choices), offset+height)] {
		s := "  " + c.name
		if offset+i == p.cursor {
			s = widget.Highlight(widget.Accent.Render("›")+" "+c.name, width)
		}
		lines = append(lines, s)
	}
	return widget.Block(lines, width, len(lines))
}
