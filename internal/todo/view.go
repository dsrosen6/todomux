package todo

import "time"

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
	// Columns are the custom columns the view shows, in order, each
	// aligned across the view's sources. Title and Done are not listed:
	// every view has them.
	Columns []ViewColumn
	// Tasks are the view's tasks after filtering and sorting. With no
	// sorts they are in creation order.
	Tasks []Task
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
