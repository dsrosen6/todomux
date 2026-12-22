package todo_test

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/dsrosen6/todomux/internal/todo"
)

// The columns of TestNewTaskValues, one of each type.
const (
	textID todo.ColumnID = iota + 1
	numberID
	checkID
	dateID
	selectID
	tagsID
	statusID
)

var newTaskColumns = []todo.ViewColumn{
	{Column: todo.Column{ID: textID, Type: todo.TypeText}},
	{Column: todo.Column{ID: numberID, Type: todo.TypeNumber}},
	{Column: todo.Column{ID: checkID, Type: todo.TypeCheckbox}},
	{Column: todo.Column{ID: dateID, Type: todo.TypeDate}, Hidden: true},
	{Column: todo.Column{ID: selectID, Type: todo.TypeSelect, Options: []todo.Option{{ID: 1, Label: "Low"}, {ID: 2, Label: "High"}}}},
	{Column: todo.Column{ID: tagsID, Type: todo.TypeMultiSelect, Options: []todo.Option{{ID: 1, Label: "Home"}, {ID: 2, Label: "Work"}, {ID: 3, Label: "Urgent"}}}},
	{Column: todo.Column{ID: statusID, Type: todo.TypeStatus, Categories: []todo.Category{
		{ID: 1, Name: "Not started", Statuses: []todo.Option{{ID: 1, Label: "To do"}}},
		{ID: 2, Name: "In progress", Statuses: []todo.Option{{ID: 2, Label: "Doing"}, {ID: 3, Label: "Waiting"}}},
		{ID: 3, Name: "Someday"},
	}}},
	{Column: todo.Column{ID: todo.BodyColumnID, Type: todo.TypeText}},
	{Column: todo.Column{ID: todo.CreatedColumnID, Type: todo.TypeDate, HasTime: true}},
	{Column: todo.Column{ID: todo.UpdatedColumnID, Type: todo.TypeDate, HasTime: true}},
}

// newTaskNow is a Wednesday.
var newTaskNow = time.Date(2026, 12, 16, 23, 30, 0, 0, time.FixedZone("", -5*60*60))

func newTaskValues(f todo.Filter) map[todo.ColumnID]todo.Value {
	return f.NewTaskValues(newTaskColumns, newTaskNow, time.Monday)
}

// Every operator of every type, with one operand and, where it takes labels,
// with two.
func TestNewTaskValuesByOperator(t *testing.T) {
	type test struct {
		column todo.ColumnID
		op     todo.Operator
	}
	today := todo.NewDate(2026, 12, 16)
	one := map[test]todo.Value{
		{textID, todo.OpIs}:           todo.Text("Lidl"),
		{numberID, todo.OpEq}:         todo.Number(3),
		{checkID, todo.OpChecked}:     todo.Checkbox(true),
		{checkID, todo.OpUnchecked}:   nil,
		{dateID, todo.OpIs}:           today,
		{dateID, todo.OpWithin}:       today,
		{selectID, todo.OpAnyOf}:      todo.Select(2),
		{tagsID, todo.OpAnyOf}:        todo.MultiSelect{2},
		{tagsID, todo.OpAllOf}:        todo.MultiSelect{2},
		{statusID, todo.OpAnyOf}:      todo.Status(3),
		{statusID, todo.OpInCategory}: todo.Status(2),
	}
	two := map[test]todo.Value{
		{tagsID, todo.OpAllOf}: todo.MultiSelect{1, 2},
	}
	labels := map[todo.ColumnID][]string{
		selectID: {"high", "Low"}, tagsID: {"Work", "Home"}, statusID: {"Waiting", "Doing"},
	}
	for _, col := range newTaskColumns {
		for _, op := range todo.Operators(col.Type) {
			c := todo.Condition{Column: col.ID, Op: op, Text: "Lidl", Number: 3, Date: todo.DateOperand{Relative: todo.RelDay}}
			if op == todo.OpWithin {
				c.Date.Relative = todo.RelWeek
			}
			ls := labels[col.ID]
			if op.Categorical() {
				ls = []string{"in progress", "Not started"}
			}
			check := func(n int, wants map[test]todo.Value) {
				c.Labels = ls[:n]
				var want map[todo.ColumnID]todo.Value
				if v, ok := wants[test{col.ID, op}]; ok {
					want = map[todo.ColumnID]todo.Value{col.ID: v}
				}
				if got := newTaskValues(todo.Filter{Conditions: []todo.Condition{c}}); !reflect.DeepEqual(got, want) {
					t.Errorf("column %d (%s) %s, %d labels: got %v, want %v", col.ID, col.Type, op, n, got, want)
				}
			}
			if ls == nil {
				check(0, one)
				continue
			}
			check(1, one)
			if op.TakesOperand() {
				check(2, two)
			}
		}
	}
	title := todo.Condition{Column: todo.TitleColumnID, Op: todo.OpIs, Text: "Milk"}
	if got := newTaskValues(todo.Filter{Conditions: []todo.Condition{title}}); got != nil {
		t.Errorf("a condition on Title gives %v, want nothing", got)
	}
}

func TestNewTaskValuesDates(t *testing.T) {
	day := todo.NewDate
	tests := []struct {
		op      todo.Operator
		operand todo.DateOperand
		want    todo.Date // zero for none
	}{
		{todo.OpIs, todo.DateOperand{Day: day(2027, 1, 5)}, day(2027, 1, 5)},
		{todo.OpIs, todo.DateOperand{Relative: todo.RelDay, Offset: 1}, day(2026, 12, 17)},
		{todo.OpIs, todo.DateOperand{Relative: todo.RelDay, Offset: -3}, day(2026, 12, 13)},
		{todo.OpWithin, todo.DateOperand{Relative: todo.RelWeek, Offset: 1}, todo.Date{}},
		{todo.OpWithin, todo.DateOperand{Relative: todo.RelWeek, Offset: -1}, todo.Date{}},
		{todo.OpWithin, todo.DateOperand{Relative: todo.RelMonth}, day(2026, 12, 16)},
		{todo.OpWithin, todo.DateOperand{Relative: todo.RelMonth, Offset: 1}, todo.Date{}},
		{todo.OpWithin, todo.DateOperand{Relative: todo.RelPastDays, Offset: 7}, day(2026, 12, 16)},
		{todo.OpWithin, todo.DateOperand{Relative: todo.RelNextDays, Offset: 1}, day(2026, 12, 16)},
	}
	for _, tt := range tests {
		var want map[todo.ColumnID]todo.Value
		if !tt.want.IsZero() {
			want = map[todo.ColumnID]todo.Value{dateID: tt.want}
		}
		got := newTaskValues(todo.Filter{Conditions: []todo.Condition{{Column: dateID, Op: tt.op, Date: tt.operand}}})
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s %s: got %v, want %v", tt.op, tt.operand, got, want)
		}
	}
}

func TestNewTaskValuesByFilter(t *testing.T) {
	checked := todo.Condition{Column: checkID, Op: todo.OpChecked}
	unchecked := todo.Condition{Column: checkID, Op: todo.OpUnchecked}
	doing := todo.Condition{Column: statusID, Op: todo.OpAnyOf, Labels: []string{"Doing"}}
	high := todo.Condition{Column: selectID, Op: todo.OpAnyOf, Labels: []string{"High"}}
	label := func(id todo.ColumnID, op todo.Operator, labels ...string) todo.Condition {
		return todo.Condition{Column: id, Op: op, Labels: labels}
	}
	group := func(j todo.Join, cs ...todo.Condition) todo.Condition {
		return todo.Condition{Group: &todo.Filter{Join: j, Conditions: cs}}
	}
	type values = map[todo.ColumnID]todo.Value
	tests := []struct {
		name string
		join todo.Join
		cs   []todo.Condition
		want values
	}{
		{"no filter", "", nil, nil},
		{"and", todo.And, []todo.Condition{doing, unchecked}, values{statusID: todo.Status(2), checkID: nil}},
		{"no join is and", "", []todo.Condition{doing, high}, values{statusID: todo.Status(2), selectID: todo.Select(2)}},
		{"or", todo.Or, []todo.Condition{doing, high}, nil},
		{"or of one condition", todo.Or, []todo.Condition{doing}, values{statusID: todo.Status(2)}},
		{"nested groups", todo.And, []todo.Condition{group(todo.And, high), group(todo.Or, checked), doing}, values{statusID: todo.Status(2)}},
		{"different values", todo.And, []todo.Condition{checked, unchecked, checked, high}, values{selectID: todo.Select(2)}},
		{"the same value twice", todo.And, []todo.Condition{doing, label(statusID, todo.OpInCategory, "In progress")}, values{statusID: todo.Status(2)}},
		{"the same options in another order", todo.And,
			[]todo.Condition{label(tagsID, todo.OpAllOf, "Home", "Work"), label(tagsID, todo.OpAllOf, "work", "home")},
			values{tagsID: todo.MultiSelect{1, 2}}},
		{"an unknown option", todo.And, []todo.Condition{label(tagsID, todo.OpAllOf, "Home", "Gone"), label(selectID, todo.OpAnyOf, "Gone")}, nil},
		{"a category with no statuses", todo.And, []todo.Condition{label(statusID, todo.OpInCategory, "Someday")}, nil},
		{"an unknown column", todo.And, []todo.Condition{{Column: 99, Op: todo.OpChecked}}, nil},
		{"empty text", todo.And, []todo.Condition{{Column: textID, Op: todo.OpIs}}, nil},
		{"zero", todo.And, []todo.Condition{{Column: numberID, Op: todo.OpEq}}, values{numberID: todo.Number(0)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := todo.Filter{Join: tt.join, Conditions: slices.Clone(tt.cs)}
			if got := newTaskValues(f); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}
