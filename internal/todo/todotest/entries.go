package todotest

import (
	"errors"
	"reflect"
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
)

func testColumnEntries(t *testing.T, newService func(t *testing.T) todo.Service) {
	t.Run("SavedAndApplied", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		work := mustCreateCollection(t, svc, "Work")
		notes := mustAddColumn(t, svc, home.ID, "Notes", todo.TypeText)
		est := mustAddColumn(t, svc, home.ID, "Est", todo.TypeNumber)
		workEst := mustAddColumn(t, svc, work.ID, "Est", todo.TypeNumber)
		owner := mustAddColumn(t, svc, work.ID, "Owner", todo.TypeText)

		entries := []todo.ColumnEntry{
			{Column: todo.DoneColumnID, Hidden: true},
			{Column: workEst.ID, Hidden: true},
			{Column: notes.ID},
			{Column: notes.ID, Hidden: true}, // a repeat: dropped
		}
		v, err := svc.SaveView(t.Context(), todo.View{Name: "Both", Type: todo.ViewTable, Sources: []todo.CollectionID{home.ID, work.ID}, Columns: entries})
		if err != nil {
			t.Fatalf("SaveView: %v", err)
		}
		wantEntries := entries[:3]
		if !reflect.DeepEqual(v.Columns, wantEntries) {
			t.Errorf("SaveView entries = %+v, want %+v (repeats dropped)", v.Columns, wantEntries)
		}
		if got, err := svc.GetView(t.Context(), v.ID); err != nil || !reflect.DeepEqual(got, v) {
			t.Errorf("GetView = %+v, %v; want %+v", got, err, v)
		}

		// Listed columns first, in order, an aligned one placed by its
		// first member listed; unlisted ones after, shown. Hidden columns
		// are still in the result.
		r := mustQuery(t, svc, v.ID)
		want := []todo.ViewColumn{
			{Name: "Est", Type: todo.TypeNumber, Members: []todo.Column{est, workEst}, Hidden: true},
			{Name: "Notes", Type: todo.TypeText, Members: []todo.Column{notes}},
			{Name: "Owner", Type: todo.TypeText, Members: []todo.Column{owner}},
		}
		if !reflect.DeepEqual(r.Columns, want) {
			t.Errorf("QueryView columns = %+v, want %+v", r.Columns, want)
		}
		if !r.View.Hidden(todo.DoneColumnID) {
			t.Error("Done not hidden in the result's view")
		}

		// A renamed column keeps its place.
		notes.Name = "Remarks"
		if _, err := svc.UpdateColumn(t.Context(), notes); err != nil {
			t.Fatal(err)
		}
		if got := mustQuery(t, svc, v.ID).Columns; got[1].Name != "Remarks" {
			t.Errorf("after rename, columns = %+v, want Remarks second", got)
		}

		dup, err := svc.DuplicateView(t.Context(), v.ID)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(dup.Columns, wantEntries) {
			t.Errorf("DuplicateView entries = %+v, want %+v", dup.Columns, wantEntries)
		}
	})

	t.Run("Rejects", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		tests := []struct {
			name  string
			entry todo.ColumnEntry
		}{
			{"ZeroID", todo.ColumnEntry{}},
			{"UnknownVirtualID", todo.ColumnEntry{Column: -99}},
			{"Width", todo.ColumnEntry{Column: todo.DoneColumnID, Width: 12}},
		}
		for _, tt := range tests {
			v := todo.View{Name: "X", Type: todo.ViewTable, Sources: []todo.CollectionID{home.ID}, Columns: []todo.ColumnEntry{tt.entry}}
			if _, err := svc.SaveView(t.Context(), v); !errors.Is(err, todo.ErrInvalid) {
				t.Errorf("SaveView with entry %s: error = %v, want ErrInvalid", tt.name, err)
			}
		}
	})
}
