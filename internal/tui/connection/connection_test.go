package connection_test

import (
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
		svc := connection.Guard(localtest.New(t), source{down}, func(err error) { failed = append(failed, err) })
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
