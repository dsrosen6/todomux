package local

import (
	"reflect"
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
)

func TestAlign(t *testing.T) {
	const home, work = todo.CollectionID(1), todo.CollectionID(2)
	col := func(id todo.ColumnID, coll todo.CollectionID, name string, typ todo.ColumnType) todo.Column {
		return todo.Column{ID: id, CollectionID: coll, Name: name, Type: typ}
	}
	homeNotes := col(1, home, "Notes", todo.TypeText)
	homeEst := col(2, home, "Est", todo.TypeNumber)
	workEst := col(3, work, "est", todo.TypeNumber)
	workNotes := col(4, work, "Notes", todo.TypeNumber) // same name, other type
	workOwner := col(5, work, "Owner", todo.TypeText)

	tests := []struct {
		name    string
		sources []todo.CollectionID
		columns []todo.Column
		want    []todo.ViewColumn
	}{
		{"None", []todo.CollectionID{home}, nil, nil},
		{
			"OneSource",
			[]todo.CollectionID{home},
			[]todo.Column{homeNotes, homeEst},
			[]todo.ViewColumn{
				{Name: "Notes", Type: todo.TypeText, Members: []todo.Column{homeNotes}},
				{Name: "Est", Type: todo.TypeNumber, Members: []todo.Column{homeEst}},
			},
		},
		{
			"TwoSources",
			[]todo.CollectionID{work, home},
			[]todo.Column{homeNotes, homeEst, workEst, workNotes, workOwner},
			[]todo.ViewColumn{
				{Name: "est", Type: todo.TypeNumber, Members: []todo.Column{workEst, homeEst}},
				{Name: "Notes", Type: todo.TypeNumber, Members: []todo.Column{workNotes}},
				{Name: "Owner", Type: todo.TypeText, Members: []todo.Column{workOwner}},
				{Name: "Notes", Type: todo.TypeText, Members: []todo.Column{homeNotes}},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := align(tt.sources, tt.columns); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("align = %+v, want %+v", got, tt.want)
			}
		})
	}
}
