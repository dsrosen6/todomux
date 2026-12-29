package todo

import (
	"math"
	"slices"
	"strconv"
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
	ID   ViewID   `json:"id,omitzero"`
	Name string   `json:"name"`
	Type ViewType `json:"type"`
	// Collection is the collection whose tasks the view shows. Its
	// filter, sorts, column entries, Number column and check refer only
	// to that collection's columns (and to Title).
	Collection CollectionID `json:"collection"`
	// Sorts order the view's tasks, first key first. With none, tasks
	// have their collection's order (see [Service.MoveTasks]).
	Sorts []Sort `json:"sorts,omitzero"`
	// Columns place the view's columns in a table: their order and which
	// are hidden. Columns not listed come after the listed ones, shown.
	// See [ColumnEntry].
	Columns []ColumnEntry `json:"columns,omitzero"`
	// Pin is the last column of the run pinned to a Table's left edge:
	// it and every column before it, Title first, stay in view while
	// the rest scroll sideways. 0 pins nothing; Title pins Title alone.
	// See [View.Pinned].
	Pin ColumnID `json:"pin,omitzero"`
	// Number holds a Number view's settings. Other view types keep them,
	// so switching the type back and forth loses nothing.
	Number NumberSettings `json:"number,omitzero"`
	// Filter decides which of the collection's tasks the view shows.
	Filter Filter `json:"filter,omitempty"`
	// Check is what a Checklist's boxes show and toggle, and what space
	// toggles in a Table. Other view types keep it, like Number.
	Check Check `json:"check,omitzero"`
	// Locked is set while the view is locked against changes. Only
	// [Service.LockView] changes it: a save ignores it.
	Locked bool `json:"locked,omitzero"`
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

// NumberStyle is how a number is drawn.
type NumberStyle string

const (
	// NumberSolid and NumberThin are big digits, in solid blocks or in
	// thin, rounded lines, where there is room for them.
	NumberSolid NumberStyle = "solid"
	NumberThin  NumberStyle = "thin"
	// NumberPlain is ordinary text.
	NumberPlain NumberStyle = "plain"
)

// NumberStyles lists every style, in the order they are offered.
var NumberStyles = []NumberStyle{NumberSolid, NumberThin, NumberPlain}

// Valid reports whether s is a known style or empty.
func (s NumberStyle) Valid() bool {
	return s == "" || slices.Contains(NumberStyles, s)
}

// NumberSettings are what a Number view shows. The zero value counts the
// view's tasks with no title, prefix or suffix, in the client's own style.
type NumberSettings struct {
	Aggregate Aggregate `json:"aggregate,omitzero"`
	// Column is the Number column that Sum, Avg, Min and Max reduce. 0,
	// or a column that is not a Number column of the view's collection,
	// gives no value, for a Sum too.
	Column ColumnID `json:"column,omitzero"`
	// Title is shown above the number, if set.
	Title string `json:"title,omitzero"`
	// Prefix and Suffix are shown around the number, as in "$120" or
	// "14 h".
	Prefix string `json:"prefix,omitzero"`
	Suffix string `json:"suffix,omitzero"`
	// Style is how the number is drawn. Empty leaves it to each client's
	// own setting.
	Style NumberStyle `json:"style,omitzero"`
}

// ShowCalculated is a Number view's number, [ViewResult.Number], as every
// client shows it between the prefix and suffix: with at most two decimal
// places and no trailing zeros. A task's own number is never rounded.
func ShowCalculated(n float64) string {
	// From 2^53 on a float64 has no decimals, and multiplying could change it
	// or overflow.
	if math.Abs(n) < 1<<53 {
		n = math.Round(n*100) / 100
	}
	if n == 0 {
		n = 0 // no "-0"
	}
	return strconv.FormatFloat(n, 'f', -1, 64)
}

// QueryOptions are how the client reads dates. They go with every call
// whose result depends on them, so that one service can serve clients in
// different zones and with different settings.
type QueryOptions struct {
	// Zone is the client's time zone. The service takes the time from its
	// own clock and reads it in Zone, for what day it is and for tasks'
	// Created and Updated. It should be a named zone rather than a fixed
	// offset, so that times on the other side of a daylight saving change
	// read right. nil is the service's own zone, that of its clock.
	//
	// [time.Local] serves within one process; its name, "Local", means
	// nothing to another machine.
	Zone *time.Location
	// WeekStart is the first day of the week for relative dates such as
	// "this week".
	WeekStart time.Weekday
}

// Today is what day it is for the client at now.
func (o QueryOptions) Today(now time.Time) Date {
	if o.Zone != nil {
		now = now.In(o.Zone)
	}
	return DateOf(now, false)
}

// A TaskQuery is a one-off question about a collection's tasks, as
// [Service.FindTasks] answers it. The zero TaskQuery asks for all of them
// in the collection's order.
type TaskQuery struct {
	// Filter and Sorts are as a [View]'s.
	Filter Filter `json:"filter,omitempty"`
	Sorts  []Sort `json:"sorts,omitzero"`
	// Search keeps the tasks in which every word of it, separated by
	// spaces, is somewhere, ignoring case: in the title, the body or a
	// custom column's value, as text, as the labels of its options or
	// status, or as a number or date in ISO form. A word may be a part of
	// a longer one, and each may be in another column. Blank searches for
	// nothing and keeps every task.
	Search string `json:"search,omitzero"`
}

// A ViewResult is what a view shows: computed by the service, rendered by
// the client.
type ViewResult struct {
	View View `json:"view"`
	// Collection is the view's collection.
	Collection Collection `json:"collection"`
	// Columns are the collection's custom columns and its body, Created
	// and Updated columns, in the order the view's column entries give;
	// those with no entry follow, custom columns shown and the built-ins
	// hidden (see [HiddenByDefault]). Hidden columns are listed too,
	// flagged: they still work in filters and sorts. Title is not listed: every view shows it, first,
	// named as Collection's TitleName says.
	Columns []ViewColumn `json:"columns,omitzero"`
	// Tasks are the view's tasks after filtering and sorting. With no
	// sorts they are in the collection's order.
	Tasks []Task `json:"tasks,omitzero"`
	// Hidden is how many of the collection's tasks the filter hid, so
	// that a client can tell an empty view from an over-strict filter.
	Hidden int `json:"hidden,omitzero"`
	// Number is a Number view's aggregate over Tasks. It is nil for other
	// view types, and when there is no value: the average, minimum or
	// maximum of no values, or anything but a count with no Number column
	// to reduce (see [NumberSettings.Column]). A count or sum of nothing
	// is 0.
	Number *float64 `json:"number,omitzero"`
}

// A ViewColumn is one column of a view's result, as the view places it:
// a custom column, or the body, Created or Updated.
type ViewColumn struct {
	Column
	// Hidden is set when the view's column entries hide the column: a
	// Table doesn't show it.
	Hidden bool `json:"hidden,omitzero"`
}

// Value returns t's value in the column. ok is false when the value is
// empty. Title's value is the task's title as Text, and the body's its
// body. Created's and
// Updated's are the task's times as Dates with a time of day: the wall
// clock of each time in its own location, to the minute.
func (c ViewColumn) Value(t Task) (v Value, ok bool) {
	switch c.ID {
	case TitleColumnID:
		return Text(t.Title), t.Title != ""
	case BodyColumnID:
		return Text(t.Body), t.Body != ""
	case CreatedColumnID:
		return stampValue(t.Created)
	case UpdatedColumnID:
		return stampValue(t.Updated)
	}
	v, ok = t.Values[c.ID]
	return v, ok
}

func stampValue(t time.Time) (Value, bool) {
	if t.IsZero() {
		return nil, false
	}
	return DateOf(t, true), true
}
