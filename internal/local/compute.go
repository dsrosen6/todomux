package local

import (
	"time"

	"github.com/dsrosen6/todomux/internal/todo"
)

// computeView works out what v shows from the tasks of its sources (in
// creation order), at now with weeks starting on weekStart. It is pure, so
// view logic is tested without a database.
//
// yagni: no filters, sorts, alignment or aggregates yet; tasks keep
// creation order. now and weekStart are for relative dates.
func computeView(v todo.View, tasks []todo.Task, now time.Time, weekStart time.Weekday) todo.ViewResult {
	return todo.ViewResult{View: v, Tasks: tasks}
}
