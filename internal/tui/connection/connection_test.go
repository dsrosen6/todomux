package connection_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/connection"
)

type source struct{ err error }

func (s source) Connection() (<-chan struct{}, error) { return nil, s.err }

// reads are the service's methods that change nothing. Any other must be
// refused while there is no connection.
var reads = []string{
	"FindTasks", "GetCanvas", "GetTask", "GetView", "ListCanvases", "ListCollections", "ListColumns", "ListTrash", "ListViews",
	"MatchingViews", "QueryCollection", "QueryView", "Subscribe",
}

func TestEveryChangeIsRefusedWhileDisconnected(t *testing.T) {
	for _, down := range []error{todo.ErrUnreachable, todo.ErrRefused} {
		var failed []error
		svc := connection.Guard(localtest.New(t), source{down}, new(connection.Saves), func(err error) { failed = append(failed, err) }, nil)
		changes := 0
		for m, v := range reflect.ValueOf(svc).Methods() {
			if _, ok := reflect.TypeFor[todo.Service]().MethodByName(m.Name); !ok || slices.Contains(reads, m.Name) {
				continue
			}
			changes++
			args := []reflect.Value{reflect.ValueOf(t.Context())}
			for i := 1; i < v.Type().NumIn(); i++ {
				args = append(args, reflect.Zero(v.Type().In(i)))
			}
			out := v.Call(args)
			err, _ := out[len(out)-1].Interface().(error)
			e, ok := errors.AsType[*connection.SaveError](err)
			if !ok || !e.Unsent || !errors.Is(err, down) || !strings.HasPrefix(err.Error(), "can't save ") {
				t.Errorf("%s with %v: err = %v, want it refused", m.Name, down, err)
			}
		}
		if changes == 0 || len(failed) != changes {
			t.Errorf("%d changes, %d reported", changes, len(failed))
		}
	}
}

// Changes made are counted, with a server or without, and those that fail or
// change nothing aren't. Without one, a failure is what the service gave.
func TestChangesAreTold(t *testing.T) {
	for _, src := range []connection.Source{nil, source{}} {
		var changes int64
		svc := connection.Guard(localtest.New(t), src, new(connection.Saves), func(err error) { t.Error(err) }, func(delta int64) { changes += delta })
		if _, err := svc.CreateCollection(t.Context(), "Home"); err != nil || changes != 1 {
			t.Errorf("creating: %v, %d changes told, want 1", err, changes)
		}
		if err := svc.DeleteTask(t.Context(), 99); !errors.Is(err, todo.ErrNotFound) {
			t.Errorf("deleting what isn't there: %v", err)
		}
		if _, err := svc.ListCollections(t.Context()); err != nil || changes != 1 {
			t.Errorf("listing: %v, %d changes told, want still 1", err, changes)
		}
	}
}

// started is a service that says how many changes were counted by the time it
// was asked for one.
type started struct {
	todo.Service
	count func()
}

func (s started) DeleteTask(ctx context.Context, id todo.TaskID) error {
	s.count()
	return s.Service.DeleteTask(ctx, id)
}

// A change counts while it is being made, and no longer once it has failed.
func TestChangesAreToldAsTheyStart(t *testing.T) {
	var changes, during int64
	svc := connection.Guard(started{localtest.New(t), func() { during = changes }}, nil, new(connection.Saves), nil, func(delta int64) { changes += delta })
	if err := svc.DeleteTask(t.Context(), 99); !errors.Is(err, todo.ErrNotFound) {
		t.Errorf("deleting what isn't there: %v", err)
	}
	if during != 1 || changes != 0 {
		t.Errorf("%d changes told while deleting and %d after it failed, want 1 and 0", during, changes)
	}
}

// Every change that fails is counted, and every one that nothing had counted
// before it was made.
func TestSavesCountFailures(t *testing.T) {
	var saves connection.Saves
	svc := connection.Guard(localtest.New(t), nil, &saves, nil, nil)
	saves.Add(1)
	if _, err := svc.CreateCollection(t.Context(), "Home"); err != nil || saves.Failed() != 0 {
		t.Errorf("creating: %v, %d failed, want none", err, saves.Failed())
	}
	if _, err := svc.GetTask(t.Context(), 99, todo.QueryOptions{}); err == nil || saves.Failed() != 0 {
		t.Errorf("reading what isn't there: %v, %d failed, want no change to have", err, saves.Failed())
	}
	if err := svc.DeleteTask(t.Context(), 99); err == nil || saves.Failed() != 1 || saves.Uncounted() != 0 {
		t.Errorf("deleting what isn't there: %v, %d failed, %d uncounted, want 1 and 0", err, saves.Failed(), saves.Uncounted())
	}
	saves.Add(-1)
	if _, err := svc.CreateCollection(t.Context(), "Work"); err != nil || saves.Running() || saves.Uncounted() != 1 {
		t.Errorf("creating uncounted: %v, %d uncounted, want 1", err, saves.Uncounted())
	}
}
