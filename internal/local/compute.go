package local

import (
	"slices"
	"strings"
	"time"

	"github.com/dsrosen6/todomux/internal/todo"
)

// computeView works out what v shows from the columns and tasks of its
// sources (tasks in creation order), at now with weeks starting on
// weekStart. It is pure, so view logic is tested without a database.
//
// yagni: no filters yet. now and weekStart are for relative dates.
func computeView(v todo.View, columns []todo.Column, tasks []todo.Task, now time.Time, weekStart time.Weekday) todo.ViewResult {
	r := todo.ViewResult{View: v, Columns: align(v.Sources, columns), Tasks: tasks}
	sortTasks(v.Sorts, r.Columns, r.Tasks)
	if v.Type == todo.ViewNumber {
		r.Number = aggregate(v.Number, r.Columns, r.Tasks)
	}
	return r
}

// aggregate reduces tasks to a Number view's number. Count and Sum of
// nothing are 0; Avg, Min and Max of no values are nil. Tasks without a
// value in the column are skipped, as are all tasks when the column is
// not a Number column of the view.
func aggregate(s todo.NumberSettings, columns []todo.ViewColumn, tasks []todo.Task) *float64 {
	if !s.Aggregate.NeedsColumn() {
		return new(float64(len(tasks)))
	}
	var values []float64
	if col, ok := numberColumn(columns, s.Column); ok {
		for _, t := range tasks {
			if v, ok := col.Value(t); ok {
				if n, ok := v.(todo.Number); ok {
					values = append(values, float64(n))
				}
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

// numberColumn returns the Number view column that has the column with
// the given ID as a member.
func numberColumn(columns []todo.ViewColumn, id todo.ColumnID) (todo.ViewColumn, bool) {
	for _, c := range columns {
		if c.Type == todo.TypeNumber && slices.ContainsFunc(c.Members, func(m todo.Column) bool { return m.ID == id }) {
			return c, true
		}
	}
	return todo.ViewColumn{}, false
}

// align lines up the sources' columns: columns of different sources with
// the same name (ignoring case) and type become one view column. Columns
// come in source order, and within a source in their own order; an aligned
// column sits where its first member does.
//
// yagni: order and visibility from the view's column entries arrive with
// ticket 12.
func align(sources []todo.CollectionID, columns []todo.Column) []todo.ViewColumn {
	var out []todo.ViewColumn
	for _, src := range sources {
		for _, c := range columns {
			if c.CollectionID != src {
				continue
			}
			i := indexAligned(out, c)
			if i < 0 {
				out = append(out, todo.ViewColumn{Name: c.Name, Type: c.Type})
				i = len(out) - 1
			}
			out[i].Members = append(out[i].Members, c)
		}
	}
	return out
}

// indexAligned returns the index of the view column that c lines up with,
// or -1. A column never lines up with another of its own collection.
func indexAligned(vcs []todo.ViewColumn, c todo.Column) int {
	for i, vc := range vcs {
		if vc.Type != c.Type || !strings.EqualFold(vc.Name, c.Name) {
			continue
		}
		if _, taken := vc.Member(c.CollectionID); !taken {
			return i
		}
	}
	return -1
}
