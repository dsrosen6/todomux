package table

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/datefmt"
)

// column is one column as the table shows it: the built-in Done or Title,
// or one of the view's custom columns.
type column struct {
	kind   kind
	custom todo.ViewColumn // for a custom column
	dates  datefmt.Format  // how a Date column shows its values
}

type kind int

const (
	doneColumn kind = iota
	titleColumn
	customColumn
)

// columnsOf lists the columns a view result shows: Done, Title, then its
// custom columns.
//
// yagni: hidden columns and the view's column order arrive with ticket 12.
func columnsOf(r todo.ViewResult, dates datefmt.Format) []column {
	cols := []column{{kind: doneColumn}, {kind: titleColumn}}
	for _, vc := range r.Columns {
		cols = append(cols, column{kind: customColumn, custom: vc, dates: dates})
	}
	return cols
}

// key identifies a column across reloads, so the cursor stays on it when
// columns come and go: the built-ins by kind, a custom column by its first
// member.
type key struct {
	kind kind
	id   todo.ColumnID
}

func (c column) key() key {
	if c.kind != customColumn || len(c.custom.Members) == 0 {
		return key{kind: c.kind}
	}
	return key{kind: c.kind, id: c.custom.Members[0].ID}
}

// has reports whether the column is (or, aligned, includes) the column
// with the given ID.
func (c column) has(id todo.ColumnID) bool {
	for _, m := range c.custom.Members {
		if m.ID == id {
			return true
		}
	}
	return false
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

// sortID is the ID a view's sorts name the column by: a built-in's
// reserved ID, or a custom column's first member.
func (c column) sortID() todo.ColumnID {
	switch c.kind {
	case doneColumn:
		return todo.DoneColumnID
	case titleColumn:
		return todo.TitleColumnID
	}
	return c.custom.Members[0].ID
}

// builtin reports whether the column is Done or Title, which can't be
// renamed or deleted.
func (c column) builtin() bool { return c.kind != customColumn }

// rightAligned reports whether the column's cells hug the right edge.
func (c column) rightAligned() bool { return c.typ() == todo.TypeNumber }

// member returns the column's member in a task's collection: where its
// value is stored. A built-in column has none; ok is false for a custom
// column the collection doesn't have.
func (c column) member(t todo.Task) (todo.Column, bool) {
	if c.kind != customColumn {
		return todo.Column{}, false
	}
	return c.custom.Member(t.CollectionID)
}

// text returns a task's cell as text, "" when empty.
func (c column) text(t todo.Task) string {
	switch c.kind {
	case doneColumn:
		return box(t.Done)
	case titleColumn:
		return t.Title
	}
	mem, ok := c.member(t)
	if !ok {
		return ""
	}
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

// typed reports whether a task's cell is edited by typing text, as
// opposed to toggled (Checkbox) or not editable at all.
func (c column) typed(t todo.Task) bool {
	switch c.kind {
	case doneColumn:
		return false
	case titleColumn:
		return true
	}
	if _, ok := c.member(t); !ok {
		return false
	}
	switch c.custom.Type {
	case todo.TypeText, todo.TypeNumber, todo.TypeDate:
		return true
	}
	return false
}

// picked reports whether a task's cell is edited with an option picker.
func (c column) picked(t todo.Task) bool {
	if _, ok := c.member(t); !ok {
		return false
	}
	return c.custom.Type == todo.TypeSelect || c.custom.Type == todo.TypeMultiSelect
}

// toggled reports whether a task's cell is a checkbox it can toggle.
func (c column) toggled(t todo.Task) bool {
	if c.kind == doneColumn {
		return true
	}
	_, ok := c.member(t)
	return ok && c.custom.Type == todo.TypeCheckbox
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

// Column widths. Custom columns fit their header and every value in the
// result, up to a cap per type; Title takes what is left, at least
// minTitle.
//
// yagni: these are ticket 12's ranges without its horizontal scrolling. A
// table wider than its widget is cut off on the right for now.
const (
	boxWidth  = 3
	minTitle  = 20
	maxNumber = 12
	maxText   = 30
	maxSelect = 16
	// maxDate fits the longest date, "2026-12-15 12:30 PM".
	maxDate = 19
)

// widths returns the width of each column in a body width cells wide,
// given the tasks shown. gap cells separate columns and a margin cell
// starts each line.
func widths(cols []column, tasks []todo.Task, width int) []int {
	ws := make([]int, len(cols))
	used := margin
	title := -1
	for i, c := range cols {
		switch c.kind {
		case doneColumn:
			ws[i] = ansi.StringWidth(c.name()) // the header is wider than a box
		case titleColumn:
			title = i
			continue
		default:
			ws[i] = customWidth(c, tasks)
		}
		used += ws[i]
	}
	used += gap * (len(cols) - 1)
	if title >= 0 {
		ws[title] = max(minTitle, width-used)
	}
	return ws
}

func customWidth(c column, tasks []todo.Task) int {
	limit := maxText
	switch c.custom.Type {
	case todo.TypeNumber:
		limit = maxNumber
	case todo.TypeSelect:
		limit = maxSelect
	case todo.TypeDate:
		limit = maxDate
	case todo.TypeCheckbox:
		limit = max(boxWidth, min(ansi.StringWidth(c.name()), maxNumber))
	}
	w := max(boxWidth, ansi.StringWidth(c.name()))
	for _, t := range tasks {
		w = max(w, ansi.StringWidth(c.text(t)))
	}
	return min(w, limit)
}

// parseDate reads text typed into a Date cell of column c, whose member
// in the task's collection is mem. Blank text is an empty value (nil).
func parseDate(c column, mem todo.Column, s string) (todo.Value, error) {
	d, err := c.dates.Parse(s)
	switch {
	case err != nil:
		return nil, err
	case d.IsZero():
		return nil, nil
	case d.HasTime && !mem.HasTime:
		return nil, fmt.Errorf("%s has no time of day: type a date only, like %s", c.name(), c.dates.Example(false))
	}
	return d, nil
}
