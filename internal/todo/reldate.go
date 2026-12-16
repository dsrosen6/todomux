package todo

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// A DateOperand is what a Date condition compares with: a fixed day, or a
// [Relative] date worked out each time the view is queried, from the
// local wall-clock time and the week start (see [DateOperand.Range]).
// Comparisons are by day, ignoring any time of day.
//
// A single day (a fixed day, or [RelDay]) goes with is, is before, is
// after, is on or before and is on or after. A range ([RelWeek],
// [RelMonth], [RelPastDays], [RelNextDays]) goes only with [OpWithin].
type DateOperand struct {
	// Day is a fixed date with no time of day. It is unset when Relative
	// is set.
	Day Date
	// Relative, when set, makes the operand a relative date.
	Relative Relative
	// Offset qualifies Relative; see each [Relative] for its meaning.
	Offset int
}

// Relative says what a relative [DateOperand] counts from, and how its
// Offset reads. Its string form is stable: it is how views store it.
type Relative string

const (
	// RelDay is the day Offset days from today: 0 is today, 1 tomorrow,
	// -1 yesterday, -3 three days ago.
	RelDay Relative = "today"
	// RelWeek is the week Offset weeks from this one (-1 last week, 0
	// this week, 1 next week), starting on the query's week start.
	RelWeek Relative = "week"
	// RelMonth is the calendar month Offset months from this one (-1
	// last month, 0 this month, 1 next month).
	RelMonth Relative = "month"
	// RelPastDays is the Offset days ending today, today included: "past
	// 7 days" is today and the six days before it. Offset is at least 1.
	RelPastDays Relative = "past_days"
	// RelNextDays is the Offset days starting today, today included:
	// "next 7 days" is today and the six days after it. Offset is at
	// least 1.
	RelNextDays Relative = "next_days"
)

// maxOffset bounds a relative date's offset: about 270 years of days,
// far beyond any real filter, and safely inside time arithmetic.
const maxOffset = 100_000

// IsZero reports whether d gives no date.
func (d DateOperand) IsZero() bool { return d.Day.IsZero() && d.Relative == "" }

// IsRange reports whether d is a range of days, for [OpWithin], rather
// than a single day.
func (d DateOperand) IsRange() bool {
	switch d.Relative {
	case RelWeek, RelMonth, RelPastDays, RelNextDays:
		return true
	}
	return false
}

// Range returns the first and last days d covers, both included and
// with no time of day, for a query made at now with weeks starting on
// weekStart. A single day gives the same day twice. Today is the date of
// now's wall clock, in now's location.
func (d DateOperand) Range(now time.Time, weekStart time.Weekday) (first, last Date) {
	y, m, day := now.Date()
	today := func(days int) Date { return NewDate(y, m, day+days) }
	switch d.Relative {
	case "":
		d := d.Day.DateOnly()
		return d, d
	case RelDay:
		return today(d.Offset), today(d.Offset)
	case RelWeek:
		into := (int(now.Weekday()) - int(weekStart) + 7) % 7
		start := -into + 7*d.Offset
		return today(start), today(start + 6)
	case RelMonth:
		return NewDate(y, m+time.Month(d.Offset), 1), NewDate(y, m+time.Month(d.Offset)+1, 0)
	case RelPastDays:
		return today(1 - d.Offset), today(0)
	case RelNextDays:
		return today(0), today(d.Offset - 1)
	}
	return Date{}, Date{}
}

// check reports whether d is a well-formed operand: a range when within
// is set (for [OpWithin]) and a single day otherwise. Errors wrap
// [ErrInvalid].
func (d DateOperand) check(within bool) error {
	switch {
	case d.IsZero():
		return fmt.Errorf("no date: %w", ErrInvalid)
	case d.Relative == "":
		if d.Offset != 0 {
			return fmt.Errorf("a fixed date has no offset: %w", ErrInvalid)
		}
		if d.Day.HasTime {
			return fmt.Errorf("dates compare by day, not time: %w", ErrInvalid)
		}
	case !d.Day.IsZero():
		return fmt.Errorf("relative date %q also has a fixed day: %w", d.Relative, ErrInvalid)
	}
	switch d.Relative {
	case "", RelDay:
	case RelWeek, RelMonth:
		if d.Offset < -1 || d.Offset > 1 {
			return fmt.Errorf("relative %s offset %d: want -1, 0 or 1: %w", d.Relative, d.Offset, ErrInvalid)
		}
	case RelPastDays, RelNextDays:
		if d.Offset < 1 {
			return fmt.Errorf("relative %s offset %d: want at least 1: %w", d.Relative, d.Offset, ErrInvalid)
		}
	default:
		return fmt.Errorf("unknown relative date %q: %w", d.Relative, ErrInvalid)
	}
	if d.Offset < -maxOffset || d.Offset > maxOffset {
		return fmt.Errorf("relative date offset %d: want at most %d days: %w", d.Offset, maxOffset, ErrInvalid)
	}
	if within && !d.IsRange() {
		return fmt.Errorf("%q is a single day; is within takes a range such as this week: %w", d, ErrInvalid)
	}
	if !within && d.IsRange() {
		return fmt.Errorf("%q is a range; only is within takes one: %w", d, ErrInvalid)
	}
	return nil
}

// String returns d as words, as [ParseRelative] reads them: "today",
// "3 days ago", "next week", "past 7 days". A fixed day is in its ISO
// form.
func (d DateOperand) String() string {
	n := d.Offset
	switch d.Relative {
	case "":
		return d.Day.String()
	case RelDay:
		switch {
		case n == 0:
			return "today"
		case n == 1:
			return "tomorrow"
		case n == -1:
			return "yesterday"
		case n < 0:
			return days(-n) + " ago"
		default:
			return days(n) + " from now"
		}
	case RelWeek, RelMonth:
		unit := "week"
		if d.Relative == RelMonth {
			unit = "month"
		}
		switch n {
		case -1:
			return "last " + unit
		case 0:
			return "this " + unit
		case 1:
			return "next " + unit
		}
		return fmt.Sprintf("%s %+d", unit, n)
	case RelPastDays:
		return "past " + days(n)
	case RelNextDays:
		return "next " + days(n)
	}
	return string(d.Relative)
}

// days returns "1 day" or "n days".
func days(n int) string {
	if n == 1 {
		return "1 day"
	}
	return strconv.Itoa(n) + " days"
}

// ParseRelative reads a relative date written as words, ignoring case and
// extra spaces: "today", "tomorrow", "yesterday", "N days ago", "N days
// from now", "this week", "last week", "next week", the same for
// "month", "past N days" and "next N days". It reports false for
// anything else, a fixed date included.
func ParseRelative(s string) (DateOperand, bool) {
	words := strings.Fields(strings.ToLower(s))
	switch strings.Join(words, " ") {
	case "today":
		return DateOperand{Relative: RelDay}, true
	case "tomorrow":
		return DateOperand{Relative: RelDay, Offset: 1}, true
	case "yesterday":
		return DateOperand{Relative: RelDay, Offset: -1}, true
	}
	switch len(words) {
	case 2:
		var off int
		switch words[0] {
		case "last":
			off = -1
		case "this":
			off = 0
		case "next":
			off = 1
		default:
			return DateOperand{}, false
		}
		switch words[1] {
		case "week":
			return DateOperand{Relative: RelWeek, Offset: off}, true
		case "month":
			return DateOperand{Relative: RelMonth, Offset: off}, true
		}
	case 3:
		// N days ago; past N days; next N days
		if n, ok := count(words[0], words[1]); ok && words[2] == "ago" {
			return DateOperand{Relative: RelDay, Offset: -n}, true
		}
		n, ok := count(words[1], words[2])
		switch {
		case ok && words[0] == "past":
			return DateOperand{Relative: RelPastDays, Offset: n}, true
		case ok && words[0] == "next":
			return DateOperand{Relative: RelNextDays, Offset: n}, true
		}
	case 4:
		// N days from now
		if n, ok := count(words[0], words[1]); ok && words[2] == "from" && words[3] == "now" {
			return DateOperand{Relative: RelDay, Offset: n}, true
		}
	}
	return DateOperand{}, false
}

// count reads "N days" (or "1 day") as N, a whole number from 1 to
// maxOffset.
func count(num, unit string) (int, bool) {
	n, err := strconv.Atoi(num)
	if err != nil || n < 1 || n > maxOffset {
		return 0, false
	}
	if unit != "days" && !(unit == "day" && n == 1) {
		return 0, false
	}
	return n, true
}
