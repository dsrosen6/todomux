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
	// TitleName is what the collection calls its Title column, the one
	// built-in column every collection has. It starts as [TitleColumn].
	TitleName string
	// TaskCount is the number of tasks in the collection when it was read.
	TaskCount int
	// Defaults are what custom columns start as in each new task, by
	// column ID: the collection's default task. Title has none. A column
	// with no default starts empty. Nil when there are none.
	Defaults map[ColumnID]Default
}

// A Task is one row in a collection. Every task has a Title, plus values
// for its collection's custom columns.
type Task struct {
	ID           TaskID
	CollectionID CollectionID
	Title        string
	// Values holds the task's custom column values. A missing key means the
	// value is empty.
	Values map[ColumnID]Value
}

// A TaskPatch changes some of a task's fields; nil or empty fields are left
// unchanged.
type TaskPatch struct {
	Title *string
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
