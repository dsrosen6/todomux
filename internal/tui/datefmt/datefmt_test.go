package datefmt_test

import (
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
