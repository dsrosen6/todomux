package datefmt_test

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/datefmt"
)

func TestShow(t *testing.T) {
	date := todo.NewDate(2026, time.March, 5)
	timed := todo.NewDateTime(2026, time.March, 5, 14, 30)
	morning := todo.NewDateTime(2026, time.March, 5, 0, 5)
	tests := []struct {
		f                    datefmt.Format
		date, timed, morning string
	}{
		{datefmt.Format{}, "2026-03-05", "2026-03-05 14:30", "2026-03-05 00:05"},
		{datefmt.Format{Order: datefmt.ISO, Clock: datefmt.H12}, "2026-03-05", "2026-03-05 2:30 PM", "2026-03-05 12:05 AM"},
		{datefmt.Format{Order: datefmt.US, Clock: datefmt.H24}, "03/05/2026", "03/05/2026 14:30", "03/05/2026 00:05"},
		{datefmt.Format{Order: datefmt.EU, Clock: datefmt.H12}, "05/03/2026", "05/03/2026 2:30 PM", "05/03/2026 12:05 AM"},
	}
	for _, tt := range tests {
		if got := tt.f.Show(date); got != tt.date {
			t.Errorf("%+v.Show(date) = %q, want %q", tt.f, got, tt.date)
		}
		if got := tt.f.Show(timed); got != tt.timed {
			t.Errorf("%+v.Show(timed) = %q, want %q", tt.f, got, tt.timed)
		}
		if got := tt.f.Show(morning); got != tt.morning {
			t.Errorf("%+v.Show(morning) = %q, want %q", tt.f, got, tt.morning)
		}
	}
	if got := (datefmt.Format{}).Show(todo.Date{}); got != "" {
		t.Errorf("Show(zero) = %q, want \"\"", got)
	}
}

func TestParse(t *testing.T) {
	date := todo.NewDate(2026, time.December, 5)
	timed := todo.NewDateTime(2026, time.December, 5, 14, 30)
	us := datefmt.Format{Order: datefmt.US}
	eu := datefmt.Format{Order: datefmt.EU, Clock: datefmt.H12}
	tests := []struct {
		f    datefmt.Format
		in   string
		want todo.Date
	}{
		{datefmt.Format{}, "2026-12-05", date},
		{datefmt.Format{}, "  2026-12-05 ", date},
		{datefmt.Format{}, "2026-12-05 14:30", timed},
		{datefmt.Format{}, "2026-12-05T14:30", timed},
		{datefmt.Format{}, "2026-12-05 2:30 PM", timed},
		{datefmt.Format{}, "2026-12-05 2:30pm", timed},
		{datefmt.Format{}, "2026-12-05 2pm", todo.NewDateTime(2026, time.December, 5, 14, 0)},
		{datefmt.Format{}, "2026-12-05 12:00 am", todo.NewDateTime(2026, time.December, 5, 0, 0)},
		{datefmt.Format{}, "", todo.Date{}},
		{us, "12/05/2026", date},
		{us, "12/5/2026 14:30", timed},
		{us, "2026-12-05", date},
		{eu, "05/12/2026", date},
		{eu, "5.12.2026 2:30 PM", timed},
		{eu, "2026-12-05 14:30", timed},
	}
	for _, tt := range tests {
		got, err := tt.f.Parse(tt.in)
		if err != nil || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%+v.Parse(%q) = %v, %v; want %v", tt.f, tt.in, got, err, tt.want)
		}
	}
}

func TestParseRejects(t *testing.T) {
	us := datefmt.Format{Order: datefmt.US}
	tests := []struct {
		f  datefmt.Format
		in string
	}{
		{datefmt.Format{}, "tomorrow"},
		{datefmt.Format{}, "12/05/2026"}, // not ISO's order
		{datefmt.Format{}, "2026-13-01"},
		{datefmt.Format{}, "2026-02-30"},
		{datefmt.Format{}, "2026-12-05 25:00"},
		{datefmt.Format{}, "2026-12-05 noon"},
		{us, "13/05/2026"},
		{us, "05.12.2026"},
	}
	for _, tt := range tests {
		if got, err := tt.f.Parse(tt.in); err == nil {
			t.Errorf("%+v.Parse(%q) = %v, want an error", tt.f, tt.in, got)
		}
	}
}

func TestParseAt(t *testing.T) {
	wed := time.Date(2026, time.December, 16, 10, 0, 0, 0, time.UTC) // a Wednesday
	us := datefmt.Format{Order: datefmt.US}
	tests := []struct {
		f    datefmt.Format
		in   string
		want todo.Date
	}{
		{datefmt.Format{}, "", todo.Date{}},
		{datefmt.Format{}, "2026-12-05", todo.NewDate(2026, time.December, 5)},
		{us, "12/5/2026 2pm", todo.NewDateTime(2026, time.December, 5, 14, 0)},
		{datefmt.Format{}, "tomorrow", todo.NewDate(2026, time.December, 17)},
		{datefmt.Format{}, "  FRI ", todo.NewDate(2026, time.December, 18)},
		{datefmt.Format{}, "next week", todo.NewDate(2026, time.December, 21)},
		{datefmt.Format{}, "fri 2pm", todo.NewDateTime(2026, time.December, 18, 14, 0)},
		{datefmt.Format{}, "fri 2:30 PM", todo.NewDateTime(2026, time.December, 18, 14, 30)},
		{datefmt.Format{}, "tomorrow at 14:30", todo.NewDateTime(2026, time.December, 17, 14, 30)},
		{datefmt.Format{}, "in 3 days 9am", todo.NewDateTime(2026, time.December, 19, 9, 0)},
		{datefmt.Format{}, "dec 20 2027 2:30pm", todo.NewDateTime(2027, time.December, 20, 14, 30)},
		{datefmt.Format{}, "next fri at 2 pm", todo.NewDateTime(2026, time.December, 25, 14, 0)},
		{datefmt.Format{}, "today 00:00", todo.NewDateTime(2026, time.December, 16, 0, 0)},
	}
	for _, tt := range tests {
		got, err := tt.f.ParseAt(tt.in, wed, time.Monday, false)
		if err != nil || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%+v.ParseAt(%q) = %v, %v; want %v", tt.f, tt.in, got, err, tt.want)
		}
	}
}

func TestParseAtRejects(t *testing.T) {
	wed := time.Date(2026, time.December, 16, 10, 0, 0, 0, time.UTC)
	us := datefmt.Format{Order: datefmt.US}
	tests := []struct {
		f       datefmt.Format
		timed   bool
		in, err string
	}{
		{us, false, "someday", `"someday" isn't a date like 12/15/2026, tomorrow, fri or dec 20`},
		{datefmt.Format{}, false, " someday ", `"someday" isn't a date like 2026-12-15, tomorrow, fri or dec 20`},
		{datefmt.Format{}, true, "3pm", `"3pm" isn't a date like 2026-12-15 14:30, tomorrow, fri or dec 20`},
		{datefmt.Format{Order: datefmt.US, Clock: datefmt.H12}, true, "3pm", `"3pm" isn't a date like 12/15/2026 2:30 PM, tomorrow, fri or dec 20`},
		{datefmt.Format{}, false, "2pm", `"2pm" isn't a date like 2026-12-15, tomorrow, fri or dec 20`},
		{datefmt.Format{}, false, "at 2pm", ""},
		{datefmt.Format{}, false, "fri at", ""},
		{datefmt.Format{}, false, "fri 25:00", ""},
		{datefmt.Format{}, false, "fri noon", ""},
		{datefmt.Format{}, false, "past 7 days", ""},
	}
	for _, tt := range tests {
		got, err := tt.f.ParseAt(tt.in, wed, time.Monday, tt.timed)
		if err == nil {
			t.Errorf("ParseAt(%q) = %v, want an error", tt.in, got)
		} else if tt.err != "" && err.Error() != tt.err {
			t.Errorf("ParseAt(%q) error = %q, want %q", tt.in, err, tt.err)
		}
	}
}

// TestFirstDay types the day that an empty Date holds, which is refused
// rather than read as nothing typed.
func TestFirstDay(t *testing.T) {
	us := datefmt.Format{Order: datefmt.US}
	for _, in := range []string{"0001-01-01", "0001-01-01 14:30", "0001-01-01T00:00", "1/1/0001"} {
		if got, err := us.Parse(in); !errors.Is(err, todo.ErrNoDay) {
			t.Errorf("Parse(%q) = %v, %v; want ErrNoDay", in, got, err)
		}
		if got, err := us.ParseAt(in, time.Now(), time.Monday, true); !errors.Is(err, todo.ErrNoDay) {
			t.Errorf("ParseAt(%q) = %v, %v; want ErrNoDay", in, got, err)
		}
	}
	if got, err := us.Parse("0001-01-02"); err != nil || got != todo.NewDate(1, time.January, 2) {
		t.Errorf("Parse of the day after = %v, %v", got, err)
	}
}
