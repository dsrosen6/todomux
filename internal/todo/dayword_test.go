package todo_test

import (
	"testing"
	"time"

	"github.com/dsrosen6/todomux/internal/todo"
)

func TestParseDay(t *testing.T) {
	wed := time.Date(2026, time.December, 16, 10, 0, 0, 0, time.UTC) // a Wednesday
	nye := time.Date(2026, time.December, 31, 9, 0, 0, 0, time.UTC)  // a Thursday
	jan31 := time.Date(2027, time.January, 31, 9, 0, 0, 0, time.UTC)
	// Late evening in New York is already tomorrow in UTC.
	evening := time.Date(2026, time.December, 16, 23, 30, 0, 0, time.FixedZone("EST", -5*3600))
	day := todo.NewDate
	tests := []struct {
		now       time.Time
		weekStart time.Weekday
		in        string
		want      todo.Date
	}{
		// Single days ParseRelative reads.
		{wed, time.Monday, "today", day(2026, 12, 16)},
		{wed, time.Monday, "Tomorrow", day(2026, 12, 17)},
		{wed, time.Monday, "yesterday", day(2026, 12, 15)},
		{wed, time.Monday, "3 days ago", day(2026, 12, 13)},
		{wed, time.Monday, " 20  days FROM now ", day(2027, 1, 5)},
		{evening, time.Monday, "today", day(2026, 12, 16)},
		{evening, time.Monday, "tomorrow", day(2026, 12, 17)},

		// A period's first day.
		{wed, time.Monday, "this week", day(2026, 12, 14)},
		{wed, time.Monday, "next week", day(2026, 12, 21)},
		{wed, time.Sunday, "next week", day(2026, 12, 20)},
		{wed, time.Monday, "last week", day(2026, 12, 7)},
		{wed, time.Monday, "this month", day(2026, 12, 1)},
		{wed, time.Monday, "next month", day(2027, 1, 1)},
		{wed, time.Monday, "last month", day(2026, 11, 1)},
		{jan31, time.Monday, "next month", day(2027, 2, 1)},

		// In N days or weeks.
		{wed, time.Monday, "in 1 day", day(2026, 12, 17)},
		{wed, time.Monday, "in 3 days", day(2026, 12, 19)},
		{wed, time.Monday, "in 1 week", day(2026, 12, 23)},
		{wed, time.Monday, "in 2 weeks", day(2026, 12, 30)},
		{wed, time.Monday, "IN 3 WEEKS", day(2027, 1, 6)},
		{nye, time.Monday, "in 1 week", day(2027, 1, 7)},

		// Weekdays: the next one, today included; next is a week later.
		{wed, time.Monday, "wed", day(2026, 12, 16)},
		{wed, time.Monday, "wednesday", day(2026, 12, 16)},
		{wed, time.Monday, "thu", day(2026, 12, 17)},
		{wed, time.Monday, "thurs", day(2026, 12, 17)},
		{wed, time.Monday, "fri", day(2026, 12, 18)},
		{wed, time.Monday, "  Friday ", day(2026, 12, 18)},
		{wed, time.Monday, "this fri", day(2026, 12, 18)},
		{wed, time.Monday, "next fri", day(2026, 12, 25)},
		{wed, time.Monday, "next wed", day(2026, 12, 23)},
		{wed, time.Monday, "sunday", day(2026, 12, 20)},
		{wed, time.Sunday, "sunday", day(2026, 12, 20)}, // the week start doesn't matter
		{wed, time.Monday, "tues", day(2026, 12, 22)},
		{wed, time.Monday, "tue", day(2026, 12, 22)},
		{nye, time.Monday, "fri", day(2027, 1, 1)},
		{nye, time.Monday, "thu", day(2026, 12, 31)},
		{nye, time.Monday, "next thu", day(2027, 1, 7)},

		// Month and day: the next one, today included, or the year given.
		{wed, time.Monday, "dec 20", day(2026, 12, 20)},
		{wed, time.Monday, "20 dec", day(2026, 12, 20)},
		{wed, time.Monday, "December 20th", day(2026, 12, 20)},
		{wed, time.Monday, "dec 16", day(2026, 12, 16)},
		{wed, time.Monday, "dec 15", day(2027, 12, 15)},
		{wed, time.Monday, "jan 3", day(2027, 1, 3)},
		{wed, time.Monday, "1st jan", day(2027, 1, 1)},
		{wed, time.Monday, "sept 2", day(2027, 9, 2)},
		{wed, time.Monday, "dec 20 2027", day(2027, 12, 20)},
		{wed, time.Monday, "dec 20, 2027", day(2027, 12, 20)},
		{wed, time.Monday, "20 dec 2025", day(2025, 12, 20)},
		{wed, time.Monday, "feb 29", day(2028, 2, 29)},
		{wed, time.Monday, "feb 29 2028", day(2028, 2, 29)},
		{nye, time.Monday, "dec 31", day(2026, 12, 31)},
		{nye, time.Monday, "dec 30", day(2027, 12, 30)},
		{nye, time.Monday, "jan 1", day(2027, 1, 1)},
	}
	for _, tt := range tests {
		got, ok := todo.ParseDay(tt.in, tt.now, tt.weekStart)
		if !ok || got != tt.want {
			t.Errorf("ParseDay(%q) at %v = %v, %v; want %v", tt.in, tt.now, got, ok, tt.want)
		}
	}
}

func TestParseDayRejects(t *testing.T) {
	now := time.Date(2026, time.December, 16, 10, 0, 0, 0, time.UTC)
	for _, in := range []string{
		"", "  ", "someday", "2026-12-20", "12/20/2026",
		"past 7 days", "next 7 days", // ranges
		"this", "next", "next next fri", "last fri", "this dec 20", "next dec 20",
		"in", "in 0 days", "in -1 days", "in 2 day", "in a week", "in 3 months", "in 3",
		"fri fri", "fridays", "fri 2pm", // times are the caller's
		"dec", "20", "feb 30", "feb 29 2027", "dec 32", "dec 0", "dec +5",
		"dec 20 27", "dec 20 2027 2028", "dec dec", "20 21",
	} {
		if got, ok := todo.ParseDay(in, now, time.Monday); ok {
			t.Errorf("ParseDay(%q) = %v, want false", in, got)
		}
	}
}

func TestRelativeDay(t *testing.T) {
	for in, want := range map[string]string{
		"today":        "today",
		"  Tomorrow ":  "tomorrow",
		"FRI":          "fri",
		"next  fri":    "next fri",
		"in 3 days":    "in 3 days",
		"next week":    "next week",
		"3 days ago":   "3 days ago",
		"this month":   "this month",
		"dec 20":       "",
		"20 dec":       "",
		"dec 20, 2027": "",
		"2026-12-20":   "",
		"past 7 days":  "",
		"fri 2pm":      "",
		"":             "",
		"someday":      "",
	} {
		got, ok := todo.RelativeDay(in)
		if got != want || ok != (want != "") {
			t.Errorf("RelativeDay(%q) = %q, %v; want %q, %v", in, got, ok, want, want != "")
		}
	}
}
