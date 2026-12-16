// Package todo holds todomux's domain: collections, columns and tasks, the
// [Service] interface every client talks to, and the sentinel errors that
// Service implementations wrap.
//
// It imports nothing from the rest of todomux, so the TUI, the CLI and later
// adapters (an HTTP client, a Postgres store) can all depend on it.
package todo

import "time"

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
	// TitleName is what the collection calls its Title column, the one
	// built-in column every collection has. It starts as [TitleColumn].
	TitleName string
	// CreatedName and UpdatedName are what the collection calls its
	// Created and Updated columns, the built-in columns showing when each
	// task was created and last changed. They start as [CreatedColumn]
	// and [UpdatedColumn].
	CreatedName, UpdatedName string
	// BodyName is what the collection calls its body column, the
	// built-in Text column holding each task's [Task.Body]. It starts as
	// [BodyColumn].
	BodyName string
	// TaskCount is the number of tasks in the collection when it was read.
	TaskCount int
	// Defaults are what custom columns start as in each new task, by
	// column ID: the collection's default task. Title has none. A column
	// with no default starts empty. Nil when there are none.
	Defaults map[ColumnID]Default
	// BodyDefault is the text each new task's body starts as, like a
	// Notion page template: "" for none.
	BodyDefault string
}

// A Task is one row in a collection. Every task has a Title and a body,
// plus values for its collection's custom columns.
type Task struct {
	ID           TaskID
	CollectionID CollectionID
	Title        string
	// Body is the task's free text, which may run to many lines: the
	// value of its collection's body column. "" is an empty body.
	Body string
	// Values holds the task's custom column values. A missing key means the
	// value is empty.
	Values map[ColumnID]Value
	// Created is when the task was created, and Updated when its title or
	// values last changed: the values of its collection's Created and
	// Updated columns. They are kept by the service, which ignores them
	// in what clients send. A service returns them in the location of its
	// clock, so that they read as the user's wall clock (see
	// [ViewColumn.Value]).
	Created, Updated time.Time
}

// A TaskPatch changes some of a task's fields; nil or empty fields are left
// unchanged.
type TaskPatch struct {
	Title *string
	// Body replaces the task's body; a pointer to "" empties it.
	Body *string
	// Set gives custom columns new values.
	Set map[ColumnID]Value
	// Clear empties custom columns.
	Clear []ColumnID
}

// Apply returns t with p applied, as a service stores it when p is
// valid: Clear first, then Set. An empty value in Set (such as an
// unchecked Checkbox) clears the column, since empty values are never
// stored.
func (t Task) Apply(p TaskPatch) Task {
	if p.Title != nil {
		t.Title = *p.Title
	}
	if p.Body != nil {
		t.Body = *p.Body
	}
	if len(p.Set) == 0 && len(p.Clear) == 0 {
		return t
	}
	values := make(map[ColumnID]Value, len(t.Values)+len(p.Set))
	for id, v := range t.Values {
		values[id] = v
	}
	for _, id := range p.Clear {
		delete(values, id)
	}
	for id, v := range p.Set {
		if IsEmpty(v) {
			delete(values, id)
		} else {
			values[id] = v
		}
	}
	if len(values) == 0 {
		values = nil
	}
	t.Values = values
	return t
}

// CheckPatch returns the patch that checks (or unchecks) the Checkbox
// column with the given ID.
func CheckPatch(id ColumnID, checked bool) TaskPatch {
	if checked {
		return TaskPatch{Set: map[ColumnID]Value{id: Checkbox(true)}}
	}
	return TaskPatch{Clear: []ColumnID{id}}
}

// IsEmpty reports whether v is an empty value: nil, an empty Text, an
// unchecked Checkbox, a zero Date, Select or Status, or an empty MultiSelect.
// Empty values are stored as no value at all.
func IsEmpty(v Value) bool {
	switch v := v.(type) {
	case nil:
		return true
	case Text:
		return v == ""
	case Checkbox:
		return !bool(v)
	case Date:
		return v.IsZero()
	case Select:
		return v == 0
	case Status:
		return v == 0
	case MultiSelect:
		return len(v) == 0
	}
	return false
}
