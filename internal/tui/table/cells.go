package table

import (
	"slices"
	"strings"
	"time"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/datefmt"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/values"
)

// column is one column as the table shows it: the built-in Title, or one
// of the view's other columns (custom columns, Created and Updated).
type column struct {
	kind kind
	// custom is the column: one of the view's, or for Title a Text column
	// with [todo.TitleColumnID] and the collection's name for it.
	custom todo.ViewColumn
	dates  datefmt.Format // how a Date column shows its values
}

type kind int

const (
	titleColumn kind = iota
	customColumn
)

// columnsOf lists the columns a view result shows: Title, then the other
// columns that aren't hidden, in the order the service gave them.
func columnsOf(r todo.ViewResult, dates datefmt.Format) []column {
	cols := []column{{kind: titleColumn, custom: todo.ViewColumn{Column: r.Collection.Title()}}}
	for _, vc := range r.Columns {
		if !vc.Hidden {
			cols = append(cols, column{kind: customColumn, custom: vc, dates: dates})
		}
	}
	return cols
}

// titleIndex returns the index of Title in cols.
func titleIndex(cols []column) int {
	return max(0, slices.IndexFunc(cols, func(c column) bool { return c.kind == titleColumn }))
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

func (c column) name() string { return c.custom.Name }

// typ is the type of the column's values: Title's is Text.
func (c column) typ() todo.ColumnType { return c.custom.Type }

// sortable reports whether the view can sort by the column: not by a
// Multi-select column or the body.
func (c column) sortable() bool {
	return c.custom.Sortable()
}

// sortID is the ID a view's sorts name the column by: Title's reserved
// ID, or a custom column's own.
func (c column) sortID() todo.ColumnID { return c.custom.ID }

// builtin reports whether the column is Title, which can't be deleted,
// retyped, moved or hidden.
func (c column) builtin() bool { return c.kind == titleColumn }

// fixed reports whether the column is built in, so it can be renamed
// but not deleted or retyped: Title, Created, Updated or the body.
func (c column) fixed() bool { return todo.IsBuiltIn(c.custom.ID) }

// stamp reports whether the column is Created or Updated: built in too,
// but placed like a custom column. It can't be deleted or retyped, and
// its cells can't be edited.
func (c column) stamp() bool { return todo.IsStamp(c.custom.ID) }

// rightAligned reports whether the column's cells hug the right edge.
func (c column) rightAligned() bool { return c.typ() == todo.TypeNumber }

// text returns a task's cell as the table shows it, "" when empty: a
// value of several lines shows its first (see [textfield.FirstLine]).
func (c column) text(t todo.Task) string {
	return textfield.FirstLine(c.full(t))
}

// full returns a task's cell as text, the way it is typed, line breaks
// included.
func (c column) full(t todo.Task) string {
	if c.kind == titleColumn {
		return t.Title
	}
	v, _ := c.custom.Value(t)
	return values.Show(c.custom.Column, v, c.dates)
}

// colors returns the colors of the labels in task t's cell, drawn as lines:
// see [values.LineColors].
func (c column) colors(t todo.Task, lines []string) [][]todo.Color {
	if !c.picked() {
		return nil
	}
	v, _ := c.custom.Value(t)
	return values.LineColors(c.custom.Column, v, c.full(t), lines)
}

// lines reports whether task t's cell is edited on the task page rather
// than in the cell: it holds more than one line, or it is the body,
// whose home is the page.
func (c column) lines(t todo.Task) bool {
	return c.kind == customColumn && (c.custom.ID == todo.BodyColumnID || strings.Contains(c.full(t), "\n"))
}

// marked reports whether task t's cell is followed by [widget.BodyMark]:
// it is Title's, and the task has a body.
func (c column) marked(t todo.Task) bool {
	return c.kind == titleColumn && t.Body != ""
}

// typed reports whether the column's cells are edited by typing text, as
// opposed to toggled (Checkbox) or picked (Select). Created and Updated
// are not edited at all.
func (c column) typed() bool {
	if c.kind == titleColumn {
		return true
	}
	if c.stamp() {
		return false
	}
	return values.Typed(c.custom.Type)
}

// picked reports whether the column's cells are edited with a picker of
// options or statuses.
func (c column) picked() bool {
	switch c.custom.Type {
	case todo.TypeSelect, todo.TypeMultiSelect, todo.TypeStatus:
		return c.kind == customColumn
	}
	return false
}

// toggled reports whether the column's cells are checkboxes to toggle.
func (c column) toggled() bool {
	return c.kind == customColumn && c.custom.Type == todo.TypeCheckbox
}

// parseDate reads text typed into a Date cell of column c. Words such
// as "fri" are resolved now, to a fixed date. Blank text is an empty
// value (nil).
func (m *Model) parseDate(c column, s string) (todo.Value, error) {
	return values.Parse(c.custom.Column, s, c.dates, time.Now(), m.env.QueryOptions.WeekStart)
}
