package todo

import (
	"strconv"
	"strings"
	"time"
)

// ParseDay reads words that name one day, as typed into a Date cell, and
// returns that day with no time of day. It is resolved once, at now (in
// now's location), with weeks starting on weekStart; the result is a fixed
// date, unlike a relative [DateOperand]. Case and extra spaces don't
// matter. It reads:
//
//   - the single days [ParseRelative] reads: "today", "tomorrow",
//     "yesterday", "3 days ago", "3 days from now";
//   - a period's first day: "this week", "next week", "last month";
//   - "in 3 days", "in 2 weeks";
//   - a weekday, "fri" or "friday" (also "this fri"): the next one, today
//     included; "next fri" is a week after that;
//   - a month and day, "dec 20", "20 dec", "december 20th": the next one,
//     today included; with a year, "dec 20 2027" or "dec 20, 2027", that
//     day.
//
// It reports false for anything else, a fixed date such as "2026-12-20"
// included. A range such as "past 7 days" names no single day.
func ParseDay(s string, now time.Time, weekStart time.Weekday) (Date, bool) {
	words := strings.Fields(strings.ToLower(strings.ReplaceAll(s, ",", " ")))
	if len(words) == 0 {
		return Date{}, false
	}
	if rel, ok := ParseRelative(strings.Join(words, " ")); ok {
		switch rel.Relative {
		case RelDay, RelWeek, RelMonth:
			first, _ := rel.Range(now, weekStart)
			return first, true
		}
		return Date{}, false
	}
	y, m, d := now.Date()
	today := func(n int) Date { return NewDate(y, m, d+n) }

	if words[0] == "in" && len(words) == 3 {
		n, err := strconv.Atoi(words[1])
		if err != nil || n < 1 {
			return Date{}, false
		}
		switch {
		case (words[2] == "days" || words[2] == "day" && n == 1) && n <= maxOffset:
			return today(n), true
		case (words[2] == "weeks" || words[2] == "week" && n == 1) && n <= maxOffset/7:
			return today(7 * n), true
		}
		return Date{}, false
	}

	qualified, next := false, false
	if words[0] == "this" || words[0] == "next" {
		if len(words) != 2 {
			return Date{}, false
		}
		qualified, next = true, words[0] == "next"
		words = words[1:]
	}
	if wd, ok := weekdays[words[0]]; ok && len(words) == 1 {
		n := (int(wd) - int(now.Weekday()) + 7) % 7
		if next {
			n += 7
		}
		return today(n), true
	}
	if qualified {
		return Date{}, false
	}
	return monthDay(words, today(0))
}

// monthDay reads "dec 20" or "20 dec", optionally followed by a year. With
// no year it is the first such day on or after today.
func monthDay(words []string, today Date) (Date, bool) {
	if len(words) != 2 && len(words) != 3 {
		return Date{}, false
	}
	m, ok := months[words[0]]
	day, dayOK := dayOfMonth(words[1])
	if !ok {
		m, ok = months[words[1]]
		day, dayOK = dayOfMonth(words[0])
	}
	if !ok || !dayOK {
		return Date{}, false
	}
	valid := func(y int) (Date, bool) {
		d := NewDate(y, m, day)
		return d, d.Time.Day() == day
	}
	if len(words) == 3 {
		y, err := strconv.Atoi(words[2])
		if err != nil || len(words[2]) != 4 || y < 1000 {
			return Date{}, false
		}
		return valid(y)
	}
	// February 29 may be up to eight years away (2096 to 2104).
	for y := today.Time.Year(); y <= today.Time.Year()+8; y++ {
		if d, ok := valid(y); ok && !d.Time.Before(today.Time) {
			return d, true
		}
	}
	return Date{}, false
}

// dayOfMonth reads a day of the month, 1 to 31, with an optional ordinal
// suffix: "20", "20th", "1st".
func dayOfMonth(s string) (int, bool) {
	for _, suffix := range []string{"st", "nd", "rd", "th"} {
		if t, ok := strings.CutSuffix(s, suffix); ok {
			s = t
			break
		}
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 || n > 31 || s[0] == '+' || s[0] == '-' {
		return 0, false
	}
	return n, true
}

var weekdays = map[string]time.Weekday{
	"sun": time.Sunday, "sunday": time.Sunday,
	"mon": time.Monday, "monday": time.Monday,
	"tue": time.Tuesday, "tues": time.Tuesday, "tuesday": time.Tuesday,
	"wed": time.Wednesday, "wednesday": time.Wednesday,
	"thu": time.Thursday, "thur": time.Thursday, "thurs": time.Thursday, "thursday": time.Thursday,
	"fri": time.Friday, "friday": time.Friday,
	"sat": time.Saturday, "saturday": time.Saturday,
}

var months = map[string]time.Month{
	"jan": time.January, "january": time.January,
	"feb": time.February, "february": time.February,
	"mar": time.March, "march": time.March,
	"apr": time.April, "april": time.April,
	"may": time.May,
	"jun": time.June, "june": time.June,
	"jul": time.July, "july": time.July,
	"aug": time.August, "august": time.August,
	"sep": time.September, "sept": time.September, "september": time.September,
	"oct": time.October, "october": time.October,
	"nov": time.November, "november": time.November,
	"dec": time.December, "december": time.December,
}
