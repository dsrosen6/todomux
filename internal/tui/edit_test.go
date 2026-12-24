package tui_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
)

// setElsewhere has another client change task title's column col to v, nil
// emptying it.
func (h *harness) setElsewhere(v todo.View, title, col string, val todo.Value) {
	h.t.Helper()
	task := taskTitled(h.t, h.svc, v, title)
	p := todo.TaskPatch{}
	for _, c := range h.columns(v.Collection) {
		switch {
		case c.Name != col:
		case val == nil:
			p.Clear = []todo.ColumnID{c.ID}
		default:
			p.Set = map[todo.ColumnID]todo.Value{c.ID: val}
		}
	}
	if text, ok := val.(todo.Text); ok && col == todo.TitleColumn {
		p = todo.TaskPatch{Title: new(string(text))}
	}
	if reflect.DeepEqual(p, todo.TaskPatch{}) {
		h.t.Fatalf("no column %q", col)
	}
	if _, err := h.svc.UpdateTask(h.t.Context(), task.ID, p, todo.QueryOptions{}); err != nil {
		h.t.Fatal(err)
	}
	h.settle()
}

// contents are the view's tasks without their times, which undoing an edit
// doesn't put back.
func (h *harness) contents(v todo.View) []todo.Task {
	h.t.Helper()
	tasks := h.query(v).Tasks
	for i := range tasks {
		tasks[i].Created, tasks[i].Updated = time.Time{}, time.Time{}
	}
	return tasks
}

func TestUndoEditsInAChecklist(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := checklistApp(t, "Milk", "Eggs", "Bread")
		h.press("e")
		h.typeText(" 2 l")
		h.press("enter", "down", "space", "down")
		h.wantTasks(v, "Milk 2 l", "x Eggs", "Bread")

		// The cursor stays where it is, whichever task is changed.
		h.press("u")
		h.wantFooter(`Undid Done of "Eggs"`)
		h.wantTasks(v, "Milk 2 l", "Eggs", "Bread")
		h.wantCursor("Bread")
		h.press("u")
		h.wantFooter(`Undid Title of "Milk"`)
		h.wantTasks(v, "Milk", "Eggs", "Bread")
		h.wantScreen("[ ] Milk\n [ ] Eggs")
		h.wantCursor("Bread")
		h.press("u")
		h.wantFooter("Nothing to undo")

		h.press("ctrl+r")
		h.wantFooter(`Redid Title of "Milk 2 l"`)
		h.press("ctrl+r")
		h.wantFooter(`Redid Done of "Eggs"`)
		h.wantTasks(v, "Milk 2 l", "x Eggs", "Bread")
		h.wantCursor("Bread")
		h.press("ctrl+r")
		h.wantFooter("Nothing to redo")

		// What was redone can be undone again.
		h.press("u", "u")
		h.wantTasks(v, "Milk", "Eggs", "Bread")
	})
}

// Every type of column a Table and the task page edit goes back to what it
// was, empty included.
func TestUndoEveryKindOfValue(t *testing.T) {
	// Each edits the field under the cursor, of Report, which has a value in
	// all of them, and of Taxes, which has none.
	fields := []struct {
		name string
		edit func(h *harness)
	}{
		{"Title", func(h *harness) { h.press("enter"); h.typeText("x"); h.press("enter") }},
		{"Done", func(h *harness) { h.press("space") }},
		{"Due", func(h *harness) { h.press("enter", "ctrl+u"); h.typeText("2027-01-04"); h.press("enter") }},
		{"At", func(h *harness) { h.press("enter", "ctrl+u"); h.typeText("2027-01-04 09:15"); h.press("enter") }},
		{"Priority", func(h *harness) { h.press("enter", "home", "enter") }},
		{"Tags", func(h *harness) { h.press("enter", "home", "space", "enter") }},
		{"Memo", nil},
		{"Stage", func(h *harness) { h.press("enter", "end", "enter") }},
	}
	memo := func(save string) func(h *harness) {
		return func(h *harness) { h.press("enter"); h.typeText("Hm"); h.press(save) }
	}
	for _, title := range []string{"Report", "Taxes"} {
		// check runs edit, and undoes and redoes it.
		check := func(t *testing.T, h *harness, v todo.View, name string, edit func(h *harness)) {
			t.Helper()
			before := h.contents(v)
			edit(h)
			after := h.contents(v)
			if reflect.DeepEqual(before, after) {
				t.Fatalf("%s: the edit changed nothing:\n%s", name, h.screen())
			}
			want := name + ` of "` + title + `"`
			h.press("u")
			if got := h.contents(v); !reflect.DeepEqual(got, before) {
				t.Errorf("%s: undone, the tasks are\n%+v, want\n%+v", name, got, before)
			}
			h.wantFooter("Undid " + want)
			h.press("ctrl+r")
			if got := h.contents(v); !reflect.DeepEqual(got, after) {
				t.Errorf("%s: redone, the tasks are\n%+v, want\n%+v", name, got, after)
			}
			h.press("u")
			if got := h.contents(v); !reflect.DeepEqual(got, before) {
				t.Errorf("%s: undone again, the tasks are\n%+v, want\n%+v", name, got, before)
			}
		}
		t.Run("Table/"+title, func(t *testing.T) {
			test(t, func(t *testing.T) {
				h, v := pageApp(t)
				if title == "Taxes" {
					h.press("end")
				}
				for _, f := range fields {
					if f.name == "Memo" && title == "Taxes" {
						f.edit = memo("enter") // Report's, of several lines, opens its page
					}
					if f.edit != nil {
						check(t, h, v, f.name, f.edit)
					}
					h.press("right")
				}
			})
		})
		t.Run("Page/"+title, func(t *testing.T) {
			test(t, func(t *testing.T) {
				h, v := pageApp(t)
				if title == "Taxes" {
					h.press("end")
				}
				h.press("o")
				for _, f := range fields {
					if f.name == "Memo" {
						f.edit = memo("ctrl+s")
					}
					check(t, h, v, f.name, f.edit)
					h.press("down")
				}
				check(t, h, v, "Notes", memo("ctrl+s"))
				h.wantPageText(title)
			})
		})
	}
}

func TestUndoInTheBrowser(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startBrowser(t)
		before := h.contents(s.view)
		h.press("right", "space", "a")
		h.typeText("Eggs")
		h.press("enter", "esc", "u")
		h.wantScreen(`Undid adding "Eggs": it is in the Trash`, " 2 tasks ─╮")
		h.press("u")
		h.wantScreen(`Undid Done of "Milk"`)
		if got := h.contents(s.view); !reflect.DeepEqual(got, before) {
			t.Errorf("the tasks are %+v, want %+v", got, before)
		}
	})
}

// The task may be in another widget, on another canvas, in no view, or left
// out by the filter.
func TestUndoAnEditOutOfSight(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeThreeViews(t, svc)
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: v.threeWidgets()})
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Empty"})
		h := start(t, svc, 80, 24)
		h.press("space", "tab", "u")
		h.wantFooter(`Undid Done of "Task A"`)
		h.wantTasks(v.a, "Task A")
		h.press("space", "]", "u")
		h.wantTabs("Main  ◆ Empty")
		h.wantFooter(`Undid Done of "Task B"`)
		h.wantTasks(v.b, "Task B")
		h.press("ctrl+r")
		h.wantTasks(v.b, "x Task B")
	})
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeChecklist(t, svc, "Milk", "Eggs")
		all := v
		all.ID, all.Name = 0, "All"
		all = mustSaveView(t, svc, all)
		v.Filter = todo.Filter{Conditions: []todo.Condition{{Column: doneColumn(t, svc, v.Collection).ID, Op: todo.OpUnchecked}}}
		mustSaveView(t, svc, v)
		h := start(t, svc, 80, 24)
		h.press("space")
		time.Sleep(time.Minute) // it lingers
		h.settle()
		h.noScreen("Milk")
		h.press("u")
		h.wantFooter(`Undid Done of "Milk"`)
		h.wantTasks(all, "Milk", "Eggs")
		h.wantScreen("[ ] Milk\n [ ] Eggs")
		h.wantCursor("Eggs")

		// While it lingers it is unticked where it is.
		h.press("space", "u")
		h.wantScreen("[ ] Milk\n [ ] Eggs")
		time.Sleep(time.Minute)
		h.settle()
		h.wantScreen("[ ] Milk\n [ ] Eggs")
	})
}

// Changes of every kind are one history, undone in the reverse order.
func TestUndoIsInOrder(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := vimChecklist(t, "Milk", "Eggs", "Bread")
		steps := []struct{ keys, undone, redone string }{
			{" ", `Undid Done of "Milk"`, `Redid Done of "Milk"`},
			{"jdd", `Restored "Eggs"`, `Deleted "Eggs" · u to undo`},
			{"p", `"Eggs" is back in the Trash`, `Put "Eggs" · u to undo`},
			{"oJam", `Undid adding "Jam": it is in the Trash`, `Added "Jam" again · u to undo`},
			{" ", `Undid Done of "Jam"`, `Redid Done of "Jam"`},
			{"yyp", `Removed the copy of "Jam"`, `Put "Jam" · u to undo`},
			{"ggA too", `Undid Title of "Milk"`, `Redid Title of "Milk too"`},
			{"dd", `Restored "Milk too"`, `Deleted "Milk too" · u to undo`},
		}
		states := [][]string{tasks(t, h.svc, v)}
		for _, s := range steps {
			if s.keys == "ggA too" {
				h.keys("gga too")
				h.press("enter")
			} else {
				h.keys(s.keys)
			}
			if s.keys == "oJam" {
				h.press("enter", "esc", "esc")
			}
			states = append(states, tasks(t, h.svc, v))
			if n := len(states); reflect.DeepEqual(states[n-1], states[n-2]) {
				t.Fatalf("%q changed nothing: %q", s.keys, states[n-1])
			}
		}
		for range 2 {
			for i := len(steps) - 1; i >= 0; i-- {
				h.keys("u")
				h.wantFooter(steps[i].undone)
				h.wantTasks(v, states[i]...)
			}
			h.keys("u")
			h.wantFooter("Nothing to undo")
			for i, s := range steps {
				h.press("ctrl+r")
				h.wantFooter(s.redone)
				h.wantTasks(v, states[i+1]...)
			}
			h.press("ctrl+r")
			h.wantFooter("Nothing to redo")
		}
	})
}

// A value someone else has changed since stays, and the next undo goes on to
// the change before. What they did to the rest of the task doesn't matter.
func TestUndoOfWhatOthersChanged(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := tableApp(t, groceries...)
		h.press("right", "right", "enter") // Store
		h.typeText(" Süd")
		h.press("enter", "right", "enter", "ctrl+u", "3", "enter") // Qty
		h.wantRows(v, "Milk|[ ]|Aldi Süd|3|[ ]", "Eggs|[x]||12|[x]", "Bread|[ ]|Bakery on Main Street|0.5|[ ]")
		h.setElsewhere(v, "Milk", "Qty", todo.Number(4))
		h.setElsewhere(v, "Milk", "Urgent", todo.Checkbox(true))
		h.press("u")
		h.wantFooter(`Can't undo Qty of "Milk": it has been changed since`)
		h.press("u")
		h.wantFooter(`Undid Store of "Milk"`)
		h.wantRows(v, "Milk|[ ]|Aldi|4|[x]", "Eggs|[x]||12|[x]", "Bread|[ ]|Bakery on Main Street|0.5|[ ]")

		// So does one changed since the undo.
		h.setElsewhere(v, "Milk", "Store", nil)
		h.press("ctrl+r")
		h.wantFooter(`Can't redo Store of "Milk": it has been changed since`)
		h.press("ctrl+r")
		h.wantFooter("Nothing to redo")
		h.press("u")
		h.wantFooter("Nothing to undo")
		h.wantRows(v, "Milk|[ ]||4|[x]", "Eggs|[x]||12|[x]", "Bread|[ ]|Bakery on Main Street|0.5|[ ]")
	})
	// Another window's edits are its own.
	test(t, func(t *testing.T) {
		one, two, v := startTwo(t)
		one.press("space")
		settleAll(one, two)
		two.press("u")
		two.wantFooter("Nothing to undo")
		one.wantTasks(v.a, "x Task A")
	})
}

// A value that has nowhere to go back to leaves everything as it is, and the
// footer says why.
func TestUndoOfWhatHasNoPlace(t *testing.T) {
	column := func(h *harness, v todo.View, name string) todo.Column {
		for _, c := range h.columns(v.Collection) {
			if c.Name == name {
				return c
			}
		}
		h.t.Fatalf("no column %q", name)
		return todo.Column{}
	}
	// Report's Priority goes from High to Low, its At to another time, and its
	// Stage from In progress to Cancelled.
	priority := func(h *harness) { h.press("right", "right", "right", "right", "enter", "home", "enter") }
	at := func(h *harness) {
		h.press("right", "right", "right", "enter", "ctrl+u")
		h.typeText("2027-01-04 09:15")
		h.press("enter")
	}
	stage := func(h *harness) {
		h.press("right", "right", "right", "right", "right", "right", "right", "enter", "end", "enter")
	}
	without := func(label string) func(*todo.Column) {
		return func(c *todo.Column) {
			var opts []todo.Option
			for _, o := range c.Options {
				if o.Label != label {
					opts = append(opts, o)
				}
			}
			c.Options = opts
		}
	}
	update := func(name string, change func(*todo.Column)) func(h *harness, v todo.View) error {
		return func(h *harness, v todo.View) error {
			c := column(h, v, name)
			change(&c)
			_, err := h.svc.UpdateColumn(h.t.Context(), c)
			return err
		}
	}
	tests := []struct {
		name string
		edit func(h *harness)
		then func(h *harness, v todo.View) error
		want string
	}{
		{"OldOption", priority, update("Priority", without("High")), `Can't undo Priority of "Report": the option has been deleted`},
		{"NewOption", priority, update("Priority", without("Low")), `Can't undo Priority of "Report": the option has been deleted`},
		{"Status", stage, update("Stage", func(c *todo.Column) { c.Categories[1].Statuses = nil }), `Can't undo Stage of "Report": the status has been deleted`},
		{"Column", priority, func(h *harness, v todo.View) error {
			return h.svc.DeleteColumn(h.t.Context(), column(h, v, "Priority").ID)
		}, `Can't undo Priority of "Report": the column has been deleted`},
		{"Type", priority, func(h *harness, v todo.View) error {
			c := column(h, v, "Priority")
			c.Type, c.Options = todo.TypeText, nil
			_, err := h.svc.ChangeColumnType(h.t.Context(), c)
			return err
		}, `Can't undo Priority of "Report": the column has another type now`},
		{"Time", at, update("At", func(c *todo.Column) { c.HasTime = false }), `Can't undo At of "Report": the column has no time of day now`},
		{"Task", priority, func(h *harness, v todo.View) error {
			return h.svc.DeleteTask(h.t.Context(), taskTitled(h.t, h.svc, v, "Report").ID)
		}, `Can't undo Priority of "Report": the task is in the Trash`},
		{"TaskForGood", priority, func(h *harness, v todo.View) error {
			id := taskTitled(h.t, h.svc, v, "Report").ID
			return errors.Join(h.svc.DeleteTask(h.t.Context(), id), h.svc.DeleteForGood(h.t.Context(), todo.InTrash(id)))
		}, `Can't undo Priority of "Report": the task isn't there anymore`},
		{"Collection", priority, func(h *harness, v todo.View) error {
			return h.svc.DeleteCollection(h.t.Context(), v.Collection)
		}, `Can't undo Priority of "Report": its collection is in the Trash`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			test(t, func(t *testing.T) {
				h, v := pageApp(t)
				tt.edit(h)
				if err := tt.then(h, v); err != nil {
					t.Fatal(err)
				}
				h.settle()
				before := dump(t, h.svc)
				h.press("u")
				h.wantFooter(tt.want)
				if after := dump(t, h.svc); after != before {
					t.Errorf("the undo changed something:\n%s\nwas\n%s", after, before)
				}
				h.press("u")
				h.wantFooter("Nothing to undo")
			})
		})
	}
}

func TestUndoAnAddedTask(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := checklistApp(t, "Milk")
		h.press("a")
		h.typeText("Eggs")
		h.press("enter")
		h.typeText("Bread")
		h.press("enter", "esc")
		h.wantTasks(v, "Milk", "Eggs", "Bread")
		h.setElsewhere(v, "Bread", "Done", todo.Checkbox(true))
		h.press("u")
		h.wantFooter(`Undid adding "Bread": it is in the Trash`)
		if got := trashed(t, h.svc); !reflect.DeepEqual(got, []string{"Bread"}) {
			t.Errorf("the Trash has %q, want Bread", got)
		}
		h.press("u")
		h.wantTasks(v, "Milk")
		h.press("ctrl+r")
		h.wantFooter(`Added "Eggs" again · u to undo`)
		h.press("ctrl+r")
		h.wantTasks(v, "Milk", "Eggs", "x Bread")

		// What someone else deleted isn't there to undo, nor restored to redo.
		if err := h.svc.DeleteTask(t.Context(), taskTitled(t, h.svc, v, "Bread").ID); err != nil {
			t.Fatal(err)
		}
		h.settle()
		h.press("u")
		h.wantFooter(`Can't undo adding "Bread": the task is in the Trash`)
		h.press("u")
		h.wantFooter(`Undid adding "Eggs": it is in the Trash`)
		if _, err := h.svc.EmptyTrash(t.Context()); err != nil {
			t.Fatal(err)
		}
		h.settle()
		h.press("ctrl+r")
		h.wantFooter(`Can't redo adding "Eggs": it isn't in the Trash anymore`)
		h.wantTasks(v, "Milk")
	})
	// In a Table too.
	test(t, func(t *testing.T) {
		h, v := tableApp(t, tableRow{title: "Milk"})
		h.press("a")
		h.typeText("Eggs")
		h.press("enter", "esc", "u")
		h.wantFooter(`Undid adding "Eggs": it is in the Trash`)
		h.wantRows(v, "Milk|[ ]|||[ ]")
	})
}

// failingEdits fails to change tasks.
type failingEdits struct{ todo.Service }

func (failingEdits) UpdateTask(context.Context, todo.TaskID, todo.TaskPatch, todo.QueryOptions) (todo.Task, error) {
	return todo.Task{}, errors.New("disk full")
}

func (failingEdits) CreateTask(context.Context, todo.Task, todo.QueryOptions) (todo.Task, error) {
	return todo.Task{}, errors.New("disk full")
}

// What failed or changed nothing isn't undone: that would be of the change
// before.
func TestUndoSkipsWhatDidNothing(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeChecklist(t, svc, "Milk", "Eggs")
		h := start(t, failingEdits{svc}, 80, 24)
		h.press("d", "space")
		h.wantFooter("disk full")
		h.press("a")
		h.typeText("Bread")
		h.press("enter", "esc", "u")
		h.wantFooter(`Restored "Milk"`)
		h.wantTasks(v, "Milk", "Eggs")
	})
	test(t, func(t *testing.T) {
		h, v := pageApp(t)
		h.press("d", "u") // to redo
		h.press("enter", "enter", "o", "enter", "enter")
		h.press("down", "down", "down", "down", "enter", "enter", "down", "enter", "enter", "esc")
		h.press("ctrl+r")
		h.wantFooter(`Deleted "Report" · u to undo`)
		h.press("u")
		h.wantFooter(`Restored "Report"`)
		h.press("u")
		h.wantFooter("Nothing to undo")
		if n := len(h.query(v).Tasks); n != 3 {
			t.Errorf("%d tasks, want 3", n)
		}
	})
}

// Undo pressed while an edit is being saved is of that edit.
func TestUndoWaitsForTheEdit(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeChecklist(t, svc, "Milk", "Eggs")
		h := start(t, slowUpdates{svc}, 80, 24)
		h.press("d", "space", "u")
		h.wantTasks(v, "Eggs")
		wait(h, 1500*time.Millisecond)
		h.wantTasks(v, "x Eggs")
		wait(h, time.Second)
		h.wantTasks(v, "Eggs")
		h.wantFooter(`Undid Done of "Eggs"`)
	})
}

// While something is typed the keys are the text's.
func TestUndoInTextFields(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := vimChecklist(t, "Milk", "Eggs")
		h.keys(" jcc")
		h.keys("Oats")
		h.press("esc")
		h.wantTasks(v, "x Milk", "Eggs")
		h.keys("x")
		h.wantScreen("Oat")
		h.keys("uu")
		h.keys("uuuu") // no more to undo in the text
		h.wantTasks(v, "x Milk", "Eggs")
		h.press("ctrl+r", "ctrl+r", "esc")
		h.wantTasks(v, "x Milk", "Oat")
		h.keys("u")
		h.wantFooter(`Undid Title of "Eggs"`)
		h.keys("u")
		h.wantTasks(v, "Milk", "Eggs")
	})
	for _, name := range keymap.Presets() {
		km, err := keymap.Preset(name)
		if err != nil {
			t.Fatal(err)
		}
		test(t, func(t *testing.T) {
			svc := localtest.New(t)
			v := arrangeChecklist(t, svc, "Milk", "Eggs")
			h := start(t, svc, 80, 24, tui.WithKeymap(km), tui.WithVimModes(false))
			h.press("space", "u")
			// A title, a search and the palette.
			for _, open := range []string{"e", "/", ":"} {
				h.press(open, "ctrl+r", "u", "ctrl+r")
				h.wantTasks(v, "Milk", "Eggs")
				h.press("ctrl+c") // esc saves the title in vim
			}
		})
	}
}

// An undo or redo the connection was lost under can be tried again, also when
// it had been carried out after all.
func TestUndoAnEditOffline(t *testing.T) {
	test(t, func(t *testing.T) {
		for _, c := range []cut{cutBefore, cutUnsaved, cutSaved} {
			o, v := onlineChecklist(t, "Milk", "Eggs")
			o.press("space")
			o.r.cutNext(c)
			o.press("u")
			o.wantFooterHas("saved")
			o.restore()
			o.press("u")
			o.wantFooterHas(`Undid Done of "Milk"`)
			o.wantTasks(v, "Milk", "Eggs")

			o.r.cutNext(c)
			o.press("ctrl+r")
			o.wantFooterHas("saved")
			o.restore()
			o.press("ctrl+r")
			o.wantFooterHas(`Redid Done of "Milk"`)
			o.wantTasks(v, "x Milk", "Eggs")

			// An edit that may not have been saved is no step.
			o.r.cutNext(cutBefore)
			o.press("down", "space")
			o.restore()
			o.press("u")
			o.wantFooterHas(`Undid Done of "Milk"`)
			o.wantTasks(v, "Milk", "Eggs")
		}
	})
}

// The same goes for undoing and redoing an added task.
func TestUndoAddingOffline(t *testing.T) {
	test(t, func(t *testing.T) {
		for _, c := range []cut{cutBefore, cutUnsaved, cutSaved} {
			o, v := onlineChecklist(t, "Milk")
			o.press("a")
			o.typeText("Eggs")
			o.press("enter", "esc")
			o.wantTasks(v, "Milk", "Eggs")
			for range 2 {
				o.r.cutNext(c)
				o.press("u")
				o.wantFooterHas("saved")
				o.restore()
				o.press("u")
				o.wantFooterHas(`Undid adding "Eggs": it is in the Trash`)
				o.wantTasks(v, "Milk")

				o.r.cutNext(c)
				o.press("ctrl+r")
				o.wantFooterHas("saved")
				o.restore()
				o.press("ctrl+r")
				o.wantFooterHas(`Added "Eggs" again`)
				o.wantTasks(v, "Milk", "Eggs")
			}
		}
	})
}
