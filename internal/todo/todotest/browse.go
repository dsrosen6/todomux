package todotest

import (
	"errors"
	"reflect"
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
)

// testQueryCollection covers the fixed view of every task in a
// collection, which no view's filter or layout can hide a task from.
func testQueryCollection(t *testing.T, newService func(t *testing.T) todo.Service) {
	t.Run("EveryTaskAndColumn", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		other := mustCreateCollection(t, svc, "Work")
		doneCol := mustDone(t, svc, home.ID)
		room := mustAddColumn(t, svc, home.ID, "Room", todo.TypeText)
		milk := mustCreateTask(t, svc, home.ID, "Milk")
		mustCreateTask(t, svc, other.ID, "Not in the collection")
		eggs := mustCreateTaskWith(t, svc, todo.Task{CollectionID: home.ID, Title: "Eggs", Values: done(doneCol)})

		// A view that hides Room, sorts, and filters out every task
		// changes nothing.
		mustSaveView(t, svc, todo.View{Name: "None", Type: todo.ViewTable, Collection: home.ID,
			Sorts:   []todo.Sort{{Column: todo.TitleColumnID}},
			Columns: []todo.ColumnEntry{{Column: room.ID, Hidden: true}},
			Filter:  todo.Filter{Conditions: []todo.Condition{{Column: todo.TitleColumnID, Op: todo.OpIs, Text: "nothing"}}}})

		got, err := svc.QueryCollection(t.Context(), home.ID, todo.QueryOptions{WeekStart: 1})
		if err != nil {
			t.Fatalf("QueryCollection: %v", err)
		}
		home.TaskCount = 2
		want := todo.ViewResult{
			View: todo.View{Name: "Home", Type: todo.ViewTable, Collection: home.ID, Columns: []todo.ColumnEntry{
				{Column: doneCol.ID}, {Column: room.ID},
				{Column: todo.CreatedColumnID}, {Column: todo.UpdatedColumnID}, {Column: todo.BodyColumnID, Hidden: true},
			}},
			Collection: home,
			Columns: []todo.ViewColumn{
				{Column: doneCol}, {Column: room},
				{Column: home.Created()}, {Column: home.Updated()}, {Column: home.Body(), Hidden: true},
			},
			Tasks: []todo.Task{milk, eggs},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("QueryCollection = %+v,\nwant %+v", got, want)
		}
	})

	t.Run("Empty", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		got, err := svc.QueryCollection(t.Context(), home.ID, todo.QueryOptions{})
		if err != nil {
			t.Fatalf("QueryCollection: %v", err)
		}
		if len(got.Tasks) != 0 || got.Collection.ID != home.ID {
			t.Errorf("QueryCollection of an empty collection = %+v, want the collection and no tasks", got)
		}
	})

	t.Run("MissingCollection", func(t *testing.T) {
		svc := newService(t)
		if _, err := svc.QueryCollection(t.Context(), 999, todo.QueryOptions{}); !errors.Is(err, todo.ErrNotFound) {
			t.Errorf("QueryCollection of a missing collection error = %v, want ErrNotFound", err)
		}
	})
}

// testMatchingViews covers which views include one task.
func testMatchingViews(t *testing.T, newService func(t *testing.T) todo.Service) {
	t.Run("ByFilter", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		work := mustCreateCollection(t, svc, "Work")
		room := mustAddColumn(t, svc, home.ID, "Room", todo.TypeText)
		milk := mustCreateTaskWith(t, svc, todo.Task{CollectionID: home.ID, Title: "Milk",
			Values: map[todo.ColumnID]todo.Value{room.ID: todo.Text("Kitchen")}})
		eggs := mustCreateTask(t, svc, home.ID, "Eggs")

		all := mustSaveView(t, svc, todo.View{Name: "All", Type: todo.ViewChecklist, Collection: home.ID})
		mustSaveView(t, svc, todo.View{Name: "Work", Type: todo.ViewChecklist, Collection: work.ID})
		// A filter on a column the view hides still decides.
		kitchen := mustSaveView(t, svc, todo.View{Name: "Kitchen", Type: todo.ViewTable, Collection: home.ID,
			Columns: []todo.ColumnEntry{{Column: room.ID, Hidden: true}},
			Filter:  todo.Filter{Conditions: []todo.Condition{{Column: room.ID, Op: todo.OpIs, Text: "kitchen"}}}})
		count := mustSaveView(t, svc, todo.View{Name: "Count", Type: todo.ViewNumber, Collection: home.ID})
		mustSaveView(t, svc, todo.View{Name: "Nothing", Type: todo.ViewTable, Collection: home.ID,
			Filter: todo.Filter{Conditions: []todo.Condition{{Column: todo.TitleColumnID, Op: todo.OpIs, Text: "nothing"}}}})

		for _, tc := range []struct {
			task todo.Task
			want []todo.View
		}{
			{milk, []todo.View{all, kitchen, count}},
			{eggs, []todo.View{all, count}},
		} {
			got, err := svc.MatchingViews(t.Context(), tc.task.ID, todo.QueryOptions{WeekStart: 1})
			if err != nil {
				t.Fatalf("MatchingViews(%s): %v", tc.task.Title, err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("MatchingViews(%s) = %+v,\nwant %+v", tc.task.Title, got, tc.want)
			}
		}

		// An edit moves the task in or out of a filter.
		if _, err := svc.UpdateTask(t.Context(), eggs.ID, todo.TaskPatch{Set: map[todo.ColumnID]todo.Value{room.ID: todo.Text("Kitchen")}}, todo.QueryOptions{}); err != nil {
			t.Fatalf("UpdateTask: %v", err)
		}
		got, err := svc.MatchingViews(t.Context(), eggs.ID, todo.QueryOptions{})
		if err != nil {
			t.Fatalf("MatchingViews: %v", err)
		}
		if want := []todo.View{all, kitchen, count}; !reflect.DeepEqual(got, want) {
			t.Errorf("MatchingViews(Eggs) after moving it to the kitchen = %+v,\nwant %+v", got, want)
		}
	})

	t.Run("AgreesWithQueryView", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		doneCol := mustDone(t, svc, home.ID)
		tasks := []todo.Task{
			mustCreateTask(t, svc, home.ID, "Milk"),
			mustCreateTaskWith(t, svc, todo.Task{CollectionID: home.ID, Title: "Eggs", Values: done(doneCol)}),
			mustCreateTask(t, svc, home.ID, "Bread"),
		}
		views := []todo.View{
			mustSaveView(t, svc, todo.View{Name: "Open", Type: todo.ViewChecklist, Collection: home.ID,
				Filter: todo.Filter{Conditions: []todo.Condition{{Column: doneCol.ID, Op: todo.OpUnchecked}}}}),
			mustSaveView(t, svc, todo.View{Name: "Either", Type: todo.ViewTable, Collection: home.ID,
				Filter: todo.Filter{Join: todo.Or, Conditions: []todo.Condition{
					{Column: todo.TitleColumnID, Op: todo.OpContains, Text: "EG"},
					{Column: todo.TitleColumnID, Op: todo.OpIs, Text: "bread"},
				}}}),
		}
		for _, task := range tasks {
			got, err := svc.MatchingViews(t.Context(), task.ID, todo.QueryOptions{})
			if err != nil {
				t.Fatalf("MatchingViews(%s): %v", task.Title, err)
			}
			var want []todo.View
			for _, v := range views {
				for _, shown := range mustQuery(t, svc, v.ID).Tasks {
					if shown.ID == task.ID {
						want = append(want, v)
					}
				}
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("MatchingViews(%s) = %+v, want the views whose query shows it: %+v", task.Title, got, want)
			}
		}
	})

	t.Run("MissingTask", func(t *testing.T) {
		svc := newService(t)
		if _, err := svc.MatchingViews(t.Context(), 999, todo.QueryOptions{}); !errors.Is(err, todo.ErrNotFound) {
			t.Errorf("MatchingViews of a missing task error = %v, want ErrNotFound", err)
		}
	})
}
