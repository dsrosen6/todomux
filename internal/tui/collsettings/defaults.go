package collsettings

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/datefmt"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/search"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/values"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// valuePicker chooses a Select, Multi-select or Status column's default
// from its options (a Status's statuses, under their category names),
// open under the default's row. As in a Table cell's picker, enter
// chooses a Select's option or a status (or clears it, when it is the one
// chosen); a Multi-select's options are toggled with space and saved with
// enter, those chosen that a search hides too.
type valuePicker struct {
	col    todo.Column
	chosen []todo.OptionID
	cursor int
	search search.List
}

// rows are the options as a search reads them: a Status's categories can't be
// chosen, so it doesn't look for them.
func (v *valuePicker) rows() []search.Row { return search.OptionRows(v.options()) }

// settle puts the cursor on an option that shows.
func (v *valuePicker) settle() { v.cursor = v.search.Settle(v.rows(), v.cursor) }

func (v *valuePicker) multi() bool { return v.col.Type == todo.TypeMultiSelect }

// options are the picker's choices: the column's options, or its
// statuses in order.
func (v *valuePicker) options() []todo.Option { return choices(v.col) }

func choices(c todo.Column) []todo.Option {
	if c.Type == todo.TypeStatus {
		return c.Statuses()
	}
	return c.Options
}

// editDefault starts editing column c's default: a text field for Text,
// Number and Date, a toggle for Checkbox, and the options for Select and
// Multi-select, and the statuses for Status.
func (m *Model) editDefault(c todo.Column) tea.Cmd {
	d := m.collection.Defaults[c.ID]
	switch c.Type {
	case todo.TypeCheckbox:
		checked, _ := d.Value.(todo.Checkbox)
		return m.setDefault(c.ID, todo.Default{Value: !checked})
	case todo.TypeSelect, todo.TypeMultiSelect, todo.TypeStatus:
		if len(choices(c)) == 0 {
			return widget.ErrorCmd(fmt.Errorf("%s has no options yet: add some with %s on its column", c.Name, m.env.KeyFor(keymap.EditOptions, append(slices.Clone(contexts), keymap.Global))))
		}
		v := &valuePicker{col: c}
		switch val := d.Value.(type) {
		case todo.Select:
			v.chosen = []todo.OptionID{todo.OptionID(val)}
		case todo.Status:
			v.chosen = []todo.OptionID{todo.OptionID(val)}
		case todo.MultiSelect:
			v.chosen = slices.Clone(val)
		}
		if len(v.chosen) > 0 {
			v.cursor = max(0, slices.IndexFunc(v.options(), func(o todo.Option) bool { return o.ID == v.chosen[0] }))
		}
		m.choose = v
		return nil
	}
	m.edit = &editor{field: textfield.New(m.defaultText(c)), on: target{kind: defaultItem, col: c.ID}, done: func(text string) tea.Cmd {
		d, err := m.parseDefault(c, text)
		if err != nil {
			return widget.ErrorCmd(err)
		}
		return m.setDefault(c.ID, d)
	}}
	return nil
}

// setDefault saves column id's default; the zero Default clears it.
func (m *Model) setDefault(id todo.ColumnID, d todo.Default) tea.Cmd {
	env := m.env
	return env.Saving(func() (tea.Msg, error) {
		_, err := env.Service.SetDefault(env.Ctx, id, d)
		return doneMsg{err: err}, err
	})
}

// chooseAction handles an action while a default's options are open.
func (m *Model) chooseAction(a keymap.Action, count int) (tea.Cmd, bool) {
	v := m.choose
	if v.search.Action(a) {
		v.settle()
		return nil, true
	}
	opts := v.options()
	if moved, ok := v.search.Move(a, count, v.rows(), v.cursor, m.viewport.RowsShown()); ok {
		v.cursor = moved
		return nil, true
	}
	if a == keymap.Cancel || len(opts) == 0 {
		m.choose = nil
		return nil, a == keymap.Cancel
	}
	id := opts[v.cursor].ID
	switch {
	case !v.search.Shows(v.rows(), v.cursor): // nothing matches
		return nil, a == keymap.Select || a == keymap.ToggleItem
	case a == keymap.ToggleItem && v.multi():
		if slices.Contains(v.chosen, id) {
			v.chosen = slices.DeleteFunc(v.chosen, func(c todo.OptionID) bool { return c == id })
		} else {
			v.chosen = append(v.chosen, id)
		}
	case a == keymap.Select && v.multi():
		m.choose = nil
		var ids todo.MultiSelect
		for _, o := range v.col.Options {
			if slices.Contains(v.chosen, o.ID) {
				ids = append(ids, o.ID)
			}
		}
		return m.setDefault(v.col.ID, todo.Default{Value: ids}), true
	case a == keymap.Select || a == keymap.ToggleItem:
		m.choose = nil
		if slices.Contains(v.chosen, id) {
			return m.setDefault(v.col.ID, todo.Default{}), true
		}
		if v.col.Type == todo.TypeStatus {
			return m.setDefault(v.col.ID, todo.Default{Value: todo.Status(id)}), true
		}
		return m.setDefault(v.col.ID, todo.Default{Value: todo.Select(id)}), true
	default:
		return nil, false
	}
	return nil, true
}

// view renders the options that show, marking those chosen, a Status's under
// faint headings with their categories. It also returns the lines the cursor can
// be on, and the one it is on.
func (v *valuePicker) view(width int) (lines []string, stops []int, at int) {
	var entries []string
	shown := v.search.Shown(v.rows())
	cursor := -1
	// add adds option i, if it shows.
	add := func(i int, o todo.Option, indent string) {
		if !slices.Contains(shown, i) {
			return
		}
		if i == v.cursor {
			cursor = len(entries)
		}
		mark := "  "
		if slices.Contains(v.chosen, o.ID) {
			mark = widget.Accent.Render("✓ ")
		}
		stops = append(stops, len(entries))
		entries = append(entries, indent+mark+widget.OptionLabel(o))
	}
	things := "options"
	if v.col.Type == todo.TypeStatus {
		things = "statuses"
		i := 0
		for _, k := range v.col.Categories {
			end := i + len(k.Statuses)
			// With nothing typed a category without statuses shows too.
			if strings.TrimSpace(v.search.Value()) == "" || slices.ContainsFunc(shown, func(s int) bool { return s >= i && s < end }) {
				entries = append(entries, widget.Faint.Render(k.Name))
			}
			for _, s := range k.Statuses {
				add(i, s, "  ")
				i++
			}
		}
	} else {
		for i, o := range v.col.Options {
			add(i, o, "")
		}
	}
	if len(shown) == 0 {
		entries = []string{widget.Faint.Render(search.NoneMatch(things))}
	}
	return listView(entries, cursor, width), stops, max(0, cursor)
}

// defaultText returns column c's default as it is typed: words for a
// relative day, "" for none.
func (m *Model) defaultText(c todo.Column) string {
	d := m.collection.Defaults[c.ID]
	if d.Day != "" {
		return d.Day
	}
	switch v := d.Value.(type) {
	case todo.Text:
		return string(v)
	case todo.Number:
		return strconv.FormatFloat(float64(v), 'f', -1, 64)
	case todo.Checkbox:
		if v {
			return "[x]"
		}
	case todo.Date:
		return m.env.Dates.Show(v)
	case todo.Select:
		return label(c, todo.OptionID(v))
	case todo.Status:
		return label(c, todo.OptionID(v))
	case todo.MultiSelect:
		labels := make([]string, len(v))
		for i, id := range v {
			labels[i] = label(c, id)
		}
		return strings.Join(labels, ", ")
	}
	return ""
}

// defaultView renders column c's default for its row: faint "empty"
// when it has none.
func (m *Model) defaultView(c todo.Column) string {
	if s := m.defaultText(c); s != "" {
		v := m.collection.Defaults[c.ID].Value
		return values.Paint(c, v, s, []string{s}, widget.OptionStyle)[0]
	}
	if c.Type == todo.TypeCheckbox {
		return widget.Fainter.Render("[ ]")
	}
	return widget.Fainter.Render("empty")
}

func label(c todo.Column, id todo.OptionID) string {
	if o, ok := c.Option(id); ok {
		return o.Label
	}
	return "?"
}

// parseDefault reads text typed as column c's default, as a Table cell
// reads it. Blank text clears the default. A Date typed as words that
// follow the day ("today", "fri", "in 3 days") stays relative; any other
// date is fixed now, and words that follow the day can't take a time.
func (m *Model) parseDefault(c todo.Column, text string) (todo.Default, error) {
	s := strings.TrimSpace(text)
	if s == "" {
		return todo.Default{}, nil
	}
	switch c.Type {
	case todo.TypeText:
		return todo.Default{Value: todo.Text(text)}, nil
	case todo.TypeNumber:
		f, err := strconv.ParseFloat(s, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return todo.Default{}, fmt.Errorf("%q isn't a number", s)
		}
		return todo.Default{Value: todo.Number(f)}, nil
	case todo.TypeDate:
		if day, ok := todo.RelativeDay(s); ok {
			return todo.Default{Day: day}, nil
		}
		d, err := m.env.Dates.ParseAt(s, time.Now(), m.env.QueryOptions.WeekStart, c.HasTime)
		if err != nil {
			return todo.Default{}, err
		}
		if d.HasTime && datefmt.RelativeWithTime(s) {
			return todo.Default{}, fmt.Errorf("a default like today can't have a time: type the day alone, or a fixed date like %s", m.env.Dates.Example(true))
		}
		if d.HasTime && !c.HasTime {
			return todo.Default{}, fmt.Errorf("%s has no time of day: type a date only, like %s", c.Name, m.env.Dates.Example(false))
		}
		return todo.Default{Value: d}, nil
	}
	return todo.Default{}, fmt.Errorf("%s defaults can't be typed", c.Type)
}
