package table

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/datefmt"
)

// column is one column as the table shows it: the built-in Done or Title,
// or one of the view's custom columns.
type column struct {
	kind   kind
	custom todo.ViewColumn // a custom column
	dates  datefmt.Format  // how a Date column shows its values
}

type kind int

const (
	doneColumn kind = iota
	titleColumn
	customColumn
)

// columnsOf lists the columns a view result shows: Done unless the view
// hides it, Title, then the custom columns that aren't hidden, in the
// order the service gave them. Done and Title are pinned: see [place].
func columnsOf(r todo.ViewResult, dates datefmt.Format) []column {
	var cols []column
	if !r.View.Hidden(todo.DoneColumnID) {
		cols = append(cols, column{kind: doneColumn})
	}
	cols = append(cols, column{kind: titleColumn})
	for _, vc := range r.Columns {
		if !vc.Hidden {
			cols = append(cols, column{kind: customColumn, custom: vc, dates: dates})
		}
	}
	return cols
}

// pinned returns how many of cols are pinned on the left: Done, when
// shown, and Title. Title is the last of them.
func pinned(cols []column) int {
	return slices.IndexFunc(cols, func(c column) bool { return c.kind == titleColumn }) + 1
}

// key identifies a column across reloads, so the cursor stays on it when
// columns come and go: the built-ins by kind, a custom column by its ID.
type key struct {
	kind kind
	id   todo.ColumnID
}

func (c column) key() key {
	return key{kind: c.kind, id: c.custom.ID}
}

func (c column) name() string {
	switch c.kind {
	case doneColumn:
		return todo.DoneColumn
	case titleColumn:
		return todo.TitleColumn
	}
	return c.custom.Name
}

// typ is the type of the column's values: Done is a Checkbox and Title is
// Text.
func (c column) typ() todo.ColumnType {
	switch c.kind {
	case doneColumn:
		return todo.TypeCheckbox
	case titleColumn:
		return todo.TypeText
	}
	return c.custom.Type
}

// sortable reports whether the view can sort by the column: not by a
// Multi-select column.
func (c column) sortable() bool {
	return c.typ().Sortable()
}

// sortID is the ID a view's sorts name the column by: a built-in's
// reserved ID, or a custom column's own.
func (c column) sortID() todo.ColumnID {
	switch c.kind {
	case doneColumn:
		return todo.DoneColumnID
	case titleColumn:
		return todo.TitleColumnID
	}
	return c.custom.ID
}

// builtin reports whether the column is Done or Title, which can't be
// renamed or deleted.
func (c column) builtin() bool { return c.kind != customColumn }

// rightAligned reports whether the column's cells hug the right edge.
func (c column) rightAligned() bool { return c.typ() == todo.TypeNumber }

// text returns a task's cell as text, "" when empty.
func (c column) text(t todo.Task) string {
	switch c.kind {
	case doneColumn:
		return box(t.Done)
	case titleColumn:
		return t.Title
	}
	mem := c.custom.Column
	v, ok := c.custom.Value(t)
	if c.custom.Type == todo.TypeCheckbox {
		checked, _ := v.(todo.Checkbox)
		return box(bool(checked))
	}
	if !ok {
		return ""
	}
	switch v := v.(type) {
	case todo.Date:
		return c.dates.Show(v)
	case todo.Select:
		return label(mem, todo.OptionID(v))
	case todo.MultiSelect:
		labels := make([]string, len(v))
		for i, id := range v {
			labels[i] = label(mem, id)
		}
		return strings.Join(labels, ", ")
	}
	return format(v)
}

// label returns the label of option id of column c.
func label(c todo.Column, id todo.OptionID) string {
	if o, ok := c.Option(id); ok {
		return o.Label
	}
	return "?"
}

// typed reports whether the column's cells are edited by typing text, as
// opposed to toggled (Checkbox) or picked (Select).
func (c column) typed() bool {
	switch c.kind {
	case doneColumn:
		return false
	case titleColumn:
		return true
	}
	switch c.custom.Type {
	case todo.TypeText, todo.TypeNumber, todo.TypeDate:
		return true
	}
	return false
}

// picked reports whether the column's cells are edited with an option
// picker.
func (c column) picked() bool {
	return c.kind == customColumn && (c.custom.Type == todo.TypeSelect || c.custom.Type == todo.TypeMultiSelect)
}

// toggled reports whether the column's cells are checkboxes to toggle.
func (c column) toggled() bool {
	return c.kind == doneColumn || (c.kind == customColumn && c.custom.Type == todo.TypeCheckbox)
}

func box(checked bool) string {
	if checked {
		return "[x]"
	}
	return "[ ]"
}

// format shows a value as text, the way it is typed.
func format(v todo.Value) string {
	switch v := v.(type) {
	case todo.Text:
		return string(v)
	case todo.Number:
		return strconv.FormatFloat(float64(v), 'f', -1, 64)
	case todo.Checkbox:
		return box(bool(v))
	}
	return ""
}

// parse reads text typed into a cell of type t. Blank text is an empty
// value (nil); a Number that doesn't parse is an error to show the user.
func parse(t todo.ColumnType, s string) (todo.Value, error) {
	switch t {
	case todo.TypeText:
		if strings.TrimSpace(s) == "" {
			return nil, nil
		}
		return todo.Text(s), nil
	case todo.TypeNumber:
		s = strings.TrimSpace(s)
		if s == "" {
			return nil, nil
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, fmt.Errorf("%q isn't a number", s)
		}
		return todo.Number(f), nil
	}
	return nil, fmt.Errorf("%s cells can't be typed into", t)
}

// parseDate reads text typed into a Date cell of column c. Words such
// as "fri" are resolved now, to a fixed date. Blank text is an empty
// value (nil).
func (m *Model) parseDate(c column, s string) (todo.Value, error) {
	d, err := c.dates.ParseAt(s, time.Now(), m.env.QueryOptions.WeekStart)
	switch {
	case err != nil:
		return nil, err
	case d.IsZero():
		return nil, nil
	case d.HasTime && !c.custom.HasTime:
		return nil, fmt.Errorf("%s has no time of day: type a date only, like %s", c.name(), c.dates.Example(false))
	}
	return d, nil
}
