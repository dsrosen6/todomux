package httpclient

import (
	"context"
	"time"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/wire"
)

// options returns q as it goes to the server.
func (c *Client) options(q todo.QueryOptions) wire.Options {
	if q.Zone == time.Local && c.local != nil {
		q.Zone = c.local
	}
	return wire.OptionsOf(q, c.now())
}

// inZone makes the times of tasks from the server read in q's zone: they
// arrive with only an offset from UTC.
func inZone(q todo.QueryOptions, tasks ...todo.Task) {
	if q.Zone == nil {
		return
	}
	for i, t := range tasks {
		tasks[i].Created, tasks[i].Updated = t.Created.In(q.Zone), t.Updated.In(q.Zone)
	}
}

// task is a reply holding one task, asked for with q.
func task(t todo.Task, err error, q todo.QueryOptions) (todo.Task, error) {
	if err != nil {
		return todo.Task{}, err
	}
	ts := []todo.Task{t}
	inZone(q, ts...)
	return ts[0], nil
}

// CreateCollection implements [todo.Service].
func (c *Client) CreateCollection(ctx context.Context, name string) (todo.Collection, error) {
	return c.write(ctx, wire.CreateCollection, wire.CollectionNameRequest{Name: name})
}

// ListCollections implements [todo.Service].
func (c *Client) ListCollections(ctx context.Context) ([]todo.Collection, error) {
	return c.read(ctx, wire.ListCollections, wire.Empty{})
}

// MoveCollection implements [todo.Service].
func (c *Client) MoveCollection(ctx context.Context, id, before todo.CollectionID) error {
	_, err := c.write(ctx, wire.MoveCollection, wire.MoveCollectionRequest{ID: id, Before: before})
	return err
}

// RenameCollection implements [todo.Service].
func (c *Client) RenameCollection(ctx context.Context, id todo.CollectionID, name string) (todo.Collection, error) {
	return c.write(ctx, wire.RenameCollection, wire.CollectionNameRequest{ID: id, Name: name})
}

// RenameBuiltIn implements [todo.Service].
func (c *Client) RenameBuiltIn(ctx context.Context, id todo.CollectionID, column todo.ColumnID, name string) (todo.Collection, error) {
	return c.write(ctx, wire.RenameBuiltIn, wire.RenameBuiltInRequest{ID: id, Column: column, Name: name})
}

// DeleteCollection implements [todo.Service].
func (c *Client) DeleteCollection(ctx context.Context, id todo.CollectionID) error {
	_, err := c.write(ctx, wire.DeleteCollection, wire.CollectionRequest{ID: id})
	return err
}

// SetDefault implements [todo.Service].
func (c *Client) SetDefault(ctx context.Context, column todo.ColumnID, d todo.Default) (todo.Collection, error) {
	return c.write(ctx, wire.SetDefault, wire.SetDefaultRequest{Column: column, Default: d})
}

// SetBodyDefault implements [todo.Service].
func (c *Client) SetBodyDefault(ctx context.Context, id todo.CollectionID, body string) (todo.Collection, error) {
	return c.write(ctx, wire.SetBodyDefault, wire.SetBodyDefaultRequest{ID: id, Body: body})
}

// SetCheck implements [todo.Service].
func (c *Client) SetCheck(ctx context.Context, id todo.CollectionID, check todo.Check) (todo.Collection, error) {
	return c.write(ctx, wire.SetCheck, wire.SetCheckRequest{ID: id, Check: check})
}

// ListColumns implements [todo.Service].
func (c *Client) ListColumns(ctx context.Context, id todo.CollectionID) ([]todo.Column, error) {
	return c.read(ctx, wire.ListColumns, wire.CollectionRequest{ID: id})
}

// AddColumn implements [todo.Service].
func (c *Client) AddColumn(ctx context.Context, col todo.Column) (todo.Column, error) {
	return c.write(ctx, wire.AddColumn, wire.ColumnRequest{Column: col})
}

// UpdateColumn implements [todo.Service].
func (c *Client) UpdateColumn(ctx context.Context, col todo.Column) (todo.Column, error) {
	return c.write(ctx, wire.UpdateColumn, wire.ColumnRequest{Column: col})
}

// DeleteColumn implements [todo.Service].
func (c *Client) DeleteColumn(ctx context.Context, id todo.ColumnID) error {
	_, err := c.write(ctx, wire.DeleteColumn, wire.DeleteColumnRequest{ID: id})
	return err
}

// ChangeColumnType implements [todo.Service].
func (c *Client) ChangeColumnType(ctx context.Context, col todo.Column) (todo.Column, error) {
	return c.write(ctx, wire.ChangeColumnType, wire.ColumnRequest{Column: col})
}

// CreateTask implements [todo.Service].
func (c *Client) CreateTask(ctx context.Context, t todo.Task, opts todo.QueryOptions) (todo.Task, error) {
	t, err := c.write(ctx, wire.CreateTask, wire.CreateTaskRequest{Task: t, Options: c.options(opts)})
	return task(t, err, opts)
}

// UpdateTask implements [todo.Service].
func (c *Client) UpdateTask(ctx context.Context, id todo.TaskID, p todo.TaskPatch, opts todo.QueryOptions) (todo.Task, error) {
	t, err := c.write(ctx, wire.UpdateTask, wire.UpdateTaskRequest{ID: id, Patch: p, Options: c.options(opts)})
	return task(t, err, opts)
}

// GetTask implements [todo.Service].
func (c *Client) GetTask(ctx context.Context, id todo.TaskID, opts todo.QueryOptions) (todo.Task, error) {
	t, err := c.read(ctx, wire.GetTask, wire.TaskQueryRequest{ID: id, Options: c.options(opts)})
	return task(t, err, opts)
}

// DeleteTask implements [todo.Service].
func (c *Client) DeleteTask(ctx context.Context, id todo.TaskID) error {
	_, err := c.write(ctx, wire.DeleteTask, wire.DeleteTaskRequest{ID: id})
	return err
}

// MoveTasks implements [todo.Service].
func (c *Client) MoveTasks(ctx context.Context, ids []todo.TaskID, before todo.TaskID) ([]todo.TaskRun, error) {
	return c.write(ctx, wire.MoveTasks, wire.MoveTasksRequest{IDs: ids, Before: before})
}

// CopyTasks implements [todo.Service].
func (c *Client) CopyTasks(ctx context.Context, ids []todo.TaskID, before todo.TaskID, opts todo.QueryOptions) ([]todo.Task, error) {
	copies, err := c.write(ctx, wire.CopyTasks, wire.CopyTasksRequest{IDs: ids, Before: before, Options: c.options(opts)})
	inZone(opts, copies...)
	return copies, err
}

// SaveView implements [todo.Service].
func (c *Client) SaveView(ctx context.Context, v todo.View) (todo.View, error) {
	return c.write(ctx, wire.SaveView, wire.SaveViewRequest{View: v})
}

// GetView implements [todo.Service].
func (c *Client) GetView(ctx context.Context, id todo.ViewID) (todo.View, error) {
	return c.read(ctx, wire.GetView, wire.ViewRequest{ID: id})
}

// ListViews implements [todo.Service].
func (c *Client) ListViews(ctx context.Context) ([]todo.View, error) {
	return c.read(ctx, wire.ListViews, wire.Empty{})
}

// MoveView implements [todo.Service].
func (c *Client) MoveView(ctx context.Context, id, before todo.ViewID) error {
	_, err := c.write(ctx, wire.MoveView, wire.MoveViewRequest{ID: id, Before: before})
	return err
}

// DuplicateView implements [todo.Service].
func (c *Client) DuplicateView(ctx context.Context, id todo.ViewID) (todo.View, error) {
	return c.write(ctx, wire.DuplicateView, wire.ViewRequest{ID: id})
}

// DeleteView implements [todo.Service].
func (c *Client) DeleteView(ctx context.Context, id todo.ViewID) error {
	_, err := c.write(ctx, wire.DeleteView, wire.ViewRequest{ID: id})
	return err
}

// LockView implements [todo.Service].
func (c *Client) LockView(ctx context.Context, id todo.ViewID, locked bool) error {
	_, err := c.write(ctx, wire.LockView, wire.LockViewRequest{ID: id, Locked: locked})
	return err
}

// QueryView implements [todo.Service].
func (c *Client) QueryView(ctx context.Context, id todo.ViewID, opts todo.QueryOptions) (todo.ViewResult, error) {
	r, err := c.read(ctx, wire.QueryView, wire.QueryViewRequest{ID: id, Options: c.options(opts)})
	inZone(opts, r.Tasks...)
	return r, err
}

// QueryCollection implements [todo.Service].
func (c *Client) QueryCollection(ctx context.Context, id todo.CollectionID, opts todo.QueryOptions) (todo.ViewResult, error) {
	r, err := c.read(ctx, wire.QueryCollection, wire.QueryCollectionRequest{ID: id, Options: c.options(opts)})
	inZone(opts, r.Tasks...)
	return r, err
}

// FindTasks implements [todo.Service].
func (c *Client) FindTasks(ctx context.Context, id todo.CollectionID, q todo.TaskQuery, opts todo.QueryOptions) (todo.ViewResult, error) {
	r, err := c.read(ctx, wire.FindTasks, wire.FindTasksRequest{ID: id, Query: q, Options: c.options(opts)})
	inZone(opts, r.Tasks...)
	return r, err
}

// MatchingViews implements [todo.Service].
func (c *Client) MatchingViews(ctx context.Context, id todo.TaskID, opts todo.QueryOptions) ([]todo.View, error) {
	return c.read(ctx, wire.MatchingViews, wire.TaskQueryRequest{ID: id, Options: c.options(opts)})
}

// SaveCanvas implements [todo.Service].
func (c *Client) SaveCanvas(ctx context.Context, canvas todo.Canvas) (todo.Canvas, error) {
	return c.write(ctx, wire.SaveCanvas, wire.SaveCanvasRequest{Canvas: canvas})
}

// GetCanvas implements [todo.Service].
func (c *Client) GetCanvas(ctx context.Context, id todo.CanvasID) (todo.Canvas, error) {
	return c.read(ctx, wire.GetCanvas, wire.CanvasRequest{ID: id})
}

// ListCanvases implements [todo.Service].
func (c *Client) ListCanvases(ctx context.Context) ([]todo.Canvas, error) {
	return c.read(ctx, wire.ListCanvases, wire.Empty{})
}

// MoveCanvas implements [todo.Service].
func (c *Client) MoveCanvas(ctx context.Context, id, before todo.CanvasID) error {
	_, err := c.write(ctx, wire.MoveCanvas, wire.MoveCanvasRequest{ID: id, Before: before})
	return err
}

// DeleteCanvas implements [todo.Service].
func (c *Client) DeleteCanvas(ctx context.Context, id todo.CanvasID) error {
	_, err := c.write(ctx, wire.DeleteCanvas, wire.CanvasRequest{ID: id})
	return err
}

// LockCanvas implements [todo.Service].
func (c *Client) LockCanvas(ctx context.Context, id todo.CanvasID, locked bool) error {
	_, err := c.write(ctx, wire.LockCanvas, wire.LockCanvasRequest{ID: id, Locked: locked})
	return err
}

// ListTrash implements [todo.Service].
func (c *Client) ListTrash(ctx context.Context) ([]todo.TrashEntry, error) {
	return c.read(ctx, wire.ListTrash, wire.Empty{})
}

// Restore implements [todo.Service].
func (c *Client) Restore(ctx context.Context, ref todo.TrashRef) (todo.TrashEntry, error) {
	return c.write(ctx, wire.Restore, wire.TrashRequest{Ref: ref})
}

// DeleteForGood implements [todo.Service].
func (c *Client) DeleteForGood(ctx context.Context, ref todo.TrashRef) error {
	_, err := c.write(ctx, wire.DeleteForGood, wire.TrashRequest{Ref: ref})
	return err
}

// EmptyTrash implements [todo.Service].
func (c *Client) EmptyTrash(ctx context.Context) (int, error) {
	return c.write(ctx, wire.EmptyTrash, wire.Empty{})
}
