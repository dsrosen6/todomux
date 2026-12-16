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

	// AddColumn adds a custom column to c.CollectionID, after its other
	// columns, and returns it with its assigned ID. c.ID is ignored. The
	// name is trimmed, must not be empty or a reserved name ([TitleColumn],
	// [DoneColumn]), and must be unique in the collection ignoring case
	// ([ErrConflict]). HasTime is only for Date columns and Options only for
	// Select and Multi-select. A missing collection is [ErrNotFound].
	AddColumn(ctx context.Context, c Column) (Column, error)
	// UpdateColumn changes the column with c.ID to match c and returns it
	// as it now is: renaming it touches no values. The name rules are
	// AddColumn's. A changed type is [ErrInvalid] (delete the column and
	// add it again); c.CollectionID is ignored. A missing column is
	// [ErrNotFound].
	UpdateColumn(ctx context.Context, c Column) (Column, error)
	// DeleteColumn deletes the column with the given ID and, in the same
	// transaction, its value from every task. A missing column is
	// [ErrNotFound].
	DeleteColumn(ctx context.Context, id ColumnID) error

	// CreateTask stores a new task in t.CollectionID and returns it with its
	// assigned ID. t.ID is ignored. The title is trimmed and must not be
	// empty. Each custom value must belong to a column of the collection
	// and match its type ([ErrInvalid]); empty values (an empty Text, an
	// unchecked Checkbox) are dropped, and a Number must be finite.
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
	// A missing view or source collection is [ErrNotFound].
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
	// QueryView computes what the view shows.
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
