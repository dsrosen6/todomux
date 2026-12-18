package tui_test

import (
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
)

// A write from another process, such as `todomux add` in another shell,
// shows up in an open app within about a second.
func TestOtherProcessWriteAppears(t *testing.T) {
	test(t, func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "todomux.db")
		svc := localtest.Open(t, path)
		v := arrangeChecklist(t, svc, "Milk")
		h := start(t, svc, 80, 24)
		h.wantScreen("Milk")

		other := localtest.Open(t, path)
		if _, err := other.CreateTask(t.Context(), todo.Task{CollectionID: v.Collection, Title: "Eggs"}, todo.QueryOptions{}); err != nil {
			t.Fatal(err)
		}
		synctest.Sleep(time.Second)
		h.settle()
		h.wantScreen("Milk", "Eggs")
	})
}
