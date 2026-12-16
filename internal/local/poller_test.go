package local_test

import (
	"context"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dsrosen6/todomux/internal/local"
	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
)

const pollInterval = time.Second

// pair opens two services on one database file, as two processes would:
// svc polls every pollInterval, and other writes through its own
// connection.
func pair(t *testing.T) (svc, other *local.Service) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "todomux.db")
	svc = localtest.Open(t, path, local.WithPollInterval(pollInterval))
	other = localtest.Open(t, path)
	return svc, other
}

// drain returns every event waiting on events, without blocking.
func drain(events <-chan todo.Event) []todo.Event {
	var got []todo.Event
	for {
		select {
		case e, ok := <-events:
			if !ok {
				return got
			}
			got = append(got, e)
		default:
			return got
		}
	}
}

// pollers counts running poll goroutines in the whole process.
func pollers() int {
	buf := make([]byte, 1<<20)
	buf = buf[:runtime.Stack(buf, true)]
	return strings.Count(string(buf), "local.(*Service).poll(")
}

func TestOtherConnectionWritesResync(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc, other := pair(t)
		ctx := t.Context()
		events := svc.Subscribe(ctx)

		synctest.Sleep(10 * pollInterval)
		if got := drain(events); len(got) > 0 {
			t.Fatalf("idle: got events %+v, want none", got)
		}

		if _, err := other.CreateCollection(ctx, "Groceries"); err != nil {
			t.Fatalf("CreateCollection through other: %v", err)
		}
		synctest.Sleep(pollInterval)
		want := []todo.Event{{Kind: todo.Resync}}
		if got := drain(events); len(got) != 1 || got[0].Kind != todo.Resync {
			t.Fatalf("after other's write: got %+v, want %+v", got, want)
		}

		// One write, one Resync: later polls see nothing new.
		synctest.Sleep(10 * pollInterval)
		if got := drain(events); len(got) > 0 {
			t.Fatalf("after the Resync: got events %+v, want none", got)
		}
	})
}

func TestOwnWritesDoNotResync(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc, _ := pair(t)
		ctx := t.Context()
		events := svc.Subscribe(ctx)

		c, err := svc.CreateCollection(ctx, "Groceries")
		if err != nil {
			t.Fatalf("CreateCollection: %v", err)
		}
		synctest.Sleep(5 * pollInterval)
		got := drain(events)
		want := todo.Event{Kind: todo.CollectionCreated, CollectionID: c.ID}
		if len(got) != 1 || got[0].Kind != want.Kind || got[0].CollectionID != want.CollectionID {
			t.Fatalf("got %+v, want only %+v", got, want)
		}
	})
}

func TestPollerStops(t *testing.T) {
	t.Run("LastSubscriptionCancelled", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			svc, other := pair(t)
			ctx1, cancel1 := context.WithCancel(t.Context())
			ctx2, cancel2 := context.WithCancel(t.Context())
			svc.Subscribe(ctx1)
			events := svc.Subscribe(ctx2)
			synctest.Wait()
			if n := pollers(); n != 1 {
				t.Fatalf("with two subscriptions, %d pollers running, want 1", n)
			}

			cancel1()
			synctest.Wait()
			if n := pollers(); n != 1 {
				t.Fatalf("with one subscription left, %d pollers running, want 1", n)
			}
			if _, err := other.CreateCollection(t.Context(), "Groceries"); err != nil {
				t.Fatalf("CreateCollection through other: %v", err)
			}
			synctest.Sleep(pollInterval)
			if got := drain(events); len(got) != 1 || got[0].Kind != todo.Resync {
				t.Fatalf("remaining subscription got %+v, want one Resync", got)
			}

			cancel2()
			synctest.Wait()
			if n := pollers(); n != 0 {
				t.Fatalf("with no subscriptions, %d pollers running, want 0", n)
			}

			// A new subscription starts polling again.
			events = svc.Subscribe(t.Context())
			if _, err := other.CreateCollection(t.Context(), "Chores"); err != nil {
				t.Fatalf("CreateCollection through other: %v", err)
			}
			synctest.Sleep(pollInterval)
			if got := drain(events); len(got) != 1 || got[0].Kind != todo.Resync {
				t.Fatalf("new subscription got %+v, want one Resync", got)
			}
		})
	})

	t.Run("ServiceClosed", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			svc, other := pair(t)
			events := svc.Subscribe(t.Context())
			synctest.Wait()
			if n := pollers(); n != 1 {
				t.Fatalf("subscribed: %d pollers running, want 1", n)
			}

			svc.Close()
			if n := pollers(); n != 0 {
				t.Fatalf("after Close: %d pollers running, want 0", n)
			}
			if _, err := other.CreateCollection(t.Context(), "Groceries"); err != nil {
				t.Fatalf("CreateCollection through other: %v", err)
			}
			svc.Subscribe(t.Context())
			synctest.Sleep(10 * pollInterval)
			if n := pollers(); n != 0 {
				t.Fatalf("subscribed after Close: %d pollers running, want 0", n)
			}
			if got := drain(events); len(got) > 0 {
				t.Fatalf("after Close: got events %+v, want none", got)
			}
		})
	})
}
