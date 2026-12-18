package todotest

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
)

// statusFixture is a collection with a Status column holding the default
// categories, and a Table view of it.
type statusFixture struct {
	svc    todo.Service
	home   todo.Collection
	status todo.Column
	view   todo.View
}

// statusOf returns the ID of the fixture column's status with the given
// label.
func (f statusFixture) statusOf(t *testing.T, label string) todo.OptionID {
	t.Helper()
	for _, s := range f.status.Statuses() {
		if s.Label == label {
			return s.ID
		}
	}
	t.Fatalf("no status %q in %+v", label, f.status.Categories)
	return 0
}

// task creates a task with the given status label ("" for none).
func (f statusFixture) task(t *testing.T, title, status string) todo.Task {
	t.Helper()
	task := todo.Task{CollectionID: f.home.ID, Title: title}
	if status != "" {
		task.Values = values{f.status.ID: todo.Status(f.statusOf(t, status))}
	}
	return mustCreateTaskWith(t, f.svc, task)
}

// update saves the fixture column with its categories edited by edit.
func (f *statusFixture) update(t *testing.T, edit func(cats []todo.Category) []todo.Category) {
	t.Helper()
	c := f.status
	c.Categories = edit(cloneCategories(c.Categories))
	got, err := f.svc.UpdateColumn(t.Context(), c)
	if err != nil {
		t.Fatalf("UpdateColumn: %v", err)
	}
	f.status = got
}

func cloneCategories(cats []todo.Category) []todo.Category {
	out := slices.Clone(cats)
	for i := range out {
		out[i].Statuses = slices.Clone(out[i].Statuses)
	}
	return out
}

func newStatusFixture(t *testing.T, newService func(t *testing.T) todo.Service) *statusFixture {
	t.Helper()
	svc := newService(t)
	home := mustCreateCollection(t, svc, "Home")
	status := mustAddColumn(t, svc, home.ID, "Status", todo.TypeStatus)
	v := mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewTable, Collection: home.ID})
	return &statusFixture{svc: svc, home: home, status: status, view: v}
}

// shape returns a Status column's categories as names and labels, without
// IDs: {"Not started": {"To do"}, …} in order.
func shape(c todo.Column) [][]string {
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

func testStatus(t *testing.T, newService func(t *testing.T) todo.Service) {
	t.Run("Defaults", func(t *testing.T) {
		f := newStatusFixture(t, newService)
		want := [][]string{{"Not started", "To do"}, {"In progress", "Doing"}, {"Complete", "Done", "Cancelled"}}
		if got := shape(f.status); !reflect.DeepEqual(got, want) {
			t.Errorf("new Status column = %v, want %v", got, want)
		}
		var ids []todo.OptionID
		for _, s := range f.status.Statuses() {
			ids = append(ids, s.ID)
		}
		if !slices.Equal(ids, []todo.OptionID{1, 2, 3, 4}) {
			t.Errorf("status IDs = %v, want 1-4", ids)
		}
		for i, k := range f.status.Categories {
			if k.ID != todo.CategoryID(i+1) {
				t.Errorf("category %q has ID %d, want %d", k.Name, k.ID, i+1)
			}
		}
		cols, err := f.svc.ListColumns(t.Context(), f.home.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got := cols[len(cols)-1]; !reflect.DeepEqual(got, f.status) {
			t.Errorf("ListColumns = %+v, want %+v", got, f.status)
		}

		// Given categories, a new column keeps them (IDs reassigned).
		own := mustAddColumnWith(t, f.svc, todo.Column{CollectionID: f.home.ID, Name: "Stage", Type: todo.TypeStatus, Categories: []todo.Category{
			{ID: 9, Name: " Open ", Statuses: []todo.Option{{ID: 7, Label: " New "}}},
			{Name: "Closed"},
		}})
		if got, want := shape(own), [][]string{{"Open", "New"}, {"Closed"}}; !reflect.DeepEqual(got, want) {
			t.Errorf("Status column with own categories = %v, want %v", got, want)
		}
		if own.Categories[0].ID != 1 || own.Categories[0].Statuses[0].ID != 1 {
			t.Errorf("own categories got IDs %+v, want them assigned from 1", own.Categories)
		}
	})

	t.Run("Rejects", func(t *testing.T) {
		f := newStatusFixture(t, newService)
		add := func(c todo.Column) error {
			c.CollectionID, c.Name = f.home.ID, "Other"
			_, err := f.svc.AddColumn(t.Context(), c)
			return err
		}
		cat := func(name string, labels ...string) todo.Category {
			return todo.Category{Name: name, Statuses: labels2(labels...)}
		}
		for name, c := range map[string]todo.Column{
			"categories on a Select":       {Type: todo.TypeSelect, Categories: []todo.Category{cat("A")}},
			"options on a Status":          {Type: todo.TypeStatus, Options: labels("A")},
			"empty category name":          {Type: todo.TypeStatus, Categories: []todo.Category{cat(" ")}},
			"category twice":               {Type: todo.TypeStatus, Categories: []todo.Category{cat("Open"), cat("OPEN")}},
			"empty status":                 {Type: todo.TypeStatus, Categories: []todo.Category{cat("Open", " ")}},
			"status twice in a category":   {Type: todo.TypeStatus, Categories: []todo.Category{cat("Open", "New", "new")}},
			"status twice across category": {Type: todo.TypeStatus, Categories: []todo.Category{cat("Open", "New"), cat("Closed", "NEW")}},
		} {
			if err := add(c); !errors.Is(err, todo.ErrInvalid) {
				t.Errorf("AddColumn with %s: error = %v, want ErrInvalid", name, err)
			}
		}

		for name, edit := range map[string]func([]todo.Category) []todo.Category{
			"no categories": func([]todo.Category) []todo.Category { return nil },
			"unknown category": func(cats []todo.Category) []todo.Category {
				cats[0].ID = 99
				return cats
			},
			"unknown status": func(cats []todo.Category) []todo.Category {
				cats[0].Statuses[0].ID = 99
				return cats
			},
			"status in two categories": func(cats []todo.Category) []todo.Category {
				cats[1].Statuses = append(cats[1].Statuses, cats[0].Statuses[0])
				return cats
			},
			"category twice": func(cats []todo.Category) []todo.Category {
				return append(cats, todo.Category{ID: cats[0].ID, Name: "Again"})
			},
		} {
			c := f.status
			c.Categories = edit(cloneCategories(c.Categories))
			if _, err := f.svc.UpdateColumn(t.Context(), c); !errors.Is(err, todo.ErrInvalid) {
				t.Errorf("UpdateColumn with %s: error = %v, want ErrInvalid", name, err)
			}
		}
		if got := mustColumn(t, f.svc, f.status.ID); !reflect.DeepEqual(got, f.status) {
			t.Errorf("after rejected updates, column = %+v, want %+v", got, f.status)
		}
	})

	t.Run("Values", func(t *testing.T) {
		f := newStatusFixture(t, newService)
		doing := f.statusOf(t, "Doing")
		task := f.task(t, "Report", "Doing")
		if got := task.Values[f.status.ID]; got != todo.Status(doing) {
			t.Errorf("CreateTask value = %v, want %v", got, doing)
		}
		if got := mustQueryTasks(t, f.svc, f.view.ID); !reflect.DeepEqual(got, []todo.Task{task}) {
			t.Errorf("QueryView = %+v, want %+v", got, []todo.Task{task})
		}
		got, err := f.svc.UpdateTask(t.Context(), task.ID, todo.TaskPatch{Set: values{f.status.ID: todo.Status(0)}}, todo.QueryOptions{})
		if err != nil || got.Values != nil {
			t.Errorf("setting Status(0) = %+v, %v; want no values", got.Values, err)
		}
		for name, v := range map[string]todo.Value{"unknown status": todo.Status(99), "a Select": todo.Select(doing)} {
			if _, err := f.svc.UpdateTask(t.Context(), task.ID, todo.TaskPatch{Set: values{f.status.ID: v}}, todo.QueryOptions{}); !errors.Is(err, todo.ErrInvalid) {
				t.Errorf("setting %s: error = %v, want ErrInvalid", name, err)
			}
		}
	})

	t.Run("Edit", func(t *testing.T) {
		f := newStatusFixture(t, newService)
		a := f.task(t, "A", "Done")
		b := f.task(t, "B", "Cancelled")
		c := f.task(t, "C", "To do")

		// Rename, reorder, add, and move Cancelled to its own new
		// category, first.
		f.update(t, func(cats []todo.Category) []todo.Category {
			cats[0].Name = "Backlog"
			cats[0].Statuses[0].Label = "Someday"
			cats[0].Statuses = append(cats[0].Statuses, todo.Option{Label: "Next"})
			cancel := cats[2].Statuses[1]
			cats[2].Statuses = cats[2].Statuses[:1]
			return append([]todo.Category{{Name: "Dropped", Statuses: []todo.Option{cancel}}}, cats[2], cats[0], cats[1])
		})
		want := [][]string{{"Dropped", "Cancelled"}, {"Complete", "Done"}, {"Backlog", "Someday", "Next"}, {"In progress", "Doing"}}
		if got := shape(f.status); !reflect.DeepEqual(got, want) {
			t.Fatalf("after editing, column = %v, want %v", got, want)
		}
		if f.status.Categories[0].ID != 4 || f.status.Categories[2].Statuses[1].ID != 5 {
			t.Errorf("new category and status IDs = %d, %d; want 4, 5", f.status.Categories[0].ID, f.status.Categories[2].Statuses[1].ID)
		}
		if got := mustColumn(t, f.svc, f.status.ID); !reflect.DeepEqual(got, f.status) {
			t.Errorf("stored column = %+v, want %+v", got, f.status)
		}
		// Values are status IDs: every task keeps its status.
		if got := mustQueryTasks(t, f.svc, f.view.ID); !reflect.DeepEqual(got, []todo.Task{a, b, c}) {
			t.Errorf("after editing, tasks = %+v, want unchanged", got)
		}

		// Deleting a status clears it from every task that had it.
		f.update(t, func(cats []todo.Category) []todo.Category {
			cats[1].Statuses = nil // Done
			return cats
		})
		a.Values = nil
		if got := mustQueryTasks(t, f.svc, f.view.ID); !reflect.DeepEqual(got, []todo.Task{a, b, c}) {
			t.Errorf("after deleting Done, tasks = %+v, want A cleared", got)
		}

		// Deleting a category with its statuses clears them too; moving
		// them out first keeps them.
		f.update(t, func(cats []todo.Category) []todo.Category {
			cats[3].Statuses = append(cats[3].Statuses, cats[2].Statuses...) // Backlog's into In progress
			return []todo.Category{cats[1], cats[3]}                         // Dropped and Backlog go
		})
		b.Values = nil
		if got := mustQueryTasks(t, f.svc, f.view.ID); !reflect.DeepEqual(got, []todo.Task{a, b, c}) {
			t.Errorf("after deleting categories, tasks = %+v, want B cleared and C kept", got)
		}
		if got, want := shape(f.status), [][]string{{"Complete"}, {"In progress", "Doing", "Someday", "Next"}}; !reflect.DeepEqual(got, want) {
			t.Errorf("column = %v, want %v", got, want)
		}
	})

	t.Run("Filters", func(t *testing.T) {
		f := newStatusFixture(t, newService)
		f.task(t, "Todo", "To do")
		f.task(t, "Doing", "Doing")
		f.task(t, "Done", "Done")
		f.task(t, "Cancelled", "Cancelled")
		f.task(t, "None", "")
		id := f.status.ID
		for _, tc := range []struct {
			cond todo.Condition
			want []string
		}{
			{todo.Condition{Column: id, Op: todo.OpAnyOf, Labels: []string{"to DO", "Doing"}}, []string{"Todo", "Doing"}},
			{todo.Condition{Column: id, Op: todo.OpNoneOf, Labels: []string{"Done"}}, []string{"Todo", "Doing", "Cancelled", "None"}},
			{todo.Condition{Column: id, Op: todo.OpInCategory, Labels: []string{"complete"}}, []string{"Done", "Cancelled"}},
			{todo.Condition{Column: id, Op: todo.OpInCategory, Labels: []string{"Not started", "In progress"}}, []string{"Todo", "Doing"}},
			{todo.Condition{Column: id, Op: todo.OpNotInCategory, Labels: []string{"Complete"}}, []string{"Todo", "Doing", "None"}},
			{todo.Condition{Column: id, Op: todo.OpEmpty}, []string{"None"}},
			{todo.Condition{Column: id, Op: todo.OpNotEmpty}, []string{"Todo", "Doing", "Done", "Cancelled"}},
		} {
			v := f.view
			v.Filter = todo.Filter{Conditions: []todo.Condition{tc.cond}}
			mustSaveView(t, f.svc, v)
			if got := titles(mustQueryTasks(t, f.svc, v.ID)); !slices.Equal(got, tc.want) {
				t.Errorf("Status %s %v: tasks = %v, want %v", tc.cond.Op.Label(todo.TypeStatus), tc.cond.Labels, got, tc.want)
			}
		}

		v := f.view
		v.Filter = todo.Filter{Conditions: []todo.Condition{{Column: id, Op: todo.OpAllOf, Labels: []string{"Done"}}}}
		if _, err := f.svc.SaveView(t.Context(), v); !errors.Is(err, todo.ErrInvalid) {
			t.Errorf("filter on a Status with has all of: error = %v, want ErrInvalid", err)
		}
		v.Filter = todo.Filter{Conditions: []todo.Condition{{Column: id, Op: todo.OpInCategory}}}
		if _, err := f.svc.SaveView(t.Context(), v); !errors.Is(err, todo.ErrInvalid) {
			t.Errorf("filter in no category: error = %v, want ErrInvalid", err)
		}
	})

	t.Run("FiltersFollowEdits", func(t *testing.T) {
		f := newStatusFixture(t, newService)
		id := f.status.ID
		v := f.view
		// "Done" is a status; name a category Done too, to show the two
		// kinds of label are kept apart.
		v.Filter = todo.Filter{Conditions: []todo.Condition{
			{Column: id, Op: todo.OpAnyOf, Labels: []string{"Done", "Doing"}},
			{Column: id, Op: todo.OpNoneOf, Labels: []string{"Cancelled"}},
			{Column: id, Op: todo.OpInCategory, Labels: []string{"Complete", "In progress"}},
			{Column: id, Op: todo.OpNotInCategory, Labels: []string{"Not started"}},
		}}
		v = mustSaveView(t, f.svc, v)
		f.update(t, func(cats []todo.Category) []todo.Category {
			cats[2].Name = "Done"                   // Complete → Done
			cats[1].Statuses[0].Label = "Underway"  // Doing → Underway
			cats[2].Statuses = cats[2].Statuses[:1] // Cancelled goes
			return cats[1:]                         // Not started (and To do) go
		})
		want := []todo.Condition{
			{Column: id, Op: todo.OpAnyOf, Labels: []string{"Done", "Underway"}},
			{Column: id, Op: todo.OpInCategory, Labels: []string{"Done", "In progress"}},
		}
		if got := getView(t, f.svc, v.ID).Filter.Conditions; !reflect.DeepEqual(got, want) {
			t.Errorf("after editing statuses, conditions = %+v, want %+v", got, want)
		}
	})

	t.Run("Sort", func(t *testing.T) {
		f := newStatusFixture(t, newService)
		// Put Doing's category last, and Cancelled before Done, so the
		// order is neither creation nor ID order.
		f.update(t, func(cats []todo.Category) []todo.Category {
			cats[2].Statuses[0], cats[2].Statuses[1] = cats[2].Statuses[1], cats[2].Statuses[0]
			return []todo.Category{cats[0], cats[2], cats[1]}
		})
		f.task(t, "None", "")
		f.task(t, "Doing", "Doing")
		f.task(t, "Done", "Done")
		f.task(t, "Todo", "To do")
		f.task(t, "Cancelled", "Cancelled")
		v := f.view
		for _, desc := range []bool{false, true} {
			v.Sorts = []todo.Sort{{Column: f.status.ID, Desc: desc}}
			mustSaveView(t, f.svc, v)
			want := []string{"Todo", "Cancelled", "Done", "Doing", "None"}
			if desc {
				want = []string{"Doing", "Done", "Cancelled", "Todo", "None"}
			}
			if got := titles(mustQueryTasks(t, f.svc, v.ID)); !slices.Equal(got, want) {
				t.Errorf("sorted (desc %v) = %v, want %v", desc, got, want)
			}
		}
	})

	t.Run("Number", func(t *testing.T) {
		f := newStatusFixture(t, newService)
		f.task(t, "A", "Done")
		f.task(t, "B", "Doing")
		f.task(t, "C", "Cancelled")
		v := mustSaveView(t, f.svc, todo.View{Name: "Finished", Type: todo.ViewNumber, Collection: f.home.ID,
			Filter: todo.Filter{Conditions: []todo.Condition{{Column: f.status.ID, Op: todo.OpInCategory, Labels: []string{"Complete"}}}}})
		if got := mustQuery(t, f.svc, v.ID).Number; got == nil || *got != 2 {
			t.Errorf("count of Complete tasks = %v, want 2", deref(got))
		}
	})

	t.Run("CheckWithStatus", func(t *testing.T) {
		f := newStatusFixture(t, newService)
		done, todoID := f.statusOf(t, "Done"), f.statusOf(t, "To do")
		v := f.view
		v.Check = todo.Check{Column: f.status.ID, Status: done}
		v = mustSaveView(t, f.svc, v)
		if got := getView(t, f.svc, v.ID).Check; got != v.Check {
			t.Errorf("GetView check = %+v, want %+v", got, v.Check)
		}
		r := mustQuery(t, f.svc, v.ID)
		if c, ok := r.CheckColumn(); !ok || c.ID != f.status.ID || r.CheckLabel() != "Done" {
			t.Errorf("CheckColumn = %+v, %v, label %q; want Status, Done", c, ok, r.CheckLabel())
		}
		for _, tc := range []struct {
			from    string
			checked bool
			to      todo.Value // nil: cleared
		}{
			{"", false, todo.Status(done)},
			{"Doing", false, todo.Status(done)},
			{"Done", true, todo.Status(todoID)},
		} {
			task := f.task(t, "T", tc.from)
			if got := r.Checked(task); got != tc.checked {
				t.Errorf("%q: Checked = %v, want %v", tc.from, got, tc.checked)
			}
			p, ok := r.ToggleCheck(task)
			if !ok {
				t.Fatalf("%q: ToggleCheck not ok", tc.from)
			}
			got, err := f.svc.UpdateTask(t.Context(), task.ID, p, todo.QueryOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if got.Values[f.status.ID] != tc.to {
				t.Errorf("toggling %q: value = %v, want %v", tc.from, got.Values[f.status.ID], tc.to)
			}
		}

		// Checking with the first status itself, unticking clears.
		v.Check.Status = todoID
		r.View = mustSaveView(t, f.svc, v)
		task := f.task(t, "T", "To do")
		if p, _ := r.ToggleCheck(task); !reflect.DeepEqual(p, todo.TaskPatch{Clear: []todo.ColumnID{f.status.ID}}) {
			t.Errorf("unticking the first status: patch %+v, want a clear", p)
		}
	})

	t.Run("CheckWithCategory", func(t *testing.T) {
		f := newStatusFixture(t, newService)
		complete := f.status.Categories[2].ID
		done, doing, todoID := f.statusOf(t, "Done"), f.statusOf(t, "Doing"), f.statusOf(t, "To do")
		v := f.view
		v.Check = todo.Check{Column: f.status.ID, Category: complete}
		v = mustSaveView(t, f.svc, v)
		r := mustQuery(t, f.svc, v.ID)
		if r.CheckLabel() != "Complete" {
			t.Errorf("CheckLabel = %q, want Complete", r.CheckLabel())
		}
		for _, tc := range []struct {
			from    string
			checked bool
			to      todo.Value
		}{
			{"", false, todo.Status(done)},
			{"Doing", false, todo.Status(done)},
			{"Done", true, todo.Status(todoID)},
			{"Cancelled", true, todo.Status(todoID)},
		} {
			task := f.task(t, "T", tc.from)
			if got := r.Checked(task); got != tc.checked {
				t.Errorf("%q: Checked = %v, want %v", tc.from, got, tc.checked)
			}
			p, _ := r.ToggleCheck(task)
			if got := task.Apply(p).Values[f.status.ID]; got != tc.to {
				t.Errorf("toggling %q: value = %v, want %v", tc.from, got, tc.to)
			}
		}

		// Checking with the first category, unticking sets the first
		// status of the next.
		v.Check.Category = f.status.Categories[0].ID
		r.View = mustSaveView(t, f.svc, v)
		p, _ := r.ToggleCheck(f.task(t, "T", "To do"))
		if !reflect.DeepEqual(p.Set, values{f.status.ID: todo.Status(doing)}) {
			t.Errorf("unticking Not started: patch %+v, want Doing", p)
		}
	})

	t.Run("CheckRejects", func(t *testing.T) {
		f := newStatusFixture(t, newService)
		done := mustDone(t, f.svc, f.home.ID)
		for name, c := range map[string]todo.Check{
			"a Status column alone":     {Column: f.status.ID},
			"both status and category":  {Column: f.status.ID, Status: 1, Category: 1},
			"an unknown status":         {Column: f.status.ID, Status: 99},
			"an unknown category":       {Column: f.status.ID, Category: 99},
			"a Checkbox with a status":  {Column: done.ID, Status: 1},
			"a status with no column":   {Status: 1},
			"a category with no column": {Category: 1},
		} {
			v := f.view
			v.Check = c
			if _, err := f.svc.SaveView(t.Context(), v); !errors.Is(err, todo.ErrInvalid) {
				t.Errorf("checking with %s: error = %v, want ErrInvalid", name, err)
			}
		}
	})

	t.Run("CheckFollowsEdits", func(t *testing.T) {
		f := newStatusFixture(t, newService)
		byStatus := mustSaveView(t, f.svc, todo.View{Name: "A", Type: todo.ViewChecklist, Collection: f.home.ID,
			Check: todo.Check{Column: f.status.ID, Status: f.statusOf(t, "Cancelled")}})
		byCategory := mustSaveView(t, f.svc, todo.View{Name: "B", Type: todo.ViewChecklist, Collection: f.home.ID,
			Check: todo.Check{Column: f.status.ID, Category: f.status.Categories[1].ID}})
		byDone := mustSaveView(t, f.svc, todo.View{Name: "C", Type: todo.ViewChecklist, Collection: f.home.ID,
			Check: todo.Check{Column: f.status.ID, Status: f.statusOf(t, "Done")}})

		// Moving and renaming keep checks.
		f.update(t, func(cats []todo.Category) []todo.Category {
			cats[2].Statuses[1].Label = "Dropped"
			cats[0].Statuses = append(cats[0].Statuses, cats[2].Statuses[1])
			cats[2].Statuses = cats[2].Statuses[:1]
			cats[1].Name = "Active"
			return cats
		})
		for _, v := range []todo.View{byStatus, byCategory, byDone} {
			if got := getView(t, f.svc, v.ID).Check; got != v.Check {
				t.Errorf("after moving and renaming, %s checks with %+v, want %+v", v.Name, got, v.Check)
			}
		}
		// Deleting the status or category clears the check.
		f.update(t, func(cats []todo.Category) []todo.Category {
			cats[0].Statuses = cats[0].Statuses[:1]
			return []todo.Category{cats[0], cats[2]}
		})
		for _, v := range []todo.View{byStatus, byCategory} {
			if got := getView(t, f.svc, v.ID).Check; !got.IsZero() {
				t.Errorf("after deleting what it checks with, %s checks with %+v, want none", v.Name, got)
			}
		}
		if got := getView(t, f.svc, byDone.ID).Check; got != byDone.Check {
			t.Errorf("C checks with %+v, want %+v", got, byDone.Check)
		}
		// Retyping the column clears it too.
		if _, err := f.svc.ChangeColumnType(t.Context(), todo.Column{ID: f.status.ID, Type: todo.TypeText}); err != nil {
			t.Fatal(err)
		}
		if got := getView(t, f.svc, byDone.ID).Check; !got.IsZero() {
			t.Errorf("after retyping, C checks with %+v, want none", got)
		}
	})

	t.Run("Default", func(t *testing.T) {
		f := newStatusFixture(t, newService)
		doing := f.statusOf(t, "Doing")
		if _, err := f.svc.SetDefault(t.Context(), f.status.ID, todo.Default{Value: todo.Status(doing)}); err != nil {
			t.Fatalf("SetDefault: %v", err)
		}
		if got := mustCreateTask(t, f.svc, f.home.ID, "New").Values[f.status.ID]; got != todo.Status(doing) {
			t.Errorf("new task's status = %v, want the default %v", got, doing)
		}
		for name, d := range map[string]todo.Default{"unknown status": {Value: todo.Status(99)}, "a Select": {Value: todo.Select(doing)}} {
			if _, err := f.svc.SetDefault(t.Context(), f.status.ID, d); !errors.Is(err, todo.ErrInvalid) {
				t.Errorf("default of %s: error = %v, want ErrInvalid", name, err)
			}
		}
		defaultOf := func() todo.Value {
			t.Helper()
			for _, c := range mustList(t, f.svc) {
				if c.ID == f.home.ID {
					return c.Defaults[f.status.ID].Value
				}
			}
			return nil
		}

		// Moving and renaming the status keep the default; deleting it
		// clears it.
		f.update(t, func(cats []todo.Category) []todo.Category {
			cats[1].Statuses[0].Label = "Underway"
			cats[0].Statuses = append(cats[0].Statuses, cats[1].Statuses[0])
			cats[1].Statuses = nil
			return cats
		})
		if got := defaultOf(); got != todo.Status(doing) {
			t.Errorf("after moving the default status, default = %v, want %v", got, doing)
		}
		f.update(t, func(cats []todo.Category) []todo.Category {
			cats[0].Statuses = cats[0].Statuses[:1]
			return cats
		})
		if got := defaultOf(); got != nil {
			t.Errorf("after deleting the default status, default = %v, want none", got)
		}
	})

	t.Run("UncheckToDefault", func(t *testing.T) {
		f := newStatusFixture(t, newService)
		todoID, doing, done := f.statusOf(t, "To do"), f.statusOf(t, "Doing"), f.statusOf(t, "Done")
		complete, inProgress := f.status.Categories[2].ID, f.status.Categories[1].ID
		setDefault := func(id todo.OptionID) {
			t.Helper()
			if _, err := f.svc.SetDefault(t.Context(), f.status.ID, todo.Default{Value: todo.Status(id)}); err != nil {
				t.Fatal(err)
			}
		}
		untick := func(check todo.Check, from string) todo.Value {
			t.Helper()
			v := f.view
			v.Check = check
			mustSaveView(t, f.svc, v)
			r := mustQuery(t, f.svc, v.ID)
			task := f.task(t, "T", from)
			if !r.Checked(task) {
				t.Fatalf("%q isn't checked by %+v", from, check)
			}
			p, _ := r.ToggleCheck(task)
			return task.Apply(p).Values[f.status.ID]
		}
		byStatus := todo.Check{Column: f.status.ID, Status: done}
		byCategory := todo.Check{Column: f.status.ID, Category: complete}

		// A default the check doesn't count as checked is used.
		setDefault(doing)
		if got := untick(byStatus, "Done"); got != todo.Status(doing) {
			t.Errorf("unticking Done with default Doing = %v, want Doing", got)
		}
		if got := untick(byCategory, "Cancelled"); got != todo.Status(doing) {
			t.Errorf("unticking Complete with default Doing = %v, want Doing", got)
		}
		// A default the check counts as checked is not: the usual rule.
		setDefault(done)
		if got := untick(byStatus, "Done"); got != todo.Status(todoID) {
			t.Errorf("unticking Done with default Done = %v, want To do", got)
		}
		if got := untick(byCategory, "Cancelled"); got != todo.Status(todoID) {
			t.Errorf("unticking Complete with default Done = %v, want To do", got)
		}
		byInProgress := todo.Check{Column: f.status.ID, Category: inProgress}
		setDefault(doing)
		if got := untick(byInProgress, "Doing"); got != todo.Status(todoID) {
			t.Errorf("unticking In progress with default Doing = %v, want To do", got)
		}
	})

	t.Run("ChangeTypeToStatus", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		notes := mustAddColumn(t, svc, home.ID, "Memo", todo.TypeText)
		got, err := svc.ChangeColumnType(t.Context(), todo.Column{ID: notes.ID, Type: todo.TypeStatus})
		if err != nil {
			t.Fatal(err)
		}
		if want := [][]string{{"Not started", "To do"}, {"In progress", "Doing"}, {"Complete", "Done", "Cancelled"}}; !reflect.DeepEqual(shape(got), want) {
			t.Errorf("retyped to Status: %v, want the defaults %v", shape(got), want)
		}
		back, err := svc.ChangeColumnType(t.Context(), todo.Column{ID: notes.ID, Type: todo.TypeSelect, Options: labels("A")})
		if err != nil || back.Categories != nil {
			t.Errorf("retyped to Select: %+v, %v; want no categories", back, err)
		}
	})
}

func labels2(ls ...string) []todo.Option {
	if len(ls) == 0 {
		return nil
	}
	return labels(ls...)
}

func mustColumn(t *testing.T, svc todo.Service, id todo.ColumnID) todo.Column {
	t.Helper()
	for _, c := range mustList(t, svc) {
		cols, err := svc.ListColumns(t.Context(), c.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, col := range cols {
			if col.ID == id {
				return col
			}
		}
	}
	t.Fatalf("no column %d", id)
	return todo.Column{}
}
