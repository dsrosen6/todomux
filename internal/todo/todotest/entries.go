package todotest

import (
	"errors"
	"reflect"
	"slices"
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

	t.Run("Wraps", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		notes := mustAddColumn(t, svc, home.ID, "Notes", todo.TypeText)
		tags := mustAddColumnWith(t, svc, todo.Column{CollectionID: home.ID, Name: "Tags", Type: todo.TypeMultiSelect,
			Options: []todo.Option{{Label: "a"}}})
		est := mustAddColumn(t, svc, home.ID, "Est", todo.TypeNumber)

		// Off, full or up to N lines, per column, Title's included and
		// alongside a width.
		entries := []todo.ColumnEntry{
			{Column: todo.TitleColumnID, Wrap: todo.WrapFull},
			{Column: notes.ID, Width: 30, Wrap: todo.MaxWrapLines},
			{Column: tags.ID, Wrap: todo.MinWrapLines},
			{Column: est.ID},
		}
		v, err := svc.SaveView(t.Context(), todo.View{Name: "Home", Type: todo.ViewTable, Collection: home.ID, Columns: entries})
		if err != nil {
			t.Fatalf("SaveView: %v", err)
		}
		if got := mustGetView(t, svc, v.ID); !reflect.DeepEqual(got.Columns, entries) {
			t.Errorf("GetView entries = %+v, want %+v", got.Columns, entries)
		}
		r := mustQuery(t, svc, v.ID)
		if r.View.Wrap(todo.TitleColumnID) != todo.WrapFull || r.View.Wrap(notes.ID) != todo.MaxWrapLines || r.View.Wrap(est.ID) != todo.WrapOff {
			t.Errorf("QueryView view entries = %+v, want the wraps", r.View.Columns)
		}
		if dup, err := svc.DuplicateView(t.Context(), v.ID); err != nil || !reflect.DeepEqual(dup.Columns, entries) {
			t.Errorf("DuplicateView entries = %+v, %v; want %+v", dup.Columns, err, entries)
		}
		// Another view of the collection wraps nothing.
		other := mustSaveView(t, svc, todo.View{Name: "Other", Type: todo.ViewChecklist, Collection: home.ID})
		if got := other.Wrap(todo.TitleColumnID); got != todo.WrapOff {
			t.Errorf("a new view's Title wrap = %v, want Off", got)
		}

		// Out of range, or on a column whose type doesn't wrap: Number,
		// Created and Updated.
		for _, e := range []todo.ColumnEntry{
			{Column: notes.ID, Wrap: 1},
			{Column: notes.ID, Wrap: todo.MaxWrapLines + 1},
			{Column: notes.ID, Wrap: -2},
			{Column: est.ID, Wrap: todo.WrapFull},
			{Column: todo.CreatedColumnID, Wrap: 3},
			{Column: todo.UpdatedColumnID, Wrap: todo.WrapFull},
		} {
			bad := v
			bad.Columns = []todo.ColumnEntry{e}
			if _, err := svc.SaveView(t.Context(), bad); !errors.Is(err, todo.ErrInvalid) {
				t.Errorf("SaveView with entry %+v: error = %v, want ErrInvalid", e, err)
			}
		}

		// Retyping to a type that wraps keeps the wrap; to one that
		// doesn't turns it off, keeping the entry's place and width.
		if _, err := svc.ChangeColumnType(t.Context(), todo.Column{ID: tags.ID, Type: todo.TypeText}); err != nil {
			t.Fatal(err)
		}
		if got := mustGetView(t, svc, v.ID).Wrap(tags.ID); got != todo.MinWrapLines {
			t.Errorf("after retyping Tags to Text, its wrap = %v, want %v", got, todo.Wrap(todo.MinWrapLines))
		}
		if _, err := svc.ChangeColumnType(t.Context(), todo.Column{ID: notes.ID, Type: todo.TypeNumber}); err != nil {
			t.Fatal(err)
		}
		want := slices.Clone(entries)
		want[1].Wrap = todo.WrapOff
		if got := mustGetView(t, svc, v.ID); !reflect.DeepEqual(got.Columns, want) {
			t.Errorf("after retyping Notes to Number, entries = %+v, want %+v", got.Columns, want)
		}
	})

	t.Run("Pin", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		doneCol := mustDone(t, svc, home.ID)
		notes := mustAddColumn(t, svc, home.ID, "Notes", todo.TypeText)
		est := mustAddColumn(t, svc, home.ID, "Est", todo.TypeNumber)
		owner := mustAddColumn(t, svc, home.ID, "Owner", todo.TypeText)

		// A new view pins nothing.
		v := mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewTable, Collection: home.ID})
		if r := mustQuery(t, svc, v.ID); r.View.Pin != 0 || r.View.Pinned(r.Columns, todo.TitleColumnID) {
			t.Errorf("new view pin = %d, want 0 and nothing pinned", r.View.Pin)
		}

		// Pinning Est pins the run up to it: Title, Done, Notes and Est,
		// hidden Notes included; Owner and the rest scroll.
		v.Columns = []todo.ColumnEntry{{Column: doneCol.ID}, {Column: notes.ID, Hidden: true}, {Column: est.ID}, {Column: owner.ID}}
		v.Pin = est.ID
		v = mustSaveView(t, svc, v)
		if got, err := svc.GetView(t.Context(), v.ID); err != nil || got.Pin != est.ID {
			t.Errorf("GetView pin = %d, %v; want Est (%d)", got.Pin, err, est.ID)
		}
		r := mustQuery(t, svc, v.ID)
		for _, c := range []todo.ColumnID{todo.TitleColumnID, doneCol.ID, notes.ID, est.ID, owner.ID, todo.CreatedColumnID} {
			want := c != owner.ID && c != todo.CreatedColumnID
			if got := r.View.Pinned(r.Columns, c); got != want {
				t.Errorf("Pinned(%d) = %v, want %v", c, got, want)
			}
		}
		if dup, err := svc.DuplicateView(t.Context(), v.ID); err != nil || dup.Pin != est.ID {
			t.Errorf("DuplicateView pin = %d, %v; want Est", dup.Pin, err)
		}

		// Changing the pinned column's type keeps the pin.
		if _, err := svc.ChangeColumnType(t.Context(), todo.Column{ID: est.ID, Type: todo.TypeText}); err != nil {
			t.Fatal(err)
		}
		if got := mustGetView(t, svc, v.ID).Pin; got != est.ID {
			t.Errorf("after retyping Est, pin = %d, want Est (%d)", got, est.ID)
		}

		// Deleting it moves the pin back to the column before it, hidden
		// or not, and then to Title.
		if err := svc.DeleteColumn(t.Context(), est.ID); err != nil {
			t.Fatal(err)
		}
		if got := mustGetView(t, svc, v.ID).Pin; got != notes.ID {
			t.Errorf("after deleting Est, pin = %d, want Notes (%d)", got, notes.ID)
		}
		for _, id := range []todo.ColumnID{notes.ID, doneCol.ID} {
			if err := svc.DeleteColumn(t.Context(), id); err != nil {
				t.Fatal(err)
			}
		}
		if got := mustGetView(t, svc, v.ID).Pin; got != todo.TitleColumnID {
			t.Errorf("after deleting every column before it, pin = %d, want Title", got)
		}

		// Unpinning clears it.
		v = mustGetView(t, svc, v.ID)
		v.Pin = 0
		if got := mustSaveView(t, svc, v); got.Pin != 0 {
			t.Errorf("unpinned view pin = %d, want 0", got.Pin)
		}

		// A pin on a column of another collection moves back, like any
		// stray reference.
		work := mustCreateCollection(t, svc, "Work")
		v.Pin = mustDone(t, svc, work.ID).ID
		if got := mustSaveView(t, svc, v); got.Pin != owner.ID {
			t.Errorf("pin on another collection's column = %d, want Owner (%d), the last entry", got.Pin, owner.ID)
		}

		// Unknown built-in IDs are refused.
		for _, pin := range []todo.ColumnID{-1, -99} {
			v.Pin = pin
			if _, err := svc.SaveView(t.Context(), v); !errors.Is(err, todo.ErrInvalid) {
				t.Errorf("SaveView pinning %d: error = %v, want ErrInvalid", pin, err)
			}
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
