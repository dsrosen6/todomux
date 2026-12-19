package tui_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
)

// arrangeStatus creates Work with its Done column and a Status column
// (the default categories), the tasks Report (Doing), Taxes (Done) and
// Dishes (no status), and a canvas showing a view of type typ.
func arrangeStatus(t *testing.T, svc todo.Service, typ todo.ViewType) todo.View {
	t.Helper()
	c := mustCreateCollection(t, svc, "Work")
	st := mustAddColumn(t, svc, c.ID, "Status", todo.TypeStatus)
	byLabel := map[string]todo.OptionID{}
	for _, s := range st.Statuses() {
		byLabel[s.Label] = s.ID
	}
	for _, task := range []struct{ title, status string }{{"Report", "Doing"}, {"Taxes", "Done"}, {"Dishes", ""}} {
		tk := todo.Task{CollectionID: c.ID, Title: task.title}
		if task.status != "" {
			tk.Values = map[todo.ColumnID]todo.Value{st.ID: todo.Status(byLabel[task.status])}
		}
		if _, err := svc.CreateTask(t.Context(), tk, todo.QueryOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	v := mustSaveView(t, svc, todo.View{Name: "Work", Type: typ, Collection: c.ID})
	mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: v.ID}})
	return v
}

func statusApp(t *testing.T, typ todo.ViewType) (*harness, todo.View) {
	t.Helper()
	svc := localtest.New(t)
	v := arrangeStatus(t, svc, typ)
	return start(t, svc, 80, 24), v
}

// statusColumn returns the view's Status column as it now is.
func (h *harness) statusColumn(v todo.View) todo.Column {
	h.t.Helper()
	for _, c := range h.columns(v.Collection) {
		if c.Type == todo.TypeStatus {
			return c
		}
	}
	h.t.Fatal("no Status column")
	return todo.Column{}
}

// statusOf returns task title's status label, "" for none.
func (h *harness) statusOf(v todo.View, title string) string {
	h.t.Helper()
	col := h.statusColumn(v)
	for _, task := range h.query(v).Tasks {
		if task.Title == title {
			s, _ := task.Values[col.ID].(todo.Status)
			o, _ := col.Option(todo.OptionID(s))
			return o.Label
		}
	}
	h.t.Fatalf("no task %q", title)
	return ""
}

func TestTableStatusPicker(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := statusApp(t, todo.ViewTable)
		// Statuses are grouped under their category names; there's no
		// entry to add one.
		h.press("right", "right", "enter")
		h.wantScreen("Not started", "( ) To do", "In progress", "(•) Doing", "Complete", "( ) Done", "( ) Cancelled")
		h.noScreen("+ New option…")
		// The cursor skips the headings.
		h.press("down", "enter")
		if got := h.statusOf(v, "Report"); got != "Done" {
			t.Errorf("Report's status = %q, want Done", got)
		}
		// space on the chosen status clears it.
		h.press("enter", "space")
		if got := h.statusOf(v, "Report"); got != "" {
			t.Errorf("Report's status = %q, want none", got)
		}
	})
}

func TestGoldenTableStatusPicker(t *testing.T) {
	golden(t, "table-status-picker", func(t *testing.T, svc todo.Service) {
		arrangeStatus(t, svc, todo.ViewTable)
	}, func(h *harness) {
		h.press("right", "right", "enter")
	})
}

// shapeOf returns a Status column's categories as names and labels.
func shapeOf(c todo.Column) [][]string {
	var out [][]string
	for _, k := range c.Categories {
		row := []string{k.Name}
		for _, s := range k.Statuses {
			row = append(row, s.Label)
		}
		out = append(out, row)
	}
	return out
}

func TestTableEditStatuses(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := statusApp(t, todo.ViewTable)
		h.press("right", "right", "m")
		h.wantScreen("Edit statuses…")
		h.press("down", "down", "enter")
		h.wantScreen(`Statuses of "Status"`, "Not started", "To do", "+ New category…")

		// a adds a status to the cursor's category.
		h.press("a")
		h.typeText("Blocked")
		h.press("enter")
		want := [][]string{{"Not started", "To do", "Blocked"}, {"In progress", "Doing"}, {"Complete", "Done", "Cancelled"}}
		if got := shapeOf(h.statusColumn(v)); !reflect.DeepEqual(got, want) {
			t.Fatalf("after adding, statuses = %v, want %v", got, want)
		}

		// Moving it past the end of its category moves it into the next.
		h.press("shift+down")
		want = [][]string{{"Not started", "To do"}, {"In progress", "Blocked", "Doing"}, {"Complete", "Done", "Cancelled"}}
		if got := shapeOf(h.statusColumn(v)); !reflect.DeepEqual(got, want) {
			t.Fatalf("after moving, statuses = %v, want %v", got, want)
		}

		// Deleting a category with statuses asks where they go.
		h.press("down", "down", "d")
		h.wantScreen(`Delete "Complete":`, "Move its 2 statuse", "Delete its 2 status")
		h.press("down", "enter")
		want = [][]string{{"Not started", "To do"}, {"In progress", "Blocked", "Doing", "Done", "Cancelled"}}
		if got := shapeOf(h.statusColumn(v)); !reflect.DeepEqual(got, want) {
			t.Fatalf("after deleting Complete, statuses = %v, want %v", got, want)
		}
		if got := h.statusOf(v, "Taxes"); got != "Done" {
			t.Errorf("Taxes's status = %q, want Done (moved, not deleted)", got)
		}

		// Deleting a status warns, then clears it from tasks.
		h.press("down", "down", "down", "d")
		h.wantConfirm(`Delete status "Done"? This removes it from 1 task.`)
		h.press("y")
		if got := h.statusOf(v, "Taxes"); got != "" {
			t.Errorf("Taxes's status = %q, want none", got)
		}

		h.press("esc")
		h.noScreen("Statuses of")
	})
}

// A status goes from every task of the collection, so its delete counts
// them all, not only the view's.
func TestTableDeleteStatusFiltered(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeStatus(t, svc, todo.ViewTable)
		v.Filter = todo.Filter{Conditions: []todo.Condition{{Column: todo.TitleColumnID, Op: todo.OpContains, Text: "Dishes"}}}
		mustSaveView(t, svc, v)
		h := start(t, svc, 80, 24)
		h.noScreen("Report", "Taxes")
		h.press("right", "right", "m", "down", "down", "enter")
		h.wantScreen(`Statuses of "Status"`)
		// Not started, To do, In progress, Doing.
		h.press("down", "down", "down", "d")
		h.wantConfirm(`Delete status "Doing"? This removes it from 1 task.`)
		h.press("y")
		if got := h.statusOf(v, "Dishes"); got != "" {
			t.Errorf("Dishes's status = %q, want none", got)
		}
	})
}

func TestCollectionSettingsStatuses(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := statusApp(t, todo.ViewTable)
		h.press("C")
		h.wantScreen("◑   Status", "Status · 4 statuses in 3 cate")
		// Name, Browse tasks, Done when, the view Work, + New view…, Title,
		// Created, Updated, Notes, Done, Status.
		h.press("down", "down", "down", "down", "down", "down", "down", "down", "down", "down")
		h.wantScreen("o statuses")
		h.press("o")
		h.wantScreen("› Not started")

		// A new category, at the end.
		h.press("end")
		h.wantScreen("Cancelled", "+ New category…")
		h.press("enter")
		h.typeText("Waiting")
		h.press("enter")
		// The last category can't go; an empty one goes after a confirm.
		h.press("d")
		h.wantConfirm(`Delete category "Waiting"?`)
		h.press("y")
		want := [][]string{{"Not started", "To do"}, {"In progress", "Doing"}, {"Complete", "Done", "Cancelled"}}
		if got := shapeOf(h.statusColumn(v)); !reflect.DeepEqual(got, want) {
			t.Fatalf("statuses = %v, want %v", got, want)
		}

		// Moving a category moves its statuses with it.
		h.press("home", "shift+down")
		want = [][]string{{"In progress", "Doing"}, {"Not started", "To do"}, {"Complete", "Done", "Cancelled"}}
		if got := shapeOf(h.statusColumn(v)); !reflect.DeepEqual(got, want) {
			t.Fatalf("after moving, statuses = %v, want %v", got, want)
		}

		// Deletes count the tasks that lose a status: none has
		// Cancelled; Taxes has Done, in Complete.
		h.press("end", "up", "d")
		h.wantConfirm(`Delete status "Cancelled"? No task has it.`)
		h.press("n", "up", "up", "d", "down", "down", "enter")
		h.wantConfirm(`Delete category "Complete" and its statuses? This removes them from 1 task.`)
		h.press("y")
		if got := h.statusOf(v, "Taxes"); got != "" {
			t.Errorf("Taxes's status = %q, want none", got)
		}
		h.press("esc")
		h.wantScreen("enter rename · t type · o statuses")
	})
}

func TestCheckWithStatusCategory(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := statusApp(t, todo.ViewChecklist)
		// Show as, Name, Collection, Filter, Sort, then Done when.
		h.press("v", "down", "down", "down", "down", "down", "enter")
		h.wantScreen("None", "Done", "Status is in Not started", "Status is in Complete", "Status is Cancelled")
		// The cursor starts on Done, the check so far.
		h.press("down", "down", "down", "enter")
		h.wantScreen("Done when   Status is in Complete")
		col := h.statusColumn(v)
		if got, want := h.view(v.ID).Check, (todo.Check{Column: col.ID, Category: col.Categories[2].ID}); got != want {
			t.Errorf("check = %+v, want %+v", got, want)
		}
		h.press("esc")
		h.wantScreen(" [ ] Report\n [x] Taxes\n [ ] Dishes")
		h.wantFooter("space toggle Complete · a add task · / search · d delete task · ? help")

		// Ticking sets the category's first status; unticking the first
		// status of the first other category.
		h.press("space")
		if got := h.statusOf(v, "Report"); got != "Done" {
			t.Errorf("Report's status = %q, want Done", got)
		}
		h.press("down", "space")
		if got := h.statusOf(v, "Taxes"); got != "To do" {
			t.Errorf("Taxes's status = %q, want To do", got)
		}
		h.wantScreen(" [x] Report\n [ ] Taxes")
	})
}

func TestFilterStatusCategory(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := statusApp(t, todo.ViewTable)
		h.press("v")
		for range workFilterRow {
			h.press("down")
		}
		h.press("enter")
		h.wantScreen("Status · Status")
		// Title, Done, Status.
		h.press("down", "down", "enter")
		h.wantScreen("is not", "is in", "is not in", "is empty")
		h.press("down", "down", "enter")
		h.wantScreen("Categories", "[ ] Not started", "[ ] Complete")
		h.noScreen("[ ] To do")
		h.press("down", "down", "enter")
		h.wantScreen("Status is in Complete")
		want := todo.Filter{Conditions: []todo.Condition{{Column: h.statusColumn(v).ID, Op: todo.OpInCategory, Labels: []string{"Complete"}}}}
		if got := h.view(v.ID).Filter; !reflect.DeepEqual(got, want) {
			t.Fatalf("filter = %+v, want %+v", got, want)
		}
		h.press("esc")
		h.wantScreen("Taxes")
		h.noScreen("Report", "Dishes")
	})
}

func TestCollectionSettingsStatusDefault(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeStatus(t, svc, todo.ViewChecklist)
		h := start(t, svc, 120, 40)
		// The defaults come last: Done, Status, then the body's.
		h.press("C", "end", "up", "enter")
		h.wantModal("Work · collection settings", "Not started", "To do", "Complete", "Cancelled")
		// Statuses are grouped by category; the cursor skips headings.
		h.press("down", "enter")
		col := h.statusColumn(v)
		doing := todo.Status(col.Categories[1].Statuses[0].ID)
		if got := h.defaults(v.Collection)[col.ID]; got != (todo.Default{Value: doing}) {
			t.Fatalf("Status default = %+v, want Doing", got)
		}
		if got := h.modal("Work · collection settings"); !strings.Contains(got, "◑ Status Doing") {
			t.Errorf("page reads %q, want Status Doing", got)
		}

		// A checklist checking with Complete unticks to the default.
		h.press("esc")
		vv := h.view(v.ID)
		vv.Check = todo.Check{Column: col.ID, Category: col.Categories[2].ID}
		mustSaveView(t, h.svc, vv)
		h.settle()
		h.press("down", "space") // Taxes: Done → Doing
		if got := h.statusOf(v, "Taxes"); got != "Doing" {
			t.Errorf("Taxes's status = %q, want the default, Doing", got)
		}
	})
}
