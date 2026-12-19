package todotest

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
)

// testFindTasks covers one-off questions: QueryCollection with a filter,
// sorts and a search that are never saved.
func testFindTasks(t *testing.T, newService func(t *testing.T) todo.Service) {
	type fixture struct {
		svc                                 todo.Service
		work                                todo.Collection
		client, est, due, tags, state, done todo.Column
		invoice                             todo.Task
	}
	setup := func(t *testing.T) fixture {
		t.Helper()
		f := fixture{svc: newService(t)}
		f.work = mustCreateCollection(t, f.svc, "Work")
		f.done = mustDone(t, f.svc, f.work.ID)
		f.client = mustAddColumn(t, f.svc, f.work.ID, "Client", todo.TypeText)
		f.est = mustAddColumn(t, f.svc, f.work.ID, "Est", todo.TypeNumber)
		f.due = mustAddColumn(t, f.svc, f.work.ID, "Due", todo.TypeDate)
		f.tags = mustAddColumnWith(t, f.svc, todo.Column{CollectionID: f.work.ID, Name: "Tags", Type: todo.TypeMultiSelect, Options: labels("Deep work", "Errand")})
		f.state = mustAddColumn(t, f.svc, f.work.ID, "State", todo.TypeStatus)
		mustCreateTaskWith(t, f.svc, todo.Task{CollectionID: f.work.ID, Title: "Write proposal",
			Body: "Ask ÉMILE\nabout the budget", Values: values{f.client.ID: todo.Text("Acme"), f.est.ID: todo.Number(2.5)}})
		f.invoice = mustCreateTaskWith(t, f.svc, todo.Task{CollectionID: f.work.ID, Title: "Invoice",
			Values: values{f.client.ID: todo.Text("acme corp"), f.est.ID: todo.Number(1), f.done.ID: todo.Checkbox(true), f.due.ID: todo.NewDate(2026, 12, 18)}})
		mustCreateTaskWith(t, f.svc, todo.Task{CollectionID: f.work.ID, Title: "Call back",
			Values: values{f.tags.ID: todo.MultiSelect{f.tags.Options[0].ID}, f.state.ID: todo.Status(f.state.Categories[1].Statuses[0].ID)}})
		other := mustCreateCollection(t, f.svc, "Home")
		mustCreateTask(t, f.svc, other.ID, "Acme at home")
		return f
	}
	find := func(t *testing.T, f fixture, q todo.TaskQuery) todo.ViewResult {
		t.Helper()
		r, err := f.svc.FindTasks(t.Context(), f.work.ID, q, todo.QueryOptions{WeekStart: 1})
		if err != nil {
			t.Fatalf("FindTasks(%+v): %v", q, err)
		}
		return r
	}

	t.Run("NothingAskedIsQueryCollection", func(t *testing.T) {
		f := setup(t)
		want, err := f.svc.QueryCollection(t.Context(), f.work.ID, todo.QueryOptions{WeekStart: 1})
		if err != nil {
			t.Fatalf("QueryCollection: %v", err)
		}
		for _, search := range []string{"", " \n"} {
			if got := find(t, f, todo.TaskQuery{Search: search}); !reflect.DeepEqual(got, want) {
				t.Errorf("FindTasks = %+v,\nwant %+v", got, want)
			}
		}
	})

	t.Run("Search", func(t *testing.T) {
		f := setup(t)
		for _, tt := range []struct {
			search string
			want   []string
		}{
			{"PROPOS", []string{"Write proposal"}},
			{"émile", []string{"Write proposal"}},
			{"acme", []string{"Write proposal", "Invoice"}},
			{"budget write acme", []string{"Write proposal"}}, // each in another column
			{"acme call", nil},
			{"2.5", []string{"Write proposal"}},
			{"2026-12-18", []string{"Invoice"}},
			{"deep", []string{"Call back"}},
			{"doing", []string{"Call back"}},
			{"errand", nil}, // an option no task has
			{"wrte", nil},
		} {
			r := find(t, f, todo.TaskQuery{Search: tt.search})
			if got := titles(r.Tasks); !slices.Equal(got, tt.want) {
				t.Errorf("searching %q = %q, want %q", tt.search, got, tt.want)
			}
			if want := 3 - len(tt.want); r.Hidden != want {
				t.Errorf("searching %q: Hidden = %d, want %d", tt.search, r.Hidden, want)
			}
		}
	})

	t.Run("FilterSortAndSearch", func(t *testing.T) {
		f := setup(t)
		q := todo.TaskQuery{
			Filter: todo.Filter{Join: todo.Or, Conditions: []todo.Condition{
				{Column: f.est.ID, Op: todo.OpGe, Number: 1},
				{Group: &todo.Filter{Conditions: []todo.Condition{{Column: f.tags.ID, Op: todo.OpAnyOf, Labels: []string{"deep work"}}}}},
			}},
			Sorts: []todo.Sort{{Column: f.est.ID}, {Column: todo.TitleColumnID, Desc: true}},
		}
		r := find(t, f, q)
		if got, want := titles(r.Tasks), []string{"Invoice", "Write proposal", "Call back"}; !slices.Equal(got, want) {
			t.Errorf("tasks = %q, want %q", got, want)
		}
		if !reflect.DeepEqual(r.View.Filter, q.Filter) || !reflect.DeepEqual(r.View.Sorts, q.Sorts) || r.View.ID != 0 {
			t.Errorf("View = %+v, want it unsaved with the query's filter and sorts", r.View)
		}
		q.Search = "acme"
		q.Filter = todo.Filter{Conditions: []todo.Condition{{Column: f.done.ID, Op: todo.OpUnchecked}}}
		if r = find(t, f, q); !slices.Equal(titles(r.Tasks), []string{"Write proposal"}) || r.Hidden != 2 {
			t.Errorf("tasks = %q with %d hidden, want Write proposal and 2", titles(r.Tasks), r.Hidden)
		}
		if vs := mustListViews(t, f.svc); len(vs) != 0 {
			t.Errorf("ListViews = %+v, want nothing saved", vs)
		}
	})

	t.Run("Built-in columns", func(t *testing.T) {
		f := setup(t)
		r := find(t, f, todo.TaskQuery{Filter: todo.Filter{Conditions: []todo.Condition{
			{Column: todo.BodyColumnID, Op: todo.OpNotEmpty},
			{Column: todo.CreatedColumnID, Op: todo.OpNotEmpty},
			{Column: todo.TitleColumnID, Op: todo.OpContains, Text: "write"},
		}}, Sorts: []todo.Sort{{Column: todo.UpdatedColumnID}}})
		if !reflect.DeepEqual(titles(r.Tasks), []string{"Write proposal"}) {
			t.Errorf("tasks = %q, want Write proposal", titles(r.Tasks))
		}
	})

	t.Run("Rejects", func(t *testing.T) {
		f := setup(t)
		gone := mustAddColumn(t, f.svc, f.work.ID, "Gone", todo.TypeText)
		mustDelete(t, f.svc, gone.ID)
		filter := func(c todo.Condition) todo.TaskQuery {
			return todo.TaskQuery{Filter: todo.Filter{Conditions: []todo.Condition{{Group: &todo.Filter{Conditions: []todo.Condition{c}}}}}}
		}
		for name, q := range map[string]todo.TaskQuery{
			"filter by a missing column": filter(todo.Condition{Column: 999, Op: todo.OpEmpty}),
			"filter by no column":        filter(todo.Condition{Op: todo.OpEmpty}),
			"filter by a deleted column": filter(todo.Condition{Column: gone.ID, Op: todo.OpEmpty}),
			"another type's operator":    filter(todo.Condition{Column: f.est.ID, Op: todo.OpContains}),
			"no labels":                  filter(todo.Condition{Column: f.tags.ID, Op: todo.OpAnyOf}),
			"unknown join":               {Filter: todo.Filter{Join: "xor"}},
			"sort by a missing column":   {Sorts: []todo.Sort{{Column: 999}}},
			"sort by a deleted column":   {Sorts: []todo.Sort{{Column: gone.ID}}},
			"sort by the body":           {Sorts: []todo.Sort{{Column: todo.BodyColumnID}}},
			"sort by a Multi-select":     {Sorts: []todo.Sort{{Column: f.tags.ID}}},
			"sort by no column":          {Sorts: []todo.Sort{{}}},
		} {
			if _, err := f.svc.FindTasks(t.Context(), f.work.ID, q, todo.QueryOptions{}); !errors.Is(err, todo.ErrInvalid) {
				t.Errorf("%s: error = %v, want ErrInvalid", name, err)
			}
		}
		if _, err := f.svc.FindTasks(t.Context(), 999, todo.TaskQuery{}, todo.QueryOptions{}); !errors.Is(err, todo.ErrNotFound) {
			t.Errorf("missing collection: error = %v, want ErrNotFound", err)
		}
	})

	t.Run("LeavesOutWhatIsInTheTrash", func(t *testing.T) {
		f := setup(t)
		mustDelete(t, f.svc, f.invoice.ID)
		mustDelete(t, f.svc, f.client.ID)
		r := find(t, f, todo.TaskQuery{Search: "acme"})
		if len(r.Tasks) != 0 || r.Hidden != 2 {
			t.Errorf("tasks = %q with %d hidden, want none and 2: the task and the column are deleted", titles(r.Tasks), r.Hidden)
		}
	})
}
