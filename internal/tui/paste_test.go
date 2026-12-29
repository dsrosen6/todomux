package tui_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
)

// Pasting several lines in the title of a new task.

// pasteText pastes s, which with several lines may not leave a field open.
func (h *harness) pasteText(s string) {
	h.t.Helper()
	h.send(tea.PasteMsg{Content: s})
}

// taskLines are the lines "Task 1" to "Task n".
func taskLines(n int) []string {
	lines := make([]string, n)
	for i := range lines {
		lines[i] = fmt.Sprintf("Task %d", i+1)
	}
	return lines
}

// inBoth runs fn in a Checklist and in a Table that show tasks titled titles.
func inBoth(t *testing.T, titles []string, fn func(t *testing.T, h *harness, v todo.View), opts ...tui.Option) {
	t.Helper()
	for _, typ := range []todo.ViewType{todo.ViewChecklist, todo.ViewTable} {
		t.Run(string(typ), func(t *testing.T) {
			test(t, func(t *testing.T) {
				svc := localtest.New(t)
				v := arrangeChecklist(t, svc, titles...)
				v.Type = typ
				v = mustSaveView(t, svc, v)
				fn(t, start(t, svc, 80, 24, opts...), v)
			})
		})
	}
}

func TestPasteAddsATaskForEachLine(t *testing.T) {
	inBoth(t, []string{"Milk", "Oats"}, func(t *testing.T, h *harness, v todo.View) {
		h.press("a")
		h.pasteText("Eggs\nBread\nJam")
		h.wantTasks(v, "Milk", "Oats", "Eggs", "Bread", "Jam")
		h.noScreen("save & next") // the field has closed
		h.wantCursor("Jam")

		// The first line joins what was typed, at the text cursor.
		h.press("a")
		h.typeText("Buy now")
		h.press("left", "left", "left")
		h.pasteText("tea \ncoffee")
		h.wantTasks(v, "Milk", "Oats", "Eggs", "Bread", "Jam", "Buy teanow", "coffee")
		h.press("u")

		h.press("a")
		h.typeText("Buy ")
		h.pasteText("\r\n- [ ] tea\r\n\r\n  * coffee\r\n \t\r\n1. sugar\r\n- \r\n")
		h.wantTasks(v, "Milk", "Oats", "Eggs", "Bread", "Jam", "Buy tea", "coffee", "sugar")
	})
}

func TestPasteUndoneAsOne(t *testing.T) {
	inBoth(t, []string{"Milk"}, func(t *testing.T, h *harness, v todo.View) {
		h.press("a")
		h.pasteText("Eggs\nBread\nJam")
		h.press("u")
		h.wantFooter("Undid adding 3 tasks: they are in the Trash")
		h.wantTasks(v, "Milk")
		h.press("u")
		h.wantFooter("Nothing to undo")
		h.press("ctrl+r")
		h.wantFooter("Added 3 tasks again · u to undo")
		h.wantTasks(v, "Milk", "Eggs", "Bread", "Jam")

		// What someone else deletes is left out.
		if err := h.svc.DeleteTask(t.Context(), taskTitled(t, h.svc, v, "Bread").ID); err != nil {
			t.Fatal(err)
		}
		h.settle()
		h.press("u")
		h.wantFooter("Undid adding 2 tasks: they are in the Trash")
		h.press("ctrl+r")
		h.wantTasks(v, "Milk", "Eggs", "Jam")
		for _, title := range []string{"Eggs", "Jam"} {
			if err := h.svc.DeleteTask(t.Context(), taskTitled(t, h.svc, v, title).ID); err != nil {
				t.Fatal(err)
			}
		}
		h.settle()
		h.press("u")
		h.wantFooter("Can't undo adding 2 tasks: they are in the Trash")
	})
}

func TestPasteOfManyAsksFirst(t *testing.T) {
	inBoth(t, nil, func(t *testing.T, h *harness, v todo.View) {
		h.press("a")
		h.pasteText(strings.Join(taskLines(20), "\n"))
		h.wantTasks(v, taskLines(20)...)
		h.press("u")
		h.wantTasks(v)

		h.press("a")
		h.typeText("My ")
		h.pasteText(strings.Join(taskLines(21), "\n"))
		h.wantConfirm("Add 21 tasks?")
		h.pasteText("one\ntwo") // only the question takes anything
		h.wantConfirm("Add 21 tasks?")
		h.press("n")
		h.wantTasks(v)
		h.wantScreen("My", "save & next")
		h.noScreen("Task")
		h.typeText("own ")
		h.pasteText(strings.Join(taskLines(21), "\n"))
		h.press("y")
		h.wantTasks(v, append([]string{"My own Task 1"}, taskLines(21)[1:]...)...)
		h.noScreen("save & next")
		h.press("u")
		h.wantTasks(v)
	})
}

// What a paste of several lines does elsewhere is as it was.
func TestPasteOfLinesElsewhere(t *testing.T) {
	inBoth(t, []string{"Milk"}, func(t *testing.T, h *harness, v todo.View) {
		h.pasteText("Eggs\nBread")
		h.wantTasks(v, "Milk")
		h.press("e")
		h.pasteText(" and\n- eggs")
		h.wantScreen("Milk and - eggs")
		h.press("enter")
		h.wantTasks(v, "Milk and - eggs")
		h.press("/")
		h.pasteText("Milk\neggs")
		h.wantScreen("/ Milk eggs")
		h.press("esc")

		// One line that isn't blank stays in the field, mark and all.
		h.press("a")
		h.pasteText("- Jam\n\n")
		h.wantTasks(v, "Milk and - eggs")
		h.wantScreen("- Jam", "save & next")
		h.press("enter", "esc")
		h.wantTasks(v, "Milk and - eggs", "- Jam")
	})
	// The other cells of a new task.
	test(t, func(t *testing.T) {
		h, v := tableApp(t)
		h.press("a")
		h.typeText("Milk")
		h.press("tab")
		h.pasteText("Aldi\nLidl")
		h.press("enter", "esc")
		h.wantRows(v, "Milk|[ ]|Aldi Lidl||[ ]")
	})
}

func TestPasteInTheBrowser(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startBrowser(t)
		h.press("a")
		h.pasteText("- Soap\n- [x] Rice")
		h.noScreen("save & next")
		for _, title := range []string{"Soap", "Rice"} {
			h.taskNamed(s.view.ID, title)
		}
		h.press("u")
		h.wantScreen("Undid adding 2 tasks")
	})
}

func TestPasteInVimModes(t *testing.T) {
	for _, tc := range []struct {
		name string
		mode []string
		want string
	}{
		{"insert", nil, "Buy milk"},
		{"normal", []string{"esc"}, "Buy milk"},
		{"visual", []string{"esc", "v", "0"}, "milk"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inBoth(t, nil, func(t *testing.T, h *harness, v todo.View) {
				h.vim = true
				h.press("o")
				h.typeText("Buy ")
				h.press(tc.mode...)
				h.pasteText("milk\nbread")
				h.wantTasks(v, tc.want, "bread")
				h.noScreen("INSERT", "NORMAL", "VISUAL")
				h.press("u")
				h.wantTasks(v)
			}, withVim())
		})
	}
}

// Every task starts as one added by hand does, with a ticked one ticked as
// space would.
func TestPastedTasksStartWithValues(t *testing.T) {
	for _, typ := range []todo.ViewType{todo.ViewChecklist, todo.ViewTable} {
		t.Run(string(typ), func(t *testing.T) {
			test(t, func(t *testing.T) {
				svc := localtest.New(t)
				v, stage, store := filtered(t, svc, typ)
				status := func(category, i int) todo.Value {
					return todo.Status(stage.Categories[category].Statuses[i].ID)
				}
				v.Check = todo.Check{Column: stage.ID, Category: stage.Categories[2].ID}
				v = mustSaveView(t, svc, v)
				all := mustSaveView(t, svc, todo.View{Name: "All", Type: typ, Collection: v.Collection})
				h := start(t, svc, 120, 24)
				h.press("a")
				h.pasteText("Report\n- [ ] Slides\n- [x] Invoice")
				h.wantFooter("Added 3 tasks · 1 not shown: this view's filter leaves it out")
				for title, want := range map[string]todo.Value{"Report": status(1, 0), "Slides": status(1, 0), "Invoice": status(2, 0)} {
					want := map[todo.ColumnID]todo.Value{stage.ID: want, store.ID: todo.Text("Lidl")}
					if got := h.taskNamed(all.ID, title).Values; !reflect.DeepEqual(got, want) {
						t.Errorf("%s has %v, want %v", title, got, want)
					}
				}
			})
		})
	}
	// The defaults may tick a task already, and ticking leaves that as it is.
	inBoth(t, nil, func(t *testing.T, h *harness, v todo.View) {
		done := doneColumn(t, h.svc, v.Collection)
		if _, err := h.svc.SetDefault(t.Context(), done.ID, todo.Default{Value: todo.Checkbox(true)}); err != nil {
			t.Fatal(err)
		}
		h.settle()
		h.press("a")
		h.pasteText("Eggs\n- [x] Bread")
		h.wantTasks(v, "x Eggs", "x Bread")
	})
}

func TestPastedTickNeedsADoneWhen(t *testing.T) {
	inBoth(t, nil, func(t *testing.T, h *harness, v todo.View) {
		h.press("a")
		h.pasteText("Eggs\n- [x] Bread\n- [X] Jam")
		h.wantTasks(v, "Eggs", "x Bread", "x Jam")
		h.press("u")

		v = h.query(v).View
		v.Check = todo.Check{}
		v = mustSaveView(t, h.svc, v)
		h.settle()
		h.press("a")
		h.pasteText("Eggs\n- [x] Bread")
		for _, title := range []string{"Eggs", "Bread"} {
			if got := h.taskNamed(v.ID, title).Values; got != nil {
				t.Errorf("%s has %v, want nothing", title, got)
			}
		}
	})
}

// fullDisk is a service that can't add tasks titled bad, while it is set.
type fullDisk struct {
	todo.Service
	bad *string
}

func (s fullDisk) CreateTask(ctx context.Context, t todo.Task, opts todo.QueryOptions) (todo.Task, error) {
	if t.Title == *s.bad {
		return todo.Task{}, errors.New("disk full")
	}
	return s.Service.CreateTask(ctx, t, opts)
}

// The lines that can't be added stay in the field, to add again or drop.
func TestPasteThatFailsPartway(t *testing.T) {
	for _, typ := range []todo.ViewType{todo.ViewChecklist, todo.ViewTable} {
		t.Run(string(typ), func(t *testing.T) {
			test(t, func(t *testing.T) {
				svc, bad := localtest.New(t), "Bread"
				v := arrangeChecklist(t, svc, "Milk")
				v.Type = typ
				v = mustSaveView(t, svc, v)
				h := start(t, fullDisk{svc, &bad}, 80, 24)
				h.press("a")
				h.pasteText("Eggs\n- [x] Bread\nJam\nTea")
				h.wantTasks(v, "Milk", "Eggs")
				h.wantFooter("Added 1 of 4 tasks: disk full")
				h.wantScreen("Bread")
				h.press("left")
				h.wantScreen("enter add 3 tasks")
				h.press("enter") // the same again
				h.wantFooter("Added 0 of 3 tasks: disk full")
				h.wantTasks(v, "Milk", "Eggs")

				bad = ""
				h.press("enter")
				h.wantTasks(v, "Milk", "Eggs", "x Bread", "Jam", "Tea")
				h.wantCursor("Tea")
				h.press("u")
				h.wantFooter("Undid adding 3 tasks: they are in the Trash")
				h.press("u")
				h.wantFooter(`Undid adding "Eggs": it is in the Trash`)
				h.wantTasks(v, "Milk")

				// Cancelling drops them, and an emptied one only itself.
				bad = "Bread"
				h.press("a")
				h.pasteText("Bread\nJam")
				h.press("esc")
				h.wantTasks(v, "Milk")
				h.press("a")
				h.pasteText("Bread\nJam")
				h.press("ctrl+u", "enter")
				h.wantTasks(v, "Milk", "Jam")

				// The last line alone is still a pasted one, and still ticked.
				h.press("a")
				h.pasteText("Rice\n- [x] Bread")
				h.wantFooter("Added 1 of 2 tasks: disk full")
				h.press("enter")
				h.wantFooter("disk full")
				bad = ""
				h.press("enter")
				h.wantTasks(v, "Milk", "Jam", "Rice", "x Bread")
			})
		})
	}
}

// cutAt loses the connection under the change after n others.
type cutAt struct {
	todo.Service
	r   *remote
	n   int
	how cut
}

func (s *cutAt) CreateTask(ctx context.Context, t todo.Task, opts todo.QueryOptions) (todo.Task, error) {
	t, err := s.Service.CreateTask(ctx, t, opts)
	if s.n--; s.n == 0 {
		s.r.cutNext(s.how)
	}
	return t, err
}

func onlineIn(t *testing.T, typ todo.ViewType, n int, how cut) (online, todo.View) {
	t.Helper()
	svc := localtest.New(t)
	v := arrangeChecklist(t, svc, "Milk")
	v.Type = typ
	v = mustSaveView(t, svc, v)
	at := &cutAt{Service: svc, n: n, how: how}
	r := newRemote(at)
	at.r = r
	o := online{start(t, r, 80, 24), r}
	o.svc = svc
	return o, v
}

func TestPasteThroughOutage(t *testing.T) {
	for _, typ := range []todo.ViewType{todo.ViewChecklist, todo.ViewTable} {
		for _, tc := range []struct {
			name   string
			how    cut
			footer string
		}{
			{"before", cutBefore, "Added 2 of 4 tasks: lost the connection"},
			{"unsaved", cutUnsaved, "Added 2 of 4 tasks, maybe 3: check before retrying"},
			{"saved", cutSaved, "Added 2 of 4 tasks, maybe 3: check before retrying"},
		} {
			t.Run(string(typ)+" "+tc.name, func(t *testing.T) {
				test(t, func(t *testing.T) {
					o, v := onlineIn(t, typ, 2, tc.how)
					o.press("a")
					o.pasteText("Eggs\nBread\nJam\nTea")
					o.wantFooterHas(tc.footer)
					o.wantScreen("Jam")
					o.press("enter")
					o.wantFooterHas(cantSave)
					o.restore()
					if tc.how == cutSaved {
						o.wantFooterHas(`"Jam" was added after all, but nothing after it`)
					}
					o.press("enter")
					o.wantTasks(v, "Milk", "Eggs", "Bread", "Jam", "Tea")

					// Each undo takes back what was added as one, with the one
					// that turned up later.
					o.press("u")
					last := []string{"Milk", "Eggs", "Bread"}
					if tc.how == cutSaved {
						last = append(last, "Jam")
					}
					o.wantTasks(v, last...)
					o.press("u")
					o.wantTasks(v, "Milk")
					o.press("ctrl+r")
					o.wantTasks(v, last...)
				})
			})
		}
		// Pasted without a connection, nothing is added and nothing lost.
		t.Run(string(typ)+" disconnected", func(t *testing.T) {
			test(t, func(t *testing.T) {
				o, v := onlineIn(t, typ, 0, notCut)
				o.press("a")
				o.drop(errUnreachable)
				o.pasteText("Eggs\nBread")
				o.wantFooterHas("Added 0 of 2 tasks: " + cantSave)
				o.pasteText(strings.Join(taskLines(20), "\n"))
				o.wantFooterHas(cantChange)
				o.wantScreen("Eggs")
				o.restore()
				o.press("enter")
				o.wantTasks(v, "Milk", "Eggs", "Bread")
			})
		})
	}
}

// A single draft that was added after all is undone too, once dropped.
func TestUndoOfATaskAddedAfterAll(t *testing.T) {
	test(t, func(t *testing.T) {
		o, v := onlineIn(t, todo.ViewChecklist, 0, notCut)
		o.press("a")
		o.typeText("Eggs")
		o.r.cutNext(cutSaved)
		o.press("enter")
		o.restore()
		o.press("esc")
		o.wantTasks(v, "Milk", "Eggs")
		o.press("u")
		o.wantFooterHas(`Undid adding "Eggs": it is in the Trash`)
		o.wantTasks(v, "Milk")
	})
}

// Undoing or redoing a paste that the connection was lost under goes on where
// it stopped, and stays one step.
func TestUndoAPasteOffline(t *testing.T) {
	test(t, func(t *testing.T) {
		for _, c := range []cut{cutBefore, cutUnsaved, cutSaved} {
			svc := localtest.New(t)
			v := arrangeChecklist(t, svc, "Milk")
			second := &cutSecond{Service: svc, how: c}
			r := newRemote(second)
			second.r = r
			o := online{start(t, r, 80, 24), r}
			o.svc = svc
			o.press("a")
			o.pasteText("Eggs\nBread\nJam")
			for _, key := range []string{"u", "ctrl+r", "u", "ctrl+r"} {
				second.n = 1
				o.press(key)
				o.wantFooterHas("saved")
				o.restore()
				o.press(key)
				if key == "u" {
					o.wantFooterHas("Undid adding 3 tasks: they are in the Trash")
					o.wantTasks(v, "Milk")
				} else {
					o.wantFooterHas("Added 3 tasks again")
					o.wantTasks(v, "Milk", "Eggs", "Bread", "Jam")
				}
			}
		}
	})
}

// cutSecond loses the connection under the change after the n-th delete or
// restore.
type cutSecond struct {
	todo.Service
	r   *remote
	n   int
	how cut
}

func (s *cutSecond) then() {
	if s.n--; s.n == 0 {
		s.r.cutNext(s.how)
	}
}

func (s *cutSecond) DeleteTask(ctx context.Context, id todo.TaskID) error {
	defer s.then()
	return s.Service.DeleteTask(ctx, id)
}

func (s *cutSecond) Restore(ctx context.Context, ref todo.TrashRef) (todo.TrashEntry, error) {
	defer s.then()
	return s.Service.Restore(ctx, ref)
}

// slowAdds is a service that takes a while to add a task.
type slowAdds struct{ todo.Service }

func (s slowAdds) CreateTask(ctx context.Context, t todo.Task, opts todo.QueryOptions) (todo.Task, error) {
	time.Sleep(time.Second)
	return s.Service.CreateTask(ctx, t, opts)
}

// While the tasks are being added they all show, and what is done meanwhile
// comes after them.
func TestPasteTakesAWhile(t *testing.T) {
	inBothSlow := func(t *testing.T, typ todo.ViewType) {
		test(t, func(t *testing.T) {
			svc := localtest.New(t)
			v := arrangeChecklist(t, svc, "Milk")
			v.Type = typ
			v = mustSaveView(t, svc, v)
			h := start(t, slowAdds{svc}, 80, 24)
			h.press("a")
			h.pasteText("Eggs\nBread\nJam")
			h.press("a")
			h.typeText("Tea")
			h.press("enter", "esc")
			wait(h, 1500*time.Millisecond)
			h.wantTasks(v, "Milk", "Eggs")
			h.wantScreen("Eggs", "Bread", "Jam", "Tea")
			h.press("u", "u")
			wait(h, 5*time.Second)
			h.wantTasks(v, "Milk")
			if got := trashed(t, svc); !slices.Contains(got, "Tea") || len(got) != 4 {
				t.Errorf("the Trash has %q, want all four", got)
			}
		})
	}
	for _, typ := range []todo.ViewType{todo.ViewChecklist, todo.ViewTable} {
		t.Run(string(typ), func(t *testing.T) { inBothSlow(t, typ) })
	}
}

// With the widget gone the footer still says how many were added.
func TestPasteFailsOnceTheWidgetHasGone(t *testing.T) {
	test(t, func(t *testing.T) {
		svc, bad := localtest.New(t), "Bread"
		v := arrangeChecklist(t, svc, "Milk")
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Other"})
		h := start(t, slowAdds{fullDisk{svc, &bad}}, 80, 24)
		h.press("a")
		h.pasteText("Eggs\nBread\nJam")
		h.press("]")
		h.wantScreen("Empty canvas")
		wait(h, 3*time.Second)
		h.wantFooter("Added 1 of 3 tasks: disk full")
		h.press("u")
		h.wantTasks(v, "Milk")
	})
}

// Quitting waits for the tasks being added, one typed after a paste too.
func TestQuitWaitsForAPaste(t *testing.T) {
	inBothSlowly := func(t *testing.T, bad string, fn func(h *harness, v todo.View)) {
		for _, typ := range []todo.ViewType{todo.ViewChecklist, todo.ViewTable} {
			t.Run(string(typ), func(t *testing.T) {
				test(t, func(t *testing.T) {
					svc := localtest.New(t)
					v := arrangeChecklist(t, svc)
					v.Type = typ
					v = mustSaveView(t, svc, v)
					fn(start(t, slowAdds{fullDisk{svc, &bad}}, 80, 24), v)
				})
			})
		}
	}
	inBothSlowly(t, "", func(h *harness, v todo.View) {
		h.press("a")
		h.pasteText("Eggs\nBread\nJam")
		h.press("a")
		h.typeText("Tea")
		h.press("enter", "esc", "q")
		h.wantFooter("Quitting once everything is saved · q to quit now")
		h.press("a") // nothing new starts
		h.pasteText("one\ntwo")
		h.wantFooter("q to quit now")
		wait(h, 3500*time.Millisecond)
		if h.quit {
			h.t.Error("it quit before the last task was added")
		}
		wait(h, 2*time.Second)
		if !h.quit || h.m.Err() != nil {
			h.t.Errorf("quit = %v, error %v; want it to have quit without one", h.quit, h.m.Err())
		}
		h.wantTasks(v, "Eggs", "Bread", "Jam", "Tea")
	})
	// What can't be added keeps the app open.
	inBothSlowly(t, "Bread", func(h *harness, v todo.View) {
		h.press("a")
		h.pasteText("Eggs\nBread\nJam")
		h.press("q")
		wait(h, 3*time.Second)
		if h.quit {
			h.t.Error("it quit with lines not added")
		}
		h.wantFooter("Added 1 of 3 tasks: disk full")
		h.wantScreen("Bread")
		h.press("ctrl+c", "q")
		if !h.quit {
			h.t.Error("it doesn't quit any more")
		}
		h.wantTasks(v, "Eggs")
	})
	// Quitting again doesn't wait, and says so.
	inBothSlowly(t, "", func(h *harness, v todo.View) {
		h.press("a")
		h.pasteText("Eggs\nBread\nJam")
		h.press("q", "q")
		if err := h.m.Err(); !h.quit || err == nil || !strings.Contains(err.Error(), "quit before everything was saved") {
			h.t.Errorf("quit = %v, error %v; want it to say that not everything was saved", h.quit, err)
		}
		wait(h, 4*time.Second) // the test can't end before its commands
	})
}
