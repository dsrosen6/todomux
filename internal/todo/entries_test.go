package todo_test

import (
	"reflect"
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
)

func TestViewArrange(t *testing.T) {
	a := todo.ViewColumn{Column: todo.Column{ID: 1, Name: "A"}}
	b := todo.ViewColumn{Column: todo.Column{ID: 2, Name: "B"}, Hidden: true}
	v := todo.View{Columns: []todo.ColumnEntry{
		{Column: 5, Hidden: true},
		{Column: 1, Width: 7, Wrap: todo.WrapFull},
		{Column: 99},
	}}
	got := v.Arrange([]todo.ViewColumn{b, a})
	want := []todo.ColumnEntry{
		{Column: 2, Hidden: true},
		{Column: 1, Width: 7, Wrap: todo.WrapFull},
		{Column: 5, Hidden: true},
		{Column: 99},
	}
	if !reflect.DeepEqual(got.Columns, want) {
		t.Errorf("Arrange = %+v, want %+v", got.Columns, want)
	}
	if len(v.Columns) != 3 || v.Columns[0].Column != 5 {
		t.Errorf("Arrange changed the original view's entries: %+v", v.Columns)
	}
}

func TestViewWrap(t *testing.T) {
	var v todo.View
	const notes todo.ColumnID = 5
	if got := v.WithWrap(notes, todo.WrapOff); len(got.Columns) != 0 {
		t.Errorf("WithWrap(off) on an unlisted column = %+v, want no entry", got.Columns)
	}
	wrapped := v.WithWrap(notes, 3).WithWrap(todo.TitleColumnID, todo.WrapFull)
	if wrapped.Wrap(notes) != 3 || wrapped.Wrap(todo.TitleColumnID) != todo.WrapFull || v.Wrap(notes) != todo.WrapOff {
		t.Errorf("WithWrap: entries %+v, original %+v", wrapped.Columns, v.Columns)
	}
	// Title's entry goes once it sets neither a width nor a wrap; a
	// custom column's stays, keeping its place.
	sized := wrapped.WithWidth(todo.TitleColumnID, 30).WithWrap(todo.TitleColumnID, todo.WrapOff)
	if sized.Width(todo.TitleColumnID) != 30 || len(sized.Columns) != 2 {
		t.Errorf("Title unwrapped with a width: entries %+v, want its width kept", sized.Columns)
	}
	off := sized.WithWidth(todo.TitleColumnID, 0).WithWrap(notes, todo.WrapOff)
	want := []todo.ColumnEntry{{Column: notes}}
	if !reflect.DeepEqual(off.Columns, want) {
		t.Errorf("everything off: entries %+v, want %+v", off.Columns, want)
	}
}

func TestWrap(t *testing.T) {
	tests := []struct {
		w     todo.Wrap
		valid bool
		lines int
		s     string
	}{
		{todo.WrapOff, true, 1, "Off"},
		{todo.WrapFull, true, 0, "Full"},
		{2, true, 2, "Up to 2 lines"},
		{20, true, 20, "Up to 20 lines"},
		{1, false, 1, "Up to 1 lines"},
		{21, false, 21, "Up to 21 lines"},
		{-2, false, 1, "Up to -2 lines"},
	}
	for _, tt := range tests {
		if tt.w.Valid() != tt.valid || tt.w.Lines() != tt.lines || tt.w.String() != tt.s {
			t.Errorf("Wrap(%d): Valid %v, Lines %d, String %q; want %v, %d, %q",
				tt.w, tt.w.Valid(), tt.w.Lines(), tt.w.String(), tt.valid, tt.lines, tt.s)
		}
	}
}

func TestViewHidden(t *testing.T) {
	var v todo.View
	const done todo.ColumnID = 5
	if v.Hidden(done) {
		t.Error("column hidden with no entries")
	}
	hidden := v.WithHidden(done, true)
	if !hidden.Hidden(done) || v.Hidden(done) {
		t.Errorf("WithHidden(5, true): Hidden = %v, original %v; want true, false", hidden.Hidden(done), v.Hidden(done))
	}
	if shown := hidden.WithHidden(done, false); shown.Hidden(done) || len(shown.Columns) != 1 {
		t.Errorf("WithHidden(5, false) = %+v, want one shown entry", shown.Columns)
	}
}

func TestViewDropRefs(t *testing.T) {
	v := todo.View{
		Collection: 1,
		Filter: todo.Filter{Conditions: []todo.Condition{
			{Column: todo.TitleColumnID, Op: todo.OpContains, Text: "a"},
			{Column: 7, Op: todo.OpEmpty},
			{Group: &todo.Filter{Conditions: []todo.Condition{
				{Column: 7, Op: todo.OpEmpty},
				{Column: 3, Op: todo.OpEmpty},
			}}},
		}},
		Sorts:   []todo.Sort{{Column: 7}, {Column: todo.TitleColumnID}, {Column: 3}},
		Columns: []todo.ColumnEntry{{Column: 7}, {Column: 3, Hidden: true}},
		Pin:     7,
		Number:  todo.NumberSettings{Aggregate: todo.AggSum, Column: 7},
		Check:   todo.Check{Column: 7},
	}
	got, n := v.DropRefs(todo.Strays([]todo.Column{{ID: 3, CollectionID: 1}}))
	want := todo.View{
		Collection: 1,
		Filter: todo.Filter{Conditions: []todo.Condition{
			{Column: todo.TitleColumnID, Op: todo.OpContains, Text: "a"},
			{Group: &todo.Filter{Conditions: []todo.Condition{{Column: 3, Op: todo.OpEmpty}}}},
		}},
		Sorts:   []todo.Sort{{Column: todo.TitleColumnID}, {Column: 3}},
		Columns: []todo.ColumnEntry{{Column: 3, Hidden: true}},
		// Nothing before 7 stays: the pin moves back to Title.
		Pin:    todo.TitleColumnID,
		Number: todo.NumberSettings{Aggregate: todo.AggSum},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("DropRefs =\n %+v\nwant\n %+v", got, want)
	}
	if n != 7 {
		t.Errorf("DropRefs dropped %d references, want 7", n)
	}
	if _, n := got.DropRefs(todo.Strays([]todo.Column{{ID: 3}})); n != 0 {
		t.Errorf("DropRefs on a clean view dropped %d, want 0", n)
	}
}

func TestViewWidth(t *testing.T) {
	v := todo.View{Columns: []todo.ColumnEntry{{Column: 1, Hidden: true}}}
	tests := []struct {
		name string
		id   todo.ColumnID
		w    int
		want []todo.ColumnEntry
	}{
		{"Listed", 1, 9, []todo.ColumnEntry{{Column: 1, Hidden: true, Width: 9}}},
		{"ListedAutomatic", 1, 0, []todo.ColumnEntry{{Column: 1, Hidden: true}}},
		{"Unlisted", 2, 9, []todo.ColumnEntry{{Column: 1, Hidden: true}, {Column: 2, Width: 9}}},
		{"UnlistedAutomatic", 2, 0, []todo.ColumnEntry{{Column: 1, Hidden: true}}},
		// Created and Updated are hidden until an entry shows them.
		{"UnlistedStamp", todo.CreatedColumnID, 9, []todo.ColumnEntry{{Column: 1, Hidden: true}, {Column: todo.CreatedColumnID, Hidden: true, Width: 9}}},
		{"Title", todo.TitleColumnID, 9, []todo.ColumnEntry{{Column: 1, Hidden: true}, {Column: todo.TitleColumnID, Width: 9}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := v.WithWidth(tt.id, tt.w)
			if !reflect.DeepEqual(got.Columns, tt.want) {
				t.Errorf("WithWidth = %+v, want %+v", got.Columns, tt.want)
			}
			if got.Width(tt.id) != tt.w {
				t.Errorf("Width = %d, want %d", got.Width(tt.id), tt.w)
			}
		})
	}
	// An automatic Title has no entry.
	titled := v.WithWidth(todo.TitleColumnID, 9).WithWidth(todo.TitleColumnID, 0)
	if !reflect.DeepEqual(titled.Columns, v.Columns) {
		t.Errorf("Title back to automatic: entries = %+v, want %+v", titled.Columns, v.Columns)
	}
	if len(v.Columns) != 1 || v.Columns[0].Width != 0 {
		t.Errorf("WithWidth changed the original view's entries: %+v", v.Columns)
	}
}
