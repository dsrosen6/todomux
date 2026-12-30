package tui_test

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/dsrosen6/todomux/internal/local"
	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/datefmt"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// startOverdue starts the app on a Table of Bills: Rent, due yesterday, Power,
// due today, and Water, due the day before yesterday and done. Due shows
// overdue dates. The app and the service are in UTC unless opts say otherwise,
// and the service polls for nothing but midnight.
func startOverdue(t *testing.T, opts ...tui.Option) (h *harness, v todo.View, due todo.Column) {
	t.Helper()
	svc := localtest.New(t, local.WithPollInterval(1000*time.Hour), local.WithClock(func() time.Time { return time.Now().UTC() }))
	c := mustCreateCollection(t, svc, "Bills")
	due = mustAddColumnWith(t, svc, todo.Column{CollectionID: c.ID, Name: "Due", Type: todo.TypeDate, Overdue: true})
	for i, title := range []string{"Power", "Rent", "Water"} {
		values := map[todo.ColumnID]todo.Value{due.ID: todo.DateOf(time.Now().UTC().AddDate(0, 0, -i), false)}
		if title == "Water" {
			values[c.Check.Column] = todo.Checkbox(true)
		}
		if _, err := svc.CreateTask(t.Context(), todo.Task{CollectionID: c.ID, Title: title, Values: values}, todo.QueryOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	v = mustSaveView(t, svc, todo.View{Name: "Bills", Type: todo.ViewTable, Collection: c.ID, Check: c.Check})
	mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: v.ID}})
	return start(t, svc, 120, 40, append([]tui.Option{tui.WithTheme(apart), tui.WithQueryOptions(todo.QueryOptions{Zone: time.UTC}),
		tui.WithDateFormat(datefmt.Format{Order: datefmt.ISO, Clock: datefmt.H24})}, opts...)...), v, due
}

// The dates of startOverdue's tasks: the bubble's clock starts on 2000-01-01.
const (
	powerDue = "2000-01-01"
	rentDue  = "1999-12-31"
	waterDue = "1999-12-30"
)

// overdue is a date as wantPaint has it, in the warning color, which is the red
// of options in this theme.
func overdue(date string) string { return "<red>" + date }

func TestTableOverdue(t *testing.T) {
	th := apart.Theme(false)
	for _, d := range []widget.Dividers{widget.DividersFull, widget.DividersStripes} {
		test(t, func(t *testing.T) {
			h, v, due := startOverdue(t, tui.WithTableDividers(d))
			h.wantPaint(th, "<text>"+powerDue, overdue(rentDue), "<muted>"+waterDue)

			// The cell under the cursor keeps its look.
			h.press("down", "right", "right")
			h.wantPaint(th, "<accent!>"+rentDue)
			h.press("left")
			h.wantPaint(th, overdue(rentDue))

			// Without a Done when the view goes by the collection's.
			v.Check = todo.Check{}
			mustSaveView(t, h.svc, v)
			h.later()
			h.wantPaint(th, overdue(rentDue), "<text>"+waterDue)
			if _, err := h.svc.SetCheck(t.Context(), v.Collection, todo.Check{}); err != nil {
				t.Fatal(err)
			}
			h.later()
			h.wantPaint(th, "<text>"+powerDue, overdue(rentDue), overdue(waterDue))

			// Turned off, no date has a color.
			due.Overdue = false
			if _, err := h.svc.UpdateColumn(t.Context(), due); err != nil {
				t.Fatal(err)
			}
			h.later()
			h.wantPaint(th, "<text>"+powerDue, "<text>"+rentDue, "<text>"+waterDue)
		})
	}
}

// What a search matched in an overdue date stands out from the rest of it.
func TestOverdueMatches(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _, _ := startOverdue(t)
		h.press("/")
		h.typeText("12-31")
		h.wantPaint(apart.Theme(false), "<red>1999-<accent>12-31")
	})
}

// A date becomes overdue at midnight, without a key press.
func TestOverdueFollowsTheDay(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _, _ := startOverdue(t)
		y, m, d := time.Now().UTC().Date()
		synctest.Sleep(time.Until(time.Date(y, m, d+1, 0, 0, 0, 0, time.UTC)) - time.Second)
		h.settle()
		h.wantPaint(apart.Theme(false), "<text>"+powerDue)
		handled := h.handled
		synctest.Sleep(time.Second)
		h.settle()
		if h.handled == handled {
			t.Error("nothing has the app draw again at midnight")
		}
		h.wantPaint(apart.Theme(false), overdue(powerDue))
	})
}

// Today is the client's, not the service's.
func TestOverdueInClientZone(t *testing.T) {
	test(t, func(t *testing.T) {
		// 2000-01-01 00:00 UTC is still the day before at UTC-6.
		h, _, _ := startOverdue(t, tui.WithQueryOptions(todo.QueryOptions{Zone: time.FixedZone("UTC-6", -6*60*60)}))
		h.wantPaint(apart.Theme(false), "<text>"+rentDue)
	})
}

func TestBrowserOverdue(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _, _ := startOverdue(t)
		h.runEntry("browse tasks: bills")
		h.wantPaint(apart.Theme(false), "<text>"+powerDue, overdue(rentDue), "<text>"+waterDue)
	})
}

// TestTaskPageOverdue opens tasks from a view whose Done when isn't the
// collection's: the page goes by the view's, as the row it was opened from does,
// and the browser, which has none, by the collection's.
func TestTaskPageOverdue(t *testing.T) {
	th := apart.Theme(false)
	test(t, func(t *testing.T) {
		h, v, _ := startOverdue(t)
		paid := mustAddColumn(t, h.svc, v.Collection, "Paid", todo.TypeCheckbox)
		page := func(want string) {
			t.Helper()
			h.press("o")
			h.wantScreen("Bills · task")
			// The page is over the row, whose date is dimmed.
			h.wantPaint(th, "<muted>Due:       "+want)
			h.press("esc")
		}
		page("<text>" + powerDue)
		h.press("down")
		page(overdue(rentDue))
		h.press("down")
		page("<text>" + waterDue)

		v.Check = todo.Check{Column: paid.ID}
		v = mustSaveView(t, h.svc, v)
		h.later()
		page(overdue(waterDue))
		h.runEntry("browse tasks: bills")
		h.press("down", "down")
		page("<text>" + waterDue)
	})
}

// TestCollectionSettingsOverdue turns overdue dates on and off for a Date
// column, which no other type offers.
func TestCollectionSettingsOverdue(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startStocked(t)
		due := mustAddColumn(t, h.svc, s.groceries.ID, "Due", todo.TypeDate)
		h.later()
		now := func() todo.Column {
			t.Helper()
			for _, c := range h.columns(s.groceries.ID) {
				if c.ID == due.ID {
					return c
				}
			}
			t.Fatal("Due has gone")
			return todo.Column{}
		}
		h.toColumn("Due")
		h.wantScreen("o past dates")
		h.press("o")
		h.wantScreen("› Past dates look like any other", "Past dates show as overdue until done")
		h.press("esc")
		h.noScreen("Past dates")
		h.press("o", "down", "enter")
		if !now().Overdue {
			t.Error("Overdue is off after choosing it")
		}
		h.wantScreen("Date · overdue")

		// A time of day leaves it, and the list opens on what is chosen.
		h.press("t", "enter", "down", "enter")
		h.wantScreen("Date · with time · overdue")
		h.press("o")
		h.wantScreen("› Past dates show as overdue until done")

		// A rename from elsewhere meanwhile is kept.
		renamed := now()
		renamed.Name = "Deadline"
		if _, err := h.svc.UpdateColumn(t.Context(), renamed); err != nil {
			t.Fatal(err)
		}
		h.later()
		h.press("up", "enter")
		if got := now(); got.Overdue || got.Name != "Deadline" {
			t.Errorf("column = %+v, want Deadline with Overdue off", got)
		}

		// Another type has none, nor does it stay with a new one.
		h.press("o", "down", "enter")
		h.press("t", "home", "enter", "y")
		if got := now(); got.Type != todo.TypeText || got.Overdue {
			t.Errorf("column = %+v, want Text without Overdue", got)
		}
		h.press("o")
		h.noScreen("Past dates")
	})
}

// Help names both things the key does in Collection settings, and is found by
// searching for either.
func TestHelpHasOverdue(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startStocked(t)
		mustAddColumn(t, h.svc, s.groceries.ID, "Due", todo.TypeDate)
		h.later()
		h.toColumn("Due")
		h.press("?")
		for _, search := range []string{"past", "overdue", "options"} {
			h.press("/")
			h.typeText(search)
			h.wantHelpEntry("o", "options, or past dates as overdue")
			h.press("esc")
		}
	})
}
