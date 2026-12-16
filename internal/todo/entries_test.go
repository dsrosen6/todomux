package todo_test

import (
	"reflect"
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
)

func TestViewArrange(t *testing.T) {
	a := todo.ViewColumn{Name: "A", Members: []todo.Column{{ID: 1}}}
	b := todo.ViewColumn{Name: "B", Members: []todo.Column{{ID: 2, CollectionID: 1}, {ID: 3, CollectionID: 2}}, Hidden: true}
	v := todo.View{Columns: []todo.ColumnEntry{
		{Column: todo.DoneColumnID, Hidden: true},
		{Column: 1, Width: 7},
		{Column: 99},
	}}
	got := v.Arrange([]todo.ViewColumn{b, a})
	want := []todo.ColumnEntry{
		{Column: 2, Hidden: true},
		{Column: 3, Hidden: true},
		{Column: 1, Width: 7},
		{Column: todo.DoneColumnID, Hidden: true},
		{Column: 99},
	}
	if !reflect.DeepEqual(got.Columns, want) {
		t.Errorf("Arrange = %+v, want %+v", got.Columns, want)
	}
	if len(v.Columns) != 3 || v.Columns[0].Column != todo.DoneColumnID {
		t.Errorf("Arrange changed the original view's entries: %+v", v.Columns)
	}
}

func TestViewHidden(t *testing.T) {
	var v todo.View
	if v.Hidden(todo.DoneColumnID) {
		t.Error("Done hidden with no entries")
	}
	hidden := v.WithHidden(todo.DoneColumnID, true)
	if !hidden.Hidden(todo.DoneColumnID) || v.Hidden(todo.DoneColumnID) {
		t.Errorf("WithHidden(Done, true): Hidden = %v, original %v; want true, false", hidden.Hidden(todo.DoneColumnID), v.Hidden(todo.DoneColumnID))
	}
	if shown := hidden.WithHidden(todo.DoneColumnID, false); shown.Hidden(todo.DoneColumnID) || len(shown.Columns) != 1 {
		t.Errorf("WithHidden(Done, false) = %+v, want one shown entry", shown.Columns)
	}
}

func TestViewResultLayout(t *testing.T) {
	a := todo.ViewColumn{Name: "A", Members: []todo.Column{{ID: 1, CollectionID: 1}}}
	b := todo.ViewColumn{Name: "B", Members: []todo.Column{{ID: 2, CollectionID: 2}}}
	r := todo.ViewResult{Columns: []todo.ViewColumn{a, b}}
	if got := r.Layout(); !reflect.DeepEqual(got, r.Columns) {
		t.Errorf("single-source Layout = %+v, want Columns", got)
	}

	r.Collection = &todo.CollectionPlace{At: 1, Hidden: true}
	got := r.Layout()
	if len(got) != 3 || !got[1].IsCollection() || !got[1].Hidden || got[1].Name != todo.CollectionColumn {
		t.Fatalf("Layout = %+v, want the hidden Collection column second", got)
	}
	if got[0].IsCollection() || got[2].IsCollection() {
		t.Errorf("Layout = %+v: only the second column is Collection", got)
	}

	// Arrange takes the layout back, the Collection column's place
	// included.
	v := todo.View{}.Arrange([]todo.ViewColumn{got[2], got[1], got[0]})
	want := []todo.ColumnEntry{{Column: 2}, {Column: todo.CollectionColumnID, Hidden: true}, {Column: 1}}
	if !reflect.DeepEqual(v.Columns, want) {
		t.Errorf("Arrange entries = %+v, want %+v", v.Columns, want)
	}
}
