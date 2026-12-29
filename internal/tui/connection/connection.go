// Package connection keeps the app honest while it uses a server that may
// go away: [Guard] refuses changes while there is no connection, and words
// what became of one the connection was lost under. It is the one gate
// every change goes through, whichever widget makes it. A local service
// has no connection: its guard only counts the changes.
package connection

import (
	"context"
	"errors"

	"github.com/dsrosen6/todomux/internal/todo"
)

// A Source says whether a service's server can be reached. A
// [todo.Service] that is also a Source is on another machine.
type Source interface {
	// Connection returns nil while the server can be reached. Otherwise
	// the error wraps [todo.ErrUnreachable] while the service keeps
	// trying to reconnect, or [todo.ErrRefused] once it has given up for
	// good. changed is closed when that changes.
	Connection() (changed <-chan struct{}, err error)
}

// Lost reports whether err means that the server didn't answer or won't,
// rather than that it turned the request down.
func Lost(err error) bool {
	return errors.Is(err, todo.ErrUnreachable) || errors.Is(err, todo.ErrRefused)
}

// MaybeSaved reports whether err leaves unknown whether the change was
// made.
func MaybeSaved(err error) bool { return errors.Is(err, todo.ErrMaybeSaved) }

// Suffix says until when nothing can be done without the server, given
// what the [Source] says: it follows "can't save" and the like.
func Suffix(err error) string {
	if errors.Is(err, todo.ErrRefused) {
		return " until you connect again"
	}
	return " while disconnected"
}

// A SaveError is a change that wasn't made, or may not have been, for want
// of the server. Its text is short enough for the footer.
type SaveError struct {
	msg string
	err error
	// Unsent is set when there was no connection to begin with, so that
	// nothing was sent.
	Unsent bool
}

func (e *SaveError) Error() string { return e.msg }
func (e *SaveError) Unwrap() error { return e.err }

// Guard returns svc with every change refused while src says there is no
// connection. The error of a change that fails for want of the server is a
// [*SaveError], which failed is given too, so that the app can report it
// even when nothing is left on screen waiting for it. Nothing is ever
// tried again. With no src, of a local service, nothing is refused.
//
// saves is told of every change that reaches the guard, and of each that fails.
//
// changed, unless it is nil, counts the changes, from whichever goroutine
// makes them: it is given 1 as each starts, and -1 if it then turns out not to
// have been made.
func Guard(svc todo.Service, src Source, saves *Saves, failed func(error), changed func(delta int64)) todo.Service {
	return &guard{Service: svc, src: src, saves: saves, failed: failed, changed: changed}
}

// guard passes reads through: they are the embedded service's. A test
// fails for a change missing below.
type guard struct {
	todo.Service
	src     Source
	saves   *Saves
	failed  func(error)
	changed func(delta int64)
}

// What a failure says when the change may have been made: one that can
// safely be made again, and one that would then be made twice.
const (
	maybe      = "connection lost: may not have been saved"
	maybeTwice = "may not have been saved: check before retrying"
)

// change makes a change, unless there is no connection.
func (g *guard) change[T any](unknown string, fn func() (T, error)) (_ T, err error) {
	var none T
	saved := g.saves.change()
	defer func() { saved(err) }()
	if g.src != nil {
		if _, err := g.src.Connection(); err != nil {
			return none, g.fail(&SaveError{msg: "can't save" + Suffix(err), err: err, Unsent: true})
		}
	}
	if g.changed != nil {
		g.changed(1)
	}
	v, err := fn()
	if g.changed != nil && err != nil && !MaybeSaved(err) && !errors.Is(err, context.Canceled) {
		g.changed(-1)
	}
	switch {
	case g.src == nil:
		return v, err
	case errors.Is(err, context.Canceled):
		// The app gave up waiting, as it does when it leaves this server.
		return none, g.fail(&SaveError{msg: "may not have been saved", err: err})
	case !Lost(err):
		return v, err
	case MaybeSaved(err):
		return none, g.fail(&SaveError{msg: unknown, err: err})
	case errors.Is(err, todo.ErrRefused):
		return none, g.fail(&SaveError{msg: "not saved: " + err.Error(), err: err})
	}
	return none, g.fail(&SaveError{msg: "not saved: lost the connection", err: err})
}

func (g *guard) fail(err error) error {
	g.failed(err)
	return err
}

// remove is change for a deletion.
func (g *guard) remove(fn func() error) error {
	_, err := g.change(maybe, func() (struct{}, error) { return struct{}{}, fn() })
	return err
}

func (g *guard) CreateCollection(ctx context.Context, name string) (todo.Collection, error) {
	return g.change(maybe, func() (todo.Collection, error) { return g.Service.CreateCollection(ctx, name) })
}

func (g *guard) RenameCollection(ctx context.Context, id todo.CollectionID, name string) (todo.Collection, error) {
	return g.change(maybe, func() (todo.Collection, error) { return g.Service.RenameCollection(ctx, id, name) })
}

func (g *guard) MoveCollection(ctx context.Context, id, before todo.CollectionID) error {
	_, err := g.change(maybe, func() (struct{}, error) { return struct{}{}, g.Service.MoveCollection(ctx, id, before) })
	return err
}

func (g *guard) RenameBuiltIn(ctx context.Context, id todo.CollectionID, column todo.ColumnID, name string) (todo.Collection, error) {
	return g.change(maybe, func() (todo.Collection, error) { return g.Service.RenameBuiltIn(ctx, id, column, name) })
}

func (g *guard) DeleteCollection(ctx context.Context, id todo.CollectionID) error {
	return g.remove(func() error { return g.Service.DeleteCollection(ctx, id) })
}

func (g *guard) SetDefault(ctx context.Context, column todo.ColumnID, d todo.Default) (todo.Collection, error) {
	return g.change(maybe, func() (todo.Collection, error) { return g.Service.SetDefault(ctx, column, d) })
}

func (g *guard) SetBodyDefault(ctx context.Context, id todo.CollectionID, body string) (todo.Collection, error) {
	return g.change(maybe, func() (todo.Collection, error) { return g.Service.SetBodyDefault(ctx, id, body) })
}

func (g *guard) SetCheck(ctx context.Context, id todo.CollectionID, c todo.Check) (todo.Collection, error) {
	return g.change(maybe, func() (todo.Collection, error) { return g.Service.SetCheck(ctx, id, c) })
}

func (g *guard) AddColumn(ctx context.Context, c todo.Column) (todo.Column, error) {
	return g.change(maybe, func() (todo.Column, error) { return g.Service.AddColumn(ctx, c) })
}

func (g *guard) UpdateColumn(ctx context.Context, c todo.Column) (todo.Column, error) {
	return g.change(maybe, func() (todo.Column, error) { return g.Service.UpdateColumn(ctx, c) })
}

func (g *guard) DeleteColumn(ctx context.Context, id todo.ColumnID) error {
	return g.remove(func() error { return g.Service.DeleteColumn(ctx, id) })
}

func (g *guard) ChangeColumnType(ctx context.Context, c todo.Column) (todo.Column, error) {
	return g.change(maybe, func() (todo.Column, error) { return g.Service.ChangeColumnType(ctx, c) })
}

func (g *guard) CreateTask(ctx context.Context, t todo.Task, opts todo.QueryOptions) (todo.Task, error) {
	return g.change(maybeTwice, func() (todo.Task, error) { return g.Service.CreateTask(ctx, t, opts) })
}

func (g *guard) UpdateTask(ctx context.Context, id todo.TaskID, p todo.TaskPatch, opts todo.QueryOptions) (todo.Task, error) {
	return g.change(maybe, func() (todo.Task, error) { return g.Service.UpdateTask(ctx, id, p, opts) })
}

func (g *guard) DeleteTask(ctx context.Context, id todo.TaskID) error {
	return g.remove(func() error { return g.Service.DeleteTask(ctx, id) })
}

func (g *guard) MoveTasks(ctx context.Context, ids []todo.TaskID, before todo.TaskID) ([]todo.TaskRun, error) {
	return g.change(maybe, func() ([]todo.TaskRun, error) { return g.Service.MoveTasks(ctx, ids, before) })
}

func (g *guard) CopyTasks(ctx context.Context, ids []todo.TaskID, before todo.TaskID, opts todo.QueryOptions) ([]todo.Task, error) {
	return g.change(maybeTwice, func() ([]todo.Task, error) { return g.Service.CopyTasks(ctx, ids, before, opts) })
}

func (g *guard) SaveView(ctx context.Context, v todo.View) (todo.View, error) {
	unknown := maybe
	if v.ID == 0 {
		unknown = maybeTwice
	}
	return g.change(unknown, func() (todo.View, error) { return g.Service.SaveView(ctx, v) })
}

func (g *guard) MoveView(ctx context.Context, id, before todo.ViewID) error {
	_, err := g.change(maybe, func() (struct{}, error) { return struct{}{}, g.Service.MoveView(ctx, id, before) })
	return err
}

func (g *guard) DuplicateView(ctx context.Context, id todo.ViewID) (todo.View, error) {
	return g.change(maybeTwice, func() (todo.View, error) { return g.Service.DuplicateView(ctx, id) })
}

func (g *guard) DeleteView(ctx context.Context, id todo.ViewID) error {
	return g.remove(func() error { return g.Service.DeleteView(ctx, id) })
}

func (g *guard) LockView(ctx context.Context, id todo.ViewID, locked bool) error {
	_, err := g.change(maybe, func() (struct{}, error) { return struct{}{}, g.Service.LockView(ctx, id, locked) })
	return err
}

func (g *guard) SaveCanvas(ctx context.Context, c todo.Canvas) (todo.Canvas, error) {
	return g.change(maybe, func() (todo.Canvas, error) { return g.Service.SaveCanvas(ctx, c) })
}

func (g *guard) MoveCanvas(ctx context.Context, id, before todo.CanvasID) error {
	_, err := g.change(maybe, func() (struct{}, error) { return struct{}{}, g.Service.MoveCanvas(ctx, id, before) })
	return err
}

func (g *guard) DeleteCanvas(ctx context.Context, id todo.CanvasID) error {
	return g.remove(func() error { return g.Service.DeleteCanvas(ctx, id) })
}

func (g *guard) LockCanvas(ctx context.Context, id todo.CanvasID, locked bool) error {
	_, err := g.change(maybe, func() (struct{}, error) { return struct{}{}, g.Service.LockCanvas(ctx, id, locked) })
	return err
}

func (g *guard) Restore(ctx context.Context, ref todo.TrashRef) (todo.TrashEntry, error) {
	return g.change(maybe, func() (todo.TrashEntry, error) { return g.Service.Restore(ctx, ref) })
}

func (g *guard) DeleteForGood(ctx context.Context, ref todo.TrashRef) error {
	return g.remove(func() error { return g.Service.DeleteForGood(ctx, ref) })
}

func (g *guard) EmptyTrash(ctx context.Context) (int, error) {
	return g.change(maybe, func() (int, error) { return g.Service.EmptyTrash(ctx) })
}
