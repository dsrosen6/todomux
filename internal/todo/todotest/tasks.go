package todotest

import (
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/dsrosen6/todomux/internal/todo"
)

func testUpdateTask(t *testing.T, newService func(t *testing.T) todo.Service) {
	// setup returns a service holding Groceries with the open task Milk,
	// the done task Eggs (checked in its Done column), and a Checklist
	// view of it.
	setup := func(t *testing.T) (svc todo.Service, v todo.View, milk, eggs todo.Task, doneCol todo.Column) {
		t.Helper()
		svc = newService(t)
		c := mustCreateCollection(t, svc, "Groceries")
		doneCol = mustDone(t, svc, c.ID)
		milk = mustCreateTask(t, svc, c.ID, "Milk")
		eggs = mustCreateTaskWith(t, svc, todo.Task{CollectionID: c.ID, Title: "Eggs", Values: done(doneCol)})
		v = mustSaveView(t, svc, todo.View{Name: "Groceries", Type: todo.ViewChecklist, Collection: c.ID})
		return svc, v, milk, eggs, doneCol
	}

	t.Run("Patch", func(t *testing.T) {
		tests := []struct {
			name  string
			patch func(done todo.ColumnID) todo.TaskPatch
			want  func(milk todo.Task, done todo.ColumnID) todo.Task
		}{
			{"Empty", func(todo.ColumnID) todo.TaskPatch { return todo.TaskPatch{} }, func(m todo.Task, _ todo.ColumnID) todo.Task { return m }},
			{"TitleOnly", func(todo.ColumnID) todo.TaskPatch { return todo.TaskPatch{Title: new(" Oat milk ")} }, func(m todo.Task, _ todo.ColumnID) todo.Task {
				m.Title = "Oat milk"
				return m
			}},
			{"DoneOnly", func(d todo.ColumnID) todo.TaskPatch { return todo.CheckPatch(d, true) }, func(m todo.Task, d todo.ColumnID) todo.Task {
				m.Values = map[todo.ColumnID]todo.Value{d: todo.Checkbox(true)}
				return m
			}},
			{"Both", func(d todo.ColumnID) todo.TaskPatch {
				p := todo.CheckPatch(d, true)
				p.Title = new("Oat milk")
				return p
			}, func(m todo.Task, d todo.ColumnID) todo.Task {
				m.Title, m.Values = "Oat milk", map[todo.ColumnID]todo.Value{d: todo.Checkbox(true)}
				return m
			}},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				svc, v, milk, eggs, doneCol := setup(t)
				got, err := svc.UpdateTask(t.Context(), milk.ID, tt.patch(doneCol.ID), todo.QueryOptions{})
				if err != nil {
					t.Fatalf("UpdateTask: %v", err)
				}
				want := tt.want(milk, doneCol.ID)
				want.Updated = got.Updated // see testStamps
				if !reflect.DeepEqual(got, want) {
					t.Errorf("UpdateTask = %+v, want %+v", got, want)
				}
				// The change is stored, and no other task changes.
				if tasks := mustQueryTasks(t, svc, v.ID); !reflect.DeepEqual(tasks, []todo.Task{want, eggs}) {
					t.Errorf("after UpdateTask, the view holds %+v, want %+v", tasks, []todo.Task{want, eggs})
				}
			})
		}
	})

	t.Run("Undone", func(t *testing.T) {
		svc, _, _, eggs, doneCol := setup(t)
		got, err := svc.UpdateTask(t.Context(), eggs.ID, todo.CheckPatch(doneCol.ID, false), todo.QueryOptions{})
		if err != nil {
			t.Fatalf("UpdateTask: %v", err)
		}
		if got.Values != nil || got.Title != "Eggs" {
			t.Errorf("UpdateTask(unchecking Done) = %+v, want Eggs not done", got)
		}
	})

	t.Run("Rejects", func(t *testing.T) {
		tests := []struct {
			name  string
			patch todo.TaskPatch
		}{
			{"EmptyTitle", todo.TaskPatch{Title: new("")}},
			{"BlankTitle", todo.TaskPatch{Title: new("   "), Set: map[todo.ColumnID]todo.Value{}}},
			{"SetUnknownColumn", todo.TaskPatch{Set: map[todo.ColumnID]todo.Value{999: todo.Text("x")}}},
			{"ClearUnknownColumn", todo.TaskPatch{Clear: []todo.ColumnID{999}}},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				svc, v, milk, eggs, _ := setup(t)
				if _, err := svc.UpdateTask(t.Context(), milk.ID, tt.patch, todo.QueryOptions{}); !isKind(err, todo.ErrInvalid) {
					t.Errorf("UpdateTask error = %v, want ErrInvalid", err)
				}
				if tasks := mustQueryTasks(t, svc, v.ID); !reflect.DeepEqual(tasks, []todo.Task{milk, eggs}) {
					t.Errorf("after a rejected UpdateTask, the view holds %+v, want it unchanged", tasks)
				}
			})
		}
	})

	// A patch with If is applied only while the task has those values.
	t.Run("If", func(t *testing.T) {
		svc, _, milk, _, doneCol := setup(t)
		coll := milk.CollectionID
		memo := mustAddColumn(t, svc, coll, "Memo", todo.TypeText)
		tags, err := svc.AddColumn(t.Context(), todo.Column{CollectionID: coll, Name: "Tags", Type: todo.TypeMultiSelect, Options: []todo.Option{{Label: "a"}, {Label: "b"}}})
		if err != nil {
			t.Fatal(err)
		}
		a, b := tags.Options[0].ID, tags.Options[1].ID
		day := mustAddColumn(t, svc, coll, "Day", todo.TypeDate)
		other := mustAddColumn(t, svc, mustCreateCollection(t, svc, "Books").ID, "Pages", todo.TypeNumber)
		christmas := todo.NewDate(2026, time.December, 25)
		milk, err = svc.UpdateTask(t.Context(), milk.ID, todo.TaskPatch{Body: new("Two\nlitres"), Set: map[todo.ColumnID]todo.Value{
			memo.ID: todo.Text("oat"), tags.ID: todo.MultiSelect{a, b}, day.ID: christmas,
		}}, todo.QueryOptions{})
		if err != nil {
			t.Fatal(err)
		}

		tests := []struct {
			name string
			cond map[todo.ColumnID]todo.Value
			want error
		}{
			{"Same", map[todo.ColumnID]todo.Value{
				todo.TitleColumnID: todo.Text("Milk"), todo.BodyColumnID: todo.Text("Two\nlitres"),
				memo.ID: todo.Text("oat"), tags.ID: todo.MultiSelect{b, a}, day.ID: christmas,
			}, nil},
			{"Empty", map[todo.ColumnID]todo.Value{doneCol.ID: nil}, nil},
			{"EmptyValue", map[todo.ColumnID]todo.Value{doneCol.ID: todo.Checkbox(false)}, nil},
			{"Title", map[todo.ColumnID]todo.Value{todo.TitleColumnID: todo.Text("Oat milk")}, todo.ErrConflict},
			{"Body", map[todo.ColumnID]todo.Value{todo.BodyColumnID: nil}, todo.ErrConflict},
			{"Value", map[todo.ColumnID]todo.Value{memo.ID: todo.Text("soy")}, todo.ErrConflict},
			{"OneOfTwo", map[todo.ColumnID]todo.Value{memo.ID: todo.Text("oat"), day.ID: nil}, todo.ErrConflict},
			{"NotEmpty", map[todo.ColumnID]todo.Value{memo.ID: nil}, todo.ErrConflict},
			{"IsEmpty", map[todo.ColumnID]todo.Value{doneCol.ID: todo.Checkbox(true)}, todo.ErrConflict},
			{"FewerOptions", map[todo.ColumnID]todo.Value{tags.ID: todo.MultiSelect{a}}, todo.ErrConflict},
			{"AnotherType", map[todo.ColumnID]todo.Value{memo.ID: todo.Number(1)}, todo.ErrConflict},
			{"AnotherCollection", map[todo.ColumnID]todo.Value{other.ID: nil}, todo.ErrInvalid},
			{"Stamp", map[todo.ColumnID]todo.Value{todo.UpdatedColumnID: nil}, todo.ErrInvalid},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				before, err := svc.GetTask(t.Context(), milk.ID, todo.QueryOptions{})
				if err != nil {
					t.Fatal(err)
				}
				// Setting what is there leaves the task fit for the next case.
				p := todo.TaskPatch{Set: map[todo.ColumnID]todo.Value{day.ID: christmas}, If: tt.cond}
				if tt.want != nil {
					p = todo.TaskPatch{Title: new("X"), Body: new("X"), Set: map[todo.ColumnID]todo.Value{memo.ID: todo.Text("X")}, Clear: []todo.ColumnID{day.ID}, If: tt.cond}
				}
				_, err = svc.UpdateTask(t.Context(), milk.ID, p, todo.QueryOptions{})
				if tt.want == nil && err != nil || tt.want != nil && !isKind(err, tt.want) {
					t.Errorf("UpdateTask error = %v, want %v", err, tt.want)
				}
				after, err := svc.GetTask(t.Context(), milk.ID, todo.QueryOptions{})
				if err != nil {
					t.Fatal(err)
				}
				if tt.want == nil {
					after.Updated = before.Updated
				}
				if !reflect.DeepEqual(after, before) {
					t.Errorf("the task is now %+v, want it unchanged: %+v", after, before)
				}
			})
		}

		// A patch may change the value it depends on.
		got, err := svc.UpdateTask(t.Context(), milk.ID, todo.TaskPatch{Clear: []todo.ColumnID{memo.ID}, If: map[todo.ColumnID]todo.Value{memo.ID: todo.Text("oat")}}, todo.QueryOptions{})
		if err != nil || got.Values[memo.ID] != nil {
			t.Errorf("UpdateTask = %+v, %v, want Memo empty", got, err)
		}
		// What is missing is that, whatever If says.
		if err := svc.DeleteTask(t.Context(), milk.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.UpdateTask(t.Context(), milk.ID, todo.TaskPatch{Title: new("X"), If: map[todo.ColumnID]todo.Value{todo.TitleColumnID: todo.Text("Milk")}}, todo.QueryOptions{}); !isKind(err, todo.ErrNotFound) {
			t.Errorf("UpdateTask of a deleted task: error = %v, want ErrNotFound", err)
		}
	})

	// Of clients changing one value at once, each depending on what it was,
	// one gets its way.
	t.Run("IfRace", func(t *testing.T) {
		svc, _, milk, _, _ := setup(t)
		errs := make(chan error)
		for i := range 8 {
			go func() {
				_, err := svc.UpdateTask(t.Context(), milk.ID, todo.TaskPatch{
					Title: new(fmt.Sprint("Milk ", i)), If: map[todo.ColumnID]todo.Value{todo.TitleColumnID: todo.Text("Milk")},
				}, todo.QueryOptions{})
				errs <- err
			}()
		}
		made := 0
		for range 8 {
			if err := <-errs; err == nil {
				made++
			} else if !isKind(err, todo.ErrConflict) {
				t.Errorf("UpdateTask error = %v, want ErrConflict", err)
			}
		}
		if made != 1 {
			t.Errorf("%d changes were made, want 1", made)
		}
	})

	t.Run("Missing", func(t *testing.T) {
		svc := newService(t)
		if _, err := svc.UpdateTask(t.Context(), 999, todo.TaskPatch{Title: new("Oat milk")}, todo.QueryOptions{}); !isKind(err, todo.ErrNotFound) {
			t.Errorf("UpdateTask(999) error = %v, want ErrNotFound", err)
		}
	})
}

func testGetTask(t *testing.T, newService func(t *testing.T) todo.Service) {
	t.Run("Get", func(t *testing.T) {
		svc := newService(t)
		c := mustCreateCollection(t, svc, "Groceries")
		doneCol := mustDone(t, svc, c.ID)
		notes := mustAddColumn(t, svc, c.ID, "Memo", todo.TypeText)
		milk := mustCreateTaskWith(t, svc, todo.Task{CollectionID: c.ID, Title: "Milk", Values: map[todo.ColumnID]todo.Value{
			doneCol.ID: todo.Checkbox(true), notes.ID: todo.Text("Oat\nor soy"),
		}})
		mustCreateTask(t, svc, c.ID, "Eggs")
		// A view that hides Milk: GetTask finds a task whatever views
		// show it.
		v := mustSaveView(t, svc, todo.View{Name: "Open", Type: todo.ViewChecklist, Collection: c.ID, Filter: todo.Filter{
			Conditions: []todo.Condition{{Column: doneCol.ID, Op: todo.OpUnchecked}},
		}})
		if tasks := mustQueryTasks(t, svc, v.ID); len(tasks) != 1 {
			t.Fatalf("the view holds %+v, want only Eggs", tasks)
		}
		got, err := svc.GetTask(t.Context(), milk.ID, todo.QueryOptions{})
		if err != nil {
			t.Fatalf("GetTask: %v", err)
		}
		if !reflect.DeepEqual(got, milk) {
			t.Errorf("GetTask = %+v, want %+v", got, milk)
		}
	})

	t.Run("Missing", func(t *testing.T) {
		svc := newService(t)
		if _, err := svc.GetTask(t.Context(), 999, todo.QueryOptions{}); !isKind(err, todo.ErrNotFound) {
			t.Errorf("GetTask(999) error = %v, want ErrNotFound", err)
		}
	})
}

func testDeleteTask(t *testing.T, newService func(t *testing.T) todo.Service) {
	t.Run("Delete", func(t *testing.T) {
		svc := newService(t)
		c := mustCreateCollection(t, svc, "Groceries")
		milk := mustCreateTask(t, svc, c.ID, "Milk")
		eggs := mustCreateTask(t, svc, c.ID, "Eggs")
		v := mustSaveView(t, svc, todo.View{Name: "Groceries", Type: todo.ViewChecklist, Collection: c.ID})

		if err := svc.DeleteTask(t.Context(), milk.ID); err != nil {
			t.Fatalf("DeleteTask: %v", err)
		}
		if tasks := mustQueryTasks(t, svc, v.ID); !reflect.DeepEqual(tasks, []todo.Task{eggs}) {
			t.Errorf("after DeleteTask, the view holds %+v, want only %+v", tasks, eggs)
		}
		if n := mustList(t, svc)[0].TaskCount; n != 1 {
			t.Errorf("after DeleteTask, the collection counts %d tasks, want 1", n)
		}
		// A deleted task is gone for every other call too.
		if _, err := svc.GetTask(t.Context(), milk.ID, todo.QueryOptions{}); !isKind(err, todo.ErrNotFound) {
			t.Errorf("GetTask on a deleted task: error = %v, want ErrNotFound", err)
		}
		if err := svc.DeleteTask(t.Context(), milk.ID); !isKind(err, todo.ErrNotFound) {
			t.Errorf("deleting a task twice: error = %v, want ErrNotFound", err)
		}
		if _, err := svc.UpdateTask(t.Context(), milk.ID, todo.TaskPatch{Title: new("Oat milk")}, todo.QueryOptions{}); !isKind(err, todo.ErrNotFound) {
			t.Errorf("UpdateTask on a deleted task: error = %v, want ErrNotFound", err)
		}
	})

	t.Run("Missing", func(t *testing.T) {
		svc := newService(t)
		if err := svc.DeleteTask(t.Context(), 999); !isKind(err, todo.ErrNotFound) {
			t.Errorf("DeleteTask(999) error = %v, want ErrNotFound", err)
		}
	})
}

func mustQueryTasks(t *testing.T, svc todo.Service, id todo.ViewID) []todo.Task {
	t.Helper()
	r, err := svc.QueryView(t.Context(), id, todo.QueryOptions{})
	if err != nil {
		t.Fatalf("QueryView: %v", err)
	}
	return r.Tasks
}
