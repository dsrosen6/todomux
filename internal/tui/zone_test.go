package tui_test

import (
	"testing"
	"time"

	"github.com/dsrosen6/todomux/internal/local"
	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/datefmt"
)

// TestDatesInClientZone shows that the app sends its zone and week start
// with the calls behind a new task and the task page, with the service's
// clock in another zone.
func TestDatesInClientZone(t *testing.T) {
	test(t, func(t *testing.T) {
		// 2000-01-01 00:00 UTC, a Saturday, is still Friday at UTC-6.
		svc := localtest.New(t, local.WithClock(func() time.Time { return time.Now().UTC() }))
		v := arrangeChecklist(t, svc)
		due := mustAddColumn(t, svc, v.Collection, "Due", todo.TypeDate)
		if _, err := svc.SetDefault(t.Context(), due.ID, todo.Default{Day: "next week"}); err != nil {
			t.Fatal(err)
		}
		h := start(t, svc, 120, 40,
			tui.WithQueryOptions(todo.QueryOptions{Zone: time.FixedZone("UTC-6", -6*60*60), WeekStart: time.Saturday}),
			tui.WithDateFormat(datefmt.Format{Order: datefmt.ISO, Clock: datefmt.H24}))
		h.press("a")
		h.typeText("Milk")
		h.press("enter", "esc", "o")
		// Friday ends a week that starts on Saturday: next week is
		// tomorrow, but for the service's date it would be the 8th.
		h.wantScreen("Due", "2000-01-01", "1999-12-31 18:00")
		h.noScreen("2000-01-08", "2000-01-01 00:00")
	})
}
