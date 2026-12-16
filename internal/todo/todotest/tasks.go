package todotest

import (
	"errors"
	"reflect"
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
)

func testUpdateTask(t *testing.T, newService func(t *testing.T) todo.Service) {
	// setup returns a service holding Groceries with the open task Milk,
	// the done task Eggs, and a Checklist view of it.
	setup := func(t *testing.T) (svc todo.Service, v todo.View, milk, eggs todo.Task) {
		t.Helper()
		svc = newService(t)
		c := mustCreateCollection(t, svc, "Groceries")
		milk = mustCreateTask(t, svc, c.ID, "Milk")
		eggs, err := svc.CreateTask(t.Context(), todo.Task{CollectionID: c.ID, Title: "Eggs", Done: true})
		if err != nil {
			t.Fatalf("CreateTask: %v", err)
		}
		v = mustSaveView(t, svc, todo.View{Name: "Groceries", Type: todo.ViewChecklist, Sources: []todo.CollectionID{c.ID}})
		return svc, v, milk, eggs
	}

	t.Run("Patch", func(t *testing.T) {
		tests := []struct {
			name  string
			patch todo.TaskPatch
			want  func(milk todo.Task) todo.Task
		}{
			{"Empty", todo.TaskPatch{}, func(m todo.Task) todo.Task { return m }},
			{"TitleOnly", todo.TaskPatch{Title: new(" Oat milk ")}, func(m todo.Task) todo.Task {
				m.Title = "Oat milk"
				return m
			}},
			{"DoneOnly", todo.TaskPatch{Done: new(true)}, func(m todo.Task) todo.Task {
				m.Done = true
				return m
			}},
			{"Both", todo.TaskPatch{Title: new("Oat milk"), Done: new(true)}, func(m todo.Task) todo.Task {
				m.Title, m.Done = "Oat milk", true
				return m
			}},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				svc, v, milk, eggs := setup(t)
				got, err := svc.UpdateTask(t.Context(), milk.ID, tt.patch)
				if err != nil {
					t.Fatalf("UpdateTask: %v", err)
				}
				want := tt.want(milk)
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
		svc, _, _, eggs := setup(t)
		got, err := svc.UpdateTask(t.Context(), eggs.ID, todo.TaskPatch{Done: new(false)})
		if err != nil {
			t.Fatalf("UpdateTask: %v", err)
		}
		if got.Done || got.Title != "Eggs" {
			t.Errorf("UpdateTask(Done: false) = %+v, want Eggs not done", got)
		}
	})

	t.Run("Rejects", func(t *testing.T) {
		tests := []struct {
			name  string
			patch todo.TaskPatch
		}{
			{"EmptyTitle", todo.TaskPatch{Title: new("")}},
			{"BlankTitle", todo.TaskPatch{Title: new("   "), Done: new(true)}},
			{"SetUnknownColumn", todo.TaskPatch{Set: map[todo.ColumnID]todo.Value{999: todo.Text("x")}}},
			{"ClearUnknownColumn", todo.TaskPatch{Clear: []todo.ColumnID{999}}},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				svc, v, milk, eggs := setup(t)
				if _, err := svc.UpdateTask(t.Context(), milk.ID, tt.patch); !errors.Is(err, todo.ErrInvalid) {
					t.Errorf("UpdateTask error = %v, want ErrInvalid", err)
				}
				if tasks := mustQueryTasks(t, svc, v.ID); !reflect.DeepEqual(tasks, []todo.Task{milk, eggs}) {
					t.Errorf("after a rejected UpdateTask, the view holds %+v, want it unchanged", tasks)
				}
			})
		}
	})

	t.Run("Missing", func(t *testing.T) {
		svc := newService(t)
		if _, err := svc.UpdateTask(t.Context(), 999, todo.TaskPatch{Done: new(true)}); !errors.Is(err, todo.ErrNotFound) {
			t.Errorf("UpdateTask(999) error = %v, want ErrNotFound", err)
		}
	})
}

func testDeleteTask(t *testing.T, newService func(t *testing.T) todo.Service) {
	t.Run("Delete", func(t *testing.T) {
		svc := newService(t)
		c := mustCreateCollection(t, svc, "Groceries")
		milk := mustCreateTask(t, svc, c.ID, "Milk")
		eggs := mustCreateTask(t, svc, c.ID, "Eggs")
		v := mustSaveView(t, svc, todo.View{Name: "Groceries", Type: todo.ViewChecklist, Sources: []todo.CollectionID{c.ID}})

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
		if err := svc.DeleteTask(t.Context(), milk.ID); !errors.Is(err, todo.ErrNotFound) {
			t.Errorf("deleting a task twice: error = %v, want ErrNotFound", err)
		}
		if _, err := svc.UpdateTask(t.Context(), milk.ID, todo.TaskPatch{Done: new(true)}); !errors.Is(err, todo.ErrNotFound) {
			t.Errorf("UpdateTask on a deleted task: error = %v, want ErrNotFound", err)
		}
	})

	t.Run("Missing", func(t *testing.T) {
		svc := newService(t)
		if err := svc.DeleteTask(t.Context(), 999); !errors.Is(err, todo.ErrNotFound) {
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
