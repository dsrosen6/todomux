// Package todo holds todomux's domain: collections, columns and tasks, the
// [Service] interface every client talks to, and the sentinel errors that
// Service implementations wrap.
//
// It imports nothing from the rest of todomux, so the TUI, the CLI and later
// adapters (an HTTP client, a Postgres store) can all depend on it.
package todo

// IDs are assigned by the store. Each entity has its own type so that a
// task ID can't be passed where a collection ID is expected.
type (
	CollectionID int64
	ColumnID     int64
	OptionID     int64
	TaskID       int64
)

// A Collection is a user-created set of tasks sharing one schema of columns.
type Collection struct {
	ID   CollectionID
	Name string
	// TaskCount is the number of tasks in the collection when it was read.
	TaskCount int
}

// A Task is one row in a collection. Every task has a Title and a Done
// state, plus values for its collection's custom columns.
type Task struct {
	ID           TaskID
	CollectionID CollectionID
	Title        string
	Done         bool
	// Values holds the task's custom column values. A missing key means the
	// value is empty.
	Values map[ColumnID]Value
}

// A TaskPatch changes some of a task's fields; nil or empty fields are left
// unchanged.
type TaskPatch struct {
	Title *string
	Done  *bool
	// Set gives custom columns new values.
	Set map[ColumnID]Value
	// Clear empties custom columns.
	Clear []ColumnID
}
