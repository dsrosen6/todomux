package local

import (
	"testing"
	"time"

	"github.com/dsrosen6/todomux/internal/todo"
)

// TestRelativeDates queries a view whose only task per day, from late 2023
// to early 2028, is due that day (every other one at 23:59, to show that
// times are ignored), and checks which days a relative condition matches
// for a fixed now.
func TestRelativeDates(t *testing.T) {
	const due = todo.ColumnID(1)
	columns := []todo.Column{{ID: due, CollectionID: home, Name: "Due", Type: todo.TypeDate}}
	var tasks []todo.Task
	for d := time.Date(2023, 11, 1, 0, 0, 0, 0, time.UTC); d.Year() < 2028 || d.Month() < 3; d = d.AddDate(0, 0, 1) {
		v := todo.DateOf(d, false)
		if len(tasks)%2 == 1 {
			v = todo.NewDateTime(d.Year(), d.Month(), d.Day(), 23, 59)
		}
		tasks = append(tasks, todo.Task{ID: todo.TaskID(len(tasks) + 1), CollectionID: home, Title: v.String(), Values: map[todo.ColumnID]todo.Value{due: v}})
	}
	firstDay, lastDay := "2023-11-01", "2028-02-29"

	at := func(y int, m time.Month, d, h, min int) time.Time { return time.Date(y, m, d, h, min, 0, 0, time.UTC) }
	tue := at(2026, 12, 15, 14, 30) // a Tuesday
	rel := func(r todo.Relative, off int) todo.DateOperand { return todo.DateOperand{Relative: r, Offset: off} }
	day := func(off int) todo.DateOperand { return rel(todo.RelDay, off) }
	type tc struct {
		name      string
		now       time.Time
		weekStart time.Weekday
		op        todo.Operator
		date      todo.DateOperand
		// from and to are the first and last day matched, inclusive.
		from, to string
	}
	tests := []tc{
		// Single days.
		{"Today", tue, time.Monday, todo.OpIs, day(0), "2026-12-15", "2026-12-15"},
		{"Tomorrow", tue, time.Monday, todo.OpIs, day(1), "2026-12-16", "2026-12-16"},
		{"Yesterday", tue, time.Monday, todo.OpIs, day(-1), "2026-12-14", "2026-12-14"},
		{"3DaysAgo", tue, time.Monday, todo.OpIs, day(-3), "2026-12-12", "2026-12-12"},
		{"20DaysFromNowNextYear", tue, time.Monday, todo.OpIs, day(20), "2027-01-04", "2027-01-04"},
		{"YesterdayLastYear", at(2027, 1, 1, 9, 0), time.Monday, todo.OpIs, day(-1), "2026-12-31", "2026-12-31"},
		{"TomorrowLeapDay", at(2024, 2, 28, 9, 0), time.Monday, todo.OpIs, day(1), "2024-02-29", "2024-02-29"},
		{"BeforeToday", tue, time.Monday, todo.OpBefore, day(0), firstDay, "2026-12-14"},
		{"OnOrBeforeToday", tue, time.Monday, todo.OpOnOrBefore, day(0), firstDay, "2026-12-15"},
		{"AfterTomorrow", tue, time.Monday, todo.OpAfter, day(1), "2026-12-17", lastDay},
		{"OnOrAfter3DaysAgo", tue, time.Monday, todo.OpOnOrAfter, day(-3), "2026-12-12", lastDay},
		// Just before midnight it is still today.
		{"TodayAt2359", at(2026, 12, 15, 23, 59), time.Monday, todo.OpIs, day(0), "2026-12-15", "2026-12-15"},
		// Today is the date of now's own wall clock, not UTC's.
		{"TodayInLocalZone", time.Date(2026, 12, 15, 22, 0, 0, 0, time.FixedZone("UTC-5", -5*3600)), time.Monday, todo.OpIs, day(0), "2026-12-15", "2026-12-15"},

		// Weeks, both week starts.
		{"ThisWeekMonday", tue, time.Monday, todo.OpWithin, rel(todo.RelWeek, 0), "2026-12-14", "2026-12-20"},
		{"ThisWeekSunday", tue, time.Sunday, todo.OpWithin, rel(todo.RelWeek, 0), "2026-12-13", "2026-12-19"},
		{"LastWeekMonday", tue, time.Monday, todo.OpWithin, rel(todo.RelWeek, -1), "2026-12-07", "2026-12-13"},
		{"LastWeekSunday", tue, time.Sunday, todo.OpWithin, rel(todo.RelWeek, -1), "2026-12-06", "2026-12-12"},
		{"NextWeekMonday", tue, time.Monday, todo.OpWithin, rel(todo.RelWeek, 1), "2026-12-21", "2026-12-27"},
		{"NextWeekSunday", tue, time.Sunday, todo.OpWithin, rel(todo.RelWeek, 1), "2026-12-20", "2026-12-26"},
		// On the week's first and last days.
		{"ThisWeekOnMonday", at(2026, 12, 14, 0, 0), time.Monday, todo.OpWithin, rel(todo.RelWeek, 0), "2026-12-14", "2026-12-20"},
		{"ThisWeekOnSundayMonday", at(2026, 12, 20, 23, 59), time.Monday, todo.OpWithin, rel(todo.RelWeek, 0), "2026-12-14", "2026-12-20"},
		{"ThisWeekOnSundaySunday", at(2026, 12, 20, 0, 0), time.Sunday, todo.OpWithin, rel(todo.RelWeek, 0), "2026-12-20", "2026-12-26"},
		{"ThisWeekOnSaturdaySunday", at(2026, 12, 19, 12, 0), time.Sunday, todo.OpWithin, rel(todo.RelWeek, 0), "2026-12-13", "2026-12-19"},
		// Across the year boundary (2027-01-02 is a Saturday).
		{"ThisWeekNewYearMonday", at(2027, 1, 2, 9, 0), time.Monday, todo.OpWithin, rel(todo.RelWeek, 0), "2026-12-28", "2027-01-03"},
		{"ThisWeekNewYearSunday", at(2027, 1, 2, 9, 0), time.Sunday, todo.OpWithin, rel(todo.RelWeek, 0), "2026-12-27", "2027-01-02"},
		{"LastWeekNewYearMonday", at(2027, 1, 2, 9, 0), time.Monday, todo.OpWithin, rel(todo.RelWeek, -1), "2026-12-21", "2026-12-27"},
		{"NextWeekYearEndSunday", at(2026, 12, 29, 9, 0), time.Sunday, todo.OpWithin, rel(todo.RelWeek, 1), "2027-01-03", "2027-01-09"},

		// Months.
		{"ThisMonth", tue, time.Monday, todo.OpWithin, rel(todo.RelMonth, 0), "2026-12-01", "2026-12-31"},
		{"LastMonth", tue, time.Monday, todo.OpWithin, rel(todo.RelMonth, -1), "2026-11-01", "2026-11-30"},
		{"NextMonthNextYear", tue, time.Monday, todo.OpWithin, rel(todo.RelMonth, 1), "2027-01-01", "2027-01-31"},
		{"LastMonthLastYear", at(2027, 1, 31, 9, 0), time.Monday, todo.OpWithin, rel(todo.RelMonth, -1), "2026-12-01", "2026-12-31"},
		{"NextMonthFromJan31", at(2027, 1, 31, 9, 0), time.Monday, todo.OpWithin, rel(todo.RelMonth, 1), "2027-02-01", "2027-02-28"},
		{"LastMonthLeapFebruary", at(2024, 3, 31, 9, 0), time.Monday, todo.OpWithin, rel(todo.RelMonth, -1), "2024-02-01", "2024-02-29"},
		{"ThisMonthOnTheFirst", at(2026, 12, 1, 0, 0), time.Monday, todo.OpWithin, rel(todo.RelMonth, 0), "2026-12-01", "2026-12-31"},

		// Past and next N days, today included.
		{"Past7Days", tue, time.Monday, todo.OpWithin, rel(todo.RelPastDays, 7), "2026-12-09", "2026-12-15"},
		{"Past1Day", tue, time.Monday, todo.OpWithin, rel(todo.RelPastDays, 1), "2026-12-15", "2026-12-15"},
		{"Next7Days", tue, time.Monday, todo.OpWithin, rel(todo.RelNextDays, 7), "2026-12-15", "2026-12-21"},
		{"Next30DaysNextYear", tue, time.Monday, todo.OpWithin, rel(todo.RelNextDays, 30), "2026-12-15", "2027-01-13"},
		{"Past10DaysLastYear", at(2027, 1, 3, 9, 0), time.Monday, todo.OpWithin, rel(todo.RelPastDays, 10), "2026-12-25", "2027-01-03"},

		// A fixed day still works, and a fixed range is one day.
		{"FixedDay", tue, time.Monday, todo.OpIs, todo.DateOperand{Day: todo.NewDate(2026, 1, 2)}, "2026-01-02", "2026-01-02"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := todo.View{Type: todo.ViewChecklist, Sources: []todo.CollectionID{home},
				Filter: todo.Filter{Conditions: []todo.Condition{{Column: due, Op: tt.op, Date: tt.date}}}}
			if err := v.Filter.Check(align(v.Sources, columns)); err != nil {
				t.Fatalf("Check: %v", err)
			}
			r := computeView(v, columns, tasks, tt.now, tt.weekStart)
			if len(r.Tasks) == 0 {
				t.Fatalf("%s %s matched nothing, want %s to %s", tt.op, tt.date, tt.from, tt.to)
			}
			from, to := r.Tasks[0].Title[:10], r.Tasks[len(r.Tasks)-1].Title[:10]
			if from != tt.from || to != tt.to {
				t.Errorf("%s %s matched %s to %s, want %s to %s", tt.op, tt.date, from, to, tt.from, tt.to)
			}
			// The days matched are contiguous: none is missing in between.
			want := int(mustParse(t, to).Sub(mustParse(t, from)).Hours()/24) + 1
			if len(r.Tasks) != want {
				t.Errorf("%s %s matched %d days from %s to %s, want all %d", tt.op, tt.date, len(r.Tasks), from, to, want)
			}
		})
	}
}

func mustParse(t *testing.T, s string) time.Time {
	t.Helper()
	d, err := todo.ParseDate(s)
	if err != nil {
		t.Fatal(err)
	}
	return d.Time
}

// TestRelativeDateWeekStartOnlyMovesWeeks checks that the week start
// changes only week ranges.
func TestRelativeDateWeekStartOnlyMovesWeeks(t *testing.T) {
	now := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	for _, d := range []todo.DateOperand{
		{Relative: todo.RelDay, Offset: -2},
		{Relative: todo.RelMonth},
		{Relative: todo.RelPastDays, Offset: 3},
		{Relative: todo.RelNextDays, Offset: 3},
	} {
		f1, l1 := d.Range(now, time.Monday)
		f2, l2 := d.Range(now, time.Sunday)
		if f1 != f2 || l1 != l2 {
			t.Errorf("%s: Monday gives %s–%s, Sunday %s–%s; want the same", d, f1, l1, f2, l2)
		}
	}
	for ws := time.Sunday; ws <= time.Saturday; ws++ {
		first, last := todo.DateOperand{Relative: todo.RelWeek}.Range(now, ws)
		if first.Time.Weekday() != ws || last.Time.Sub(first.Time) != 6*24*time.Hour {
			t.Errorf("week starting %s: %s to %s", ws, first, last)
		}
		if now.Before(first.Time) || now.After(last.Time.Add(24*time.Hour)) {
			t.Errorf("week starting %s: %s to %s doesn't hold %s", ws, first, last, now.Format(time.DateOnly))
		}
	}
}
