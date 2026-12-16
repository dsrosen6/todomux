package sqlite

import (
	"reflect"
	"strings"
	"testing"

	"github.com/dsrosen6/todomux/internal/sqlite/sqlcgen"
	"github.com/dsrosen6/todomux/internal/todo"
)

// TestDecodeNestedFilter documents the stored filter format, including a
// nested group, which the MVP never writes but reads.
func TestDecodeNestedFilter(t *testing.T) {
	const def = `{"sources":[1],"filter":{"join":"and","conditions":[
		{"column":-2,"op":"contains","text":"milk"},
		{"group":{"join":"or","conditions":[
			{"column":7,"op":"on_or_before","date":"2026-12-15"},
			{"column":8,"op":"any_of","labels":["High","Low"]},
			{"column":9,"op":"ge","number":2.5}]}}]}}`
	got, err := decodeView(sqlcgen.View{ID: 1, Name: "V", Type: "table", Definition: def})
	if err != nil {
		t.Fatalf("decodeView: %v", err)
	}
	want := todo.Filter{Join: todo.And, Conditions: []todo.Condition{
		{Column: todo.TitleColumnID, Op: todo.OpContains, Text: "milk"},
		{Group: &todo.Filter{Join: todo.Or, Conditions: []todo.Condition{
			{Column: 7, Op: todo.OpOnOrBefore, Date: todo.DateOperand{Day: todo.NewDate(2026, 12, 15)}},
			{Column: 8, Op: todo.OpAnyOf, Labels: []string{"High", "Low"}},
			{Column: 9, Op: todo.OpGe, Number: 2.5},
		}}},
	}}
	if !reflect.DeepEqual(got.Filter, want) {
		t.Errorf("filter = %+v, want %+v", got.Filter, want)
	}
	enc, err := encodeView(got)
	if err != nil {
		t.Fatalf("encodeView: %v", err)
	}
	again, err := decodeView(sqlcgen.View{ID: 1, Name: "V", Type: "table", Definition: enc})
	if err != nil || !reflect.DeepEqual(again.Filter, want) {
		t.Errorf("re-decoded filter = %+v, %v; want %+v", again.Filter, err, want)
	}
}

// TestRelativeDateFormat documents how relative dates are stored: as
// relative, with the offset written even when it is zero.
func TestRelativeDateFormat(t *testing.T) {
	v := todo.View{ID: 1, Name: "V", Type: todo.ViewTable, Filter: todo.Filter{Conditions: []todo.Condition{
		{Column: 7, Op: todo.OpIs, Date: todo.DateOperand{Relative: todo.RelDay}},
		{Column: 7, Op: todo.OpWithin, Date: todo.DateOperand{Relative: todo.RelPastDays, Offset: 7}},
	}}}
	enc, err := encodeView(v)
	if err != nil {
		t.Fatalf("encodeView: %v", err)
	}
	for _, want := range []string{
		`{"column":7,"op":"is","relative":"today","offset":0}`,
		`{"column":7,"op":"within","relative":"past_days","offset":7}`,
	} {
		if !strings.Contains(enc, want) {
			t.Errorf("definition %s\ndoesn't contain %s", enc, want)
		}
	}
	got, err := decodeView(sqlcgen.View{ID: 1, Name: "V", Type: "table", Definition: enc})
	if err != nil || !reflect.DeepEqual(got.Filter, v.Filter) {
		t.Errorf("decoded filter = %+v, %v; want %+v", got.Filter, err, v.Filter)
	}
}
