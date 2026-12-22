package tui_test

import (
	"testing"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
)

func TestGoldenTaskPageEditingBody(t *testing.T) {
	// The body, last, open in a text area as wide as the page.
	goldenPage(t, "task-page-body", func(h *harness) {
		h.press("o", "end", "enter")
	})
}

func TestTaskPageEditsBody(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := pageApp(t)
		// Dishes has no body: the page shows its heading over "empty",
		// and the Table no mark after its title.
		h.wantScreen("Report ≡")
		h.noScreen("Dishes ≡")
		h.press("down", "o")
		h.wantPageText("Notes ─", "Notes ──────────────────────────────────────────────────────────────────────────────────────── empty")

		// The body is the last field, edited in a text area: enter breaks
		// the line, esc saves.
		h.press("end", "enter")
		h.wantFooter("ctrl+s save · ctrl+c cancel edit")
		h.typeText("Rinse first.")
		h.press("enter")
		h.typeText("Then dry.")
		h.press("enter", "enter", "esc")
		if got := taskTitled(t, h.svc, v, "Dishes").Body; got != "Rinse first.\nThen dry." {
			t.Errorf("Dishes body = %q, want two lines", got)
		}
		h.wantPageText("Notes ─", "Rinse first. Then dry.")

		// The Table marks it now.
		h.press("esc")
		h.wantScreen("Dishes ≡")

		// Emptying it takes the mark away.
		h.press("o", "end", "enter")
		for range len("Rinse first.\nThen dry.") {
			h.press("backspace")
		}
		h.press("esc")
		if got := taskTitled(t, h.svc, v, "Dishes").Body; got != "" {
			t.Errorf("Dishes body = %q, want it empty", got)
		}
		h.press("esc")
		h.noScreen("Dishes ≡")
	})
}

func TestTableBodyColumn(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangePage(t, svc)
		h := start(t, svc, 120, 40)
		// Hidden until View settings shows it.
		h.noScreen("Notes")
		v = mustSaveView(t, svc, v.WithHidden(todo.BodyColumnID, false))
		h.settle()
		// Its cells show the first line; the column can be renamed or
		// hidden but not deleted, and not sorted by.
		h.wantScreen("│ Notes ", "The draft is in the shared fo…")
		h.press("right", "m")
		h.wantScreen("Rename column", "Hide column")
		h.noScreen("Sort ascending")
		h.press("esc")

		// Editing a cell opens the task page on the body.
		h.press("enter")
		h.wantPageText("Report", "Notes ─", "The draft is in the shared folder.")
		h.wantFooter("ctrl+s save · ctrl+c cancel edit")
		h.typeText(" Soon.")
		h.press("esc")
		if got := taskTitled(t, svc, v, "Report").Body; got != body+" Soon." {
			t.Errorf("Report body = %q, want %q", got, body+" Soon.")
		}
	})
}

func TestChecklistMarksBody(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := checklistApp(t, "Milk", "Eggs")
		h.noScreen("≡")
		milk := taskTitled(t, h.svc, v, "Milk")
		if _, err := h.svc.UpdateTask(t.Context(), milk.ID, todo.TaskPatch{Body: new("Oat, not dairy")}, todo.QueryOptions{}); err != nil {
			t.Fatal(err)
		}
		h.settle()
		h.wantScreen("Milk ≡")
		h.noScreen("Eggs ≡", "Oat")
	})
}

func TestBodyMarkFollowsWrappedTitle(t *testing.T) {
	test(t, func(t *testing.T) {
		const long = "Buy the oat milk that comes in the blue carton from the shop on the corner of the high street"
		h, v := checklistApp(t, long)
		milk := taskTitled(t, h.svc, v, long)
		if _, err := h.svc.UpdateTask(t.Context(), milk.ID, todo.TaskPatch{Body: new("Two cartons")}, todo.QueryOptions{}); err != nil {
			t.Fatal(err)
		}
		mustSaveView(t, h.svc, v.WithWrap(todo.TitleColumnID, todo.WrapFull))
		h.settle()
		// The mark follows the title's last line, not its first.
		h.wantScreen("of the high street ≡")
		h.noScreen("corner ≡")

		// In a Table too.
		v.Type = todo.ViewTable
		mustSaveView(t, h.svc, v.WithWrap(todo.TitleColumnID, todo.WrapFull))
		h.settle()
		h.wantScreen("street ≡")
	})
}
