package local

import (
	"strings"
	"time"

	"github.com/dsrosen6/todomux/internal/todo"
)

// computeView works out what v shows from the columns and tasks of its
// sources (tasks in creation order), at now with weeks starting on
// weekStart. It is pure, so view logic is tested without a database.
//
// yagni: no filters, sorts or aggregates yet; tasks keep creation order.
// now and weekStart are for relative dates.
func computeView(v todo.View, columns []todo.Column, tasks []todo.Task, now time.Time, weekStart time.Weekday) todo.ViewResult {
	return todo.ViewResult{View: v, Columns: align(v.Sources, columns), Tasks: tasks}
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
