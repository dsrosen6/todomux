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
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// valuePicker chooses a Select, Multi-select or Status column's default
// from its options (a Status's statuses, under their category names),
// open under the default's row. As in a Table cell's picker, enter
// chooses a Select's option or a status (or clears it, when it is the one
// chosen); a Multi-select's options are toggled with space and saved with
// enter.
type valuePicker struct {
	col    todo.Column
	chosen []todo.OptionID
	cursor int
}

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
	return func() tea.Msg {
		_, err := env.Service.SetDefault(env.Ctx, id, d)
		return doneMsg{err: err}
	}
}

// chooseAction handles an action while a default's options are open.
func (m *Model) chooseAction(a keymap.Action, count int) (tea.Cmd, bool) {
	v := m.choose
	opts := v.options()
	if moved, ok := move(a, count, v.cursor, len(opts)); ok {
		v.cursor = moved
		return nil, true
	}
	if a == keymap.Cancel || len(opts) == 0 {
		m.choose = nil
		return nil, a == keymap.Cancel
	}
	id := opts[v.cursor].ID
	switch {
	case a == keymap.Cancel:
		m.choose = nil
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

// chooseView renders the open options of a default, marking those
// chosen. A Status's statuses come under faint category headings.
func (m *Model) chooseView(v *valuePicker, width int) []string {
	entry := func(o todo.Option) string {
		mark := "  "
		if slices.Contains(v.chosen, o.ID) {
			mark = widget.Accent.Render("✓ ")
		}
		return mark + o.Label
	}
	if v.col.Type != todo.TypeStatus {
		entries := make([]string, len(v.col.Options))
		for i, o := range v.col.Options {
			entries[i] = entry(o)
		}
		return listView(entries, v.cursor, width)
	}
	var entries []string
	cursor, i := -1, 0
	for _, k := range v.col.Categories {
		entries = append(entries, widget.Faint.Render(k.Name))
		for _, s := range k.Statuses {
			if i == v.cursor {
				cursor = len(entries)
			}
			entries = append(entries, "  "+entry(s))
			i++
		}
	}
	return listView(entries, cursor, width)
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
		return s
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
		d, err := m.env.Dates.ParseAt(s, time.Now(), m.env.QueryOptions.WeekStart)
		if err != nil {
			return todo.Default{}, err
		}
		if d.HasTime && relativeWithTime(s) {
			return todo.Default{}, fmt.Errorf("a default that follows the day has no time of day: type a day like today, or a fixed date and time like %s", m.env.Dates.Example(true))
		}
		if d.HasTime && !c.HasTime {
			return todo.Default{}, fmt.Errorf("%s has no time of day: type a date only, like %s", c.Name, m.env.Dates.Example(false))
		}
		return todo.Default{Value: d}, nil
	}
	return todo.Default{}, fmt.Errorf("%s defaults can't be typed", c.Type)
}

// relativeWithTime reports whether s, a date with a time, starts with
// words that follow the day, as in "fri 2pm" or "today at 9:30 am".
func relativeWithTime(s string) bool {
	words := strings.Fields(s)
	for n := 1; n <= 2 && n < len(words); n++ {
		rest := words[:len(words)-n]
		if len(rest) > 1 && strings.EqualFold(rest[len(rest)-1], "at") {
			rest = rest[:len(rest)-1]
		}
		if _, ok := todo.RelativeDay(strings.Join(rest, " ")); ok {
			return true
		}
	}
	return false
}

// line is the cursor's line in chooseView: a Status's category headings
// come before its statuses.
func (v *valuePicker) line() int {
	if v.col.Type != todo.TypeStatus {
		return v.cursor
	}
	line, i := 0, 0
	for _, k := range v.col.Categories {
		line++
		for range k.Statuses {
			if i == v.cursor {
				return line
			}
			line++
			i++
		}
	}
	return line
}
