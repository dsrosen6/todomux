package local

import (
	"cmp"
	"slices"
	"time"

	"github.com/dsrosen6/todomux/internal/todo"
)

// computeView works out what v shows from its collection's columns
// (custom, then Created and Updated) and tasks (in their own order), at
// now with weeks starting on weekStart: relative dates in the filter
// count from now's wall-clock date. It is pure, so view logic is tested without a database.
func computeView(v todo.View, columns []todo.Column, tasks []todo.Task, now time.Time, weekStart time.Weekday) todo.ViewResult {
	// Hidden columns stay in r.Columns, flagged, so filters and sorts
	// still work on them.
	r := todo.ViewResult{View: v}
	r.Columns = arrange(columns, v.Columns)
	r.Tasks, r.Hidden = matcher{r.Columns, now, weekStart}.filterTasks(v.Filter, tasks)
	sortTasks(v.Sorts, r.Columns, r.Tasks)
	if v.Type == todo.ViewNumber {
		r.Number = aggregate(v.Number, r.Columns, r.Tasks)
	}
	return r
}

// aggregate reduces tasks to a Number view's number. Count and Sum of
// nothing are 0; Avg, Min and Max of no values are nil, and so is each but
// Count when the column is not a Number column of the view. Tasks without
// a value in the column are skipped.
func aggregate(s todo.NumberSettings, columns []todo.ViewColumn, tasks []todo.Task) *float64 {
	if !s.Aggregate.NeedsColumn() {
		return new(float64(len(tasks)))
	}
	col, ok := numberColumn(columns, s.Column)
	if !ok {
		return nil
	}
	var values []float64
	for _, t := range tasks {
		if v, ok := col.Value(t); ok {
			if n, ok := v.(todo.Number); ok {
				values = append(values, float64(n))
			}
		}
	}
	var sum float64
	for _, v := range values {
		sum += v
	}
	switch {
	case s.Aggregate == todo.AggSum:
		return new(sum)
	case len(values) == 0:
		return nil
	case s.Aggregate == todo.AggAvg:
		return new(sum / float64(len(values)))
	case s.Aggregate == todo.AggMin:
		return new(slices.Min(values))
	case s.Aggregate == todo.AggMax:
		return new(slices.Max(values))
	}
	return nil
}

// numberColumn returns the Number view column with the given ID.
func numberColumn(columns []todo.ViewColumn, id todo.ColumnID) (todo.ViewColumn, bool) {
	i := slices.IndexFunc(columns, func(c todo.ViewColumn) bool { return c.ID == id && c.Type == todo.TypeNumber })
	if i < 0 {
		return todo.ViewColumn{}, false
	}
	return columns[i], true
}

// arrange orders a collection's columns by the view's column entries and
// flags the hidden ones. Columns with no entry follow, in their own
// order: shown, except the body, Created and Updated, which are hidden
// until an entry shows them.
func arrange(cols []todo.Column, entries []todo.ColumnEntry) []todo.ViewColumn {
	entry := func(id todo.ColumnID) int {
		return slices.IndexFunc(entries, func(e todo.ColumnEntry) bool { return e.Column == id })
	}
	unlisted := len(entries)
	at := func(c todo.ViewColumn) int {
		if p := entry(c.ID); p >= 0 {
			return p
		}
		return unlisted
	}
	if len(cols) == 0 {
		return nil
	}
	out := make([]todo.ViewColumn, len(cols))
	for i, c := range cols {
		out[i] = todo.ViewColumn{Column: c, Hidden: todo.HiddenByDefault(c.ID)}
		if p := entry(c.ID); p >= 0 {
			out[i].Hidden = entries[p].Hidden
		}
	}
	slices.SortStableFunc(out, func(a, b todo.ViewColumn) int { return cmp.Compare(at(a), at(b)) })
	return out
}
