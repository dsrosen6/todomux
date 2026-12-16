package todo_test

import (
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
)

func TestParseRelative(t *testing.T) {
	rel := func(r todo.Relative, off int) todo.DateOperand { return todo.DateOperand{Relative: r, Offset: off} }
	tests := []struct {
		in    string
		want  todo.DateOperand
		canon string // String's form, when it differs from in
	}{
		{"today", rel(todo.RelDay, 0), ""},
		{"tomorrow", rel(todo.RelDay, 1), ""},
		{"yesterday", rel(todo.RelDay, -1), ""},
		{"3 days ago", rel(todo.RelDay, -3), ""},
		{"1 day ago", rel(todo.RelDay, -1), "yesterday"},
		{"10 days from now", rel(todo.RelDay, 10), ""},
		{"1 day from now", rel(todo.RelDay, 1), "tomorrow"},
		{"this week", rel(todo.RelWeek, 0), ""},
		{"last week", rel(todo.RelWeek, -1), ""},
		{"next week", rel(todo.RelWeek, 1), ""},
		{"this month", rel(todo.RelMonth, 0), ""},
		{"last month", rel(todo.RelMonth, -1), ""},
		{"next month", rel(todo.RelMonth, 1), ""},
		{"past 7 days", rel(todo.RelPastDays, 7), ""},
		{"past 1 day", rel(todo.RelPastDays, 1), ""},
		{"next 30 days", rel(todo.RelNextDays, 30), ""},
		{"  Next   7  DAYS ", rel(todo.RelNextDays, 7), "next 7 days"},
		{"TODAY", rel(todo.RelDay, 0), "today"},
	}
	for _, tt := range tests {
		got, ok := todo.ParseRelative(tt.in)
		if !ok || got != tt.want {
			t.Errorf("ParseRelative(%q) = %+v, %v; want %+v", tt.in, got, ok, tt.want)
			continue
		}
		canon := tt.canon
		if canon == "" {
			canon = tt.in
		}
		if s := got.String(); s != canon {
			t.Errorf("ParseRelative(%q).String() = %q, want %q", tt.in, s, canon)
		}
		if again, ok := todo.ParseRelative(got.String()); !ok || again != got {
			t.Errorf("ParseRelative(%q) = %+v, %v; want %+v", got.String(), again, ok, got)
		}
	}
	for _, in := range []string{"", "2026-12-15", "now", "0 days ago", "-2 days ago", "past 0 days", "2 day ago",
		"1 week ago", "this year", "past days", "in 3 days", "3 days", "next 999999999 days"} {
		if got, ok := todo.ParseRelative(in); ok {
			t.Errorf("ParseRelative(%q) = %+v, want no match", in, got)
		}
	}
}

func TestDayChangedAffects(t *testing.T) {
	due := todo.ColumnID(7)
	plain := todo.View{ID: 1, Sources: []todo.CollectionID{1},
		Filter: todo.Filter{Conditions: []todo.Condition{{Column: due, Op: todo.OpIs, Date: todo.DateOperand{Day: todo.NewDate(2026, 12, 15)}}}}}
	relative := todo.View{ID: 2, Sources: []todo.CollectionID{1},
		Filter: todo.Filter{Conditions: []todo.Condition{{Column: due, Op: todo.OpIs, Date: todo.DateOperand{Relative: todo.RelDay}}}}}
	nested := todo.View{ID: 3, Sources: []todo.CollectionID{1}, Filter: todo.Filter{Conditions: []todo.Condition{
		{Group: &todo.Filter{Conditions: []todo.Condition{{Column: due, Op: todo.OpWithin, Date: todo.DateOperand{Relative: todo.RelWeek}}}}}}}}
	e := todo.Event{Kind: todo.DayChanged}
	for _, tt := range []struct {
		name string
		v    todo.View
		want bool
	}{
		{"NoFilter", todo.View{ID: 4, Sources: []todo.CollectionID{1}}, false},
		{"FixedDate", plain, false},
		{"RelativeDate", relative, true},
		{"NestedRelativeDate", nested, true},
	} {
		if got := e.Affects(tt.v); got != tt.want {
			t.Errorf("%s: DayChanged.Affects = %v, want %v", tt.name, got, tt.want)
		}
	}
}
