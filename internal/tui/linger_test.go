package tui_test

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
)

// todoList arranges a Checklist of Milk, Eggs and Bread showing only
// what isn't done, and starts the app with opts.
func todoList(t *testing.T, opts ...tui.Option) (*harness, todo.View) {
	t.Helper()
	svc := localtest.New(t)
	v := arrangeChecklist(t, svc, "Milk", "Eggs", "Bread")
	v.Filter = todo.Filter{Conditions: []todo.Condition{{Column: doneColumn(t, svc, v.Collection).ID, Op: todo.OpUnchecked}}}
	v = mustSaveView(t, svc, v)
	return start(t, svc, 80, 24, opts...), v
}

// wait lets d pass and the app catch up.
func (h *harness) wait(d time.Duration) {
	h.t.Helper()
	synctest.Sleep(d)
	h.settle()
}

// A task ticked off a list of what is left stays, ticked, for done_linger
// (2 seconds by default), and then drops out; the cursor stays on the
// row, now the next task's.
func TestChecklistCheckedTaskLingers(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := todoList(t)
		h.press("space")
		h.wantScreen(" [x] Milk", " [ ] Eggs", "2 tasks")
		h.wantTasks(v, "Eggs", "Bread")
		h.wait(time.Second)
		h.wantScreen(" [x] Milk")
		h.wait(time.Second)
		h.noScreen("Milk")
		h.wantScreen("2 tasks")
		h.wantCursor("Eggs")
	})
}

// Moving the cursor off a lingering task drops it at once, the cursor
// staying on the task it moved to.
func TestChecklistLingerEndsWhenCursorLeaves(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := todoList(t)
		h.press("down", "space")
		h.wantScreen(" [x] Eggs")
		h.press("up")
		h.noScreen("Eggs")
		h.wantCursor("Milk")
		h.press("down")
		h.wantCursor("Bread")

		// A click on another row does too.
		h.press("space")
		h.wantScreen(" [x] Bread")
		h.click(10, 1)
		h.noScreen("Bread")
		h.wantCursor("Milk")
	})
}

// space on a lingering task unticks it, and it stays.
func TestChecklistLingeringTaskUnticks(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := todoList(t)
		h.press("space")
		h.wantScreen(" [x] Milk")
		h.press("space")
		h.wantScreen(" [ ] Milk", "3 tasks")
		h.wait(3 * time.Second)
		h.wantScreen(" [ ] Milk")
		h.wantTasks(v, "Milk", "Eggs", "Bread")
	})
}

// With done_linger at 0 a ticked task drops out at once.
func TestChecklistNoLinger(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := todoList(t, tui.WithDoneLinger(0))
		h.press("space")
		h.noScreen("Milk")
		h.wantCursor("Eggs")
	})
}

// A Table lingers the same way, for the view's check and for any
// Checkbox cell whose toggle drops the task.
func TestTableCheckedTaskLingers(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeTable(t, svc, groceries...)
		v.Filter = todo.Filter{Conditions: []todo.Condition{{Column: doneColumn(t, svc, v.Collection).ID, Op: todo.OpUnchecked}}}
		v = mustSaveView(t, svc, v)
		h := start(t, svc, 80, 24)
		h.wantScreen("Milk", "Bread", "2 tasks")
		h.press("space")
		h.wantScreen("Milk                 ▌ [x]", "1 task")
		h.wantRows(v, "Bread|[ ]|Bakery on Main Street|0.5|[ ]")
		h.wait(2 * time.Second)
		h.noScreen("Milk")
		h.wantCell("Bread", "Title")

		// Toggling the Done cell itself; moving along the row keeps it.
		h.press("right", "space")
		h.wantScreen("Bread                ▐ [x]")
		h.press("h")
		h.wantScreen("Bread                ▌ [x]")
		h.wait(2 * time.Second)
		h.noScreen("Bread")
	})
}
