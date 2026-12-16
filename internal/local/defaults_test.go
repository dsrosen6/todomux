package local_test

import (
	"testing"
	"time"

	"github.com/dsrosen6/todomux/internal/local"
	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
)

// TestRelativeDefaultsResolveAtCreation shows that a relative default is
// worked out from the service's clock and week start when each task is
// created, not when the default was set.
func TestRelativeDefaultsResolveAtCreation(t *testing.T) {
	now := time.Date(2026, time.December, 16, 10, 0, 0, 0, time.UTC) // a Wednesday
	for _, tc := range []struct {
		weekStart time.Weekday
		want      todo.Date
	}{
		{time.Monday, todo.NewDate(2026, time.December, 21)},
		{time.Sunday, todo.NewDate(2026, time.December, 20)},
	} {
		svc := localtest.New(t, local.WithClock(func() time.Time { return now }), local.WithWeekStart(tc.weekStart))
		ctx := t.Context()
		c, err := svc.CreateCollection(ctx, "Work")
		if err != nil {
			t.Fatal(err)
		}
		due, err := svc.AddColumn(ctx, todo.Column{CollectionID: c.ID, Name: "Due", Type: todo.TypeDate})
		if err != nil {
			t.Fatal(err)
		}
		review, err := svc.AddColumn(ctx, todo.Column{CollectionID: c.ID, Name: "Review", Type: todo.TypeDate})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.SetDefault(ctx, due.ID, todo.Default{Day: "fri"}); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.SetDefault(ctx, review.ID, todo.Default{Day: "next week"}); err != nil {
			t.Fatal(err)
		}

		first, err := svc.CreateTask(ctx, todo.Task{CollectionID: c.ID, Title: "First"})
		if err != nil {
			t.Fatal(err)
		}
		now = now.AddDate(0, 0, 3) // Saturday
		second, err := svc.CreateTask(ctx, todo.Task{CollectionID: c.ID, Title: "Second"})
		if err != nil {
			t.Fatal(err)
		}
		now = now.AddDate(0, 0, -3)

		if got, want := first.Values[due.ID], todo.NewDate(2026, time.December, 18); got != want {
			t.Errorf("week start %v: first task Due = %v, want %v", tc.weekStart, got, want)
		}
		if got, want := second.Values[due.ID], todo.NewDate(2026, time.December, 25); got != want {
			t.Errorf("week start %v: second task Due = %v, want %v", tc.weekStart, got, want)
		}
		if got := first.Values[review.ID]; got != tc.want {
			t.Errorf("week start %v: first task Review = %v, want %v", tc.weekStart, got, tc.want)
		}
	}
}
