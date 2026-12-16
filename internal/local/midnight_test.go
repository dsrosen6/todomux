package local_test

import (
	"reflect"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dsrosen6/todomux/internal/local"
	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
)

// nextMidnight returns the local midnight after now.
func nextMidnight(now time.Time) time.Time {
	y, m, d := now.Date()
	return time.Date(y, m, d+1, 0, 0, 0, 0, now.Location())
}

// wantDayChanged fails unless got is exactly n DayChanged events.
func wantDayChanged(t *testing.T, when string, got []todo.Event, n int) {
	t.Helper()
	if len(got) != n {
		t.Fatalf("%s: got events %+v, want %d DayChanged", when, got, n)
	}
	for _, e := range got {
		if !reflect.DeepEqual(e, todo.Event{Kind: todo.DayChanged}) {
			t.Fatalf("%s: got event %+v, want a bare DayChanged", when, e)
		}
	}
}

func TestDayChangedAtMidnight(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// A poll interval far longer than a day shows that the midnight
		// timer, not the poll, sends the event on time.
		svc := localtest.New(t, local.WithPollInterval(1000*time.Hour))
		events := svc.Subscribe(t.Context())

		midnight := nextMidnight(time.Now())
		synctest.Sleep(time.Until(midnight) - time.Second)
		wantDayChanged(t, "just before midnight", drain(events), 0)

		synctest.Sleep(time.Second)
		wantDayChanged(t, "at midnight", drain(events), 1)

		// The timer re-arms for the next midnight, and only then.
		next := nextMidnight(time.Now())
		synctest.Sleep(time.Until(next) - time.Minute)
		wantDayChanged(t, "during the next day", drain(events), 0)
		synctest.Sleep(time.Minute)
		wantDayChanged(t, "at the next midnight", drain(events), 1)
	})
}

// A timer doesn't count time asleep, so after waking past midnight the
// next poll notices the new day.
func TestDayChangedAfterSleep(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var jump atomic.Int64 // how far the wall clock is ahead of the timers
		clock := func() time.Time { return time.Now().Add(time.Duration(jump.Load())) }
		svc := localtest.New(t, local.WithClock(clock), local.WithPollInterval(pollInterval))
		events := svc.Subscribe(t.Context())

		synctest.Sleep(10 * pollInterval)
		wantDayChanged(t, "idle", drain(events), 0)

		// The computer sleeps through midnight: the wall clock moves on
		// a day, the timers don't.
		jump.Store(int64(24 * time.Hour))
		synctest.Sleep(pollInterval)
		wantDayChanged(t, "after waking", drain(events), 1)

		synctest.Sleep(10 * pollInterval)
		wantDayChanged(t, "after the DayChanged", drain(events), 0)
	})
}

// With no subscriber nothing runs, so nothing is published.
func TestNoDayChangedWithoutSubscribers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc := localtest.New(t)
		synctest.Sleep(48 * time.Hour)
		events := svc.Subscribe(t.Context())
		synctest.Wait()
		wantDayChanged(t, "after subscribing", drain(events), 0)
	})
}
