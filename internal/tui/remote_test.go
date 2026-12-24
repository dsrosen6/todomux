package tui_test

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/dsrosen6/todomux/internal/todo"
)

// remote is a service on another machine whose connection tests drop and
// restore: every call fails while it is down, as the HTTP client's do.
type remote struct {
	todo.Service // the server's

	mu      sync.Mutex
	err     error // why it is down
	changed chan struct{}
	cut     cut
	// back is told of each reconnection.
	back chan struct{}
}

// cut is how the connection goes under the next change.
type cut int

const (
	notCut cut = iota
	// cutBefore loses it before the request is sent.
	cutBefore
	// cutUnsaved and cutSaved lose it before the reply: what the change
	// did is unknown, and it wasn't made or was.
	cutUnsaved
	cutSaved
)

var (
	errUnreachable = fmt.Errorf("%w at http://nas.test: connection refused", todo.ErrUnreachable)
	errMaybe       = fmt.Errorf("%w; %w", errUnreachable, todo.ErrMaybeSaved)
	errToken       = &refusal{"the todomux server at http://nas.test refused the token"}
)

type refusal struct{ msg string }

func (r *refusal) Error() string { return r.msg }
func (r *refusal) Unwrap() error { return todo.ErrRefused }

func newRemote(svc todo.Service) *remote {
	return &remote{Service: svc, changed: make(chan struct{}), back: make(chan struct{}, 1)}
}

func (r *remote) Connection() (<-chan struct{}, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.changed, r.err
}

// drop loses the connection for err; nil restores it, with a Resync.
func (r *remote) drop(err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	was := r.err
	r.err = err
	close(r.changed)
	r.changed = make(chan struct{})
	if was != nil && err == nil {
		r.back <- struct{}{}
	}
}

// cutNext loses the connection under the next change.
func (r *remote) cutNext(c cut) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cut = c
}

func (r *remote) call[T any](change bool, fn func() (T, error)) (T, error) {
	var none T
	r.mu.Lock()
	down, how := r.err, r.cut
	if change && down == nil {
		r.cut = notCut
	}
	r.mu.Unlock()
	switch {
	case down != nil:
		return none, down
	case !change || how == notCut:
		return fn()
	case how == cutBefore:
		r.drop(errUnreachable)
		return none, errUnreachable
	}
	r.drop(errUnreachable)
	if how == cutSaved {
		if _, err := fn(); err != nil {
			return none, errors.Join(errors.New("the change itself failed"), err)
		}
	}
	return none, errMaybe
}

// Subscribe passes on the server's events while it is up.
func (r *remote) Subscribe(ctx context.Context) <-chan todo.Event {
	in, out := r.Service.Subscribe(ctx), make(chan todo.Event, 64)
	go func() {
		defer close(out)
		for {
			select {
			case e, ok := <-in:
				if !ok {
					return
				}
				if _, err := r.Connection(); err == nil {
					out <- e
				}
			case <-r.back:
				out <- todo.Event{Kind: todo.Resync}
			case <-ctx.Done():
				return
			}
		}
	}()
	return out
}

func (r *remote) CreateCollection(ctx context.Context, name string) (todo.Collection, error) {
	return r.call(true, func() (todo.Collection, error) { return r.Service.CreateCollection(ctx, name) })
}

func (r *remote) ListCollections(ctx context.Context) ([]todo.Collection, error) {
	return r.call(false, func() ([]todo.Collection, error) { return r.Service.ListCollections(ctx) })
}

func (r *remote) RenameCollection(ctx context.Context, id todo.CollectionID, name string) (todo.Collection, error) {
	return r.call(true, func() (todo.Collection, error) { return r.Service.RenameCollection(ctx, id, name) })
}

func (r *remote) MoveCollection(ctx context.Context, id, before todo.CollectionID) error {
	_, err := r.call(true, func() (struct{}, error) { return struct{}{}, r.Service.MoveCollection(ctx, id, before) })
	return err
}

func (r *remote) RenameBuiltIn(ctx context.Context, id todo.CollectionID, column todo.ColumnID, name string) (todo.Collection, error) {
	return r.call(true, func() (todo.Collection, error) { return r.Service.RenameBuiltIn(ctx, id, column, name) })
}

func (r *remote) DeleteCollection(ctx context.Context, id todo.CollectionID) error {
	_, err := r.call(true, func() (struct{}, error) { return struct{}{}, r.Service.DeleteCollection(ctx, id) })
	return err
}

func (r *remote) SetDefault(ctx context.Context, column todo.ColumnID, d todo.Default) (todo.Collection, error) {
	return r.call(true, func() (todo.Collection, error) { return r.Service.SetDefault(ctx, column, d) })
}

func (r *remote) SetBodyDefault(ctx context.Context, id todo.CollectionID, body string) (todo.Collection, error) {
	return r.call(true, func() (todo.Collection, error) { return r.Service.SetBodyDefault(ctx, id, body) })
}

func (r *remote) SetCheck(ctx context.Context, id todo.CollectionID, c todo.Check) (todo.Collection, error) {
	return r.call(true, func() (todo.Collection, error) { return r.Service.SetCheck(ctx, id, c) })
}

func (r *remote) ListColumns(ctx context.Context, id todo.CollectionID) ([]todo.Column, error) {
	return r.call(false, func() ([]todo.Column, error) { return r.Service.ListColumns(ctx, id) })
}

func (r *remote) AddColumn(ctx context.Context, c todo.Column) (todo.Column, error) {
	return r.call(true, func() (todo.Column, error) { return r.Service.AddColumn(ctx, c) })
}

func (r *remote) UpdateColumn(ctx context.Context, c todo.Column) (todo.Column, error) {
	return r.call(true, func() (todo.Column, error) { return r.Service.UpdateColumn(ctx, c) })
}

func (r *remote) DeleteColumn(ctx context.Context, id todo.ColumnID) error {
	_, err := r.call(true, func() (struct{}, error) { return struct{}{}, r.Service.DeleteColumn(ctx, id) })
	return err
}

func (r *remote) ChangeColumnType(ctx context.Context, c todo.Column) (todo.Column, error) {
	return r.call(true, func() (todo.Column, error) { return r.Service.ChangeColumnType(ctx, c) })
}

func (r *remote) CreateTask(ctx context.Context, t todo.Task, opts todo.QueryOptions) (todo.Task, error) {
	return r.call(true, func() (todo.Task, error) { return r.Service.CreateTask(ctx, t, opts) })
}

func (r *remote) UpdateTask(ctx context.Context, id todo.TaskID, p todo.TaskPatch, opts todo.QueryOptions) (todo.Task, error) {
	return r.call(true, func() (todo.Task, error) { return r.Service.UpdateTask(ctx, id, p, opts) })
}

func (r *remote) GetTask(ctx context.Context, id todo.TaskID, opts todo.QueryOptions) (todo.Task, error) {
	return r.call(false, func() (todo.Task, error) { return r.Service.GetTask(ctx, id, opts) })
}

func (r *remote) DeleteTask(ctx context.Context, id todo.TaskID) error {
	_, err := r.call(true, func() (struct{}, error) { return struct{}{}, r.Service.DeleteTask(ctx, id) })
	return err
}

func (r *remote) MoveTasks(ctx context.Context, ids []todo.TaskID, before todo.TaskID) ([]todo.TaskRun, error) {
	return r.call(true, func() ([]todo.TaskRun, error) { return r.Service.MoveTasks(ctx, ids, before) })
}

func (r *remote) CopyTasks(ctx context.Context, ids []todo.TaskID, before todo.TaskID, opts todo.QueryOptions) ([]todo.Task, error) {
	return r.call(true, func() ([]todo.Task, error) { return r.Service.CopyTasks(ctx, ids, before, opts) })
}

func (r *remote) SaveView(ctx context.Context, v todo.View) (todo.View, error) {
	return r.call(true, func() (todo.View, error) { return r.Service.SaveView(ctx, v) })
}

func (r *remote) GetView(ctx context.Context, id todo.ViewID) (todo.View, error) {
	return r.call(false, func() (todo.View, error) { return r.Service.GetView(ctx, id) })
}

func (r *remote) ListViews(ctx context.Context) ([]todo.View, error) {
	return r.call(false, func() ([]todo.View, error) { return r.Service.ListViews(ctx) })
}

func (r *remote) MoveView(ctx context.Context, id, before todo.ViewID) error {
	_, err := r.call(true, func() (struct{}, error) { return struct{}{}, r.Service.MoveView(ctx, id, before) })
	return err
}

func (r *remote) DuplicateView(ctx context.Context, id todo.ViewID) (todo.View, error) {
	return r.call(true, func() (todo.View, error) { return r.Service.DuplicateView(ctx, id) })
}

func (r *remote) DeleteView(ctx context.Context, id todo.ViewID) error {
	_, err := r.call(true, func() (struct{}, error) { return struct{}{}, r.Service.DeleteView(ctx, id) })
	return err
}

func (r *remote) QueryView(ctx context.Context, id todo.ViewID, opts todo.QueryOptions) (todo.ViewResult, error) {
	return r.call(false, func() (todo.ViewResult, error) { return r.Service.QueryView(ctx, id, opts) })
}

func (r *remote) QueryCollection(ctx context.Context, id todo.CollectionID, opts todo.QueryOptions) (todo.ViewResult, error) {
	return r.call(false, func() (todo.ViewResult, error) { return r.Service.QueryCollection(ctx, id, opts) })
}

func (r *remote) FindTasks(ctx context.Context, id todo.CollectionID, q todo.TaskQuery, opts todo.QueryOptions) (todo.ViewResult, error) {
	return r.call(false, func() (todo.ViewResult, error) { return r.Service.FindTasks(ctx, id, q, opts) })
}

func (r *remote) MatchingViews(ctx context.Context, id todo.TaskID, opts todo.QueryOptions) ([]todo.View, error) {
	return r.call(false, func() ([]todo.View, error) { return r.Service.MatchingViews(ctx, id, opts) })
}

func (r *remote) SaveCanvas(ctx context.Context, c todo.Canvas) (todo.Canvas, error) {
	return r.call(true, func() (todo.Canvas, error) { return r.Service.SaveCanvas(ctx, c) })
}

func (r *remote) GetCanvas(ctx context.Context, id todo.CanvasID) (todo.Canvas, error) {
	return r.call(false, func() (todo.Canvas, error) { return r.Service.GetCanvas(ctx, id) })
}

func (r *remote) ListCanvases(ctx context.Context) ([]todo.Canvas, error) {
	return r.call(false, func() ([]todo.Canvas, error) { return r.Service.ListCanvases(ctx) })
}

func (r *remote) MoveCanvas(ctx context.Context, id, before todo.CanvasID) error {
	_, err := r.call(true, func() (struct{}, error) { return struct{}{}, r.Service.MoveCanvas(ctx, id, before) })
	return err
}

func (r *remote) DeleteCanvas(ctx context.Context, id todo.CanvasID) error {
	_, err := r.call(true, func() (struct{}, error) { return struct{}{}, r.Service.DeleteCanvas(ctx, id) })
	return err
}

func (r *remote) LockView(ctx context.Context, id todo.ViewID, locked bool) error {
	_, err := r.call(true, func() (struct{}, error) { return struct{}{}, r.Service.LockView(ctx, id, locked) })
	return err
}

func (r *remote) LockCanvas(ctx context.Context, id todo.CanvasID, locked bool) error {
	_, err := r.call(true, func() (struct{}, error) { return struct{}{}, r.Service.LockCanvas(ctx, id, locked) })
	return err
}

func (r *remote) ListTrash(ctx context.Context) ([]todo.TrashEntry, error) {
	return r.call(false, func() ([]todo.TrashEntry, error) { return r.Service.ListTrash(ctx) })
}

func (r *remote) Restore(ctx context.Context, ref todo.TrashRef) (todo.TrashEntry, error) {
	return r.call(true, func() (todo.TrashEntry, error) { return r.Service.Restore(ctx, ref) })
}

func (r *remote) DeleteForGood(ctx context.Context, ref todo.TrashRef) error {
	_, err := r.call(true, func() (struct{}, error) { return struct{}{}, r.Service.DeleteForGood(ctx, ref) })
	return err
}

func (r *remote) EmptyTrash(ctx context.Context) (int, error) {
	return r.call(true, func() (int, error) { return r.Service.EmptyTrash(ctx) })
}
