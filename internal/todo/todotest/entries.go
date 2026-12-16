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
		notes := mustAddColumn(t, svc, home.ID, "Notes", todo.TypeText)
		est := mustAddColumn(t, svc, home.ID, "Est", todo.TypeNumber)
		owner := mustAddColumn(t, svc, home.ID, "Owner", todo.TypeText)
		doneCol := mustDone(t, svc, home.ID)

		entries := []todo.ColumnEntry{
			{Column: doneCol.ID, Hidden: true},
			{Column: est.ID, Hidden: true},
			{Column: notes.ID},
			{Column: notes.ID, Hidden: true}, // a repeat: dropped
		}
		v, err := svc.SaveView(t.Context(), todo.View{Name: "Home", Type: todo.ViewTable, Collection: home.ID, Columns: entries})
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

		// Listed columns first, in order; unlisted custom ones after,
		// shown, then Created and Updated, hidden. Hidden columns are
		// still in the result.
		r := mustQuery(t, svc, v.ID)
		want := withStamps(home,
			todo.ViewColumn{Column: doneCol, Hidden: true},
			todo.ViewColumn{Column: est, Hidden: true},
			todo.ViewColumn{Column: notes},
			todo.ViewColumn{Column: owner},
		)
		if !reflect.DeepEqual(r.Columns, want) {
			t.Errorf("QueryView columns = %+v, want %+v", r.Columns, want)
		}
		if !r.View.Hidden(doneCol.ID) {
			t.Error("Done not hidden in the result's view")
		}

		// A renamed column keeps its place.
		notes.Name = "Remarks"
		if _, err := svc.UpdateColumn(t.Context(), notes); err != nil {
			t.Fatal(err)
		}
		if got := mustQuery(t, svc, v.ID).Columns; got[2].Name != "Remarks" {
			t.Errorf("after rename, columns = %+v, want Remarks third", got)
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
			{"OldDoneID", todo.ColumnEntry{Column: -1}},
			{"Width", todo.ColumnEntry{Column: mustDone(t, svc, home.ID).ID, Width: 12}},
		}
		for _, tt := range tests {
			v := todo.View{Name: "X", Type: todo.ViewTable, Collection: home.ID, Columns: []todo.ColumnEntry{tt.entry}}
			if _, err := svc.SaveView(t.Context(), v); !errors.Is(err, todo.ErrInvalid) {
				t.Errorf("SaveView with entry %s: error = %v, want ErrInvalid", tt.name, err)
			}
		}
	})
}
