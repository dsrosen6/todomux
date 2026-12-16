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

	// CreateTask stores a new task in t.CollectionID and returns it with its
	// assigned ID. t.ID is ignored. The title is trimmed and must not be
	// empty.
	CreateTask(ctx context.Context, t Task) (Task, error)
}
