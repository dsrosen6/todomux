package todotest

import (
	"reflect"
	"strings"
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
)

// ordered is a collection whose tasks are put in order, by title.
type ordered struct {
	svc  todo.Service
	coll todo.Collection
	ids  map[string]todo.TaskID // 0 for ""
}

// arrangeOrder makes the collection Home with the tasks A to D, and Work with
// X, made between them.
func arrangeOrder(t *testing.T, svc todo.Service) ordered {
	t.Helper()
	o := ordered{svc, mustCreateCollection(t, svc, "Home"), map[string]todo.TaskID{"": 0, "999": 999}}
	work := mustCreateCollection(t, svc, "Work")
	for _, title := range []string{"A", "B", "X", "C", "D"} {
		c := o.coll
		if title == "X" {
			c = work
		}
		o.ids[title] = mustCreateTask(t, svc, c.ID, title).ID
	}
	return o
}

// tasks are the IDs of the tasks titled titles, one letter each.
func (o ordered) tasks(titles string) []todo.TaskID {
	var ids []todo.TaskID
	for _, title := range titles {
		ids = append(ids, o.ids[string(title)])
	}
	return ids
}

func titlesOf(tasks []todo.Task) string {
	var s strings.Builder
	for _, t := range tasks {
		s.WriteString(t.Title)
	}
	return s.String()
}

// want checks the order of the tasks in all that shows them without sorts.
func (o ordered) want(t *testing.T, want string) {
	t.Helper()
	r, err := o.svc.QueryCollection(t.Context(), o.coll.ID, todo.QueryOptions{})
	if err != nil {
		t.Fatal(err)
	}
	found, err := o.svc.FindTasks(t.Context(), o.coll.ID, todo.TaskQuery{}, todo.QueryOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got := titlesOf(r.Tasks); got != want {
		t.Errorf("QueryCollection gives %s, want %s", got, want)
	}
	if got := titlesOf(found.Tasks); got != want {
		t.Errorf("FindTasks gives %s, want %s", got, want)
	}
}

func testMoveTasks(t *testing.T, newService func(t *testing.T) todo.Service) {
	t.Run("Move", func(t *testing.T) {
		o := arrangeOrder(t, newService(t))
		o.want(t, "ABCD")
		for _, tt := range []struct{ tasks, before, want string }{
			{"D", "A", "DABC"},
			{"D", "B", "ADBC"},
			{"A", "", "DBCA"},
			{"A", "", "DBCA"},   // last already
			{"DB", "C", "DBCA"}, // there already
			{"B", "B", "DBCA"},
			{"AD", "C", "BADC"}, // in the order given
			{"BC", "", "ADBC"},
			{"", "A", "ADBC"},
			{"", "", "ADBC"},
			{"CBDA", "", "CBDA"},
		} {
			if _, err := o.svc.MoveTasks(t.Context(), o.tasks(tt.tasks), o.ids[tt.before]); err != nil {
				t.Fatalf("MoveTasks(%s, %s): %v", tt.tasks, tt.before, err)
			}
			o.want(t, tt.want)
		}
		mustCreateTask(t, o.svc, o.coll.ID, "E")
		o.want(t, "CBDAE")
	})

	t.Run("KeepsUpdated", func(t *testing.T) {
		o := arrangeOrder(t, newService(t))
		was, err := o.svc.GetTask(t.Context(), o.ids["A"], todo.QueryOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := o.svc.MoveTasks(t.Context(), o.tasks("A"), 0); err != nil {
			t.Fatal(err)
		}
		if got, err := o.svc.GetTask(t.Context(), was.ID, todo.QueryOptions{}); err != nil || !reflect.DeepEqual(got, was) {
			t.Errorf("after a move the task is %+v, %v; want %+v", got, err, was)
		}
	})

	t.Run("Rejects", func(t *testing.T) {
		o := arrangeOrder(t, newService(t))
		mustDelete(t, o.svc, o.ids["B"])
		for _, tt := range []struct {
			ids    []todo.TaskID
			before string
			want   error
		}{
			{[]todo.TaskID{999}, "", todo.ErrNotFound},
			{[]todo.TaskID{999}, "999", todo.ErrNotFound},
			{o.tasks("A"), "999", todo.ErrNotFound},
			{append(o.tasks("D"), 999), "A", todo.ErrNotFound},
			{o.tasks("DB"), "A", todo.ErrNotFound},
			{o.tasks("DX"), "A", todo.ErrInvalid},
			{o.tasks("D"), "X", todo.ErrInvalid},
			{o.tasks("DA"), "A", todo.ErrInvalid},
		} {
			if _, err := o.svc.MoveTasks(t.Context(), tt.ids, o.ids[tt.before]); !isKind(err, tt.want) {
				t.Errorf("MoveTasks(%v, %s) error = %v, want %v", tt.ids, tt.before, err, tt.want)
			}
		}
		o.want(t, "ACD")
	})

	// What is in the Trash comes back to its place among the others.
	t.Run("Restored", func(t *testing.T) {
		o := arrangeOrder(t, newService(t))
		mustDelete(t, o.svc, o.ids["B"])
		if _, err := o.svc.MoveTasks(t.Context(), o.tasks("D"), o.ids["A"]); err != nil {
			t.Fatal(err)
		}
		mustRestore(t, o.svc, o.ids["B"])
		o.want(t, "DABC")
	})

	// The runs it returns say where the tasks were, those in the Trash counted
	// too, and moving them back undoes it.
	t.Run("Returns", func(t *testing.T) {
		for _, tt := range []struct{ trashed, tasks, before, want string }{
			{"", "B", "", "B<C"},
			{"", "D", "A", "D<"},
			{"", "DA", "C", "A<B D<"},
			{"", "BA", "", "AB<C"},
			{"", "AB", "C", ""}, // there already
			{"", "B", "B", ""},
			{"B", "A", "", "A<B"},
			{"BC", "A", "", "A<B"},
			{"C", "BA", "", "AB<C"},
			{"D", "C", "A", "C<D"},
			{"B", "D", "B", "D<"},
			{"B", "A", "C", ""},
		} {
			o := arrangeOrder(t, newService(t))
			for _, id := range o.tasks(tt.trashed) {
				mustDelete(t, o.svc, id)
			}
			were, err := o.svc.MoveTasks(t.Context(), o.tasks(tt.tasks), o.ids[tt.before])
			if err != nil {
				t.Fatalf("MoveTasks(%s, %s): %v", tt.tasks, tt.before, err)
			}
			var want []todo.TaskRun
			for run := range strings.FieldsSeq(tt.want) {
				ids, next, _ := strings.Cut(run, "<")
				want = append(want, todo.TaskRun{IDs: o.tasks(ids), Next: o.ids[next]})
			}
			if !reflect.DeepEqual(were, want) {
				t.Errorf("without %q, MoveTasks(%s, %s) = %v, want %v", tt.trashed, tt.tasks, tt.before, were, want)
			}
			for _, r := range were {
				if _, err := o.svc.MoveTasks(t.Context(), r.IDs, r.Next); err != nil {
					t.Fatalf("moving %v back: %v", r, err)
				}
			}
			for _, id := range o.tasks(tt.trashed) {
				mustRestore(t, o.svc, id)
			}
			o.want(t, "ABCD")
		}
	})

	// One in the Trash has a collection too.
	t.Run("BeforeTrashedElsewhere", func(t *testing.T) {
		o := arrangeOrder(t, newService(t))
		mustDelete(t, o.svc, o.ids["X"])
		if _, err := o.svc.MoveTasks(t.Context(), o.tasks("D"), o.ids["X"]); !isKind(err, todo.ErrNotFound) {
			t.Errorf("MoveTasks before a trashed task of another collection: %v, want %v", err, todo.ErrNotFound)
		}
		o.want(t, "ABCD")
	})

	// Sorts come first, and the order decides between equals.
	t.Run("BreaksTies", func(t *testing.T) {
		o := arrangeOrder(t, newService(t))
		done := mustDone(t, o.svc, o.coll.ID)
		if _, err := o.svc.UpdateTask(t.Context(), o.ids["A"], todo.CheckPatch(done.ID, true), todo.QueryOptions{}); err != nil {
			t.Fatal(err)
		}
		if _, err := o.svc.MoveTasks(t.Context(), o.tasks("D"), o.ids["A"]); err != nil {
			t.Fatal(err)
		}
		v := mustSaveView(t, o.svc, todo.View{Name: "Home", Type: todo.ViewTable, Collection: o.coll.ID, Sorts: []todo.Sort{{Column: done.ID}}})
		if got := titlesOf(mustQueryTasks(t, o.svc, v.ID)); got != "DBCA" {
			t.Errorf("sorted by Done, the view gives %s, want DBCA", got)
		}
	})
}

func testCopyTasks(t *testing.T, newService func(t *testing.T) todo.Service) {
	t.Run("Copy", func(t *testing.T) {
		o := arrangeOrder(t, newService(t))
		for _, tt := range []struct{ tasks, before, want string }{
			{"A", "", "ABCDA"},
			{"DB", "B", "ADBBCDA"},
			{"C", "C", "ADBBCCDA"},
			{"", "C", "ADBBCCDA"},
		} {
			copies, err := o.svc.CopyTasks(t.Context(), o.tasks(tt.tasks), o.ids[tt.before], todo.QueryOptions{})
			if err != nil {
				t.Fatalf("CopyTasks(%s, %s): %v", tt.tasks, tt.before, err)
			}
			if got := titlesOf(copies); got != tt.tasks {
				t.Errorf("CopyTasks returns %s, want %s", got, tt.tasks)
			}
			o.want(t, tt.want)
		}
	})

	// A copy has all of its original, and nothing of the collection's
	// defaults, and is a task of its own.
	t.Run("Values", func(t *testing.T) {
		svc := newService(t)
		c := mustCreateCollection(t, svc, "Home")
		store, est := mustAddColumn(t, svc, c.ID, "Store", todo.TypeText), mustAddColumn(t, svc, c.ID, "Est", todo.TypeNumber)
		full := mustCreateTaskWith(t, svc, todo.Task{CollectionID: c.ID, Title: "Milk", Body: "Two\nlines",
			Values: map[todo.ColumnID]todo.Value{store.ID: todo.Text("Aldi"), est.ID: todo.Number(2)}})
		bare := mustCreateTask(t, svc, c.ID, "Eggs")
		if _, err := svc.SetDefault(t.Context(), store.ID, todo.Default{Value: todo.Text("Coop")}); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.SetBodyDefault(t.Context(), c.ID, "Notes"); err != nil {
			t.Fatal(err)
		}
		mustDelete(t, svc, est.ID)
		copies, err := svc.CopyTasks(t.Context(), []todo.TaskID{full.ID, bare.ID}, 0, todo.QueryOptions{})
		if err != nil {
			t.Fatal(err)
		}
		mustRestore(t, svc, est.ID)
		if _, err := svc.UpdateTask(t.Context(), full.ID, todo.TaskPatch{Title: new("Oat milk")}, todo.QueryOptions{}); err != nil {
			t.Fatal(err)
		}
		for i, of := range []todo.Task{full, bare} {
			got, err := svc.GetTask(t.Context(), copies[i].ID, todo.QueryOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if got.ID == of.ID || !got.Created.Equal(got.Updated) || got.Created.Before(of.Created) {
				t.Errorf("the copy is %+v, want a new task", got)
			}
			got.ID, got.Created, got.Updated = of.ID, of.Created, of.Updated
			if !reflect.DeepEqual(got, of) {
				t.Errorf("the copy has %+v, want what its original had: %+v", got, of)
			}
		}
	})

	t.Run("Rejects", func(t *testing.T) {
		o := arrangeOrder(t, newService(t))
		mustDelete(t, o.svc, o.ids["B"])
		for _, tt := range []struct {
			ids    []todo.TaskID
			before string
			want   error
		}{
			{append(o.tasks("A"), 999), "", todo.ErrNotFound},
			{o.tasks("AB"), "", todo.ErrNotFound},
			{o.tasks("A"), "B", todo.ErrNotFound},
			{o.tasks("AX"), "", todo.ErrInvalid},
			{o.tasks("A"), "X", todo.ErrInvalid},
		} {
			if _, err := o.svc.CopyTasks(t.Context(), tt.ids, o.ids[tt.before], todo.QueryOptions{}); !isKind(err, tt.want) {
				t.Errorf("CopyTasks(%v, %s) error = %v, want %v", tt.ids, tt.before, err, tt.want)
			}
		}
		o.want(t, "ACD")
	})
}
