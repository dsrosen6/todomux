package local

import (
	"fmt"
	"reflect"
	"testing"
	"time"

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

func TestArrange(t *testing.T) {
	const home, work = todo.CollectionID(1), todo.CollectionID(2)
	col := func(id todo.ColumnID, coll todo.CollectionID, name string) todo.Column {
		return todo.Column{ID: id, CollectionID: coll, Name: name, Type: todo.TypeText}
	}
	a, b, c := col(1, home, "A"), col(2, home, "B"), col(3, home, "C")
	workB := col(4, work, "b")
	columns := []todo.Column{a, b, c, workB}
	sources := []todo.CollectionID{home, work}
	vc := func(hidden bool, members ...todo.Column) todo.ViewColumn {
		return todo.ViewColumn{Name: members[0].Name, Type: todo.TypeText, Members: members, Hidden: hidden}
	}

	tests := []struct {
		name    string
		entries []todo.ColumnEntry
		want    []todo.ViewColumn
	}{
		{"NoEntries", nil, []todo.ViewColumn{vc(false, a), vc(false, b, workB), vc(false, c)}},
		{
			"Reordered",
			[]todo.ColumnEntry{{Column: 3}, {Column: 1}, {Column: 2}},
			[]todo.ViewColumn{vc(false, c), vc(false, a), vc(false, b, workB)},
		},
		{
			"UnlistedGoLastShown",
			[]todo.ColumnEntry{{Column: 3, Hidden: true}},
			[]todo.ViewColumn{vc(true, c), vc(false, a), vc(false, b, workB)},
		},
		{
			// An aligned column takes its place and flag from the first
			// of its members listed, whichever collection it is in.
			"AlignedFirstMemberListed",
			[]todo.ColumnEntry{{Column: 4, Hidden: true}, {Column: 1}, {Column: 2}},
			[]todo.ViewColumn{vc(true, b, workB), vc(false, a), vc(false, c)},
		},
		{
			// Entries for Done and for columns that don't exist are
			// ignored.
			"IgnoresOthers",
			[]todo.ColumnEntry{{Column: todo.DoneColumnID, Hidden: true}, {Column: 99}, {Column: 2}},
			[]todo.ViewColumn{vc(false, b, workB), vc(false, a), vc(false, c)},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := todo.View{Sources: sources, Columns: tt.entries}
			got := computeView(v, columns, nil, time.Time{}, time.Monday).Columns
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("columns = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// TestComputeAlignment covers a multi-source view's columns end to end:
// columns line up by name (ignoring case) and type, the same name with
// another type stays apart, and a task whose collection lacks a column
// has no value in it.
func TestComputeAlignment(t *testing.T) {
	const home, work = todo.CollectionID(1), todo.CollectionID(2)
	homeDue := todo.Column{ID: 1, CollectionID: home, Name: "Due", Type: todo.TypeDate}
	homeEst := todo.Column{ID: 2, CollectionID: home, Name: "Est", Type: todo.TypeNumber}
	workDue := todo.Column{ID: 3, CollectionID: work, Name: "DUE", Type: todo.TypeDate}
	workEst := todo.Column{ID: 4, CollectionID: work, Name: "Est", Type: todo.TypeText} // same name, other type
	workOwner := todo.Column{ID: 5, CollectionID: work, Name: "Owner", Type: todo.TypeText}
	columns := []todo.Column{homeDue, homeEst, workDue, workEst, workOwner}
	day := todo.NewDate(2026, time.December, 15)
	tasks := []todo.Task{
		{ID: 1, CollectionID: home, Values: map[todo.ColumnID]todo.Value{homeDue.ID: day, homeEst.ID: todo.Number(2)}},
		{ID: 2, CollectionID: work, Values: map[todo.ColumnID]todo.Value{workDue.ID: day, workEst.ID: todo.Text("2h"), workOwner.ID: todo.Text("Ann")}},
	}
	v := todo.View{Sources: []todo.CollectionID{home, work}}
	r := computeView(v, columns, tasks, time.Time{}, time.Monday)

	want := []todo.ViewColumn{
		{Name: "Due", Type: todo.TypeDate, Members: []todo.Column{homeDue, workDue}},
		{Name: "Est", Type: todo.TypeNumber, Members: []todo.Column{homeEst}},
		{Name: "Est", Type: todo.TypeText, Members: []todo.Column{workEst}},
		{Name: "Owner", Type: todo.TypeText, Members: []todo.Column{workOwner}},
	}
	if !reflect.DeepEqual(r.Columns, want) {
		t.Fatalf("columns = %+v, want %+v", r.Columns, want)
	}

	values := []struct {
		col  int
		task int
		want todo.Value // nil: blank
	}{
		{0, 0, day}, {0, 1, day}, // aligned: both sources
		{1, 0, todo.Number(2)}, {1, 1, nil}, // Work has no Number Est
		{2, 0, nil}, {2, 1, todo.Text("2h")},
		{3, 0, nil}, {3, 1, todo.Text("Ann")}, // Home has no Owner
	}
	for _, tt := range values {
		got, ok := r.Columns[tt.col].Value(r.Tasks[tt.task])
		if ok != (tt.want != nil) || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("column %d task %d = %v, %v; want %v", tt.col, tt.task, got, ok, tt.want)
		}
	}

	// A sort by a column a source lacks puts that source's tasks last,
	// in both directions.
	for _, desc := range []bool{false, true} {
		v.Sorts = []todo.Sort{{Column: workOwner.ID, Desc: desc}}
		r := computeView(v, columns, tasks, time.Time{}, time.Monday)
		if r.Tasks[0].ID != 2 {
			t.Errorf("sort by Owner (desc %v): first task %d, want 2", desc, r.Tasks[0].ID)
		}
	}
}

func TestCollectionPlace(t *testing.T) {
	const home, work = todo.CollectionID(1), todo.CollectionID(2)
	a := todo.Column{ID: 1, CollectionID: home, Name: "A", Type: todo.TypeText}
	b := todo.Column{ID: 2, CollectionID: work, Name: "B", Type: todo.TypeText}
	c := todo.Column{ID: 3, CollectionID: work, Name: "C", Type: todo.TypeText}
	columns := []todo.Column{a, b, c}
	coll := todo.CollectionColumnID

	tests := []struct {
		name    string
		sources []todo.CollectionID
		entries []todo.ColumnEntry
		want    *todo.CollectionPlace
	}{
		{"SingleSource", []todo.CollectionID{home}, []todo.ColumnEntry{{Column: coll}}, nil},
		{"NoEntries", []todo.CollectionID{home, work}, nil, &todo.CollectionPlace{}},
		{"UnlistedFirst", []todo.CollectionID{home, work}, []todo.ColumnEntry{{Column: 2}, {Column: 1}}, &todo.CollectionPlace{}},
		{"Listed", []todo.CollectionID{home, work}, []todo.ColumnEntry{{Column: 2}, {Column: coll}, {Column: 1}}, &todo.CollectionPlace{At: 1}},
		// Unlisted columns (C) follow every listed one.
		{"Last", []todo.CollectionID{home, work}, []todo.ColumnEntry{{Column: 1}, {Column: 2}, {Column: coll, Hidden: true}}, &todo.CollectionPlace{At: 2, Hidden: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := todo.View{Sources: tt.sources, Columns: tt.entries}
			if got := computeView(v, columns, nil, time.Time{}, time.Monday).Collection; !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Collection = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestComputeNumber(t *testing.T) {
	const home, work = todo.CollectionID(1), todo.CollectionID(2)
	homeEst := todo.Column{ID: 1, CollectionID: home, Name: "Est", Type: todo.TypeNumber}
	workEst := todo.Column{ID: 2, CollectionID: work, Name: "est", Type: todo.TypeNumber}
	notes := todo.Column{ID: 3, CollectionID: home, Name: "Notes", Type: todo.TypeText}
	columns := []todo.Column{homeEst, workEst, notes}
	task := func(coll todo.CollectionID, values map[todo.ColumnID]todo.Value) todo.Task {
		return todo.Task{CollectionID: coll, Values: values}
	}
	tasks := []todo.Task{
		task(home, map[todo.ColumnID]todo.Value{homeEst.ID: todo.Number(2)}),
		task(home, nil), // no value: skipped
		task(work, map[todo.ColumnID]todo.Value{workEst.ID: todo.Number(4.5)}),
		task(work, map[todo.ColumnID]todo.Value{workEst.ID: todo.Number(-1)}),
	}
	noValues := []todo.Task{task(home, nil), task(work, nil)}

	tests := []struct {
		name     string
		settings todo.NumberSettings
		tasks    []todo.Task
		want     *float64
	}{
		{"CountDefault", todo.NumberSettings{}, tasks, new(4.0)},
		{"Count", todo.NumberSettings{Aggregate: todo.AggCount}, tasks, new(4.0)},
		{"CountEmpty", todo.NumberSettings{}, nil, new(0.0)},
		// Either member names the aligned column, across both sources.
		{"Sum", todo.NumberSettings{Aggregate: todo.AggSum, Column: workEst.ID}, tasks, new(5.5)},
		{"Avg", todo.NumberSettings{Aggregate: todo.AggAvg, Column: homeEst.ID}, tasks, new(5.5 / 3)},
		{"Min", todo.NumberSettings{Aggregate: todo.AggMin, Column: homeEst.ID}, tasks, new(-1.0)},
		{"Max", todo.NumberSettings{Aggregate: todo.AggMax, Column: homeEst.ID}, tasks, new(4.5)},
		{"SumEmpty", todo.NumberSettings{Aggregate: todo.AggSum, Column: homeEst.ID}, nil, new(0.0)},
		{"SumNoValues", todo.NumberSettings{Aggregate: todo.AggSum, Column: homeEst.ID}, noValues, new(0.0)},
		{"AvgEmpty", todo.NumberSettings{Aggregate: todo.AggAvg, Column: homeEst.ID}, nil, nil},
		{"MinNoValues", todo.NumberSettings{Aggregate: todo.AggMin, Column: homeEst.ID}, noValues, nil},
		{"MaxNoValues", todo.NumberSettings{Aggregate: todo.AggMax, Column: homeEst.ID}, noValues, nil},
		{"NoColumn", todo.NumberSettings{Aggregate: todo.AggSum}, tasks, new(0.0)},
		{"NoColumnAvg", todo.NumberSettings{Aggregate: todo.AggAvg}, tasks, nil},
		{"NotNumberColumn", todo.NumberSettings{Aggregate: todo.AggMax, Column: notes.ID}, tasks, nil},
		{"UnknownColumn", todo.NumberSettings{Aggregate: todo.AggMax, Column: 99}, tasks, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := todo.View{Type: todo.ViewNumber, Sources: []todo.CollectionID{home, work}, Number: tt.settings}
			got := computeView(v, columns, tt.tasks, time.Time{}, time.Monday).Number
			switch {
			case got == nil && tt.want == nil:
			case got == nil || tt.want == nil || *got != *tt.want:
				t.Errorf("Number = %s, want %s", show(got), show(tt.want))
			}
		})
	}

	t.Run("OtherTypes", func(t *testing.T) {
		v := todo.View{Type: todo.ViewTable, Sources: []todo.CollectionID{home}}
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
