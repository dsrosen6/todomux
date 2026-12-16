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
