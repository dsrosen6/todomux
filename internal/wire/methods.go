package wire

import "github.com/dsrosen6/todomux/internal/todo"

// A Method is one method of [todo.Service] as a route: a POST to its Path
// of a Req, answered with a Resp.
type Method[Req, Resp any] struct {
	name string
}

// Path returns the method's path on the server.
func (m Method[Req, Resp]) Path() string { return "/api/" + m.name }

// The methods, each named after [todo.Service]'s.
var (
	CreateCollection = Method[CollectionNameRequest, todo.Collection]{"create-collection"}
	ListCollections  = Method[Empty, []todo.Collection]{"list-collections"}
	MoveCollection   = Method[MoveCollectionRequest, Empty]{"move-collection"}
	RenameCollection = Method[CollectionNameRequest, todo.Collection]{"rename-collection"}
	RenameBuiltIn    = Method[RenameBuiltInRequest, todo.Collection]{"rename-built-in"}
	DeleteCollection = Method[CollectionRequest, Empty]{"delete-collection"}
	SetDefault       = Method[SetDefaultRequest, todo.Collection]{"set-default"}
	SetBodyDefault   = Method[SetBodyDefaultRequest, todo.Collection]{"set-body-default"}
	SetCheck         = Method[SetCheckRequest, todo.Collection]{"set-check"}

	ListColumns      = Method[CollectionRequest, []todo.Column]{"list-columns"}
	AddColumn        = Method[ColumnRequest, todo.Column]{"add-column"}
	UpdateColumn     = Method[ColumnRequest, todo.Column]{"update-column"}
	DeleteColumn     = Method[DeleteColumnRequest, Empty]{"delete-column"}
	ChangeColumnType = Method[ColumnRequest, todo.Column]{"change-column-type"}

	CreateTask = Method[CreateTaskRequest, todo.Task]{"create-task"}
	UpdateTask = Method[UpdateTaskRequest, todo.Task]{"update-task"}
	GetTask    = Method[TaskQueryRequest, todo.Task]{"get-task"}
	DeleteTask = Method[DeleteTaskRequest, Empty]{"delete-task"}
	MoveTasks  = Method[MoveTasksRequest, []todo.TaskRun]{"move-tasks"}
	CopyTasks  = Method[CopyTasksRequest, []todo.Task]{"copy-tasks"}

	SaveView        = Method[SaveViewRequest, todo.View]{"save-view"}
	GetView         = Method[ViewRequest, todo.View]{"get-view"}
	ListViews       = Method[Empty, []todo.View]{"list-views"}
	MoveView        = Method[MoveViewRequest, Empty]{"move-view"}
	DuplicateView   = Method[ViewRequest, todo.View]{"duplicate-view"}
	DeleteView      = Method[ViewRequest, Empty]{"delete-view"}
	LockView        = Method[LockViewRequest, Empty]{"lock-view"}
	QueryView       = Method[QueryViewRequest, todo.ViewResult]{"query-view"}
	QueryCollection = Method[QueryCollectionRequest, todo.ViewResult]{"query-collection"}
	FindTasks       = Method[FindTasksRequest, todo.ViewResult]{"find-tasks"}
	MatchingViews   = Method[TaskQueryRequest, []todo.View]{"matching-views"}

	SaveCanvas   = Method[SaveCanvasRequest, todo.Canvas]{"save-canvas"}
	GetCanvas    = Method[CanvasRequest, todo.Canvas]{"get-canvas"}
	ListCanvases = Method[Empty, []todo.Canvas]{"list-canvases"}
	MoveCanvas   = Method[MoveCanvasRequest, Empty]{"move-canvas"}
	DeleteCanvas = Method[CanvasRequest, Empty]{"delete-canvas"}
	LockCanvas   = Method[LockCanvasRequest, Empty]{"lock-canvas"}

	ListTrash     = Method[Empty, []todo.TrashEntry]{"list-trash"}
	Restore       = Method[TrashRequest, todo.TrashEntry]{"restore"}
	DeleteForGood = Method[TrashRequest, Empty]{"delete-for-good"}
	EmptyTrash    = Method[Empty, int]{"empty-trash"}
)

// Empty is a request or a reply that holds nothing.
type Empty struct{}

// CollectionRequest names a collection.
type CollectionRequest struct {
	ID todo.CollectionID `json:"id"`
}

// MoveCollectionRequest is [todo.Service]'s MoveCollection. Moving a collection
// to the end leaves out Before.
type MoveCollectionRequest struct {
	ID     todo.CollectionID `json:"id"`
	Before todo.CollectionID `json:"before,omitzero"`
}

// CollectionNameRequest names a collection anew. Creating one leaves out
// the ID.
type CollectionNameRequest struct {
	ID   todo.CollectionID `json:"id,omitzero"`
	Name string            `json:"name"`
}

// RenameBuiltInRequest is [todo.Service]'s RenameBuiltIn.
type RenameBuiltInRequest struct {
	ID     todo.CollectionID `json:"id"`
	Column todo.ColumnID     `json:"column"`
	Name   string            `json:"name"`
}

// SetDefaultRequest is [todo.Service]'s SetDefault.
type SetDefaultRequest struct {
	Column  todo.ColumnID `json:"column"`
	Default todo.Default  `json:"default"`
}

// SetBodyDefaultRequest is [todo.Service]'s SetBodyDefault.
type SetBodyDefaultRequest struct {
	ID   todo.CollectionID `json:"id"`
	Body string            `json:"body"`
}

// SetCheckRequest is [todo.Service]'s SetCheck.
type SetCheckRequest struct {
	ID    todo.CollectionID `json:"id"`
	Check todo.Check        `json:"check"`
}

// ColumnRequest holds a whole column.
type ColumnRequest struct {
	Column todo.Column `json:"column"`
}

// DeleteColumnRequest is [todo.Service]'s DeleteColumn.
type DeleteColumnRequest struct {
	ID todo.ColumnID `json:"id"`
}

// CreateTaskRequest is [todo.Service]'s CreateTask.
type CreateTaskRequest struct {
	Task    todo.Task `json:"task"`
	Options Options   `json:"options"`
}

// UpdateTaskRequest is [todo.Service]'s UpdateTask.
type UpdateTaskRequest struct {
	ID      todo.TaskID    `json:"id"`
	Patch   todo.TaskPatch `json:"patch"`
	Options Options        `json:"options"`
}

// TaskQueryRequest asks about a task.
type TaskQueryRequest struct {
	ID      todo.TaskID `json:"id"`
	Options Options     `json:"options"`
}

// DeleteTaskRequest is [todo.Service]'s DeleteTask.
type DeleteTaskRequest struct {
	ID todo.TaskID `json:"id"`
}

// MoveTasksRequest is [todo.Service]'s MoveTasks. Moving tasks to the end
// leaves out Before.
type MoveTasksRequest struct {
	IDs    []todo.TaskID `json:"ids"`
	Before todo.TaskID   `json:"before,omitzero"`
}

// CopyTasksRequest is [todo.Service]'s CopyTasks. Copies that go to the end
// leave out Before.
type CopyTasksRequest struct {
	IDs     []todo.TaskID `json:"ids"`
	Before  todo.TaskID   `json:"before,omitzero"`
	Options Options       `json:"options"`
}

// SaveViewRequest holds a whole view: a new one when its ID is left out.
type SaveViewRequest struct {
	View todo.View `json:"view"`
}

// ViewRequest names a view.
type ViewRequest struct {
	ID todo.ViewID `json:"id"`
}

// MoveViewRequest is [todo.Service]'s MoveView. Moving a view to the end leaves
// out Before.
type MoveViewRequest struct {
	ID     todo.ViewID `json:"id"`
	Before todo.ViewID `json:"before,omitzero"`
}

// LockViewRequest is [todo.Service]'s LockView.
type LockViewRequest struct {
	ID     todo.ViewID `json:"id"`
	Locked bool        `json:"locked"`
}

// QueryViewRequest is [todo.Service]'s QueryView.
type QueryViewRequest struct {
	ID      todo.ViewID `json:"id"`
	Options Options     `json:"options"`
}

// QueryCollectionRequest is [todo.Service]'s QueryCollection.
type QueryCollectionRequest struct {
	ID      todo.CollectionID `json:"id"`
	Options Options           `json:"options"`
}

// FindTasksRequest is [todo.Service]'s FindTasks.
type FindTasksRequest struct {
	ID      todo.CollectionID `json:"id"`
	Query   todo.TaskQuery    `json:"query"`
	Options Options           `json:"options"`
}

// SaveCanvasRequest holds a whole canvas: a new one when its ID is left
// out.
type SaveCanvasRequest struct {
	Canvas todo.Canvas `json:"canvas"`
}

// MoveCanvasRequest is [todo.Service]'s MoveCanvas. Moving a canvas to the end
// leaves out Before.
type MoveCanvasRequest struct {
	ID     todo.CanvasID `json:"id"`
	Before todo.CanvasID `json:"before,omitzero"`
}

// LockCanvasRequest is [todo.Service]'s LockCanvas.
type LockCanvasRequest struct {
	ID     todo.CanvasID `json:"id"`
	Locked bool          `json:"locked"`
}

// CanvasRequest names a canvas.
type CanvasRequest struct {
	ID todo.CanvasID `json:"id"`
}

// TrashRequest names a thing in the Trash.
type TrashRequest struct {
	Ref todo.TrashRef `json:"ref"`
}
