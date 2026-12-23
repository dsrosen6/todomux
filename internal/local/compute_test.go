package local

import (
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/dsrosen6/todomux/internal/todo"
)

func TestArrange(t *testing.T) {
	col := func(id todo.ColumnID, name string) todo.Column {
		return todo.Column{ID: id, CollectionID: 1, Name: name, Type: todo.TypeText}
	}
	a, b, c := col(1, "A"), col(2, "B"), col(3, "C")
	columns := []todo.Column{a, b, c}
	vc := func(hidden bool, c todo.Column) todo.ViewColumn {
		return todo.ViewColumn{Column: c, Hidden: hidden}
	}

	tests := []struct {
		name    string
		entries []todo.ColumnEntry
		want    []todo.ViewColumn
	}{
		{"NoEntries", nil, []todo.ViewColumn{vc(false, a), vc(false, b), vc(false, c)}},
		{
			"Reordered",
			[]todo.ColumnEntry{{Column: 3}, {Column: 1}, {Column: 2}},
			[]todo.ViewColumn{vc(false, c), vc(false, a), vc(false, b)},
		},
		{
			"UnlistedGoLastShown",
			[]todo.ColumnEntry{{Column: 3, Hidden: true}},
			[]todo.ViewColumn{vc(true, c), vc(false, a), vc(false, b)},
		},
		{
			// Entries for columns that don't exist (such as the old
			// built-in Done's, -1) are ignored.
			"IgnoresOthers",
			[]todo.ColumnEntry{{Column: -1, Hidden: true}, {Column: 99}, {Column: 2}},
			[]todo.ViewColumn{vc(false, b), vc(false, a), vc(false, c)},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := todo.View{Collection: 1, Columns: tt.entries}
			got := computeView(v, columns, nil, time.Time{}, time.Monday).Columns
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("columns = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestComputeNumber(t *testing.T) {
	const home = todo.CollectionID(1)
	est := todo.Column{ID: 1, CollectionID: home, Name: "Est", Type: todo.TypeNumber}
	notes := todo.Column{ID: 3, CollectionID: home, Name: "Notes", Type: todo.TypeText}
	columns := []todo.Column{est, notes}
	task := func(values map[todo.ColumnID]todo.Value) todo.Task {
		return todo.Task{CollectionID: home, Values: values}
	}
	tasks := []todo.Task{
		task(map[todo.ColumnID]todo.Value{est.ID: todo.Number(2)}),
		task(nil), // no value: skipped
		task(map[todo.ColumnID]todo.Value{est.ID: todo.Number(4.5)}),
		task(map[todo.ColumnID]todo.Value{est.ID: todo.Number(-1)}),
	}
	noValues := []todo.Task{task(nil), task(nil)}

	tests := []struct {
		name     string
		settings todo.NumberSettings
		tasks    []todo.Task
		want     *float64
	}{
		{"CountDefault", todo.NumberSettings{}, tasks, new(4.0)},
		{"Count", todo.NumberSettings{Aggregate: todo.AggCount}, tasks, new(4.0)},
		{"CountEmpty", todo.NumberSettings{}, nil, new(0.0)},
		{"Sum", todo.NumberSettings{Aggregate: todo.AggSum, Column: est.ID}, tasks, new(5.5)},
		{"Avg", todo.NumberSettings{Aggregate: todo.AggAvg, Column: est.ID}, tasks, new(5.5 / 3)},
		{"Min", todo.NumberSettings{Aggregate: todo.AggMin, Column: est.ID}, tasks, new(-1.0)},
		{"Max", todo.NumberSettings{Aggregate: todo.AggMax, Column: est.ID}, tasks, new(4.5)},
		{"SumEmpty", todo.NumberSettings{Aggregate: todo.AggSum, Column: est.ID}, nil, new(0.0)},
		{"SumNoValues", todo.NumberSettings{Aggregate: todo.AggSum, Column: est.ID}, noValues, new(0.0)},
		{"AvgEmpty", todo.NumberSettings{Aggregate: todo.AggAvg, Column: est.ID}, nil, nil},
		{"MinNoValues", todo.NumberSettings{Aggregate: todo.AggMin, Column: est.ID}, noValues, nil},
		{"MaxNoValues", todo.NumberSettings{Aggregate: todo.AggMax, Column: est.ID}, noValues, nil},
		{"NoColumn", todo.NumberSettings{Aggregate: todo.AggSum}, tasks, nil},
		{"NoColumnAvg", todo.NumberSettings{Aggregate: todo.AggAvg}, tasks, nil},
		{"SumNotNumberColumn", todo.NumberSettings{Aggregate: todo.AggSum, Column: notes.ID}, tasks, nil},
		{"NotNumberColumn", todo.NumberSettings{Aggregate: todo.AggMax, Column: notes.ID}, tasks, nil},
		{"UnknownColumn", todo.NumberSettings{Aggregate: todo.AggMax, Column: 99}, tasks, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := todo.View{Type: todo.ViewNumber, Collection: home, Number: tt.settings}
			got := computeView(v, columns, tt.tasks, time.Time{}, time.Monday).Number
			switch {
			case got == nil && tt.want == nil:
			case got == nil || tt.want == nil || *got != *tt.want:
				t.Errorf("Number = %s, want %s", show(got), show(tt.want))
			}
		})
	}

	t.Run("OtherTypes", func(t *testing.T) {
		v := todo.View{Type: todo.ViewTable, Collection: home}
		if got := computeView(v, columns, tasks, time.Time{}, time.Monday).Number; got != nil {
			t.Errorf("Table view Number = %v, want nil", *got)
		}
	})
}

func show(f *float64) string {
	if f == nil {
		return "nil"
	}
	return fmt.Sprint(*f)
}
