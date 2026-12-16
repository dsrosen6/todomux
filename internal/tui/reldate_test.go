package tui_test

import (
	"reflect"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dsrosen6/todomux/internal/local"
	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/datefmt"
)

// dayFrom returns the local date offset days from now, as an ISO date.
func dayFrom(now time.Time, offset int) string {
	y, m, d := now.Date()
	return todo.NewDate(y, m, d+offset).String()
}

// filterWork sets the Work view's filter to one condition on Due.
func filterWork(t *testing.T, svc todo.Service, v todo.View, op todo.Operator, d todo.DateOperand) {
	t.Helper()
	r, err := svc.QueryView(t.Context(), v.ID, todo.QueryOptions{})
	if err != nil {
		t.Fatal(err)
	}
	due, ok := todo.FindColumn(r.Columns, r.Columns[0].Members[0].ID)
	if !ok || due.Name != "Due" {
		t.Fatalf("Work's first column is %q, want Due", due.Name)
	}
	v.Filter = todo.Filter{Conditions: []todo.Condition{{Column: due.Members[0].ID, Op: op, Date: d}}}
	mustSaveView(t, svc, v)
}

func TestRelativeFilterRequeriesAtMidnight(t *testing.T) {
	test(t, func(t *testing.T) {
		// Polls are rare, so only the midnight timer can tell the
		// widget about the new day.
		svc := localtest.New(t, local.WithPollInterval(1000*time.Hour))
		now := time.Now()
		v := arrangeWork(t, svc,
			workRow{title: "Yesterday", due: dayFrom(now, -1)},
			workRow{title: "Today", due: dayFrom(now, 0)},
			workRow{title: "Tomorrow", due: dayFrom(now, 1)})
		filterWork(t, svc, v, todo.OpIs, todo.DateOperand{Relative: todo.RelDay})
		h := start(t, svc, 80, 24, tui.WithDateFormat(datefmt.Format{Order: datefmt.ISO, Clock: datefmt.H24}))
		h.wantScreen("Today")
		h.noScreen("Yesterday", "Tomorrow")

		y, m, d := now.Date()
		synctest.Sleep(time.Until(time.Date(y, m, d+1, 0, 0, 0, 0, now.Location())) - time.Second)
		h.settle()
		h.wantScreen("Today")
		h.noScreen("Tomorrow")

		// At midnight, tomorrow becomes today without a key press.
		synctest.Sleep(time.Second)
		h.settle()
		h.wantScreen("Tomorrow")
		h.noScreen("Yesterday", dayFrom(now, 0))
	})
}

func TestRelativeFilterUsesWeekStart(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		now := time.Now()
		var rows []workRow
		for i := -7; i <= 7; i++ {
			rows = append(rows, workRow{title: "Task " + dayFrom(now, i), due: dayFrom(now, i)})
		}
		v := arrangeWork(t, svc, rows...)
		thisWeek := todo.DateOperand{Relative: todo.RelWeek}
		filterWork(t, svc, v, todo.OpWithin, thisWeek)

		for _, ws := range []time.Weekday{time.Monday, time.Sunday} {
			h := start(t, svc, 80, 24, tui.WithQueryOptions(todo.QueryOptions{WeekStart: ws}),
				tui.WithDateFormat(datefmt.Format{Order: datefmt.ISO, Clock: datefmt.H24}))
			first, last := thisWeek.Range(now, ws)
			if first.Time.Weekday() != ws {
				t.Fatalf("week starting %s starts on a %s", ws, first.Time.Weekday())
			}
			for _, r := range rows {
				d, _ := todo.ParseDate(r.due)
				if in := !d.Time.Before(first.Time) && !d.Time.After(last.Time); in {
					h.wantScreen(r.title)
				} else {
					h.noScreen(r.title)
				}
			}
		}
	})
}

func TestFilterEditorRelativeDates(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := workApp(t, datefmt.Format{Order: datefmt.ISO, Clock: datefmt.H24}, work...)
		due := h.columnID(v, "Due")
		h.press("v")
		for range workFilterRow {
			h.press("down")
		}

		// Due is today, typed in words.
		h.press("enter", "down", "down", "enter", "enter")
		h.wantScreen("e.g. 2026-12-15, today, 3 days ago", "or tomorrow, yesterday, 2 days from now")
		h.typeText("today")
		h.press("enter")
		h.wantScreen("Due is today")
		want := todo.Filter{Conditions: []todo.Condition{{Column: due, Op: todo.OpIs, Date: todo.DateOperand{Relative: todo.RelDay}}}}
		if got := h.view(v.ID).Filter; !reflect.DeepEqual(got, want) {
			t.Fatalf("filter = %+v, want %+v", got, want)
		}

		// Editing keeps the words: Due is on or after 3 days ago.
		h.press("enter", "enter", "down", "down", "down", "down", "enter")
		h.wantScreen("Value     today")
		for range len("today") {
			h.press("backspace")
		}
		h.typeText("3 days ago")
		h.press("enter")
		h.wantScreen("Due is on or after 3 days ago")

		// is within takes only a range.
		h.press("enter", "enter", "down", "enter")
		h.wantScreen("e.g. this week, last month, past 7 days", "or next week, this month, next 30 days")
		for range len("3 days ago") {
			h.press("backspace") // nothing to delete: a range isn't kept
		}
		h.typeText("tomorrow")
		h.press("enter")
		h.wantScreen(`"tomorrow" is one day`)
		for range len("tomorrow") {
			h.press("backspace")
		}
		h.typeText("2026-12-15")
		h.press("enter")
		h.wantScreen(`"2026-12-15" isn't a range`)
		for range len("2026-12-15") {
			h.press("backspace")
		}
		h.typeText("Past 7 Days")
		h.press("enter")
		h.wantScreen("Due is within past 7 days")
		want = todo.Filter{Conditions: []todo.Condition{{Column: due, Op: todo.OpWithin, Date: todo.DateOperand{Relative: todo.RelPastDays, Offset: 7}}}}
		if got := h.view(v.ID).Filter; !reflect.DeepEqual(got, want) {
			t.Fatalf("filter = %+v, want %+v", got, want)
		}

		// A range doesn't suit the other operators, and isn't kept when
		// switching to one.
		h.press("enter", "enter", "up", "enter")
		h.wantScreen("Value     ")
		h.noScreen("Value     past")
		h.typeText("this week")
		h.press("enter")
		h.wantScreen(`"this week" is a range`)
		h.press("esc", "esc", "esc", "esc")
		if got := h.view(v.ID).Filter; !reflect.DeepEqual(got, want) {
			t.Fatalf("after a rejected edit, filter = %+v, want %+v", got, want)
		}
	})
}
