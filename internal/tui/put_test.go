package tui_test

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
)

// d and y with a motion cover the tasks from the cursor's to where the motion
// goes, and one u brings back all that d deleted.
func TestVimMotions(t *testing.T) {
	all := []string{"A", "B", "C", "D", "E"}
	tests := []struct {
		at     string // the keys that go to the row it starts on
		motion string
		covers string
		cursor string // after deleting them
	}{
		{"gg", "j", "AB", "C"},
		{"gg", "3j", "ABCD", "E"},
		{"3G", "k", "BC", "D"},
		{"4G", "2k", "BCD", "E"},
		{"3G", "G", "CDE", "B"},
		{"3G", "gg", "ABC", "D"},
		{"2G", "4G", "BCD", "E"},
		{"4G", "2gg", "BCD", "E"},
		{"2G", "9j", "BCDE", "A"},
		{"G", "G", "E", "D"},
		{"G", "j", "", "E"},
		{"gg", "k", "", "A"},
	}
	for _, typ := range []todo.ViewType{todo.ViewChecklist, todo.ViewTable} {
		test(t, func(t *testing.T) {
			svc := localtest.New(t)
			v := arrangeChecklist(t, svc, all...)
			v.Type = typ
			mustSaveView(t, svc, v)
			h := startVim(t, svc, 80, 24)
			for _, tt := range tests {
				var left []string
				for _, s := range all {
					if !strings.Contains(tt.covers, s) {
						left = append(left, s)
					}
				}
				h.clipboard = ""
				h.keys(tt.at + "y" + tt.motion)
				if want := strings.Join(strings.Split(tt.covers, ""), "\n"); h.clipboard != want {
					t.Errorf("%s: %sy%s copied %q, want %q", typ, tt.at, tt.motion, h.clipboard, want)
				}
				h.keys(tt.at + "d" + tt.motion)
				if got := tasks(t, svc, v); !reflect.DeepEqual(got, left) {
					t.Errorf("%s: %sd%s left %q, want %q", typ, tt.at, tt.motion, got, left)
				}
				h.wantCursor(tt.cursor)
				if tt.covers != "" {
					h.keys("u")
				}
				h.wantTasks(v, all...)
			}
			h.keys("u")
			h.wantFooter("Nothing to undo")
		})
	}
}

// d waits for its motion however long it takes, and esc drops it.
func TestVimMotionWaits(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := vimChecklist(t, "Milk", "Eggs", "Bread")
		h.keys("d")
		wait(h, 5*keymap.SequenceTimeout)
		h.wantScreen("d …")
		h.press("esc")
		h.keys("j")
		h.wantTasks(v, "Milk", "Eggs", "Bread")
		h.wantCursor("Eggs")
		h.keys("d")
		wait(h, 5*keymap.SequenceTimeout)
		h.keys("j")
		h.wantTasks(v, "Milk")
	})
}

func TestPutCopies(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := vimTable(t, groceries...)
		milk := h.query(v).Tasks[0]
		h.keys("p")
		h.wantFooter("Nothing to put yet: copy or delete a task first")

		h.keys("yyjp")
		h.wantFooter(`Put "Milk" · u to undo`)
		h.wantTasks(v, "Milk", "x Eggs", "Milk", "Bread")
		h.wantCursor("Milk")
		got := h.query(v).Tasks[2]
		if got.ID == milk.ID || !reflect.DeepEqual(got.Values, milk.Values) || got.Body != milk.Body {
			t.Errorf("copy = %+v, want a new task with the values of %+v", got, milk)
		}

		h.keys("u")
		h.wantFooter(`Removed the copy of "Milk"`)
		h.wantTasks(v, "Milk", "x Eggs", "Bread")
		h.press("ctrl+r")
		h.wantFooter(`Put "Milk" · u to undo`)
		h.wantTasks(v, "Milk", "x Eggs", "Milk", "Bread")
		h.keys("uu")
		h.wantFooter("Nothing to undo")

		// Several, above, and again, for they are remembered until the next.
		h.keys("ggyjGP")
		h.wantFooter("Put 2 tasks · u to undo")
		h.wantTasks(v, "Milk", "x Eggs", "Milk", "x Eggs", "Bread")
		h.keys("Gp")
		h.wantTasks(v, "Milk", "x Eggs", "Milk", "x Eggs", "Bread", "Milk", "x Eggs")
		h.keys("uu")
		h.wantFooter("Removed 2 copies")
		h.wantTasks(v, "Milk", "x Eggs", "Bread")
		h.press("ctrl+r", "ctrl+r")
		h.wantTasks(v, "Milk", "x Eggs", "Milk", "x Eggs", "Bread", "Milk", "x Eggs")
		h.press("ctrl+r")
		h.wantFooter("Nothing to redo")
	})
}

func TestPutMoves(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := vimChecklist(t, "Milk", "Eggs", "Bread", "Jam")
		ids := h.query(v).Tasks
		h.keys("ddjp") // Milk, below Bread
		h.wantFooter(`Put "Milk" · u to undo`)
		h.wantTasks(v, "Eggs", "Bread", "Milk", "Jam")
		h.wantCursor("Milk")
		if got := h.query(v).Tasks[2].ID; got != ids[0].ID {
			t.Errorf("the task put is %d, want %d itself", got, ids[0].ID)
		}
		h.keys("p")
		h.wantFooter(`"Milk" isn't in the Trash anymore`)
		h.wantTasks(v, "Eggs", "Bread", "Milk", "Jam")

		// The put is undone, then the delete, each to where it was.
		h.keys("u")
		h.wantFooter(`"Milk" is back in the Trash`)
		h.wantTasks(v, "Eggs", "Bread", "Jam")
		h.keys("u")
		h.wantTasks(v, "Milk", "Eggs", "Bread", "Jam")
		h.press("ctrl+r")
		h.wantFooter(`Deleted "Milk" · u to undo`)
		h.wantTasks(v, "Eggs", "Bread", "Jam")
		h.press("ctrl+r")
		h.wantTasks(v, "Eggs", "Bread", "Milk", "Jam")
		h.keys("uu")

		// Several, above, to the top, and from an empty list.
		h.keys("GdkggP")
		h.wantFooter("Put 2 tasks · u to undo")
		h.wantTasks(v, "Bread", "Jam", "Milk", "Eggs")
		h.wantCursor("Bread")
		h.keys("u")
		h.wantFooter("2 tasks are back in the Trash")
		h.keys("u")
		h.wantTasks(v, "Milk", "Eggs", "Bread", "Jam")
		h.keys("ggdGp")
		h.wantTasks(v, "Milk", "Eggs", "Bread", "Jam")
		h.wantCursor("Milk")

		// One deleted on its page too.
		h.press("enter", "d", "d")
		h.keys("p")
		h.wantTasks(v, "Eggs", "Milk", "Bread", "Jam")
	})
	// Next to where the task was may be one that is in the Trash itself.
	test(t, func(t *testing.T) {
		h, v := vimChecklist(t, "Milk", "Eggs", "Bread")
		h.keys("jddggddp") // Eggs, then Milk, below Bread
		h.wantTasks(v, "Bread", "Milk")
		h.keys("uu")
		h.wantTasks(v, "Milk", "Bread")
		h.keys("u")
		h.wantTasks(v, "Milk", "Eggs", "Bread")
		h.press("ctrl+r", "ctrl+r", "ctrl+r")
		h.wantTasks(v, "Bread", "Milk")
		h.keys("uuu")
		h.wantTasks(v, "Milk", "Eggs", "Bread")
	})
}

// Where a view sorts, its sort places what is put, and the cursor goes there.
func TestPutInASortedView(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeChecklist(t, svc, "Cheese", "Apples", "Dates", "Bread")
		v.Sorts = []todo.Sort{{Column: todo.TitleColumnID}}
		mustSaveView(t, svc, v)
		h := startVim(t, svc, 80, 24)
		h.keys("ddGp") // Apples, with the cursor on Dates
		h.wantTasks(v, "Apples", "Bread", "Cheese", "Dates")
		h.wantCursor("Apples")
		h.keys("jyjGp")
		h.wantTasks(v, "Apples", "Bread", "Bread", "Cheese", "Cheese", "Dates")
		h.wantCursor("Bread")
		h.keys("uuu")
		h.wantTasks(v, "Apples", "Bread", "Cheese", "Dates")
		v.Sorts = nil
		mustSaveView(t, svc, v)
		h.wantTasks(v, "Cheese", "Apples", "Dates", "Bread") // the order they had
	})
}

// Tasks go only into their own collection.
func TestPutElsewhere(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeThreeViews(t, svc)
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: v.threeWidgets()})
		h := startVim(t, svc, 100, 30)
		h.keys("yyLp")
		h.wantFooter(`"Task A" can only be put in its own collection`)
		h.wantTasks(v.b, "Task B")
		h.keys("HddLp")
		h.wantFooter(`"Task A" can only be put in its own collection`)
		h.wantTasks(v.b, "Task B")
		h.wantTasks(v.a)
		h.keys("Hp")
		h.wantTasks(v.a, "Task A")
	})
}

// What someone else did to the tasks meanwhile is minded.
func TestPutOfWhatHasGone(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := vimChecklist(t, "Milk", "Eggs", "Bread")
		ids := h.query(v).Tasks
		del := func(i int) {
			t.Helper()
			if err := h.svc.DeleteTask(t.Context(), ids[i].ID); err != nil {
				t.Fatal(err)
			}
			h.settle()
		}
		h.keys("yj")
		del(0)
		h.keys("Gp")
		h.wantFooter(`Put "Eggs" · u to undo`)
		h.wantTasks(v, "Eggs", "Bread", "Eggs")
		h.keys("u")
		del(1)
		h.keys("p")
		h.wantFooter("2 tasks have been deleted since")
		h.wantTasks(v, "Bread")

		h.keys("dd")
		if err := h.svc.DeleteForGood(t.Context(), todo.InTrash(ids[2].ID)); err != nil {
			t.Fatal(err)
		}
		h.keys("p")
		h.wantFooter(`"Bread" isn't in the Trash anymore`)
		h.wantTasks(v)
	})
}

// Anything else that is changed empties what can be redone, and what another
// window changes doesn't.
func TestRedo(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := vimChecklist(t, "Milk", "Eggs", "Bread")
		h.press("ctrl+r")
		h.wantFooter("Nothing to redo")

		h.keys("ddddu")
		if _, err := h.svc.CreateTask(t.Context(), todo.Task{CollectionID: v.Collection, Title: "Jam"}, todo.QueryOptions{}); err != nil {
			t.Fatal(err)
		}
		h.settle()
		h.press("ctrl+r")
		h.wantFooter(`Deleted "Eggs" · u to undo`)
		h.wantTasks(v, "Bread", "Jam")

		for _, change := range []string{" ", "dd", "yyp"} {
			h.keys("gg")
			h.keys("u")
			h.keys(change)
			h.press("ctrl+r")
			h.wantFooter("Nothing to redo")
		}
	})
	// Not only tasks are deleted.
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeThreeViews(t, svc)
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: v.threeWidgets()})
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Other"})
		h := startVim(t, svc, 100, 30)
		h.press("ctrl+w", "t")
		h.keys("dd")
		h.press("esc")
		h.wantFooter(`? help`)
		h.keys("u")
		h.wantFooter(`Restored "Main"`)
		h.press("ctrl+r")
		h.wantFooter(`Deleted "Main" · u to undo`)
		h.press("ctrl+r")
		h.wantFooter("Nothing to redo")
		h.keys("u")
		h.wantScreen("Task A")
	})
	// A change counts from when it is made, not from when it is saved.
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeChecklist(t, svc, "Milk", "Eggs", "Bread")
		h := startVim(t, slowUpdates{svc}, 80, 24)
		h.keys("ddugg ")
		h.press("ctrl+r")
		h.wantTasks(v, "Milk", "Eggs", "Bread")
		wait(h, 2*time.Second)
		h.wantFooter("Nothing to redo")
		h.wantTasks(v, "x Milk", "Eggs", "Bread")

		h.keys("ggdd u") // the undo is of the tick, once that is saved
		h.wantTasks(v, "Eggs", "Bread")
		wait(h, 1500*time.Millisecond)
		h.wantTasks(v, "x Eggs", "Bread")
		wait(h, 2*time.Second)
		h.wantFooter(`Undid Done of "Eggs"`)
		h.wantTasks(v, "Eggs", "Bread")
		h.keys("u")
		h.wantTasks(v, "x Milk", "Eggs", "Bread")
		h.press("ctrl+r", "ctrl+r")
		wait(h, 2*time.Second)
		h.wantFooter(`Redid Done of "Eggs"`)
		h.wantTasks(v, "x Eggs", "Bread")
	})
}

// slowUpdates is a service that takes a while to edit a task.
type slowUpdates struct{ todo.Service }

func (s slowUpdates) UpdateTask(ctx context.Context, id todo.TaskID, p todo.TaskPatch, opts todo.QueryOptions) (todo.Task, error) {
	time.Sleep(time.Second)
	return s.Service.UpdateTask(ctx, id, p, opts)
}

// slowTrash is a service whose changes to the Trash take a while.
type slowTrash struct{ todo.Service }

func (s slowTrash) DeleteTask(ctx context.Context, id todo.TaskID) error {
	time.Sleep(time.Second)
	return s.Service.DeleteTask(ctx, id)
}

func (s slowTrash) Restore(ctx context.Context, ref todo.TrashRef) (todo.TrashEntry, error) {
	time.Sleep(time.Second)
	return s.Service.Restore(ctx, ref)
}

// wait lets d pass, with what goes on meanwhile.
func wait(h *harness, d time.Duration) {
	h.t.Helper()
	for ; d > 0; d -= 100 * time.Millisecond {
		time.Sleep(100 * time.Millisecond)
		h.settle()
	}
}

// Undos, redos and puts pressed before the last is done wait for it.
func TestPutWaits(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeChecklist(t, svc, "Milk", "Eggs", "Bread")
		h := startVim(t, slowTrash{svc}, 80, 24)
		h.keys("ddjpuu")
		h.wantTasks(v, "Milk", "Eggs", "Bread")
		wait(h, 1500*time.Millisecond)
		h.wantTasks(v, "Eggs", "Bread") // deleted, and being put
		wait(h, 10*time.Second)
		h.wantFooter(`Restored "Milk"`)
		h.wantTasks(v, "Milk", "Eggs", "Bread")
		h.press("ctrl+r", "ctrl+r", "u", "ctrl+r")
		wait(h, 10*time.Second)
		h.wantFooter(`Put "Milk" · u to undo`)
		h.wantTasks(v, "Eggs", "Bread", "Milk")
	})
}

// The browser's order is the collection's own, and its tasks are put there.
func TestPutInTheBrowser(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeChecklist(t, svc, "Milk", "Eggs", "Bread")
		h := startVim(t, svc, 120, 40)
		h.press("C", "down", "enter")
		h.wantModal("Groceries · all tasks", "Milk")
		h.keys("ddGpggyyP")
		h.wantTasks(v, "Eggs", "Eggs", "Bread", "Milk")
		h.keys("uu")
		h.press("ctrl+r")
		h.wantTasks(v, "Eggs", "Bread", "Milk")
	})
}

// A copy that the view's filter leaves out would look lost.
func TestPutLeftOut(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeChecklist(t, svc, "Milk", "Eggs")
		v.Filter = todo.Filter{Conditions: []todo.Condition{{Column: doneColumn(t, svc, v.Collection).ID, Op: todo.OpUnchecked}}}
		mustSaveView(t, svc, v)
		h := startVim(t, svc, 120, 24)
		milk := h.query(v).Tasks[0]
		h.keys("yyj")
		if _, err := svc.UpdateTask(t.Context(), milk.ID, todo.CheckPatch(doneColumn(t, svc, v.Collection).ID, true), todo.QueryOptions{}); err != nil {
			t.Fatal(err)
		}
		h.settle()
		h.keys("p")
		h.wantFooter(`Put "Milk" · not shown: this view's filter leaves it out`)
	})
}

// Without its server nothing is put, undone or redone, and what the connection
// was lost under can be tried again.
func TestPutOffline(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeChecklist(t, svc, "Milk", "Eggs", "Bread")
		o := startOnline(t, svc, 100, 24, withVim())
		o.vim = true
		o.keys("ddp")
		o.wantTasks(v, "Eggs", "Milk", "Bread")
		o.drop(errUnreachable)
		for _, k := range []string{"dj", "p", "P", "u"} {
			o.keys(k)
			o.wantFooterHas("can't make changes while disconnected")
		}
		o.press("ctrl+r")
		o.wantFooterHas("can't make changes while disconnected")
		o.restore()
		o.wantTasks(v, "Eggs", "Milk", "Bread")

		o.r.cutNext(cutBefore)
		o.keys("u")
		o.wantTasks(v, "Eggs", "Milk", "Bread")
		o.restore()
		o.keys("u")
		o.wantTasks(v, "Eggs", "Bread")
		o.r.cutNext(cutBefore)
		o.press("ctrl+r")
		o.wantTasks(v, "Eggs", "Bread")
		o.restore()
		o.press("ctrl+r")
		o.wantTasks(v, "Eggs", "Milk", "Bread")
	})
}

// The standard keymap has keys for none of this, but it can be given some, and
// the command palette has it.
func TestPutWithTheStandardKeymap(t *testing.T) {
	test(t, func(t *testing.T) {
		k, err := keymap.Standard().WithOverrides(map[string][]string{"task.put": {"p"}, "app.redo": {"R"}, "task.copy-down": {"Y j"}})
		if err != nil {
			t.Fatal(err)
		}
		svc := localtest.New(t)
		v := arrangeChecklist(t, svc, "Milk", "Eggs")
		h := start(t, svc, 80, 24, tui.WithKeymap(k))
		h.press("Y", "j", "p")
		h.wantTasks(v, "Milk", "Milk", "Eggs", "Eggs")
		h.press("u", "R")
		h.wantTasks(v, "Milk", "Milk", "Eggs", "Eggs")
		h.press("home", "y", ":")
		h.typeText("above")
		h.press("enter")
		h.wantTasks(v, "Milk", "Milk", "Milk", "Eggs", "Eggs")
	})
}
