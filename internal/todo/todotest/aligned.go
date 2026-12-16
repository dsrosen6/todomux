package todotest

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
)

// testAligned covers changes to an aligned column as a whole: the
// all-or-nothing AddAlignedColumn, UpdateColumns and DeleteColumns, and
// what QueryView says about a multi-source view.
func testAligned(t *testing.T, newService func(t *testing.T) todo.Service) {
	// setup returns a service holding the collections Home and Work and a
	// Table view of both.
	setup := func(t *testing.T) (todo.Service, todo.Collection, todo.Collection, todo.View) {
		t.Helper()
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		work := mustCreateCollection(t, svc, "Work")
		v := mustSaveView(t, svc, todo.View{Name: "All", Type: todo.ViewTable, Sources: []todo.CollectionID{home.ID, work.ID}})
		return svc, home, work, v
	}

	t.Run("AddToAllSources", func(t *testing.T) {
		svc, home, work, v := setup(t)
		added, err := svc.AddAlignedColumn(t.Context(), todo.Column{ID: 99, Name: " Due ", Type: todo.TypeDate, HasTime: true},
			[]todo.CollectionID{home.ID, work.ID})
		if err != nil {
			t.Fatalf("AddAlignedColumn: %v", err)
		}
		if len(added) != 2 {
			t.Fatalf("AddAlignedColumn added %d columns, want 2", len(added))
		}
		for i, coll := range []todo.CollectionID{home.ID, work.ID} {
			want := todo.Column{ID: added[i].ID, CollectionID: coll, Name: "Due", Type: todo.TypeDate, HasTime: true}
			if added[i].ID == 0 || added[i].ID == 99 || !reflect.DeepEqual(added[i], want) {
				t.Errorf("added[%d] = %+v, want %+v with a new ID", i, added[i], want)
			}
		}
		want := []todo.ViewColumn{{Name: "Due", Type: todo.TypeDate, Members: added}}
		if cols := mustQuery(t, svc, v.ID).Columns; !reflect.DeepEqual(cols, want) {
			t.Errorf("QueryView columns = %+v, want %+v", cols, want)
		}
	})

	t.Run("AddSkipsSourcesThatHaveIt", func(t *testing.T) {
		svc, home, work, v := setup(t)
		homeEst := mustAddColumn(t, svc, home.ID, "Est", todo.TypeNumber)
		added, err := svc.AddAlignedColumn(t.Context(), todo.Column{Name: "est", Type: todo.TypeNumber}, []todo.CollectionID{home.ID, work.ID})
		if err != nil {
			t.Fatalf("AddAlignedColumn: %v", err)
		}
		if len(added) != 1 || added[0].CollectionID != work.ID {
			t.Fatalf("AddAlignedColumn = %+v, want one column in Work", added)
		}
		want := []todo.ViewColumn{{Name: "Est", Type: todo.TypeNumber, Members: []todo.Column{homeEst, added[0]}}}
		if cols := mustQuery(t, svc, v.ID).Columns; !reflect.DeepEqual(cols, want) {
			t.Errorf("QueryView columns = %+v, want %+v", cols, want)
		}

		// Now every source has it.
		_, err = svc.AddAlignedColumn(t.Context(), todo.Column{Name: "EST", Type: todo.TypeNumber}, []todo.CollectionID{home.ID, work.ID})
		if !errors.Is(err, todo.ErrConflict) {
			t.Errorf("AddAlignedColumn when every source has it: error = %v, want ErrConflict", err)
		}
	})

	t.Run("AddFailsOnTypeClash", func(t *testing.T) {
		svc, home, work, v := setup(t)
		workDue := mustAddColumn(t, svc, work.ID, "Due", todo.TypeText)
		_, err := svc.AddAlignedColumn(t.Context(), todo.Column{Name: "due", Type: todo.TypeDate}, []todo.CollectionID{home.ID, work.ID})
		if !errors.Is(err, todo.ErrConflict) || !strings.Contains(err.Error(), "Work") {
			t.Fatalf("AddAlignedColumn with a type clash: error = %v, want ErrConflict naming Work", err)
		}
		// Nothing was added, not even to Home.
		want := []todo.ViewColumn{{Name: "Due", Type: todo.TypeText, Members: []todo.Column{workDue}}}
		if cols := mustQuery(t, svc, v.ID).Columns; !reflect.DeepEqual(cols, want) {
			t.Errorf("after a failed add, columns = %+v, want %+v", cols, want)
		}
	})

	t.Run("AddRejects", func(t *testing.T) {
		svc, home, _, _ := setup(t)
		tests := []struct {
			name        string
			col         todo.Column
			collections []todo.CollectionID
			want        error
		}{
			{"NoCollections", todo.Column{Name: "X", Type: todo.TypeText}, nil, todo.ErrInvalid},
			{"Reserved", todo.Column{Name: "done", Type: todo.TypeCheckbox}, []todo.CollectionID{home.ID}, todo.ErrInvalid},
			{"UnknownType", todo.Column{Name: "X", Type: "money"}, []todo.CollectionID{home.ID}, todo.ErrInvalid},
			{"MissingCollection", todo.Column{Name: "X", Type: todo.TypeText}, []todo.CollectionID{home.ID, 999}, todo.ErrNotFound},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if _, err := svc.AddAlignedColumn(t.Context(), tt.col, tt.collections); !errors.Is(err, tt.want) {
					t.Errorf("AddAlignedColumn error = %v, want %v", err, tt.want)
				}
			})
		}
		if r := mustQuery(t, svc, mustListViews(t, svc)[0].ID); len(r.Columns) != 0 {
			t.Errorf("after rejected adds, columns = %+v, want none", r.Columns)
		}
	})

	t.Run("RenameAllOrNothing", func(t *testing.T) {
		svc, home, work, v := setup(t)
		homeDue := mustAddColumn(t, svc, home.ID, "Due", todo.TypeDate)
		workDue := mustAddColumn(t, svc, work.ID, "due", todo.TypeDate)
		workDeadline := mustAddColumn(t, svc, work.ID, "Deadline", todo.TypeText)
		before := mustQuery(t, svc, v.ID).Columns

		// Work already has a Deadline: nothing is renamed, and the error
		// names Work.
		homeDue.Name, workDue.Name = "Deadline", "Deadline"
		_, err := svc.UpdateColumns(t.Context(), []todo.Column{homeDue, workDue})
		if !errors.Is(err, todo.ErrConflict) || !strings.Contains(err.Error(), "Work") {
			t.Fatalf("UpdateColumns with a clash: error = %v, want ErrConflict naming Work", err)
		}
		if after := mustQuery(t, svc, v.ID).Columns; !reflect.DeepEqual(after, before) {
			t.Errorf("after a failed rename, columns = %+v, want %+v", after, before)
		}

		if err := svc.DeleteColumn(t.Context(), workDeadline.ID); err != nil {
			t.Fatalf("DeleteColumn: %v", err)
		}
		got, err := svc.UpdateColumns(t.Context(), []todo.Column{homeDue, workDue})
		if err != nil {
			t.Fatalf("UpdateColumns: %v", err)
		}
		if want := []todo.Column{homeDue, workDue}; !reflect.DeepEqual(got, want) {
			t.Errorf("UpdateColumns = %+v, want %+v", got, want)
		}
		want := []todo.ViewColumn{{Name: "Deadline", Type: todo.TypeDate, Members: []todo.Column{homeDue, workDue}}}
		if cols := mustQuery(t, svc, v.ID).Columns; !reflect.DeepEqual(cols, want) {
			t.Errorf("after rename, columns = %+v, want %+v", cols, want)
		}
	})

	t.Run("UpdateRollsBackValueChanges", func(t *testing.T) {
		svc, home, work, v := setup(t)
		homeDue := mustAddColumnWith(t, svc, todo.Column{CollectionID: home.ID, Name: "Due", Type: todo.TypeDate, HasTime: true})
		workDue := mustAddColumnWith(t, svc, todo.Column{CollectionID: work.ID, Name: "Due", Type: todo.TypeDate, HasTime: true})
		at := todo.NewDateTime(2026, 12, 15, 14, 30)
		mustCreateTaskWith(t, svc, todo.Task{CollectionID: home.ID, Title: "Call", Values: map[todo.ColumnID]todo.Value{homeDue.ID: at}})

		// The second change fails (a type change), so the first one's
		// cut times are rolled back with it.
		homeDue.HasTime = false
		workDue.Type = todo.TypeText
		if _, err := svc.UpdateColumns(t.Context(), []todo.Column{homeDue, workDue}); !errors.Is(err, todo.ErrInvalid) {
			t.Fatalf("UpdateColumns with a type change: error = %v, want ErrInvalid", err)
		}
		r := mustQuery(t, svc, v.ID)
		if got := r.Tasks[0].Values[homeDue.ID]; !reflect.DeepEqual(got, at) {
			t.Errorf("after a failed update, due = %v, want %v", got, at)
		}
		if !r.Columns[0].Members[0].HasTime {
			t.Error("after a failed update, Home's Due lost its time of day")
		}
	})

	t.Run("DeleteAllOrNothing", func(t *testing.T) {
		svc, home, work, v := setup(t)
		homeDue := mustAddColumn(t, svc, home.ID, "Due", todo.TypeText)
		workDue := mustAddColumn(t, svc, work.ID, "Due", todo.TypeText)
		mustCreateTaskWith(t, svc, todo.Task{CollectionID: work.ID, Title: "Ship", Values: map[todo.ColumnID]todo.Value{workDue.ID: todo.Text("Fri")}})

		if err := svc.DeleteColumns(t.Context(), []todo.ColumnID{homeDue.ID, 999}); !errors.Is(err, todo.ErrNotFound) {
			t.Fatalf("DeleteColumns with a missing column: error = %v, want ErrNotFound", err)
		}
		if cols := mustQuery(t, svc, v.ID).Columns; len(cols) != 1 || len(cols[0].Members) != 2 {
			t.Fatalf("after a failed delete, columns = %+v, want Due in both sources", cols)
		}

		if err := svc.DeleteColumns(t.Context(), []todo.ColumnID{homeDue.ID, workDue.ID}); err != nil {
			t.Fatalf("DeleteColumns: %v", err)
		}
		r := mustQuery(t, svc, v.ID)
		if len(r.Columns) != 0 {
			t.Errorf("after DeleteColumns, columns = %+v, want none", r.Columns)
		}
		if r.Tasks[0].Values != nil {
			t.Errorf("after DeleteColumns, values = %v, want none", r.Tasks[0].Values)
		}
	})

	t.Run("FiltersFollowAlignedChanges", func(t *testing.T) {
		svc, home, work, v := setup(t)
		homePrio := mustAddColumnWith(t, svc, todo.Column{CollectionID: home.ID, Name: "Prio", Type: todo.TypeSelect, Options: []todo.Option{{Label: "Low"}}})
		workPrio := mustAddColumnWith(t, svc, todo.Column{CollectionID: work.ID, Name: "Prio", Type: todo.TypeSelect, Options: []todo.Option{{Label: "low"}}})
		v.Filter = todo.Filter{Conditions: []todo.Condition{{Column: homePrio.ID, Op: todo.OpAnyOf, Labels: []string{"Low"}}}}
		v = mustSaveView(t, svc, v)

		// Renaming the option in every member renames it in the filter.
		homePrio.Options[0].Label, workPrio.Options[0].Label = "Minor", "Minor"
		if _, err := svc.UpdateColumns(t.Context(), []todo.Column{homePrio, workPrio}); err != nil {
			t.Fatalf("UpdateColumns: %v", err)
		}
		got := mustListViews(t, svc)[0].Filter.Conditions
		if len(got) != 1 || !reflect.DeepEqual(got[0].Labels, []string{"Minor"}) {
			t.Errorf("after an aligned option rename, conditions = %+v, want labels [Minor]", got)
		}

		// Deleting every member drops the condition.
		if err := svc.DeleteColumns(t.Context(), []todo.ColumnID{homePrio.ID, workPrio.ID}); err != nil {
			t.Fatalf("DeleteColumns: %v", err)
		}
		if got := mustListViews(t, svc)[0].Filter.Conditions; len(got) != 0 {
			t.Errorf("after deleting the aligned column, conditions = %+v, want none", got)
		}
	})

	t.Run("QuerySourcesAndCollectionColumn", func(t *testing.T) {
		svc, home, work, v := setup(t)
		mustCreateTask(t, svc, work.ID, "Ship")
		due := mustAddColumn(t, svc, home.ID, "Due", todo.TypeText)
		r := mustQuery(t, svc, v.ID)
		names := func(cs []todo.Collection) []string {
			var out []string
			for _, c := range cs {
				out = append(out, c.Name)
			}
			return out
		}
		if got := names(r.Sources); !reflect.DeepEqual(got, []string{"Home", "Work"}) {
			t.Errorf("Sources = %v, want [Home Work]", got)
		}
		// With no entry, the Collection column comes first.
		if want := (&todo.CollectionPlace{}); !reflect.DeepEqual(r.Collection, want) {
			t.Errorf("Collection = %+v, want %+v", r.Collection, want)
		}

		// Its entry places and hides it.
		v.Columns = []todo.ColumnEntry{{Column: due.ID}, {Column: todo.CollectionColumnID, Hidden: true}}
		v = mustSaveView(t, svc, v)
		if r := mustQuery(t, svc, v.ID); !reflect.DeepEqual(r.Collection, &todo.CollectionPlace{At: 1, Hidden: true}) {
			t.Errorf("Collection = %+v, want At 1, hidden", r.Collection)
		}

		// A single-source view has none.
		v.Sources = []todo.CollectionID{work.ID}
		v = mustSaveView(t, svc, v)
		r = mustQuery(t, svc, v.ID)
		if r.Collection != nil {
			t.Errorf("single-source Collection = %+v, want nil", r.Collection)
		}
		if got := names(r.Sources); !reflect.DeepEqual(got, []string{"Work"}) {
			t.Errorf("single-source Sources = %v, want [Work]", got)
		}
	})
}
