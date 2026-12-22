package todo

import (
	"reflect"
	"slices"
	"strings"
	"time"
)

// NewTaskValues returns the values a task added in a view with filter f
// starts with, so that the view shows it: one for each column where f
// plainly means one value. They go before the collection's defaults. nil
// means that the column starts empty, whatever its default.
//
// Only the conditions of an And filter count, not those in its nested
// groups. (With a single condition there is nothing to join, so its Join
// doesn't matter.) A condition gives a value when it says what the value
// is: checked or unchecked, "is" or "=" one value, "has all of" some
// options, or a category, for its first status. A Date "is within" a range
// gives today, if that is in the range. Other operators give none, and nor
// do conditions on built-in columns. Conditions that give one column
// different values give it none.
//
// columns are the view's, and relative dates are worked out at now with
// weeks starting on weekStart. A task given the values may still not meet
// f.
func (f Filter) NewTaskValues(columns []ViewColumn, now time.Time, weekStart time.Weekday) map[ColumnID]Value {
	if f.Join == Or && len(f.Conditions) > 1 {
		return nil
	}
	values := map[ColumnID]Value{}
	var unclear []ColumnID
	for _, c := range f.Conditions {
		if c.Group != nil || !IsCustom(c.Column) {
			continue
		}
		col, ok := FindColumn(columns, c.Column)
		if !ok {
			continue
		}
		v, ok := c.meant(col.Column, now, weekStart)
		if !ok {
			continue
		}
		if was, ok := values[col.ID]; ok && !reflect.DeepEqual(was, v) {
			unclear = append(unclear, col.ID)
			continue
		}
		values[col.ID] = v
	}
	for _, id := range unclear {
		delete(values, id)
	}
	if len(values) == 0 {
		return nil
	}
	return values
}

// meant returns the value of column col that c plainly means, nil for an
// empty one. ok is false when it means none in particular.
func (c Condition) meant(col Column, now time.Time, weekStart time.Weekday) (v Value, ok bool) {
	switch {
	case col.Type == TypeCheckbox && c.Op == OpChecked:
		return Checkbox(true), true
	case col.Type == TypeCheckbox && c.Op == OpUnchecked:
		return nil, true
	case col.Type == TypeText && c.Op == OpIs:
		v = Text(c.Text)
	case col.Type == TypeNumber && c.Op == OpEq:
		v = Number(c.Number)
	case col.Type == TypeDate && c.Op == OpIs:
		v, _ = c.Date.Range(now, weekStart)
	case col.Type == TypeDate && c.Op == OpWithin:
		today := DateOf(now, false)
		first, last := c.Date.Range(now, weekStart)
		if today.Time.Before(first.Time) || today.Time.After(last.Time) {
			return nil, false
		}
		v = today
	case c.Op == OpAnyOf && len(c.Labels) == 1, col.Type == TypeMultiSelect && c.Op == OpAllOf:
		v = col.labeled(c.Labels)
	case col.Type == TypeStatus && c.Op == OpInCategory && len(c.Labels) == 1:
		for _, k := range col.Categories {
			if strings.EqualFold(k.Name, c.Labels[0]) && len(k.Statuses) > 0 {
				v = Status(k.Statuses[0].ID)
			}
		}
	}
	return v, !IsEmpty(v)
}

// labeled returns the value of a Select, Multi-select or Status column that
// has the options with the given labels, ignoring case, or nil if one of
// them isn't there. Only a Multi-select takes more than one.
func (c Column) labeled(labels []string) Value {
	options := c.Options
	if c.Type == TypeStatus {
		options = c.Statuses()
	}
	var ids MultiSelect
	for _, o := range options {
		if slices.ContainsFunc(labels, func(l string) bool { return strings.EqualFold(l, o.Label) }) {
			ids = append(ids, o.ID)
		}
	}
	for _, l := range labels {
		if !slices.ContainsFunc(options, func(o Option) bool { return strings.EqualFold(l, o.Label) }) {
			return nil
		}
	}
	switch {
	case len(ids) == 0:
		return nil
	case c.Type == TypeMultiSelect:
		return ids
	case c.Type == TypeStatus:
		return Status(ids[0])
	}
	return Select(ids[0])
}
