package todotest

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/dsrosen6/todomux/internal/todo"
)

// eventTimeout is how long the suite waits for an event that should come.
const eventTimeout = 5 * time.Second

// overflowWrites is how many changes the overflow test makes without
// reading events: more than any subscriber buffer should hold.
const overflowWrites = 500

func testEvents(t *testing.T, newService func(t *testing.T) todo.Service) {
	t.Run("EachMutation", func(t *testing.T) {
		svc := newService(t)
		ctx := t.Context()
		events := svc.Subscribe(ctx)

		c := mustCreateCollection(t, svc, "Groceries")
		wantEvent(t, events, todo.Event{Kind: todo.CollectionCreated, CollectionID: c.ID})

		milk := mustCreateTask(t, svc, c.ID, "Milk")
		wantEvent(t, events, todo.Event{Kind: todo.TaskCreated, CollectionID: c.ID, TaskIDs: []todo.TaskID{milk.ID}})

		if _, err := svc.UpdateTask(ctx, milk.ID, todo.TaskPatch{Title: new("Oat milk")}, todo.QueryOptions{}); err != nil {
			t.Fatalf("UpdateTask: %v", err)
		}
		wantEvent(t, events, todo.Event{Kind: todo.TaskUpdated, CollectionID: c.ID, TaskIDs: []todo.TaskID{milk.ID}})

		// One event for all that are copied or moved together, and none for a
		// move to where they are.
		copies, err := svc.CopyTasks(ctx, []todo.TaskID{milk.ID, milk.ID}, 0, todo.QueryOptions{})
		if err != nil {
			t.Fatalf("CopyTasks: %v", err)
		}
		ids := []todo.TaskID{copies[0].ID, copies[1].ID}
		wantEvent(t, events, todo.Event{Kind: todo.TaskCreated, CollectionID: c.ID, TaskIDs: ids})
		for range 2 {
			if _, err := svc.MoveTasks(ctx, ids, milk.ID); err != nil {
				t.Fatalf("MoveTasks: %v", err)
			}
		}
		wantEvent(t, events, todo.Event{Kind: todo.TaskUpdated, CollectionID: c.ID, TaskIDs: ids})

		v := mustSaveView(t, svc, todo.View{Name: "Groceries", Type: todo.ViewChecklist, Collection: c.ID})
		wantEvent(t, events, todo.Event{Kind: todo.ViewCreated, ViewID: v.ID})
		v.Name = "Shopping"
		mustSaveView(t, svc, v)
		wantEvent(t, events, todo.Event{Kind: todo.ViewUpdated, ViewID: v.ID})

		canvas := mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{}})
		wantEvent(t, events, todo.Event{Kind: todo.CanvasCreated, CanvasID: canvas.ID})
		canvas.Root = todo.WidgetNode{ViewID: v.ID}
		mustSaveCanvas(t, svc, canvas)
		wantEvent(t, events, todo.Event{Kind: todo.CanvasUpdated, CanvasID: canvas.ID})

		// One event for a move, of the canvas moved, and none for a move to
		// where it is.
		moved := mustSaveCanvas(t, svc, todo.Canvas{Name: "Other"})
		wantEvent(t, events, todo.Event{Kind: todo.CanvasCreated, CanvasID: moved.ID})
		for range 2 {
			if err := svc.MoveCanvas(ctx, moved.ID, canvas.ID); err != nil {
				t.Fatalf("MoveCanvas: %v", err)
			}
		}
		wantEvent(t, events, todo.Event{Kind: todo.CanvasUpdated, CanvasID: moved.ID})

		second := mustCreateCollection(t, svc, "Other")
		wantEvent(t, events, todo.Event{Kind: todo.CollectionCreated, CollectionID: second.ID})
		for range 2 {
			if err := svc.MoveCollection(ctx, second.ID, c.ID); err != nil {
				t.Fatalf("MoveCollection: %v", err)
			}
		}
		wantEvent(t, events, todo.Event{Kind: todo.CollectionUpdated, CollectionID: second.ID})

		movedView := mustSaveView(t, svc, todo.View{Name: "Table", Type: todo.ViewTable, Collection: c.ID})
		wantEvent(t, events, todo.Event{Kind: todo.ViewCreated, ViewID: movedView.ID})
		for range 2 {
			if err := svc.MoveView(ctx, movedView.ID, v.ID); err != nil {
				t.Fatalf("MoveView: %v", err)
			}
		}
		wantEvent(t, events, todo.Event{Kind: todo.ViewUpdated, ViewID: movedView.ID})

		if err := svc.DeleteTask(ctx, milk.ID); err != nil {
			t.Fatalf("DeleteTask: %v", err)
		}
		wantEvent(t, events, todo.Event{Kind: todo.TaskDeleted, CollectionID: c.ID, TaskIDs: []todo.TaskID{milk.ID}})

		col := mustAddColumn(t, svc, c.ID, "Store", todo.TypeText)
		wantEvent(t, events, todo.Event{Kind: todo.ColumnCreated, CollectionID: c.ID})
		col.Name = "Shop"
		if _, err := svc.UpdateColumn(ctx, col); err != nil {
			t.Fatalf("UpdateColumn: %v", err)
		}
		wantEvent(t, events, todo.Event{Kind: todo.ColumnUpdated, CollectionID: c.ID})
		if _, err := svc.ChangeColumnType(ctx, todo.Column{ID: col.ID, Type: todo.TypeNumber}); err != nil {
			t.Fatalf("ChangeColumnType: %v", err)
		}
		wantEvent(t, events, todo.Event{Kind: todo.ColumnUpdated, CollectionID: c.ID})
		if err := svc.DeleteColumn(ctx, col.ID); err != nil {
			t.Fatalf("DeleteColumn: %v", err)
		}
		wantEvent(t, events, todo.Event{Kind: todo.ColumnDeleted, CollectionID: c.ID})

		other := mustCreateCollection(t, svc, "Hardware")
		wantEvent(t, events, todo.Event{Kind: todo.CollectionCreated, CollectionID: other.ID})

		dup, err := svc.DuplicateView(ctx, v.ID)
		if err != nil {
			t.Fatalf("DuplicateView: %v", err)
		}
		wantEvent(t, events, todo.Event{Kind: todo.ViewCreated, ViewID: dup.ID})

		// The view is on the canvas, so deleting it changes the canvas.
		if err := svc.DeleteView(ctx, v.ID); err != nil {
			t.Fatalf("DeleteView: %v", err)
		}
		wantEvent(t, events, todo.Event{Kind: todo.ViewDeleted, ViewID: v.ID})
		wantEvent(t, events, todo.Event{Kind: todo.CanvasUpdated, CanvasID: canvas.ID})
		if err := svc.DeleteView(ctx, dup.ID); err != nil {
			t.Fatalf("DeleteView: %v", err)
		}
		wantEvent(t, events, todo.Event{Kind: todo.ViewDeleted, ViewID: dup.ID})

		if err := svc.DeleteCanvas(ctx, canvas.ID); err != nil {
			t.Fatalf("DeleteCanvas: %v", err)
		}
		wantEvent(t, events, todo.Event{Kind: todo.CanvasDeleted, CanvasID: canvas.ID})

		if _, err := svc.RenameCollection(ctx, other.ID, "Tools"); err != nil {
			t.Fatalf("RenameCollection: %v", err)
		}
		wantEvent(t, events, todo.Event{Kind: todo.CollectionUpdated, CollectionID: other.ID})
		if _, err := svc.RenameBuiltIn(ctx, other.ID, todo.TitleColumnID, "Name"); err != nil {
			t.Fatalf("RenameBuiltIn: %v", err)
		}
		wantEvent(t, events, todo.Event{Kind: todo.CollectionUpdated, CollectionID: other.ID})
		if err := svc.DeleteCollection(ctx, other.ID); err != nil {
			t.Fatalf("DeleteCollection: %v", err)
		}
		wantEvent(t, events, todo.Event{Kind: todo.CollectionDeleted, CollectionID: other.ID})
	})

	t.Run("DeleteCollection", func(t *testing.T) {
		svc := newService(t)
		ctx := t.Context()
		home := mustCreateCollection(t, svc, "Home")
		work := mustCreateCollection(t, svc, "Work")
		only := mustSaveView(t, svc, todo.View{Name: "Work", Type: todo.ViewChecklist, Collection: work.ID})
		table := mustSaveView(t, svc, todo.View{Name: "Work table", Type: todo.ViewTable, Collection: work.ID})
		mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewChecklist, Collection: home.ID})
		canvas := mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: only.ID}})
		events := svc.Subscribe(ctx)

		if err := svc.DeleteCollection(ctx, work.ID); err != nil {
			t.Fatalf("DeleteCollection: %v", err)
		}
		// Deleted views come first, so that clients empty their widgets
		// before anything prompts a query of a view that is gone.
		wantEvent(t, events, todo.Event{Kind: todo.ViewDeleted, ViewID: only.ID})
		wantEvent(t, events, todo.Event{Kind: todo.ViewDeleted, ViewID: table.ID})
		wantEvent(t, events, todo.Event{Kind: todo.CollectionDeleted, CollectionID: work.ID})
		wantEvent(t, events, todo.Event{Kind: todo.CanvasUpdated, CanvasID: canvas.ID})
	})

	t.Run("NoneForFailedChanges", func(t *testing.T) {
		svc := newService(t)
		ctx := t.Context()
		c := mustCreateCollection(t, svc, "Groceries")
		events := svc.Subscribe(ctx)

		// Each of these fails, so the next event is the one after them.
		failures := []func() error{
			func() error { _, err := svc.CreateCollection(ctx, "groceries"); return err },
			func() error {
				_, err := svc.CreateTask(ctx, todo.Task{CollectionID: c.ID, Title: " "}, todo.QueryOptions{})
				return err
			},
			func() error {
				_, err := svc.UpdateTask(ctx, 999, todo.TaskPatch{Title: new("X")}, todo.QueryOptions{})
				return err
			},
			func() error { return svc.DeleteTask(ctx, 999) },
			func() error { return second(svc.MoveTasks(ctx, []todo.TaskID{999}, 0)) },
			func() error {
				_, err := svc.CopyTasks(ctx, []todo.TaskID{999}, 0, todo.QueryOptions{})
				return err
			},
			func() error { return svc.DeleteCanvas(ctx, 999) },
			func() error { return svc.MoveCanvas(ctx, 999, 0) },
			func() error { return svc.MoveCollection(ctx, 999, 0) },
			func() error { return svc.MoveView(ctx, 999, 0) },
			func() error { return svc.DeleteCollection(ctx, 999) },
			func() error { _, err := svc.RenameCollection(ctx, 999, "X"); return err },
			func() error { _, err := svc.RenameCollection(ctx, c.ID, " "); return err },
			func() error { _, err := svc.RenameBuiltIn(ctx, 999, todo.TitleColumnID, "X"); return err },
			func() error { _, err := svc.RenameBuiltIn(ctx, c.ID, todo.TitleColumnID, "done"); return err },
			func() error {
				_, err := svc.SaveView(ctx, todo.View{Name: "Bad", Type: todo.ViewChecklist})
				return err
			},
			func() error {
				_, err := svc.SaveCanvas(ctx, todo.Canvas{Name: "Bad", Root: todo.WidgetNode{ViewID: 999}})
				return err
			},
			func() error {
				_, err := svc.AddColumn(ctx, todo.Column{CollectionID: c.ID, Name: "Title", Type: todo.TypeText})
				return err
			},
			func() error {
				_, err := svc.UpdateColumn(ctx, todo.Column{ID: 999, Name: "X", Type: todo.TypeText})
				return err
			},
			func() error { return svc.DeleteColumn(ctx, 999) },
			func() error {
				_, err := svc.ChangeColumnType(ctx, todo.Column{ID: 999, Type: todo.TypeText})
				return err
			},
			func() error { _, err := svc.DuplicateView(ctx, 999); return err },
			func() error { return svc.DeleteView(ctx, 999) },
			func() error { _, err := svc.Restore(ctx, todo.InTrash(c.ID)); return err },
			func() error { return svc.DeleteForGood(ctx, todo.InTrash(c.ID)) },
		}
		for i, fail := range failures {
			if err := fail(); err == nil {
				t.Fatalf("failing change %d succeeded", i)
			}
		}

		work := mustCreateCollection(t, svc, "Work")
		wantEvent(t, events, todo.Event{Kind: todo.CollectionCreated, CollectionID: work.ID})
	})

	t.Run("EverySubscriber", func(t *testing.T) {
		svc := newService(t)
		a, b := svc.Subscribe(t.Context()), svc.Subscribe(t.Context())
		c := mustCreateCollection(t, svc, "Groceries")
		want := todo.Event{Kind: todo.CollectionCreated, CollectionID: c.ID}
		wantEvent(t, a, want)
		wantEvent(t, b, want)
	})

	t.Run("ResyncOnOverflow", func(t *testing.T) {
		svc := newService(t)
		ctx := t.Context()
		c := mustCreateCollection(t, svc, "Groceries")
		milk := mustCreateTask(t, svc, c.ID, "Milk")
		events := svc.Subscribe(ctx)

		// Nobody reads while the subscriber falls behind; the writes
		// must still finish.
		for i := range overflowWrites {
			if _, err := svc.UpdateTask(ctx, milk.ID, todo.TaskPatch{Title: new(fmt.Sprint("Milk ", i))}, todo.QueryOptions{}); err != nil {
				t.Fatalf("UpdateTask %d: %v", i, err)
			}
		}

		// The missed events collapse into a Resync, so fewer than one
		// event per write arrives.
		received := 0
		for {
			e := nextEvent(t, events)
			received++
			if e.Kind == todo.Resync {
				break
			}
			if received >= overflowWrites {
				t.Fatalf("received %d events and no Resync", received)
			}
		}

		// Once caught up, events flow again.
		drain(events)
		work := mustCreateCollection(t, svc, "Work")
		wantEvent(t, events, todo.Event{Kind: todo.CollectionCreated, CollectionID: work.ID})
	})

	t.Run("ClosedOnCancel", func(t *testing.T) {
		svc := newService(t)
		ctx, cancel := context.WithCancel(t.Context())
		events := svc.Subscribe(ctx)
		cancel()
		deadline := time.After(eventTimeout)
		for {
			select {
			case _, ok := <-events:
				if !ok {
					return
				}
			case <-deadline:
				t.Fatal("the event channel was not closed after its context was cancelled")
			}
		}
	})
}

// nextEvent waits for the next event.
func nextEvent(t *testing.T, events <-chan todo.Event) todo.Event {
	t.Helper()
	select {
	case e, ok := <-events:
		if !ok {
			t.Fatal("the event channel closed")
		}
		return e
	case <-time.After(eventTimeout):
		t.Fatal("no event arrived")
	}
	panic("unreachable")
}

// wantEvent fails the test unless the next event is want.
func wantEvent(t *testing.T, events <-chan todo.Event, want todo.Event) {
	t.Helper()
	if got := nextEvent(t, events); !reflect.DeepEqual(got, want) {
		t.Errorf("event = %+v, want %+v", got, want)
	}
}

// drain discards the events already waiting, pausing briefly so that ones
// in flight arrive first.
func drain(events <-chan todo.Event) {
	for {
		select {
		case <-events:
		case <-time.After(100 * time.Millisecond):
			return
		}
	}
}
