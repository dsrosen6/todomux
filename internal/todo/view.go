package todo

import (
	"slices"
	"time"
)

// ViewID identifies a [View].
type ViewID int64

// ViewType is how a view renders its tasks.
type ViewType string

const (
	ViewChecklist ViewType = "checklist"
	ViewTable     ViewType = "table"
	ViewNumber    ViewType = "number"
)

// Valid reports whether t is a known view type.
func (t ViewType) Valid() bool {
	switch t {
	case ViewChecklist, ViewTable, ViewNumber:
		return true
	}
	return false
}

// A View is a named, saved way of looking at tasks. Views are saved and
// read as whole objects.
type View struct {
	ID   ViewID
	Name string
	Type ViewType
	// Sources are the collections the view draws tasks from, in the order
	// the user chose them. A view always has at least one.
	Sources []CollectionID
	// Sorts order the view's tasks, first key first. With none, tasks
	// keep creation order.
	Sorts []Sort
	// Columns place the view's columns in a table: their order and which
	// are hidden. Columns not listed come after the listed ones, shown.
	// See [ColumnEntry].
	Columns []ColumnEntry
	// Number holds a Number view's settings. Other view types keep them,
	// so switching the type back and forth loses nothing.
	Number NumberSettings
	// Filter decides which of the sources' tasks the view shows.
	Filter Filter
}

// Aggregate is how a Number view reduces its tasks to one number.
type Aggregate string

const (
	// AggCount counts the view's tasks. An empty Aggregate counts too.
	AggCount Aggregate = "count"
	// AggSum, AggAvg, AggMin and AggMax reduce the values of one Number
	// column, skipping tasks with no value.
	AggSum Aggregate = "sum"
	AggAvg Aggregate = "avg"
	AggMin Aggregate = "min"
	AggMax Aggregate = "max"
)

// Aggregates lists every aggregate, in the order they are offered.
var Aggregates = []Aggregate{AggCount, AggSum, AggAvg, AggMin, AggMax}

// Valid reports whether a is a known aggregate or empty (a count).
func (a Aggregate) Valid() bool {
	return a == "" || slices.Contains(Aggregates, a)
}

// String returns how the aggregate is shown to the user, such as "Average".
func (a Aggregate) String() string {
	switch a {
	case AggCount, "":
		return "Count"
	case AggSum:
		return "Sum"
	case AggAvg:
		return "Average"
	case AggMin:
		return "Minimum"
	case AggMax:
		return "Maximum"
	}
	return string(a)
}

// NeedsColumn reports whether a reduces a column's values rather than
// counting tasks.
func (a Aggregate) NeedsColumn() bool {
	return a != AggCount && a != ""
}

// NumberSettings are what a Number view shows. The zero value counts the
// view's tasks with no title, prefix or suffix.
type NumberSettings struct {
	Aggregate Aggregate
	// Column is the Number column that Sum, Avg, Min and Max reduce: the
	// aligned view column that this column is a member of, so values of
	// every source with a member count. 0, or a column that is not a
	// Number member of the view's columns, gives no values.
	Column ColumnID
	// Title is shown above the number, if set.
	Title string
	// Prefix and Suffix are shown around the number, as in "$120" or
	// "14 h".
	Prefix, Suffix string
}

// QueryOptions are the client's settings that affect a view's results.
type QueryOptions struct {
	// WeekStart is the first day of the week for relative dates such as
	// "this week".
	WeekStart time.Weekday
}

// A ViewResult is what a view shows: computed by the service, rendered by
// the client.
type ViewResult struct {
	View View
	// Columns are the view's custom columns, each aligned across the
	// view's sources, in the order its column entries give. Hidden
	// columns are listed too, flagged: they still work in filters and
	// sorts. Title and Done are not listed: every view has them, and
	// whether Done is hidden is [View.Hidden] of [DoneColumnID].
	Columns []ViewColumn
	// Tasks are the view's tasks after filtering and sorting. With no
	// sorts they are in creation order.
	Tasks []Task
	// Sources are the view's source collections, in the view's order, so
	// a client can name a task's collection.
	Sources []Collection
	// Collection places the virtual Collection column of a view with
	// more than one source; it is nil for a single-source view, which
	// never shows it. See [ViewResult.Layout].
	Collection *CollectionPlace
	// Hidden is how many of the sources' tasks the filter hid, so that a
	// client can tell an empty view from an over-strict filter.
	Hidden int
	// Number is a Number view's aggregate over Tasks. It is nil for other
	// view types, and when there is no value: the average, minimum or
	// maximum of no values. A count or sum of nothing is 0.
	Number *float64
}

// CollectionPlace is where a multi-source view's virtual Collection column
// goes: before Columns[At] (At is len(Columns) for last), hidden or not.
// It takes its place from its column entry ([CollectionColumnID]) as a
// custom column does, and comes first, right after Title, when it has
// none.
type CollectionPlace struct {
	At     int
	Hidden bool
}

// CollectionColumn is the name of the virtual Collection column.
const CollectionColumn = "Collection"

// Layout returns r's columns as a Table lays them out: Columns with, in a
// multi-source view, the virtual Collection column in its place. That
// column has one member, a Column with [CollectionColumnID] (see
// [ViewColumn.IsCollection]), so [View.Arrange] takes the list back,
// keeping its place.
func (r ViewResult) Layout() []ViewColumn {
	if r.Collection == nil {
		return r.Columns
	}
	c := ViewColumn{
		Name:    CollectionColumn,
		Type:    TypeText,
		Members: []Column{{ID: CollectionColumnID, Name: CollectionColumn, Type: TypeText}},
		Hidden:  r.Collection.Hidden,
	}
	at := max(0, min(r.Collection.At, len(r.Columns)))
	return slices.Insert(slices.Clone(r.Columns), at, c)
}

// Source returns the source collection with the given ID.
func (r ViewResult) Source(id CollectionID) (Collection, bool) {
	i := slices.IndexFunc(r.Sources, func(c Collection) bool { return c.ID == id })
	if i < 0 {
		return Collection{}, false
	}
	return r.Sources[i], true
}

// A ViewColumn is one custom column of a view's result: the columns of the
// view's sources that share a name (ignoring case) and a type, lined up as
// one. In a single-source view each has exactly one member.
type ViewColumn struct {
	// Name is the first member's name.
	Name string
	Type ColumnType
	// Members are the aligned columns, at most one per source collection,
	// in source order. A source with no member shows the column blank.
	Members []Column
	// Hidden is set when the view's column entries hide the column: a
	// Table doesn't show it.
	Hidden bool
}

// IsCollection reports whether c is the virtual Collection column of
// [ViewResult.Layout].
func (c ViewColumn) IsCollection() bool {
	return len(c.Members) == 1 && c.Members[0].ID == CollectionColumnID
}

// Member returns the column's member in the given collection.
func (c ViewColumn) Member(id CollectionID) (Column, bool) {
	for _, m := range c.Members {
		if m.CollectionID == id {
			return m, true
		}
	}
	return Column{}, false
}

// Value returns t's value in the column. ok is false when the value is
// empty or t's collection has no member of the column.
func (c ViewColumn) Value(t Task) (v Value, ok bool) {
	m, ok := c.Member(t.CollectionID)
	if !ok {
		return nil, false
	}
	v, ok = t.Values[m.ID]
	return v, ok
}
