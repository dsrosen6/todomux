package todotest

import (
	"errors"
	"reflect"
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
)

// testRenameCollection covers the name rules of RenameCollection.
func testRenameCollection(t *testing.T, newService func(t *testing.T) todo.Service) {
	t.Run("TrimsAndKeepsViewNames", func(t *testing.T) {
		svc := newService(t)
		work := mustCreateCollection(t, svc, "Work")
		mustCreateTask(t, svc, work.ID, "Report")
		v := mustSaveView(t, svc, todo.View{Name: "Work", Type: todo.ViewChecklist, Collection: work.ID})

		got, err := svc.RenameCollection(t.Context(), work.ID, "  Job ")
		if err != nil {
			t.Fatalf("RenameCollection: %v", err)
		}
		want := todo.Collection{ID: work.ID, Name: "Job", TitleName: todo.TitleColumn, CreatedName: todo.CreatedColumn, UpdatedName: todo.UpdatedColumn, BodyName: todo.BodyColumn, TaskCount: 1, Check: work.Check}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("RenameCollection = %+v, want %+v", got, want)
		}
		if list := mustList(t, svc); !reflect.DeepEqual(list, []todo.Collection{want}) {
			t.Errorf("ListCollections = %+v, want %+v", list, []todo.Collection{want})
		}
		if views := mustListViews(t, svc); !reflect.DeepEqual(views, []todo.View{v}) {
			t.Errorf("ListViews = %+v, want the view unchanged: %+v", views, v)
		}
	})

	t.Run("OwnNameInAnotherCase", func(t *testing.T) {
		svc := newService(t)
		work := mustCreateCollection(t, svc, "Work")
		got, err := svc.RenameCollection(t.Context(), work.ID, "WORK")
		if err != nil || got.Name != "WORK" {
			t.Errorf("RenameCollection to its own name in capitals = %+v, %v; want WORK", got, err)
		}
	})

	t.Run("Rejects", func(t *testing.T) {
		svc := newService(t)
		mustCreateCollection(t, svc, "Home")
		work := mustCreateCollection(t, svc, "Work")
		for _, tc := range []struct {
			id   todo.CollectionID
			name string
			want error
		}{
			{work.ID, "  ", todo.ErrInvalid},
			{work.ID, "home", todo.ErrConflict},
			{999, "Other", todo.ErrNotFound},
		} {
			if _, err := svc.RenameCollection(t.Context(), tc.id, tc.name); !errors.Is(err, tc.want) {
				t.Errorf("RenameCollection(%d, %q) error = %v, want %v", tc.id, tc.name, err, tc.want)
			}
		}
		if got := mustList(t, svc); got[1].Name != "Work" {
			t.Errorf("after failed renames, collections = %+v, want Work unchanged", got)
		}
	})
}

// testDeleteCollection covers the DeleteCollection cascade.
func testDeleteCollection(t *testing.T, newService func(t *testing.T) todo.Service) {
	t.Run("Cascade", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		work := mustCreateCollection(t, svc, "Work")
		mustAddColumn(t, svc, work.ID, "Est", todo.TypeNumber)
		milk := mustCreateTask(t, svc, home.ID, "Milk")
		mustCreateTask(t, svc, work.ID, "Report")

		workOnly := mustSaveView(t, svc, todo.View{Name: "Work", Type: todo.ViewChecklist, Collection: work.ID})
		workTable := mustSaveView(t, svc, todo.View{Name: "Work table", Type: todo.ViewTable, Collection: work.ID})
		homeOnly := mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewTable, Collection: home.ID})

		main := mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.Split{
			Dir: todo.LeftRight, Ratio: 0.5,
			A: todo.WidgetNode{ViewID: workOnly.ID, TitleOverride: "Mine"},
			B: todo.WidgetNode{ViewID: homeOnly.ID},
		}})
		other := mustSaveCanvas(t, svc, todo.Canvas{Name: "Other", Root: todo.WidgetNode{ViewID: workTable.ID}})

		if err := svc.DeleteCollection(t.Context(), work.ID); err != nil {
			t.Fatalf("DeleteCollection: %v", err)
		}

		if got, want := mustList(t, svc), []todo.Collection{{ID: home.ID, Name: "Home", TitleName: todo.TitleColumn, CreatedName: todo.CreatedColumn, UpdatedName: todo.UpdatedColumn, BodyName: todo.BodyColumn, TaskCount: 1, Check: home.Check}}; !reflect.DeepEqual(got, want) {
			t.Errorf("ListCollections = %+v, want %+v", got, want)
		}
		if got, want := mustListViews(t, svc), []todo.View{homeOnly}; !reflect.DeepEqual(got, want) {
			t.Errorf("ListViews = %+v,\nwant %+v", got, want)
		}

		main.Root = todo.Split{Dir: todo.LeftRight, Ratio: 0.5, A: todo.WidgetNode{Trashed: workOnly.ID, TitleOverride: "Mine"}, B: todo.WidgetNode{ViewID: homeOnly.ID}}
		other.Root = todo.WidgetNode{Trashed: workTable.ID}
		if got, want := mustListCanvases(t, svc), []todo.Canvas{main, other}; !reflect.DeepEqual(got, want) {
			t.Errorf("ListCanvases = %+v,\nwant %+v", got, want)
		}
		if got := mustQueryTasks(t, svc, homeOnly.ID); len(got) != 1 || got[0].ID != milk.ID {
			t.Errorf("Home tasks = %+v, want Milk", got)
		}
	})

	t.Run("NameFreed", func(t *testing.T) {
		svc := newService(t)
		work := mustCreateCollection(t, svc, "Work")
		mustAddColumn(t, svc, work.ID, "Est", todo.TypeNumber)
		if err := svc.DeleteCollection(t.Context(), work.ID); err != nil {
			t.Fatalf("DeleteCollection: %v", err)
		}
		again := mustCreateCollection(t, svc, "work")
		if again.TaskCount != 0 {
			t.Errorf("recreated collection = %+v, want no tasks", again)
		}
	})

	t.Run("Missing", func(t *testing.T) {
		svc := newService(t)
		if err := svc.DeleteCollection(t.Context(), 999); !errors.Is(err, todo.ErrNotFound) {
			t.Errorf("DeleteCollection(999) error = %v, want ErrNotFound", err)
		}
	})
}

// testColumnRefs covers what deleting a column does to the views that
// refer to it: its filter conditions, sorts, column entry and Number
// column go.
func testColumnRefs(t *testing.T, newService func(t *testing.T) todo.Service) {
	svc := newService(t)
	home := mustCreateCollection(t, svc, "Home")
	est := mustAddColumn(t, svc, home.ID, "Est", todo.TypeNumber)
	owner := mustAddColumn(t, svc, home.ID, "Owner", todo.TypeText)
	doneCol := mustDone(t, svc, home.ID)
	v := mustSaveView(t, svc, todo.View{
		Name: "Home", Type: todo.ViewNumber, Collection: home.ID,
		Filter: todo.Filter{Conditions: []todo.Condition{
			{Column: est.ID, Op: todo.OpGe, Number: 1},
			{Column: todo.TitleColumnID, Op: todo.OpContains, Text: "a"},
		}},
		Sorts:   []todo.Sort{{Column: est.ID}, {Column: todo.TitleColumnID}, {Column: owner.ID, Desc: true}},
		Columns: []todo.ColumnEntry{{Column: doneCol.ID, Hidden: true}, {Column: est.ID, Hidden: true}, {Column: owner.ID}},
		Number:  todo.NumberSettings{Aggregate: todo.AggMax, Column: est.ID},
	})
	if err := svc.DeleteColumn(t.Context(), est.ID); err != nil {
		t.Fatalf("DeleteColumn: %v", err)
	}
	v.Filter.Conditions = v.Filter.Conditions[1:]
	v.Sorts = []todo.Sort{{Column: todo.TitleColumnID}, {Column: owner.ID, Desc: true}}
	v.Columns = []todo.ColumnEntry{{Column: doneCol.ID, Hidden: true}, {Column: owner.ID}}
	v.Number.Column = 0
	if got, err := svc.GetView(t.Context(), v.ID); err != nil || !reflect.DeepEqual(got, v) {
		t.Errorf("GetView = %+v, %v;\nwant %+v", got, err, v)
	}
}
