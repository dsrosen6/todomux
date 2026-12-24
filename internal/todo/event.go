package todo

// EventKind says what kind of change an [Event] reports. Its string form
// is stable, so that it can cross a process boundary.
type EventKind string

const (
	// CollectionCreated: a collection was created. CollectionID is set.
	CollectionCreated EventKind = "collection.created"
	// CollectionUpdated: a collection was renamed, or moved among
	// the others. CollectionID is set.
	CollectionUpdated EventKind = "collection.updated"
	// CollectionDeleted: a collection went to the Trash, with its tasks
	// and columns (they get no events of their own). CollectionID is set.
	// The views and canvases the delete changed each get their own event:
	// ViewDeleted and CanvasUpdated.
	CollectionDeleted EventKind = "collection.deleted"

	// ColumnCreated, ColumnUpdated and ColumnDeleted: a collection's
	// columns changed. CollectionID is the collection. Deleting a column
	// also takes its values from the tasks, and restoring one brings them
	// back, with no task events.
	ColumnCreated EventKind = "column.created"
	ColumnUpdated EventKind = "column.updated"
	ColumnDeleted EventKind = "column.deleted"

	// TaskCreated, TaskUpdated and TaskDeleted: tasks changed, or moved
	// among the others (TaskUpdated).
	// CollectionID is the collection they are in, and TaskIDs lists them.
	TaskCreated EventKind = "task.created"
	TaskUpdated EventKind = "task.updated"
	TaskDeleted EventKind = "task.deleted"

	// ViewCreated and ViewUpdated: a view was saved, locked or unlocked, or
	// moved among the others. ViewDeleted: a view was deleted; the canvases
	// whose widgets showed it each get a CanvasUpdated too. ViewID is set.
	ViewCreated EventKind = "view.created"
	ViewUpdated EventKind = "view.updated"
	ViewDeleted EventKind = "view.deleted"

	// CanvasCreated and CanvasUpdated: a canvas was saved, locked or
	// unlocked, or moved among the others. CanvasID is set.
	CanvasCreated EventKind = "canvas.created"
	CanvasUpdated EventKind = "canvas.updated"
	// CanvasDeleted: a canvas was deleted. CanvasID is set.
	CanvasDeleted EventKind = "canvas.deleted"

	// TrashPurged: things were removed from the Trash for good. Nothing
	// but the Trash shows any change. No IDs are set. What goes to the
	// Trash is reported as deleted (TaskDeleted, ViewDeleted, …), and what
	// is restored from it as created, with a ViewUpdated or CanvasUpdated
	// for each view or canvas that shows it again.
	TrashPurged EventKind = "trash.purged"

	// Resync means "anything may have changed": re-read everything shown.
	// It replaces events a subscriber fell too far behind to receive, and
	// reports changes the service can't describe, such as another
	// process's writes. No IDs are set.
	Resync EventKind = "resync"

	// DayChanged: the client's local date changed, at midnight or on
	// waking from sleep, so views with a relative date (see
	// [Filter.UsesRelativeDate]) may show different tasks. No IDs are
	// set.
	DayChanged EventKind = "day.changed"
)

// An Event reports that something changed. Events are invalidations: they
// say what changed, never the new data, and a client re-reads what it
// shows (see [Service.Subscribe]). Only the IDs the kind describes are
// set.
type Event struct {
	Kind         EventKind    `json:"kind"`
	CollectionID CollectionID `json:"collection_id,omitzero"`
	TaskIDs      []TaskID     `json:"task_ids,omitzero"`
	ViewID       ViewID       `json:"view_id,omitzero"`
	CanvasID     CanvasID     `json:"canvas_id,omitzero"`
}

// Affects reports whether e may change what v shows: it is a Resync, it
// touches v itself or v's collection, or it is a
// DayChanged and v's filter uses a relative date. A client showing v
// re-runs its query when it does.
func (e Event) Affects(v View) bool {
	switch {
	case e.Kind == Resync:
		return true
	case e.Kind == DayChanged:
		return v.Filter.UsesRelativeDate()
	case e.ViewID != 0 && e.ViewID == v.ID:
		return true
	case e.CollectionID != 0 && e.CollectionID == v.Collection:
		return true
	}
	return false
}
