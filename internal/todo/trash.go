package todo

import (
	"strings"
	"time"
)

// TrashDays is how many days a deleted thing stays in the Trash before it
// is removed for good.
const TrashDays = 30

// TrashKind says what kind of thing is in the Trash. Its string form is
// stable, so that it can cross a process boundary.
type TrashKind string

const (
	TrashTask       TrashKind = "task"
	TrashCollection TrashKind = "collection"
	TrashView       TrashKind = "view"
	TrashCanvas     TrashKind = "canvas"
	TrashColumn     TrashKind = "column"
)

// TrashKinds is every TrashKind.
var TrashKinds = []TrashKind{TrashTask, TrashCollection, TrashView, TrashCanvas, TrashColumn}

// A TrashRef names a thing in the Trash: its kind and the ID it had, which
// it has again once restored.
type TrashRef struct {
	Kind TrashKind `json:"kind"`
	ID   int64     `json:"id"`
}

// InTrash returns the TrashRef of the task, collection, view, canvas or
// column with the given ID.
func InTrash[ID TaskID | CollectionID | ViewID | CanvasID | ColumnID](id ID) TrashRef {
	var kind TrashKind
	switch any(id).(type) {
	case TaskID:
		kind = TrashTask
	case CollectionID:
		kind = TrashCollection
	case ViewID:
		kind = TrashView
	case CanvasID:
		kind = TrashCanvas
	case ColumnID:
		kind = TrashColumn
	}
	return TrashRef{Kind: kind, ID: int64(id)}
}

// A TrashEntry is one deleted thing in the Trash. A collection deleted
// with its tasks, columns and views is one entry.
type TrashEntry struct {
	TrashRef
	// Name is its name, or a task's title.
	Name string `json:"name"`
	// Collection is the collection it was deleted from, and
	// CollectionName that collection's name now: for a task, a view and a
	// column.
	Collection     CollectionID `json:"collection,omitzero"`
	CollectionName string       `json:"collection_name,omitzero"`
	// Deleted is when it was deleted, in UTC.
	Deleted time.Time `json:"deleted"`
	// DaysLeft is in how many days it is removed for good, counting a
	// part of a day as one: [TrashDays] for something just deleted.
	DaysLeft int `json:"days_left"`
	// Tasks and Views count what is lost with it: a collection's tasks
	// and views, and the tasks with a value in a column.
	Tasks int `json:"tasks,omitzero"`
	Views int `json:"views,omitzero"`
	// ViewNames are the names of a collection's views, in creation order:
	// those that Views counts, and any deleted before the collection.
	ViewNames []string `json:"view_names,omitzero"`
}

// FindTrashed finds a thing of the given kind by name, ignoring case, in
// trash, as [Service.ListTrash] gives it. It returns the thing's own name
// and the entry that brings it back: its own, or for a view that has none,
// the entry of the collection it is in, so of another kind. With several of
// one name, it is the one deleted last.
func FindTrashed(trash []TrashEntry, kind TrashKind, name string) (string, TrashEntry, bool) {
	name = strings.TrimSpace(name)
	for _, e := range trash {
		if e.Kind == kind && strings.EqualFold(e.Name, name) {
			return e.Name, e, true
		}
	}
	if kind == TrashView {
		for _, e := range trash {
			for _, v := range e.ViewNames {
				if strings.EqualFold(v, name) {
					return v, e, true
				}
			}
		}
	}
	return "", TrashEntry{}, false
}

// Trashed is a thing in the Trash as it is stored, from which the service
// works out the [TrashEntry] it lists.
type Trashed struct {
	TrashRef
	Name       string
	Collection CollectionID
	Deleted    time.Time
	// Tasks is as in TrashEntry.
	Tasks int
	// WithCollection: it is a view that was deleted along with its
	// collection, so it has no entry of its own and returns with it.
	WithCollection bool
}
