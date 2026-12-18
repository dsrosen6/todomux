package todo

import (
	"strings"
	"time"
)

// A Default is what one custom column starts as in each new task of its
// collection, like a field of Notion's default page template. It is a
// fixed Value, or for a Date column a relative Day resolved when each
// task is created. The zero Default is no default: the column starts
// empty.
type Default struct {
	// Value is a value of the column's type, stored as a task value is.
	Value Value `json:"value,omitzero"`
	// Day, for a Date column instead of Value, is a day relative to the
	// day a task is created, as words [RelativeDay] reads: "today",
	// "tomorrow", "fri", "in 3 days", "next week". It never has a time
	// of day.
	Day string `json:"day,omitzero"`
}

// IsZero reports whether d gives no default.
func (d Default) IsZero() bool { return IsEmpty(d.Value) && d.Day == "" }

// Resolve returns the value d gives a task created at now, with weeks
// starting on weekStart: Value, or the date Day names then. It is nil for
// no default.
func (d Default) Resolve(now time.Time, weekStart time.Weekday) Value {
	if d.Day != "" {
		day, ok := ParseDay(d.Day, now, weekStart)
		if !ok {
			return nil
		}
		return day
	}
	if IsEmpty(d.Value) {
		return nil
	}
	return d.Value
}

// ResolveDefaults returns the values a task created in c at now starts
// with: each of c's defaults, resolved. It is nil when c has none.
func (c Collection) ResolveDefaults(now time.Time, weekStart time.Weekday) map[ColumnID]Value {
	var values map[ColumnID]Value
	for id, d := range c.Defaults {
		v := d.Resolve(now, weekStart)
		if v == nil {
			continue
		}
		if values == nil {
			values = make(map[ColumnID]Value, len(c.Defaults))
		}
		values[id] = v
	}
	return values
}

// RelativeDay reports whether s names a day relative to today, as a
// [Default]'s Day: words [ParseDay] reads, except a month and day ("dec
// 20"), which names a fixed day. It returns the words in their stored
// form, lower case with single spaces.
func RelativeDay(s string) (string, bool) {
	words := strings.Fields(strings.ToLower(strings.ReplaceAll(s, ",", " ")))
	if len(words) == 0 {
		return "", false
	}
	ref := time.Date(2000, time.January, 1, 0, 0, 0, 0, time.UTC)
	if _, ok := ParseDay(strings.Join(words, " "), ref, time.Monday); !ok {
		return "", false
	}
	if _, ok := monthDay(words, DateOf(ref, false)); ok {
		return "", false
	}
	return strings.Join(words, " "), true
}
