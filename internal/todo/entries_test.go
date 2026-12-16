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
		{Column: 1, Width: 7},
		{Column: 99},
	}}
	got := v.Arrange([]todo.ViewColumn{b, a})
	want := []todo.ColumnEntry{
		{Column: 2, Hidden: true},
		{Column: 1, Width: 7},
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
		Number:  todo.NumberSettings{Aggregate: todo.AggSum},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("DropRefs =\n %+v\nwant\n %+v", got, want)
	}
	if n != 6 {
		t.Errorf("DropRefs dropped %d references, want 6", n)
	}
	if _, n := got.DropRefs(todo.Strays([]todo.Column{{ID: 3}})); n != 0 {
		t.Errorf("DropRefs on a clean view dropped %d, want 0", n)
	}
}
