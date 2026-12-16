package local

import (
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/dsrosen6/todomux/internal/todo"
)

// matcher tests tasks against a view's filter.
type matcher struct {
	// columns are the view's custom columns.
	columns []todo.ViewColumn
	// now and weekStart resolve relative dates.
	now       time.Time
	weekStart time.Weekday
}

// filterTasks returns the tasks f lets through, in their order, and how
// many it hid.
func (m matcher) filterTasks(f todo.Filter, tasks []todo.Task) (kept []todo.Task, hidden int) {
	if f.IsZero() {
		return tasks, 0
	}
	kept = make([]todo.Task, 0, len(tasks))
	for _, t := range tasks {
		if m.matchFilter(f, t) {
			kept = append(kept, t)
		}
	}
	return kept, len(tasks) - len(kept)
}

// matchFilter reports whether t meets f. A group with no conditions
// matches every task, whatever its join.
func (m matcher) matchFilter(f todo.Filter, t todo.Task) bool {
	if len(f.Conditions) == 0 {
		return true
	}
	or := f.Join == todo.Or
	for _, c := range f.Conditions {
		if m.matchCondition(c, t) == or {
			return or
		}
	}
	return !or
}

// matchCondition reports whether t meets c. A column the view doesn't
// have matches nothing: not even "is empty" or a negative operator.
func (m matcher) matchCondition(c todo.Condition, t todo.Task) bool {
	if c.Group != nil {
		return m.matchFilter(*c.Group, t)
	}
	col, ok := todo.FindColumn(m.columns, c.Column)
	if !ok {
		return false
	}
	var v todo.Value
	if c.Column == todo.TitleColumnID {
		v = todo.Text(t.Title)
	} else {
		v = t.Values[col.ID]
	}
	if todo.IsEmpty(v) {
		v = nil
	}

	switch c.Op {
	case todo.OpEmpty:
		return v == nil
	case todo.OpNotEmpty:
		return v != nil
	}
	switch col.Type {
	case todo.TypeText:
		return matchText(c, v)
	case todo.TypeNumber:
		return matchNumber(c, v)
	case todo.TypeCheckbox:
		checked := v != nil
		return checked == (c.Op == todo.OpChecked)
	case todo.TypeDate:
		return m.matchDate(c, v)
	case todo.TypeSelect, todo.TypeMultiSelect:
		return matchLabels(c, labelsOf(col.Column, v))
	case todo.TypeStatus:
		return matchStatus(c, col.Column, v)
	}
	return false
}

// matchText tests a Text value (nil when empty) ignoring case. Negative
// operators match an empty value.
func matchText(c todo.Condition, v todo.Value) bool {
	s, _ := v.(todo.Text)
	have := v != nil
	switch c.Op {
	case todo.OpIs:
		return have && strings.EqualFold(string(s), c.Text)
	case todo.OpIsNot:
		return !have || !strings.EqualFold(string(s), c.Text)
	case todo.OpContains:
		return have && strings.Contains(foldCase(string(s)), foldCase(c.Text))
	case todo.OpNotContains:
		return !have || !strings.Contains(foldCase(string(s)), foldCase(c.Text))
	}
	return false
}

// matchNumber tests a Number value (nil when empty). ≠ matches an empty
// value; the orderings don't.
func matchNumber(c todo.Condition, v todo.Value) bool {
	n, have := v.(todo.Number)
	x := float64(n)
	switch c.Op {
	case todo.OpEq:
		return have && x == c.Number
	case todo.OpNe:
		return !have || x != c.Number
	case todo.OpLt:
		return have && x < c.Number
	case todo.OpLe:
		return have && x <= c.Number
	case todo.OpGt:
		return have && x > c.Number
	case todo.OpGe:
		return have && x >= c.Number
	}
	return false
}

// matchDate tests a Date value (nil when empty) by day: a time of day is
// ignored, so 14:30 on the 15th "is" the 15th and isn't before it. A
// relative operand is worked out from the matcher's now and week start.
func (m matcher) matchDate(c todo.Condition, v todo.Value) bool {
	d, have := v.(todo.Date)
	if !have {
		return false
	}
	first, last := c.Date.Range(m.now, m.weekStart)
	day := d.DateOnly().Time
	from, to := first.Time, last.Time
	switch c.Op {
	case todo.OpIs, todo.OpWithin:
		return !day.Before(from) && !day.After(to)
	case todo.OpBefore:
		return day.Before(from)
	case todo.OpAfter:
		return day.After(to)
	case todo.OpOnOrBefore:
		return !day.After(to)
	case todo.OpOnOrAfter:
		return !day.Before(from)
	}
	return false
}

// labelsOf returns the labels of the options a Select or Multi-select
// value holds, looked up in its column. An ID the column no longer has
// is skipped.
func labelsOf(c todo.Column, v todo.Value) []string {
	var ids []todo.OptionID
	switch v := v.(type) {
	case todo.Select:
		ids = []todo.OptionID{todo.OptionID(v)}
	case todo.Status:
		ids = []todo.OptionID{todo.OptionID(v)}
	case todo.MultiSelect:
		ids = v
	}
	var out []string
	for _, id := range ids {
		if o, ok := c.Option(id); ok {
			out = append(out, o.Label)
		}
	}
	return out
}

// matchStatus tests a Status value (nil when empty) of column col: "is"
// and "is not" by the status's label, "is in" and "is not in" by its
// category's name.
func matchStatus(c todo.Condition, col todo.Column, v todo.Value) bool {
	if !c.Op.Categorical() {
		return matchLabels(c, labelsOf(col, v))
	}
	var have []string
	if s, ok := v.(todo.Status); ok {
		if k, ok := col.CategoryOf(todo.OptionID(s)); ok {
			have = []string{k.Name}
		}
	}
	op := todo.OpAnyOf
	if c.Op == todo.OpNotInCategory {
		op = todo.OpNoneOf
	}
	c.Op = op
	return matchLabels(c, have)
}

// matchLabels tests a Select or Multi-select value, as its labels,
// against the condition's labels, ignoring case. "None of" matches an
// empty value.
func matchLabels(c todo.Condition, have []string) bool {
	in := func(label string) bool {
		return slices.ContainsFunc(have, func(h string) bool { return strings.EqualFold(h, label) })
	}
	switch c.Op {
	case todo.OpAnyOf:
		return slices.ContainsFunc(c.Labels, in)
	case todo.OpNoneOf:
		return !slices.ContainsFunc(c.Labels, in)
	case todo.OpAllOf:
		return len(have) > 0 && !slices.ContainsFunc(c.Labels, func(l string) bool { return !in(l) })
	}
	return false
}

// foldCase returns s in a canonical case: every rune replaced by the smallest
// rune of its Unicode simple case-folding orbit. Two strings fold to the
// same text exactly when [strings.EqualFold] reports them equal, so
// substrings can be matched ignoring case.
func foldCase(s string) string {
	return strings.Map(func(r rune) rune {
		least := r
		for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
			least = min(least, f)
		}
		return least
	}, s)
}
