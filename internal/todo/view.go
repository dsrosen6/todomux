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
	// Tasks are the view's tasks after filtering and sorting. With no
	// sorts they are in creation order.
	Tasks []Task
}
