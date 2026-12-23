package tui_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/local"
	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/tuitest"
)

// notes is Report's Memo on the task page: three lines, the last long
// enough to wrap.
const notes = "Send to Sam by Friday.\nAttach the Q3 figures.\nCheck the totals against last year's report before it goes out, and fix the chart labels."

// body is Report's body: two lines.
const body = "The draft is in the shared folder.\nAsk Lee about the appendix."

// arrangePage creates Work (see arrangeWork) with Memo (Text) and Stage
// (Status) columns besides, Report's Memo set to notes, its Stage to
// Doing and its body to body, and a canvas showing its Table.
func arrangePage(t *testing.T, svc todo.Service) todo.View {
	t.Helper()
	v := arrangeWork(t, svc, work...)
	note := mustAddColumn(t, svc, v.Collection, "Memo", todo.TypeText)
	stage := mustAddColumn(t, svc, v.Collection, "Stage", todo.TypeStatus)
	report := taskTitled(t, svc, v, "Report")
	doing := stage.Statuses()[1].ID
	if _, err := svc.UpdateTask(t.Context(), report.ID, todo.TaskPatch{Body: new(body), Set: map[todo.ColumnID]todo.Value{
		note.ID: todo.Text(notes), stage.ID: todo.Status(doing),
	}}, todo.QueryOptions{}); err != nil {
		t.Fatal(err)
	}
	return v
}

// taskTitled returns the view's task titled title.
func taskTitled(t *testing.T, svc todo.Service, v todo.View, title string) todo.Task {
	t.Helper()
	r, err := svc.QueryView(t.Context(), v.ID, todo.QueryOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, task := range r.Tasks {
		if task.Title == title {
			return task
		}
	}
	t.Fatalf("no task %q", title)
	return todo.Task{}
}

// pageApp starts the app at 120×40, wide enough for Memo, on
// arrangePage's Table.
func pageApp(t *testing.T) (*harness, todo.View) {
	t.Helper()
	svc := localtest.New(t)
	v := arrangePage(t, svc)
	return start(t, svc, 120, 40), v
}

// page returns the task page's text, as [harness.modal] reads it.
func (h *harness) page() string {
	return h.modal("Work · task")
}

// wantPage fails the test unless the task page reads want, as
// [harness.modal] reads it.
func (h *harness) wantPageText(want ...string) {
	h.t.Helper()
	got := h.page()
	for _, w := range want {
		if !strings.Contains(got, w) {
			h.t.Errorf("task page reads %q, want %q in it:\n%s", got, w, h.screen())
		}
	}
}

// value returns task title's value in the column named col, as the
// service has it.
func (h *harness) value(v todo.View, title, col string) todo.Value {
	h.t.Helper()
	task := taskTitled(h.t, h.svc, v, title)
	for _, c := range h.columns(v.Collection) {
		if c.Name == col {
			return task.Values[c.ID]
		}
	}
	h.t.Fatalf("no column %q", col)
	return nil
}

// goldenPage is golden for arrangePage's Table, over a service whose
// clock is in UTC, so Created and Updated read the same everywhere.
func goldenPage(t *testing.T, name string, act func(h *harness)) {
	t.Helper()
	for _, size := range sizes {
		t.Run(fmt.Sprintf("%dx%d", size.w, size.h), func(t *testing.T) {
			test(t, func(t *testing.T) {
				svc := localtest.New(t, local.WithClock(func() time.Time { return time.Now().UTC() }))
				arrangePage(t, svc)
				h := start(t, svc, size.w, size.h)
				act(h)
				tuitest.Golden(t, fmt.Sprintf("%s-%dx%d", name, size.w, size.h), h.m.View().Content)
			})
		})
	}
}

func TestGoldenTaskPage(t *testing.T) {
	// Every field of Report, hidden Created and Updated included, its
	// Memo wrapped in full.
	goldenPage(t, "task-page", func(h *harness) { h.press("o") })
}

func TestGoldenTaskPageEditingText(t *testing.T) {
	// Memo open in a text area of several lines, wrapped as they were
	// shown, the cursor at the end.
	goldenPage(t, "task-page-text", func(h *harness) {
		h.press("o", "down", "down", "down", "down", "down", "down", "enter")
	})
}

func TestGoldenTaskPagePicker(t *testing.T) {
	// Stage's statuses open under it, under their categories.
	goldenPage(t, "task-page-picker", func(h *harness) {
		h.press("o", "down", "down", "down", "down", "down", "down", "down", "enter")
	})
}

func TestGoldenTaskPageSide(t *testing.T) {
	// The page as a side panel: the canvas's right third, full height.
	goldenPage(t, "task-page-side", func(h *harness) { h.press("o", "z", "z") })
}

func TestTaskPageSizes(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := pageApp(t)
		h.press("o")
		// Each size keeps its height however long the page is.
		sizes := []struct {
			name string
			want rect
		}{
			{"centered", rect{10, 2, 100, 35}},
			{"side", rect{80, 0, 40, 39}},
			{"full", rect{0, 0, 120, 39}},
			{"centered again", rect{10, 2, 100, 35}},
		}
		for i, size := range sizes {
			if i > 0 {
				h.press("z")
			}
			if got := h.box("Work · task"); got != size.want {
				t.Errorf("%s page at %+v, want %+v", size.name, got, size.want)
			}
		}
		// The size holds for the session: the next page opens as a side
		// panel too.
		h.press("z", "esc", "down", "o")
		if got, want := h.box("Work · task"), (rect{80, 0, 40, 39}); got != want {
			t.Errorf("next page at %+v, want a side panel at %+v", got, want)
		}
		// z typed in a field is text.
		h.press("enter")
		h.typeText("z")
		h.press("enter")
		h.wantPageText("Dishesz")
	})
	test(t, func(t *testing.T) {
		// task_page_size opens the page at its size, and a Settings
		// change applies at once.
		svc := localtest.New(t)
		arrangePage(t, svc)
		f := newFakeSettings()
		f.list[f.index("task_page_size")].Value = "side"
		h := start(t, svc, 120, 40, tui.WithTaskPageSize(tui.TaskPageSide), tui.WithSettings(f))
		h.press("o")
		if got, want := h.box("Work · task"), (rect{80, 0, 40, 39}); got != want {
			t.Errorf("page at %+v, want a side panel at %+v", got, want)
		}
		h.press("esc")
		h.openSettings(f, "task_page_size")
		h.press("enter", "esc", "o")
		if got, want := h.box("Work · task"), (rect{0, 0, 120, 39}); got != want {
			t.Errorf("page at %+v after the setting changed to full, want %+v", got, want)
		}
	})
}

func TestTaskPageOpensAndCloses(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := pageApp(t)
		h.press("o")
		h.wantPageText("Report", "Memo: Send to Sam by Friday. Attach the Q3 figures.", "Priority: High", "Stage: Doing", "Stage: Doing Info ─", "Created:", "Updated:")
		h.wantFooter("enter edit field · d delete task · esc cancel · z change size · ? help")
		h.press("esc")
		if got := h.page(); got != "" {
			t.Errorf("after esc, the task page is still open: %q", got)
		}

		// Another task, from the row under the cursor.
		h.press("down", "o")
		h.wantPageText("Dishes", "Due: empty")
		h.press("esc")
	})
}

func TestTaskPageOpensFromChecklist(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := checklistApp(t, "Milk", "Eggs")
		h.press("down", "o")
		if got := h.modal("Groceries · task"); !strings.Contains(got, "Eggs Done: [ ]") {
			t.Errorf("task page reads %q, want Eggs with its Done box", got)
		}
	})
}

func TestTaskPageOpensOnDoubleClick(t *testing.T) {
	t.Run("table", func(t *testing.T) {
		test(t, func(t *testing.T) {
			h, _ := pageApp(t)
			// Dishes's title, on the second row below the header.
			h.click(3, 4)
			if h.page() != "" {
				t.Fatal("a single click opened the task page")
			}
			h.click(3, 4)
			h.wantPageText("Dishes")
			h.press("esc")

			// Clicks on two different titles aren't a double click, nor
			// are clicks on a title's row in another column.
			h.click(3, 5)
			h.click(3, 3)
			h.click(40, 3)
			h.click(3, 3)
			if h.page() != "" {
				t.Error("clicks on two titles opened the task page")
			}
		})
	})
	t.Run("checklist", func(t *testing.T) {
		test(t, func(t *testing.T) {
			h, _ := checklistApp(t, "Milk", "Eggs")
			// The box toggles; the title opens.
			h.click(7, 2)
			h.click(7, 2)
			if got := h.modal("Groceries · task"); !strings.Contains(got, "Eggs") {
				t.Errorf("double-clicking Eggs opened %q, want its task page", got)
			}
		})
	})
}

func TestTaskPageEditsFields(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := pageApp(t)
		h.press("o")

		// The title.
		h.press("enter", "ctrl+w")
		h.typeText("Annual report")
		h.press("enter")
		h.wantPageText("Annual report")
		if got := taskTitled(t, h.svc, v, "Annual report"); got.ID == 0 {
			t.Error("the title wasn't saved")
		}

		// Done toggles with space or enter.
		h.press("down", "space")
		if got := h.value(v, "Annual report", "Done"); got != todo.Checkbox(true) {
			t.Errorf("Done = %v, want checked", got)
		}
		h.press("enter")
		if got := h.value(v, "Annual report", "Done"); got != nil {
			t.Errorf("Done = %v, want unchecked", got)
		}

		// Due takes date words; one that doesn't parse leaves the field
		// open.
		h.press("down", "enter")
		for range 10 {
			h.press("backspace")
		}
		h.typeText("nonsense")
		h.press("enter")
		if f := h.footer(); !strings.Contains(f, `"nonsense" isn't a date`) {
			t.Errorf("footer = %q, want the date's error", f)
		}
		for range 8 {
			h.press("backspace")
		}
		h.typeText("2027-01-04")
		h.press("enter")
		if got, ok := h.value(v, "Annual report", "Due").(todo.Date); !ok || got.String() != "2027-01-04" {
			t.Errorf("Due = %v, want 2027-01-04", got)
		}

		// Priority is picked.
		h.press("down", "down", "enter")
		h.wantPageText("Low", "Med", "High")
		h.press("up", "enter")
		h.wantPageText("Priority: Med")

		// Tags are toggled, then saved.
		h.press("down", "enter", "home", "space", "enter")
		h.wantPageText("Tags: home, work, urgent")

		// Stage is picked from its statuses.
		h.press("down", "down", "enter")
		h.wantPageText("Not started", "In progress", "Complete")
		h.press("end", "enter")
		h.wantPageText("Stage: Cancelled")

		// The cursor skips the Info section, which can't be edited: down
		// from Stage is the body.
		h.press("down")
		h.wantPageText("Stage: Cancelled Info ─", "Shown in: Work › Notes ─")

		// Every change reached the Table behind.
		h.press("esc")
		h.wantScreen("Annual report", "Med")
	})
}

func TestTaskPageTextTakesLineBreaks(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := pageApp(t)
		h.press("down", "o") // Dishes, whose Memo are empty
		for range 6 {
			h.press("down")
		}
		h.press("enter")
		h.wantFooter("ctrl+s save · ctrl+c cancel edit")
		h.typeText("Plates")
		h.press("enter")
		h.typeText("Glasses")
		h.press("ctrl+s")
		if got := h.value(v, "Dishes", "Memo"); got != todo.Text("Plates\nGlasses") {
			t.Errorf("Memo = %q, want two lines", got)
		}
		h.wantPageText("Memo: Plates Glasses")

		// esc saves too, and line breaks left at the end are dropped.
		h.press("enter", "end", "enter")
		h.typeText("Pans")
		h.press("enter", "enter", "esc")
		if got := h.value(v, "Dishes", "Memo"); got != todo.Text("Plates\nGlasses\nPans") {
			t.Errorf("Memo = %q, want three lines", got)
		}

		// The Table shows the first line.
		h.press("esc")
		h.wantScreen("Plates …")
		h.noScreen("Glasses")
	})
}

func TestTableEditsLinesOnTaskPage(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := pageApp(t)
		// Report's Memo in the Table: its first line, and enter opens
		// the task page editing them.
		h.wantScreen("Send to Sam by Friday. …")
		for range 6 {
			h.press("right")
		}
		h.press("enter")
		h.wantFooter("ctrl+s save · ctrl+c cancel edit")
		h.typeText("!")
		h.press("ctrl+s")
		if got := h.value(v, "Report", "Memo"); got != todo.Text(notes+"!") {
			t.Errorf("Memo = %q, want them kept with ! added", got)
		}
		h.press("esc")

		// A single line is edited in its cell.
		h.press("down", "enter")
		h.typeText("Soap")
		h.press("enter")
		if got := h.value(v, "Dishes", "Memo"); got != todo.Text("Soap") {
			t.Errorf("Memo = %q, want Soap", got)
		}
		if h.page() != "" {
			t.Error("editing a single line opened the task page")
		}
	})
}

func TestTaskPageScrolls(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangePage(t, svc)
		h := start(t, svc, 80, 14)
		h.press("o")
		h.wantScreen("─ Work · task ", " 1–7 of 23 ─╮")
		h.noScreen("Updated:")
		// The body, last, shows the page's end.
		h.press("end")
		h.wantScreen("Updated:", "Shown in:", "Ask Lee about the appendix.", " 17–23 of 23 ─╮")
		h.send(tea.MouseWheelMsg{X: 40, Y: 5, Button: tea.MouseWheelUp})
		h.wantScreen(" 16–22 of 23 ─╮")
	})
}

func TestTaskPageFollowsChanges(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := pageApp(t)
		h.press("o")
		report := taskTitled(t, h.svc, v, "Report")

		// A change made elsewhere shows.
		if _, err := h.svc.UpdateTask(t.Context(), report.ID, todo.TaskPatch{Title: new("Quarterly report")}, todo.QueryOptions{}); err != nil {
			t.Fatal(err)
		}
		h.settle()
		h.wantPageText("Quarterly report")

		// A column added elsewhere shows too.
		mustAddColumn(t, h.svc, v.Collection, "Owner", todo.TypeText)
		h.settle()
		h.wantPageText("Owner: empty")

		// The task deleted elsewhere closes the page.
		if err := h.svc.DeleteTask(t.Context(), report.ID); err != nil {
			t.Fatal(err)
		}
		h.settle()
		if got := h.page(); got != "" {
			t.Errorf("after the task was deleted, the page reads %q", got)
		}
	})
}

// TestTaskPageWrapsWithinItsWidth shows every line of a title, a Text value
// and the body in full, read or being edited: a line whose last word ends at
// the page's edge isn't cut short with … for the space after it.
func TestTaskPageWrapsWithinItsWidth(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangePage(t, svc)
		// A paragraph for each word length, so that at any width some line
		// ends on a word's last letter.
		var text []string
		for n := 1; n <= 10; n++ {
			text = append(text, strings.TrimSpace(strings.Repeat(strings.Repeat("a", n)+" ", 300/(n+1))))
		}
		long := strings.Join(text, "\n")
		report := taskTitled(t, svc, v, "Report")
		cols, err := svc.ListColumns(t.Context(), v.Collection)
		if err != nil {
			t.Fatal(err)
		}
		memo := cols[slices.IndexFunc(cols, func(c todo.Column) bool { return c.Name == "Memo" })]
		if _, err := svc.UpdateTask(t.Context(), report.ID, todo.TaskPatch{Title: new(strings.ReplaceAll(long, "\n", " ")), Body: &long,
			Set: map[todo.ColumnID]todo.Value{memo.ID: todo.Text(long)}}, todo.QueryOptions{}); err != nil {
			t.Fatal(err)
		}
		h := start(t, svc, 120, 100)
		for _, size := range []string{"centered", "side", "full"} {
			h.press("o")
			for range 3 {
				if strings.Contains(h.page(), "…") {
					t.Errorf("the %s page cuts a line short:\n%s", size, h.screen())
				}
				h.press("end", "enter") // the body, then editing it
			}
			h.press("esc", "z", "esc")
		}
	})
}

// Deleting the task closes the page to what it was opened from, and undoing
// that restores the task without opening the page again.
func TestTaskPageDeletes(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := pageApp(t)
		n := len(h.query(v).Tasks)
		h.press("o", "down", "d")
		h.noScreen("─ Work · task ")
		h.wantFooter(`Deleted "Report" · u to undo`)
		if got := len(h.query(v).Tasks); got != n-1 {
			t.Errorf("%d tasks are left, want %d", got, n-1)
		}
		h.press("u")
		h.wantFooter(`Restored "Report"`)
		h.noScreen("─ Work · task ")
		taskTitled(t, h.svc, v, "Report")

		// Over the browser, it goes back to that.
		h.press("C", "down", "enter", "o")
		h.wantScreen("─ Work · task ")
		h.press("delete")
		h.noScreen("─ Work · task ")
		h.wantScreen("Work · all tasks", `Deleted "Report" · u to undo`)
		h.press("u")
		h.wantScreen("Work · all tasks", `Restored "Report"`)
		h.noScreen("─ Work · task ")
	})
}

// In a field of the page d is text, and delete deletes a character.
func TestTaskPageDeleteKeysInFields(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := pageApp(t)
		h.press("o", "enter", "d", "home", "delete", "enter")
		h.wantScreen("─ Work · task ")
		taskTitled(t, h.svc, v, "eportd")
	})
}

// A task that couldn't be deleted for want of the server keeps its page, to
// try again.
func TestTaskPageDeleteLost(t *testing.T) {
	test(t, func(t *testing.T) {
		o, v := onlineChecklist(t, "Milk", "Eggs")
		o.press("o")
		o.r.cutNext(cutBefore)
		o.press("d")
		o.wantFooterHas(notSaved)
		o.wantScreen("─ Groceries · task ")
		o.restore()
		o.press("d")
		o.noScreen("─ Groceries · task ")
		o.wantTasks(v, "Eggs")
	})
}
