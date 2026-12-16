package todotest

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
)

func testSorts(t *testing.T, newService func(t *testing.T) todo.Service) {
	t.Run("RoundTrip", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		est := mustAddColumn(t, svc, home.ID, "Est", todo.TypeNumber)
		sorts := []todo.Sort{{Column: todo.DoneColumnID}, {Column: est.ID, Desc: true}, {Column: todo.TitleColumnID}}
		v := mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewTable, Sources: []todo.CollectionID{home.ID}, Sorts: sorts})
		got, err := svc.GetView(t.Context(), v.ID)
		if err != nil {
			t.Fatalf("GetView: %v", err)
		}
		if !reflect.DeepEqual(got.Sorts, sorts) {
			t.Errorf("GetView Sorts = %+v, want %+v", got.Sorts, sorts)
		}
		dup, err := svc.DuplicateView(t.Context(), v.ID)
		if err != nil {
			t.Fatalf("DuplicateView: %v", err)
		}
		if !reflect.DeepEqual(dup.Sorts, sorts) {
			t.Errorf("DuplicateView Sorts = %+v, want %+v", dup.Sorts, sorts)
		}
	})

	t.Run("RejectsMultiSelect", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		tags := mustAddColumn(t, svc, home.ID, "Tags", todo.TypeMultiSelect)
		v := mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewTable, Sources: []todo.CollectionID{home.ID}})

		bad := v
		bad.Sorts = []todo.Sort{{Column: todo.TitleColumnID}, {Column: tags.ID}}
		if _, err := svc.SaveView(t.Context(), bad); !errors.Is(err, todo.ErrInvalid) {
			t.Errorf("SaveView sorting by a Multi-select column: error = %v, want ErrInvalid", err)
		}
		bad.Sorts = []todo.Sort{{}}
		if _, err := svc.SaveView(t.Context(), bad); !errors.Is(err, todo.ErrInvalid) {
			t.Errorf("SaveView sorting by no column: error = %v, want ErrInvalid", err)
		}
		if got, err := svc.GetView(t.Context(), v.ID); err != nil || len(got.Sorts) != 0 {
			t.Errorf("after rejected saves, GetView = %+v, %v; want no sorts", got, err)
		}
	})

	t.Run("QueryOrder", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		work := mustCreateCollection(t, svc, "Work")
		homeEst := mustAddColumn(t, svc, home.ID, "Est", todo.TypeNumber)
		workEst := mustAddColumn(t, svc, work.ID, "est", todo.TypeNumber)
		with := func(c todo.CollectionID, title string, values map[todo.ColumnID]todo.Value) todo.Task {
			return mustCreateTaskWith(t, svc, todo.Task{CollectionID: c, Title: title, Values: values})
		}
		a := with(home.ID, "a", map[todo.ColumnID]todo.Value{homeEst.ID: todo.Number(2)})
		b := with(work.ID, "b", nil)
		c := with(work.ID, "c", map[todo.ColumnID]todo.Value{workEst.ID: todo.Number(5)})
		d := with(home.ID, "d", map[todo.ColumnID]todo.Value{homeEst.ID: todo.Number(5)})

		// Descending by the aligned Est (named by Work's member), empties
		// last, ties in creation order.
		v := mustSaveView(t, svc, todo.View{Name: "Both", Type: todo.ViewTable, Sources: []todo.CollectionID{home.ID, work.ID},
			Sorts: []todo.Sort{{Column: workEst.ID, Desc: true}}})
		var got []string
		for _, task := range mustQuery(t, svc, v.ID).Tasks {
			got = append(got, task.Title)
		}
		if want := []string{c.Title, d.Title, a.Title, b.Title}; !slices.Equal(got, want) {
			t.Errorf("QueryView order = %v, want %v", got, want)
		}
	})
}
