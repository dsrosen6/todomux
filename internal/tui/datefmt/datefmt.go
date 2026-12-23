// Package datefmt shows and reads Date values the way the user configured:
// the date_format (iso, us, eu) and time_format (24h, 12h) settings.
package datefmt

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/dsrosen6/todomux/internal/todo"
)

// Order is the date_format setting: the order of a date's parts.
type Order string

const (
	ISO Order = "iso" // 2026-12-15
	US  Order = "us"  // 12/15/2026
	EU  Order = "eu"  // 15/12/2026
)

// Clock is the time_format setting.
type Clock string

const (
	H24 Clock = "24h" // 14:30
	H12 Clock = "12h" // 2:30 PM
)

// Format is how dates are shown and read. The zero Format is ISO with a
// 24-hour clock.
type Format struct {
	Order Order
	Clock Clock
}

func (f Format) dateLayout() string {
	switch f.Order {
	case US:
		return "01/02/2006"
	case EU:
		return "02/01/2006"
	}
	return "2006-01-02"
}

func (f Format) timeLayout() string {
	if f.Clock == H12 {
		return "3:04 PM"
	}
	return "15:04"
}

// Show returns d as the user reads it, such as "12/15/2026 2:30 PM". The
// zero Date shows as "".
func (f Format) Show(d todo.Date) string {
	if d.IsZero() {
		return ""
	}
	if !d.HasTime {
		return d.Time.Format(f.dateLayout())
	}
	return d.Time.Format(f.dateLayout() + " " + f.timeLayout())
}

// Example returns how a date is typed, with a time when withTime is set,
// for hints and error messages.
func (f Format) Example(withTime bool) string {
	ex := todo.NewDate(2026, time.December, 15)
	if withTime {
		ex = todo.NewDateTime(2026, time.December, 15, 14, 30)
	}
	return f.Show(ex)
}

// Parse reads a typed date: ISO ("2026-12-15", "2026-12-15 14:30" or
// "2026-12-15T14:30") or the configured order ("12/15/2026"), optionally
// followed by a time in either clock ("14:30", "2:30 PM", "2pm"). Blank
// text is the zero Date, and the day that would be one too is
// [todo.ErrNoDay]. The result has a time only when one was typed.
func (f Format) Parse(s string) (todo.Date, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return todo.Date{}, nil
	}
	datePart, timePart, _ := strings.Cut(s, " ")
	if d, t, ok := strings.Cut(datePart, "T"); ok && timePart == "" {
		datePart, timePart = d, t
	}
	day, ok := f.parseDate(datePart)
	if !ok {
		return todo.Date{}, f.errorFor(s)
	}
	if err := todo.DateOf(day, false).CheckDay(); err != nil {
		return todo.Date{}, err
	}
	timePart = strings.TrimSpace(timePart)
	if timePart == "" {
		return todo.DateOf(day, false), nil
	}
	clock, ok := parseTime(timePart)
	if !ok {
		return todo.Date{}, f.errorFor(s)
	}
	return todo.NewDateTime(day.Year(), day.Month(), day.Day(), clock.Hour(), clock.Minute()), nil
}

// ParseAt is [Format.Parse] that also reads words naming a day, as
// [todo.ParseDay] does ("tomorrow", "fri", "in 3 days", "dec 20"),
// resolved at now with weeks starting on weekStart, each optionally
// followed by a time ("fri 2pm", "tomorrow at 14:30"). The result is a
// fixed date. Blank text is the zero Date. withTime says that a time of day
// is wanted too, for the example in the error; the caller refuses one that
// isn't.
func (f Format) ParseAt(s string, now time.Time, weekStart time.Weekday, withTime bool) (todo.Date, error) {
	s = strings.TrimSpace(s)
	if d, err := f.Parse(s); err == nil || errors.Is(err, todo.ErrNoDay) {
		return d, err
	}
	if d, ok := todo.ParseDay(s, now, weekStart); ok {
		return d, nil
	}
	// A time at the end: one word ("2pm", "14:30") or two ("2:30 pm").
	words := strings.Fields(s)
	for n := 1; n <= 2 && n < len(words); n++ {
		clock, ok := parseTime(strings.Join(words[len(words)-n:], ""))
		if !ok {
			continue
		}
		rest := words[:len(words)-n]
		if len(rest) > 1 && strings.EqualFold(rest[len(rest)-1], "at") {
			rest = rest[:len(rest)-1]
		}
		if d, ok := todo.ParseDay(strings.Join(rest, " "), now, weekStart); ok {
			y, m, day := d.Time.Date()
			return todo.NewDateTime(y, m, day, clock.Hour(), clock.Minute()), nil
		}
	}
	return todo.Date{}, fmt.Errorf("%q isn't a date like %s, tomorrow, fri or dec 20", s, f.Example(withTime))
}

// RelativeWithTime reports whether s, a date with a time, starts with
// words that follow the day, as in "fri 2pm" or "today at 9:30 am". A
// [todo.Default] can't be one: what follows the day has no time of day.
func RelativeWithTime(s string) bool {
	words := strings.Fields(s)
	for n := 1; n <= 2 && n < len(words); n++ {
		rest := words[:len(words)-n]
		if len(rest) > 1 && strings.EqualFold(rest[len(rest)-1], "at") {
			rest = rest[:len(rest)-1]
		}
		if _, ok := todo.RelativeDay(strings.Join(rest, " ")); ok {
			return true
		}
	}
	return false
}

func (f Format) parseDate(s string) (time.Time, bool) {
	layouts := []string{"2006-01-02"}
	switch f.Order {
	case US:
		layouts = append(layouts, "1/2/2006")
	case EU:
		layouts = append(layouts, "2/1/2006", "2.1.2006")
	}
	for _, l := range layouts {
		if t, err := time.Parse(l, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// parseTime reads a time of day in either clock. Case and the space
// before am/pm don't matter.
func parseTime(s string) (time.Time, bool) {
	s = strings.ToLower(strings.ReplaceAll(s, " ", ""))
	for _, l := range []string{"15:04", "3:04pm", "3pm"} {
		if t, err := time.Parse(l, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func (f Format) errorFor(s string) error {
	want := f.Example(false)
	if f.Order != ISO && f.Order != "" {
		want += " or 2026-12-15"
	}
	return fmt.Errorf("%q isn't a date like %s", s, want)
}
