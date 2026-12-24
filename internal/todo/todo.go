// Package todo holds todomux's domain: collections, columns and tasks, the
// [Service] interface every client talks to, and the sentinel errors that
// Service implementations wrap.
//
// It imports nothing from the rest of todomux, so the TUI, the CLI and later
// adapters (an HTTP client, a Postgres store) can all depend on it.
//
// The json tags name fields on the wire between a todomux server and its
// clients. The format itself, and the JSON form of the types that need
// more than tags ([Value], [Node], [DateOperand], [QueryOptions]), is
// internal/wire's. Stores have formats of their own and don't use the tags.
package todo

import (
	"slices"
	"time"
)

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
	ID   CollectionID `json:"id"`
	Name string       `json:"name"`
	// TitleName is what the collection calls its Title column, the one
	// built-in column every collection has. It starts as [TitleColumn].
	TitleName string `json:"title_name,omitzero"`
	// CreatedName and UpdatedName are what the collection calls its
	// Created and Updated columns, the built-in columns showing when each
	// task was created and last changed. They start as [CreatedColumn]
	// and [UpdatedColumn].
	CreatedName string `json:"created_name,omitzero"`
	UpdatedName string `json:"updated_name,omitzero"`
	// BodyName is what the collection calls its body column, the
	// built-in Text column holding each task's [Task.Body]. It starts as
	// [BodyColumn].
	BodyName string `json:"body_name,omitzero"`
	// TaskCount is the number of tasks in the collection when it was read.
	TaskCount int `json:"task_count"`
	// Defaults are what custom columns start as in each new task, by
	// column ID: the collection's default task. Title has none. A column
	// with no default starts empty. Nil when there are none.
	Defaults map[ColumnID]Default `json:"defaults,omitzero"`
	// BodyDefault is the text each new task's body starts as, like a
	// Notion page template: "" for none.
	BodyDefault string `json:"body_default,omitzero"`
	// Check is the collection's "Done when": the check its new views start
	// with, and what marks its tasks done where no view is concerned. Each
	// view has its own from then on (see [View.Check]). It is none while
	// the column it names is in the Trash.
	Check Check `json:"check,omitzero"`
}

// A Task is one row in a collection. Every task has a Title and a body,
// plus values for its collection's custom columns.
type Task struct {
	ID           TaskID       `json:"id,omitzero"`
	CollectionID CollectionID `json:"collection_id"`
	Title        string       `json:"title"`
	// Body is the task's free text, which may run to many lines: the
	// value of its collection's body column. "" is an empty body.
	Body string `json:"body,omitzero"`
	// Values holds the task's custom column values. A missing key means the
	// value is empty.
	Values map[ColumnID]Value `json:"values,omitzero"`
	// Created is when the task was created, and Updated when its title or
	// values last changed: the values of its collection's Created and
	// Updated columns. They are kept by the service, which ignores them
	// in what clients send. A service returns them in the location of its
	// clock, so that they read as the user's wall clock (see
	// [ViewColumn.Value]).
	Created time.Time `json:"created,omitzero"`
	Updated time.Time `json:"updated,omitzero"`
}

// A TaskPatch changes some of a task's fields; nil or empty fields are left
// unchanged.
type TaskPatch struct {
	Title *string `json:"title,omitzero"`
	// Body replaces the task's body; a pointer to "" empties it.
	Body *string `json:"body,omitzero"`
	// Set gives custom columns new values.
	Set map[ColumnID]Value `json:"set,omitzero"`
	// Clear empties custom columns.
	Clear []ColumnID `json:"clear,omitzero"`
	// If makes the patch conditional: it is applied only while the task has
	// exactly these values, by column, nil for an empty one. Title and the
	// body are in it as Text, by their built-in columns' IDs.
	If map[ColumnID]Value `json:"if,omitzero"`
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

// SameValue reports whether a and b are the same value of a column: any two
// empty ones are, and two MultiSelects with the same options in any order.
func SameValue(a, b Value) bool {
	if IsEmpty(a) || IsEmpty(b) {
		return IsEmpty(a) && IsEmpty(b)
	}
	switch a := a.(type) {
	case Date:
		b, ok := b.(Date)
		return ok && a.HasTime == b.HasTime && a.Time.Equal(b.Time)
	case MultiSelect:
		b, ok := b.(MultiSelect)
		return ok && len(a) == len(b) && !slices.ContainsFunc(a, func(id OptionID) bool { return !slices.Contains(b, id) })
	}
	return a == b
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
