package todo

import "context"

// Service is everything a client (the TUI, the CLI, a future server) can do
// with todomux data. Implementations are safe for concurrent use, and their
// errors wrap [ErrNotFound], [ErrInvalid] or [ErrConflict] where one applies.
type Service interface {
	// CreateCollection creates an empty collection. The name is trimmed,
	// must not be empty, and must be unique ignoring case.
	CreateCollection(ctx context.Context, name string) (Collection, error)
	// ListCollections returns every collection, with its task count, in
	// creation order.
	ListCollections(ctx context.Context) ([]Collection, error)
	// RenameCollection renames the collection with the given ID and
	// returns it as it now is. The name rules are CreateCollection's; a
	// collection may change the case of its own name. Views keep their
	// names. A missing collection is [ErrNotFound].
	RenameCollection(ctx context.Context, id CollectionID, name string) (Collection, error)
	// DeleteCollection deletes the collection with the given ID and, in
	// one transaction, everything that depends on it: its tasks and
	// columns; its place as a source of views drawing on other
	// collections too; the views it was the only source of, with every
	// widget showing them on every canvas emptied (as [Service.DeleteView]
	// does); and the filter conditions, sorts, column entries and Number
	// columns that referred to its columns (see [Service.DeleteColumns]).
	// A missing collection is [ErrNotFound].
	DeleteCollection(ctx context.Context, id CollectionID) error

	// ListColumns returns the custom columns of the collection with the
	// given ID, in creation order. A missing collection is [ErrNotFound].
	ListColumns(ctx context.Context, id CollectionID) ([]Column, error)
	// AddColumn adds a custom column to c.CollectionID, after its other
	// columns, and returns it with its assigned ID. c.ID is ignored. The
	// name is trimmed, must not be empty or a reserved name ([TitleColumn],
	// [DoneColumn]), and must be unique in the collection ignoring case
	// ([ErrConflict]). HasTime is only for Date columns and Options only for
	// Select and Multi-select ([ErrInvalid] otherwise). Option labels are
	// trimmed, must not be empty and must be unique in the column ignoring
	// case ([ErrInvalid]); the given option IDs are ignored and new ones
	// assigned, starting at 1. A missing collection is [ErrNotFound].
	AddColumn(ctx context.Context, c Column) (Column, error)
	// UpdateColumn changes the column with c.ID to match c and returns it
	// as it now is: renaming it touches no values. The name and option
	// label rules are AddColumn's. A changed type is [ErrInvalid] (delete
	// the column and add it again); c.CollectionID is ignored. A missing
	// column is [ErrNotFound].
	//
	// c.Options is the whole new option list, in order: an option with ID
	// 0 is new and gets an ID; one with the ID of an existing option
	// renames or moves it; any other ID is [ErrInvalid]. An existing
	// option left out is deleted, and in the same transaction removed from
	// every task's value. Turning HasTime off cuts the time from every
	// task's date in the column; turning it on leaves dates date-only.
	UpdateColumn(ctx context.Context, c Column) (Column, error)
	// DeleteColumn deletes the column with the given ID and, in the same
	// transaction, its value from every task and the references to it
	// that DeleteColumns removes. A missing column is [ErrNotFound].
	DeleteColumn(ctx context.Context, id ColumnID) error
	// ChangeColumnType gives the column with c.ID the type c.Type, with
	// c's type-specific settings (HasTime, Options) under AddColumn's
	// rules: the given option IDs are ignored and new ones assigned. It
	// returns the column as it now is. The column keeps its ID, name and
	// collection; c.Name and c.CollectionID are ignored. Values are not
	// converted: in the same transaction the column's value is cleared
	// from every task, and every view's filter conditions, sorts and
	// Number column that refer to it move to another member of its old
	// aligned column in that view, or go when there is none, as
	// [Service.DeleteColumns] does. Column entries keep it, and its old
	// aligned column, where they were in each view. The column's own type
	// is [ErrInvalid] (UpdateColumn changes its settings). A missing
	// column is [ErrNotFound].
	ChangeColumnType(ctx context.Context, c Column) (Column, error)

	// Aligned columns: a column that several of a view's sources share
	// (see [ViewColumn]) changes as one, all or nothing.

	// AddAlignedColumn adds c to each of the given collections, in one
	// transaction, and returns the columns added, in the order given.
	// c.ID and c.CollectionID are ignored, and the rules are AddColumn's.
	// A collection that already has a column with c's name (ignoring
	// case) and type is skipped: its column lines up with the new ones,
	// which take its name, case and all. A
	// collection where the name has another type fails the whole add with
	// [ErrConflict], and the error names it. When every collection
	// already has the column, nothing is added and the error is
	// [ErrConflict]. A missing collection is [ErrNotFound].
	AddAlignedColumn(ctx context.Context, c Column, collections []CollectionID) ([]Column, error)
	// UpdateColumns applies UpdateColumn to each of cols in one
	// transaction, and returns them as they now are. If any change fails,
	// none is made, and the error names the collection of the column
	// that failed, such as one that already has a column with the new
	// name.
	UpdateColumns(ctx context.Context, cols []Column) ([]Column, error)
	// DeleteColumns deletes the columns with the given IDs, with their
	// values, in one transaction. If any is missing ([ErrNotFound]), none
	// is deleted. In the same transaction, every view's filter
	// conditions, sorts, column entries and Number column that refer to a
	// deleted column move to another member of its aligned column in that
	// view; when none is left they go (the Number column becomes 0).
	DeleteColumns(ctx context.Context, ids []ColumnID) error

	// CreateTask stores a new task in t.CollectionID and returns it with its
	// assigned ID. t.ID is ignored. The title is trimmed and must not be
	// empty. Each custom value must belong to a column of the collection
	// and match its type ([ErrInvalid]); empty values (an empty Text, an
	// unchecked Checkbox, a zero Date or Select, an empty MultiSelect) are
	// dropped, and a Number must be finite. A Date has no time unless its
	// column has HasTime, and is stored to the minute. A Select or
	// MultiSelect must name options of its column; a MultiSelect is stored
	// without duplicates, in the column's option order.
	CreateTask(ctx context.Context, t Task) (Task, error)
	// UpdateTask applies p to the task with the given ID and returns the
	// task as it now is. Fields p leaves nil are unchanged. A new title is
	// trimmed and must not be empty. Values in p.Set follow CreateTask's
	// rules, and setting an empty value clears it. p.Clear must name
	// columns of the task's collection. A missing task is [ErrNotFound].
	UpdateTask(ctx context.Context, id TaskID, p TaskPatch) (Task, error)
	// DeleteTask deletes the task with the given ID. A missing task is
	// [ErrNotFound].
	DeleteTask(ctx context.Context, id TaskID) error

	// SaveView stores v as a whole: a new view when v.ID is 0, otherwise
	// it replaces the view with that ID. The name is trimmed, must not be
	// empty, and must be unique ignoring case. The type must be valid and
	// there must be at least one source; duplicate sources are dropped.
	// The Number aggregate must be valid or empty. A missing view or
	// source collection is [ErrNotFound].
	SaveView(ctx context.Context, v View) (View, error)
	// GetView returns the view with the given ID.
	GetView(ctx context.Context, id ViewID) (View, error)
	// ListViews returns every view in creation order.
	ListViews(ctx context.Context) ([]View, error)
	// DuplicateView saves an independent copy of the view with the given
	// ID and returns it. The copy is named "<name> copy", or "<name> copy
	// 2", "<name> copy 3" and so on when that name is taken. A missing
	// view is [ErrNotFound].
	DuplicateView(ctx context.Context, id ViewID) (View, error)
	// DeleteView deletes the view with the given ID and, in the same
	// change, empties every widget showing it on every canvas. A missing
	// view is [ErrNotFound].
	DeleteView(ctx context.Context, id ViewID) error
	// QueryView computes what the view shows: its aligned columns, its
	// tasks and, for a Number view, its aggregate.
	QueryView(ctx context.Context, id ViewID, opts QueryOptions) (ViewResult, error)

	// SaveCanvas stores c as a whole: a new canvas when c.ID is 0,
	// otherwise it replaces the canvas with that ID. The name is trimmed,
	// must not be empty, and must be unique ignoring case. Every split
	// needs a valid direction, a ratio strictly between 0 and 1 and two
	// children; every widget's view must exist ([ErrNotFound]).
	SaveCanvas(ctx context.Context, c Canvas) (Canvas, error)
	// GetCanvas returns the canvas with the given ID.
	GetCanvas(ctx context.Context, id CanvasID) (Canvas, error)
	// ListCanvases returns every canvas in creation order.
	ListCanvases(ctx context.Context) ([]Canvas, error)
	// DeleteCanvas deletes the canvas with the given ID, keeping the
	// views its widgets show. It may delete the last canvas: keeping one
	// is the client's job. A missing canvas is [ErrNotFound].
	DeleteCanvas(ctx context.Context, id CanvasID) error

	// Subscribe returns a channel of [Event]s reporting every change made
	// after it returns, by any client. Each subscriber has its own buffer:
	// one that falls behind never blocks writers, and instead receives a
	// single [Resync] in place of the events it missed. The channel is
	// closed once ctx is cancelled.
	Subscribe(ctx context.Context) <-chan Event
}
