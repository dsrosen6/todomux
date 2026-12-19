package local_test

import (
	"context"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dsrosen6/todomux/internal/local"
	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/sqlite"
	"github.com/dsrosen6/todomux/internal/todo"
)

const (
	day  = 24 * time.Hour
	stay = todo.TrashDays * day
)

// trashed returns a new database's path, with one task in it that is in
// the Trash since now.
func trashed(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "todomux.db")
	svc := localtest.Open(t, path)
	c, err := svc.CreateCollection(t.Context(), "Home")
	if err != nil {
		t.Fatal(err)
	}
	task, err := svc.CreateTask(t.Context(), todo.Task{CollectionID: c.ID, Title: "Milk"}, todo.QueryOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteTask(t.Context(), task.ID); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestRunningServiceEmptiesTrash shows that a service with a subscriber
// removes what has been in the Trash for 30 days: at once, if it was
// closed on the day, and within the hour while it runs.
func TestRunningServiceEmptiesTrash(t *testing.T) {
	purged := func(events <-chan todo.Event) bool {
		for _, e := range drain(events) {
			if e.Kind == todo.TrashPurged {
				return true
			}
		}
		return false
	}
	t.Run("Running", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			svc := localtest.Open(t, trashed(t), local.WithPollInterval(day))
			events := svc.Subscribe(t.Context())
			synctest.Sleep(stay - time.Minute)
			if purged(events) {
				t.Error("purged before its 30 days were over")
			}
			drain(events)
			synctest.Sleep(time.Hour)
			if !purged(events) {
				t.Error("not purged an hour after its 30 days")
			}
		})
	})
	t.Run("Opened", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			path := trashed(t)
			synctest.Sleep(stay + day)
			events := localtest.Open(t, path).Subscribe(t.Context())
			synctest.Wait()
			if !purged(events) {
				t.Error("not purged on opening")
			}
		})
	})
}

// TestTendTrash shows that it works without subscribers, as in a server no
// client uses, and stops.
func TestTendTrash(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		path := trashed(t)
		// The store shows what is there without removing anything itself.
		store, err := sqlite.Open(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}
		defer store.Close()
		inTrash := func() int {
			t.Helper()
			trash, err := store.ListTrash(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			return len(trash)
		}
		svc := localtest.Open(t, path)
		ctx, cancel := context.WithCancel(t.Context())
		var tending sync.WaitGroup
		tending.Go(func() { svc.TendTrash(ctx) })
		synctest.Sleep(stay - time.Minute)
		if n := inTrash(); n != 1 {
			t.Errorf("before its 30 days are over, %d things in the trash, want 1", n)
		}
		synctest.Sleep(time.Hour)
		if n := inTrash(); n != 0 {
			t.Errorf("an hour after its 30 days, %d things in the trash, want none", n)
		}
		cancel()
		tending.Wait()
	})
}

// TestOneShotCallsStartNothing covers what `todomux add` and scripts do.
func TestOneShotCallsStartNothing(t *testing.T) {
	path := trashed(t)
	svc := localtest.Open(t, path)
	if entries, err := svc.ListTrash(t.Context()); err != nil || len(entries) != 1 {
		t.Fatalf("ListTrash = %+v, %v", entries, err)
	}
	buf := make([]byte, 1<<20)
	if s := string(buf[:runtime.Stack(buf, true)]); strings.Contains(s, "TendTrash(") || pollers() != 0 {
		t.Error("a service with no subscribers is running goroutines")
	}
}
