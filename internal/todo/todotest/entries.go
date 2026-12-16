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

	t.Run("Widths", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		notes := mustAddColumn(t, svc, home.ID, "Notes", todo.TypeText)
		est := mustAddColumn(t, svc, home.ID, "Est", todo.TypeNumber)

		// Widths are kept, Title's included; Title's entry places
		// nothing.
		entries := []todo.ColumnEntry{
			{Column: todo.TitleColumnID, Width: 40},
			{Column: est.ID, Width: todo.MinColumnWidth},
			{Column: notes.ID, Width: 120},
		}
		v, err := svc.SaveView(t.Context(), todo.View{Name: "Home", Type: todo.ViewTable, Collection: home.ID, Columns: entries})
		if err != nil {
			t.Fatalf("SaveView: %v", err)
		}
		if got, err := svc.GetView(t.Context(), v.ID); err != nil || !reflect.DeepEqual(got.Columns, entries) {
			t.Errorf("GetView entries = %+v, %v; want %+v", got.Columns, err, entries)
		}
		r := mustQuery(t, svc, v.ID)
		if r.View.Width(todo.TitleColumnID) != 40 || r.View.Width(notes.ID) != 120 {
			t.Errorf("QueryView view entries = %+v, want the widths", r.View.Columns)
		}
		if r.Columns[0].ID != est.ID || r.Columns[1].ID != notes.ID {
			t.Errorf("QueryView columns = %+v, want Est then Notes", r.Columns)
		}

		// Two views of one collection keep their own widths.
		other := mustSaveView(t, svc, todo.View{Name: "Other", Type: todo.ViewTable, Collection: home.ID})
		if got := mustQuery(t, svc, other.ID).View.Width(notes.ID); got != 0 {
			t.Errorf("another view's Notes width = %d, want 0 (automatic)", got)
		}

		// Deleting a column drops its entry, width and all.
		if err := svc.DeleteColumn(t.Context(), notes.ID); err != nil {
			t.Fatal(err)
		}
		got, err := svc.GetView(t.Context(), v.ID)
		if want := entries[:2]; err != nil || !reflect.DeepEqual(got.Columns, want) {
			t.Errorf("after deleting Notes, entries = %+v, %v; want %+v", got.Columns, err, want)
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
			{"HiddenTitle", todo.ColumnEntry{Column: todo.TitleColumnID, Hidden: true}},
			{"NegativeWidth", todo.ColumnEntry{Column: mustDone(t, svc, home.ID).ID, Width: -1}},
			{"NarrowWidth", todo.ColumnEntry{Column: mustDone(t, svc, home.ID).ID, Width: todo.MinColumnWidth - 1}},
		}
		for _, tt := range tests {
			v := todo.View{Name: "X", Type: todo.ViewTable, Collection: home.ID, Columns: []todo.ColumnEntry{tt.entry}}
			if _, err := svc.SaveView(t.Context(), v); !errors.Is(err, todo.ErrInvalid) {
				t.Errorf("SaveView with entry %s: error = %v, want ErrInvalid", tt.name, err)
			}
		}
	})
}
