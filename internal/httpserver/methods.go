package httpserver

import (
	"context"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/wire"
)

// methods routes every method of [todo.Service] but Subscribe.
func (h *Handler) methods() {
	svc := h.svc

	handle(h, wire.CreateCollection, func(ctx context.Context, r wire.CollectionNameRequest) (todo.Collection, error) {
		return svc.CreateCollection(ctx, r.Name)
	})
	handle(h, wire.ListCollections, func(ctx context.Context, _ wire.Empty) ([]todo.Collection, error) {
		return svc.ListCollections(ctx)
	})
	handle(h, wire.MoveCollection, func(ctx context.Context, r wire.MoveCollectionRequest) (wire.Empty, error) {
		return wire.Empty{}, svc.MoveCollection(ctx, r.ID, r.Before)
	})
	handle(h, wire.RenameCollection, func(ctx context.Context, r wire.CollectionNameRequest) (todo.Collection, error) {
		return svc.RenameCollection(ctx, r.ID, r.Name)
	})
	handle(h, wire.RenameBuiltIn, func(ctx context.Context, r wire.RenameBuiltInRequest) (todo.Collection, error) {
		return svc.RenameBuiltIn(ctx, r.ID, r.Column, r.Name)
	})
	handle(h, wire.DeleteCollection, func(ctx context.Context, r wire.CollectionRequest) (wire.Empty, error) {
		return wire.Empty{}, svc.DeleteCollection(ctx, r.ID)
	})
	handle(h, wire.SetDefault, func(ctx context.Context, r wire.SetDefaultRequest) (todo.Collection, error) {
		return svc.SetDefault(ctx, r.Column, r.Default)
	})
	handle(h, wire.SetBodyDefault, func(ctx context.Context, r wire.SetBodyDefaultRequest) (todo.Collection, error) {
		return svc.SetBodyDefault(ctx, r.ID, r.Body)
	})
	handle(h, wire.SetCheck, func(ctx context.Context, r wire.SetCheckRequest) (todo.Collection, error) {
		return svc.SetCheck(ctx, r.ID, r.Check)
	})

	handle(h, wire.ListColumns, func(ctx context.Context, r wire.CollectionRequest) ([]todo.Column, error) {
		return svc.ListColumns(ctx, r.ID)
	})
	handle(h, wire.AddColumn, func(ctx context.Context, r wire.ColumnRequest) (todo.Column, error) {
		return svc.AddColumn(ctx, r.Column)
	})
	handle(h, wire.UpdateColumn, func(ctx context.Context, r wire.ColumnRequest) (todo.Column, error) {
		return svc.UpdateColumn(ctx, r.Column)
	})
	handle(h, wire.DeleteColumn, func(ctx context.Context, r wire.DeleteColumnRequest) (wire.Empty, error) {
		return wire.Empty{}, svc.DeleteColumn(ctx, r.ID)
	})
	handle(h, wire.ChangeColumnType, func(ctx context.Context, r wire.ColumnRequest) (todo.Column, error) {
		return svc.ChangeColumnType(ctx, r.Column)
	})

	handle(h, wire.CreateTask, func(ctx context.Context, r wire.CreateTaskRequest) (todo.Task, error) {
		opts, err := r.Options.QueryOptions()
		if err != nil {
			return todo.Task{}, err
		}
		return svc.CreateTask(ctx, r.Task, opts)
	})
	handle(h, wire.UpdateTask, func(ctx context.Context, r wire.UpdateTaskRequest) (todo.Task, error) {
		opts, err := r.Options.QueryOptions()
		if err != nil {
			return todo.Task{}, err
		}
		return svc.UpdateTask(ctx, r.ID, r.Patch, opts)
	})
	handle(h, wire.GetTask, func(ctx context.Context, r wire.TaskQueryRequest) (todo.Task, error) {
		opts, err := r.Options.QueryOptions()
		if err != nil {
			return todo.Task{}, err
		}
		return svc.GetTask(ctx, r.ID, opts)
	})
	handle(h, wire.DeleteTask, func(ctx context.Context, r wire.DeleteTaskRequest) (wire.Empty, error) {
		return wire.Empty{}, svc.DeleteTask(ctx, r.ID)
	})
	handle(h, wire.MoveTasks, func(ctx context.Context, r wire.MoveTasksRequest) ([]todo.TaskRun, error) {
		return svc.MoveTasks(ctx, r.IDs, r.Before)
	})
	handle(h, wire.CopyTasks, func(ctx context.Context, r wire.CopyTasksRequest) ([]todo.Task, error) {
		opts, err := r.Options.QueryOptions()
		if err != nil {
			return nil, err
		}
		return svc.CopyTasks(ctx, r.IDs, r.Before, opts)
	})

	handle(h, wire.SaveView, func(ctx context.Context, r wire.SaveViewRequest) (todo.View, error) {
		return svc.SaveView(ctx, r.View)
	})
	handle(h, wire.GetView, func(ctx context.Context, r wire.ViewRequest) (todo.View, error) {
		return svc.GetView(ctx, r.ID)
	})
	handle(h, wire.ListViews, func(ctx context.Context, _ wire.Empty) ([]todo.View, error) {
		return svc.ListViews(ctx)
	})
	handle(h, wire.MoveView, func(ctx context.Context, r wire.MoveViewRequest) (wire.Empty, error) {
		return wire.Empty{}, svc.MoveView(ctx, r.ID, r.Before)
	})
	handle(h, wire.DuplicateView, func(ctx context.Context, r wire.ViewRequest) (todo.View, error) {
		return svc.DuplicateView(ctx, r.ID)
	})
	handle(h, wire.DeleteView, func(ctx context.Context, r wire.ViewRequest) (wire.Empty, error) {
		return wire.Empty{}, svc.DeleteView(ctx, r.ID)
	})
	handle(h, wire.LockView, func(ctx context.Context, r wire.LockViewRequest) (wire.Empty, error) {
		return wire.Empty{}, svc.LockView(ctx, r.ID, r.Locked)
	})
	handle(h, wire.QueryView, func(ctx context.Context, r wire.QueryViewRequest) (todo.ViewResult, error) {
		opts, err := r.Options.QueryOptions()
		if err != nil {
			return todo.ViewResult{}, err
		}
		return svc.QueryView(ctx, r.ID, opts)
	})
	handle(h, wire.QueryCollection, func(ctx context.Context, r wire.QueryCollectionRequest) (todo.ViewResult, error) {
		opts, err := r.Options.QueryOptions()
		if err != nil {
			return todo.ViewResult{}, err
		}
		return svc.QueryCollection(ctx, r.ID, opts)
	})
	handle(h, wire.FindTasks, func(ctx context.Context, r wire.FindTasksRequest) (todo.ViewResult, error) {
		opts, err := r.Options.QueryOptions()
		if err != nil {
			return todo.ViewResult{}, err
		}
		return svc.FindTasks(ctx, r.ID, r.Query, opts)
	})
	handle(h, wire.MatchingViews, func(ctx context.Context, r wire.TaskQueryRequest) ([]todo.View, error) {
		opts, err := r.Options.QueryOptions()
		if err != nil {
			return nil, err
		}
		return svc.MatchingViews(ctx, r.ID, opts)
	})

	handle(h, wire.SaveCanvas, func(ctx context.Context, r wire.SaveCanvasRequest) (todo.Canvas, error) {
		return svc.SaveCanvas(ctx, r.Canvas)
	})
	handle(h, wire.GetCanvas, func(ctx context.Context, r wire.CanvasRequest) (todo.Canvas, error) {
		return svc.GetCanvas(ctx, r.ID)
	})
	handle(h, wire.ListCanvases, func(ctx context.Context, _ wire.Empty) ([]todo.Canvas, error) {
		return svc.ListCanvases(ctx)
	})
	handle(h, wire.MoveCanvas, func(ctx context.Context, r wire.MoveCanvasRequest) (wire.Empty, error) {
		return wire.Empty{}, svc.MoveCanvas(ctx, r.ID, r.Before)
	})
	handle(h, wire.DeleteCanvas, func(ctx context.Context, r wire.CanvasRequest) (wire.Empty, error) {
		return wire.Empty{}, svc.DeleteCanvas(ctx, r.ID)
	})
	handle(h, wire.LockCanvas, func(ctx context.Context, r wire.LockCanvasRequest) (wire.Empty, error) {
		return wire.Empty{}, svc.LockCanvas(ctx, r.ID, r.Locked)
	})

	handle(h, wire.ListTrash, func(ctx context.Context, _ wire.Empty) ([]todo.TrashEntry, error) {
		return svc.ListTrash(ctx)
	})
	handle(h, wire.Restore, func(ctx context.Context, r wire.TrashRequest) (todo.TrashEntry, error) {
		return svc.Restore(ctx, r.Ref)
	})
	handle(h, wire.DeleteForGood, func(ctx context.Context, r wire.TrashRequest) (wire.Empty, error) {
		return wire.Empty{}, svc.DeleteForGood(ctx, r.Ref)
	})
	handle(h, wire.EmptyTrash, func(ctx context.Context, _ wire.Empty) (int, error) {
		return svc.EmptyTrash(ctx)
	})
}
