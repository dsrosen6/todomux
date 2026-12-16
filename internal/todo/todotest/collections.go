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
		v := mustSaveView(t, svc, todo.View{Name: "Work", Type: todo.ViewChecklist, Sources: []todo.CollectionID{work.ID}})

		got, err := svc.RenameCollection(t.Context(), work.ID, "  Job ")
		if err != nil {
			t.Fatalf("RenameCollection: %v", err)
		}
		want := todo.Collection{ID: work.ID, Name: "Job", TaskCount: 1}
		if got != want {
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
		homeEst := mustAddColumn(t, svc, home.ID, "Est", todo.TypeNumber)
		workEst := mustAddColumn(t, svc, work.ID, "Est", todo.TypeNumber)
		owner := mustAddColumn(t, svc, work.ID, "Owner", todo.TypeText)
		milk := mustCreateTask(t, svc, home.ID, "Milk")
		mustCreateTask(t, svc, work.ID, "Report")
		mustCreateTask(t, svc, work.ID, "Email")

		workOnly := mustSaveView(t, svc, todo.View{Name: "Work", Type: todo.ViewChecklist, Sources: []todo.CollectionID{work.ID}})
		workTable := mustSaveView(t, svc, todo.View{Name: "Work table", Type: todo.ViewTable, Sources: []todo.CollectionID{work.ID}})
		homeOnly := mustSaveView(t, svc, todo.View{
			Name: "Home", Type: todo.ViewTable, Sources: []todo.CollectionID{home.ID},
			// A sort on a Work column the view doesn't draw on: it goes.
			Sorts: []todo.Sort{{Column: owner.ID}, {Column: todo.TitleColumnID}},
		})
		everything := mustSaveView(t, svc, todo.View{
			Name: "Everything", Type: todo.ViewNumber, Sources: []todo.CollectionID{work.ID, home.ID},
			Filter: todo.Filter{Conditions: []todo.Condition{
				{Column: workEst.ID, Op: todo.OpGe, Number: 1},
				{Column: owner.ID, Op: todo.OpIs, Text: "me"},
			}},
			Sorts:   []todo.Sort{{Column: workEst.ID, Desc: true}, {Column: owner.ID}},
			Columns: []todo.ColumnEntry{{Column: owner.ID, Hidden: true}, {Column: workEst.ID, Hidden: true}, {Column: todo.CollectionColumnID}},
			Number:  todo.NumberSettings{Aggregate: todo.AggSum, Column: workEst.ID},
		})

		main := mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.Split{
			Dir: todo.LeftRight, Ratio: 0.5,
			A: todo.WidgetNode{ViewID: workOnly.ID, TitleOverride: "Mine"},
			B: todo.WidgetNode{ViewID: everything.ID},
		}})
		other := mustSaveCanvas(t, svc, todo.Canvas{Name: "Other", Root: todo.WidgetNode{ViewID: workTable.ID}})
		untouched := mustSaveCanvas(t, svc, todo.Canvas{Name: "Untouched", Root: todo.WidgetNode{ViewID: homeOnly.ID}})

		if err := svc.DeleteCollection(t.Context(), work.ID); err != nil {
			t.Fatalf("DeleteCollection: %v", err)
		}

		if got, want := mustList(t, svc), []todo.Collection{{ID: home.ID, Name: "Home", TaskCount: 1}}; !reflect.DeepEqual(got, want) {
			t.Errorf("ListCollections = %+v, want %+v", got, want)
		}

		homeOnly.Sorts = []todo.Sort{{Column: todo.TitleColumnID}}
		everything.Sources = []todo.CollectionID{home.ID}
		everything.Filter = todo.Filter{Conditions: []todo.Condition{{Column: homeEst.ID, Op: todo.OpGe, Number: 1}}}
		everything.Sorts = []todo.Sort{{Column: homeEst.ID, Desc: true}}
		everything.Columns = []todo.ColumnEntry{{Column: homeEst.ID, Hidden: true}, {Column: todo.CollectionColumnID}}
		everything.Number.Column = homeEst.ID
		if got, want := mustListViews(t, svc), []todo.View{homeOnly, everything}; !reflect.DeepEqual(got, want) {
			t.Errorf("ListViews = %+v,\nwant %+v", got, want)
		}

		main.Root = todo.Split{Dir: todo.LeftRight, Ratio: 0.5, A: todo.WidgetNode{}, B: todo.WidgetNode{ViewID: everything.ID}}
		other.Root = todo.WidgetNode{}
		if got, want := mustListCanvases(t, svc), []todo.Canvas{main, other, untouched}; !reflect.DeepEqual(got, want) {
			t.Errorf("ListCanvases = %+v,\nwant %+v", got, want)
		}

		r := mustQuery(t, svc, everything.ID)
		if len(r.Tasks) != 0 || r.Hidden != 1 {
			t.Errorf("QueryView after the delete: %d tasks, %d hidden; want Milk hidden by Est ≥ 1", len(r.Tasks), r.Hidden)
		}
		if want := []todo.ViewColumn{{Name: "Est", Type: todo.TypeNumber, Members: []todo.Column{homeEst}, Hidden: true}}; !reflect.DeepEqual(r.Columns, want) {
			t.Errorf("QueryView columns = %+v, want %+v", r.Columns, want)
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
// refer to it: filter conditions, sorts, column entries and the Number
// column move to a surviving member of the aligned column, or go with the
// last member.
func testColumnRefs(t *testing.T, newService func(t *testing.T) todo.Service) {
	setup := func(t *testing.T) (svc todo.Service, homeEst, workEst todo.Column, v todo.View) {
		t.Helper()
		svc = newService(t)
		home := mustCreateCollection(t, svc, "Home")
		work := mustCreateCollection(t, svc, "Work")
		homeEst = mustAddColumn(t, svc, home.ID, "Est", todo.TypeNumber)
		workEst = mustAddColumn(t, svc, work.ID, "Est", todo.TypeNumber)
		v = mustSaveView(t, svc, todo.View{
			Name: "Both", Type: todo.ViewNumber, Sources: []todo.CollectionID{home.ID, work.ID},
			Filter: todo.Filter{Conditions: []todo.Condition{
				{Column: workEst.ID, Op: todo.OpGe, Number: 1},
				{Column: todo.TitleColumnID, Op: todo.OpContains, Text: "a"},
			}},
			Sorts:   []todo.Sort{{Column: workEst.ID}, {Column: todo.TitleColumnID}, {Column: homeEst.ID, Desc: true}},
			Columns: []todo.ColumnEntry{{Column: todo.DoneColumnID, Hidden: true}, {Column: workEst.ID, Hidden: true}, {Column: homeEst.ID}},
			Number:  todo.NumberSettings{Aggregate: todo.AggMax, Column: workEst.ID},
		})
		return svc, homeEst, workEst, v
	}

	t.Run("MoveToSurvivingMember", func(t *testing.T) {
		svc, homeEst, workEst, v := setup(t)
		if err := svc.DeleteColumn(t.Context(), workEst.ID); err != nil {
			t.Fatalf("DeleteColumn: %v", err)
		}
		v.Filter.Conditions[0].Column = homeEst.ID
		// The moved sort and entry come first; the later repeats go.
		v.Sorts = []todo.Sort{{Column: homeEst.ID}, {Column: todo.TitleColumnID}}
		v.Columns = []todo.ColumnEntry{{Column: todo.DoneColumnID, Hidden: true}, {Column: homeEst.ID, Hidden: true}}
		v.Number.Column = homeEst.ID
		if got, err := svc.GetView(t.Context(), v.ID); err != nil || !reflect.DeepEqual(got, v) {
			t.Errorf("GetView = %+v, %v;\nwant %+v", got, err, v)
		}
	})

	t.Run("GoWithLastMember", func(t *testing.T) {
		svc, homeEst, workEst, v := setup(t)
		if err := svc.DeleteColumns(t.Context(), []todo.ColumnID{workEst.ID, homeEst.ID}); err != nil {
			t.Fatalf("DeleteColumns: %v", err)
		}
		v.Filter.Conditions = v.Filter.Conditions[1:]
		v.Sorts = []todo.Sort{{Column: todo.TitleColumnID}}
		v.Columns = []todo.ColumnEntry{{Column: todo.DoneColumnID, Hidden: true}}
		v.Number.Column = 0
		if got, err := svc.GetView(t.Context(), v.ID); err != nil || !reflect.DeepEqual(got, v) {
			t.Errorf("GetView = %+v, %v;\nwant %+v", got, err, v)
		}
	})
}
