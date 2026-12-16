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
// a multi-source view's virtual Collection column, or one of the view's
// custom columns.
type column struct {
	kind kind
	// custom is a custom column, or the Collection column as
	// [todo.ViewResult.Layout] gives it.
	custom  todo.ViewColumn
	dates   datefmt.Format    // how a Date column shows its values
	sources []todo.Collection // the view's sources, for the Collection column
}

type kind int

const (
	doneColumn kind = iota
	titleColumn
	collectionColumn
	customColumn
)

// columnsOf lists the columns a view result shows: Done unless the view
// hides it, Title, then the custom columns (and, in a multi-source view,
// the Collection column) that aren't hidden, in the order the service gave
// them. Done and Title are pinned: see [place].
func columnsOf(r todo.ViewResult, dates datefmt.Format) []column {
	var cols []column
	if !r.View.Hidden(todo.DoneColumnID) {
		cols = append(cols, column{kind: doneColumn})
	}
	cols = append(cols, column{kind: titleColumn})
	for _, vc := range r.Layout() {
		if !vc.Hidden {
			cols = append(cols, columnOf(vc, dates, r.Sources))
		}
	}
	return cols
}

// columnOf returns the table column for vc, one of a result's
// [todo.ViewResult.Layout].
func columnOf(vc todo.ViewColumn, dates datefmt.Format, sources []todo.Collection) column {
	if vc.IsCollection() {
		return column{kind: collectionColumn, custom: vc, sources: sources}
	}
	return column{kind: customColumn, custom: vc, dates: dates}
}

// pinned returns how many of cols are pinned on the left: Done, when
// shown, and Title. Title is the last of them.
func pinned(cols []column) int {
	return slices.IndexFunc(cols, func(c column) bool { return c.kind == titleColumn }) + 1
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
	case collectionColumn:
		return todo.CollectionColumn
	}
	return c.custom.Name
}

// typ is the type of the column's values: Done is a Checkbox and Title is
// Text.
func (c column) typ() todo.ColumnType {
	switch c.kind {
	case doneColumn:
		return todo.TypeCheckbox
	case titleColumn, collectionColumn:
		return todo.TypeText
	}
	return c.custom.Type
}

// sortable reports whether the view can sort by the column: not by the
// Collection column, nor by a Multi-select column.
func (c column) sortable() bool {
	return c.kind != collectionColumn && c.typ().Sortable()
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

// builtin reports whether the column is Done, Title or Collection, which
// can't be renamed or deleted.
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
	case collectionColumn:
		if src := slices.IndexFunc(c.sources, func(s todo.Collection) bool { return s.ID == t.CollectionID }); src >= 0 {
			return c.sources[src].Name
		}
		return ""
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
	case doneColumn, collectionColumn:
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

// parseDate reads text typed into a Date cell of column c, whose member
// in the task's collection is mem. Words such as "fri" are resolved now,
// to a fixed date. Blank text is an empty value (nil).
func (m *Model) parseDate(c column, mem todo.Column, s string) (todo.Value, error) {
	d, err := c.dates.ParseAt(s, time.Now(), m.env.QueryOptions.WeekStart)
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
