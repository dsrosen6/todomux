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
)

// TestTableCreatedAndUpdated shows the built-in Created and Updated
// columns: hidden until View settings shows them, kept by the service as
// tasks change, read-only in cells, and renamable from the column menu.
func TestTableCreatedAndUpdated(t *testing.T) {
	test(t, func(t *testing.T) {
		// The bubble's clock starts at 2000-01-01 00:00 UTC; a UTC
		// service clock keeps the shown times the same in any zone.
		svc := localtest.New(t, local.WithClock(func() time.Time { return time.Now().UTC() }))
		v := arrangeTable(t, svc, groceries[:2]...)
		h := start(t, svc, 120, 40, tui.WithDateFormat(datefmt.Format{Order: datefmt.ISO, Clock: datefmt.H24}))
		h.wantScreen("Done │ Store", "Urgent")
		h.noScreen("Created", "Updated")

		// View settings lists them last, unticked. Show as, Name,
		// Collection, + New condition…, + New sort…, Check with, then the
		// columns: Title, Done, Store, Qty, Urgent, Created, Updated.
		h.press("v")
		h.wantModal("View settings", "[ ] Created", "[ ] Updated")
		h.press("down", "down", "down", "down", "down", "down", "down", "down", "down", "down", "down", "down", "space")
		h.wantScreen("[x] Updated")
		h.press("esc")
		h.wantScreen("Urgent │ Updated")
		h.noScreen("Created")
		if got := h.view(v.ID); len(got.Columns) == 0 || got.Hidden(todo.UpdatedColumnID) {
			t.Errorf("view entries = %+v, want Updated shown", got.Columns)
		}
		h.wantScreen("Milk", "2000-01-01 00:00")

		// Checking Milk off later changes its Updated; Eggs keeps its own.
		synctest.Sleep(90 * time.Minute)
		h.press("space")
		h.settle()
		h.wantScreen("2000-01-01 01:30")
		h.wantScreen("2000-01-01 00:00")

		// Its cells can't be edited, and the menu has no type settings.
		// (Delete column is listed, disabled, as for Title.)
		h.press("right", "right", "right", "right", "right")
		h.wantCell("Milk", "Updated")
		h.press("enter")
		h.wantScreen("Updated can't be edited")
		h.press("m")
		h.wantScreen("Rename column", "Delete column")
		h.noScreen("Time of day")

		// Renaming it renames the collection's Updated column.
		h.press("down", "enter", "ctrl+w")
		h.typeText("Changed")
		h.press("enter")
		h.wantScreen("Urgent │ Changed")
		if got := mustListCollections(t, svc)[0].UpdatedName; got != "Changed" {
			t.Errorf("UpdatedName = %q, want Changed", got)
		}
	})
}
