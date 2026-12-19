package todotest

import (
	"errors"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/dsrosen6/todomux/internal/todo"
)

// RunClocked runs the parts of the contract that need to control the
// service's clock: the built-in Created and Updated columns, dates in a
// client's own zone, and how long things stay in the Trash. newService must
// return a fresh, empty service that reads the time from now; it is called
// once per subtest.
func RunClocked(t *testing.T, newService func(t *testing.T, now func() time.Time) todo.Service) {
	t.Run("Stamps", func(t *testing.T) { testStamps(t, newService) })
	t.Run("Zones", func(t *testing.T) { testZones(t, newService) })
	t.Run("TrashDays", func(t *testing.T) { testTrashDays(t, newService) })
	t.Run("CheckDays", func(t *testing.T) { testCheckDays(t, newService) })
}

// clock is a settable time for a service under test.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

// withStamps returns cols followed by c's Created, Updated and body
// columns, hidden: a view's columns when its entries don't list those
// three.
func withStamps(c todo.Collection, cols ...todo.ViewColumn) []todo.ViewColumn {
	return append(cols, todo.ViewColumn{Column: c.Created(), Hidden: true},
		todo.ViewColumn{Column: c.Updated(), Hidden: true}, todo.ViewColumn{Column: c.Body(), Hidden: true})
}

// testStamps covers Created and Updated, the built-in columns showing
// when each task was created and last changed.
func testStamps(t *testing.T, newService func(t *testing.T, now func() time.Time) todo.Service) {
	// A zone other than UTC and the machine's, to show that times read
	// as the wall clock of the service's clock.
	zone := time.FixedZone("UTC-6", -6*60*60)
	start := time.Date(2026, time.December, 14, 9, 30, 15, 0, zone) // a Monday
	setup := func(t *testing.T) (todo.Service, *clock, todo.Collection, todo.View) {
		t.Helper()
		c := &clock{t: start}
		svc := newService(t, c.now)
		home := mustCreateCollection(t, svc, "Home")
		v := mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewTable, Collection: home.ID})
		return svc, c, home, v
	}
	value := func(t *testing.T, r todo.ViewResult, id todo.ColumnID, task todo.TaskID) todo.Value {
		t.Helper()
		col, ok := r.FindColumn(id)
		if !ok {
			t.Fatalf("view has no column %d", id)
		}
		i := slices.IndexFunc(r.Tasks, func(t todo.Task) bool { return t.ID == task })
		if i < 0 {
			t.Fatalf("view has no task %d", task)
		}
		v, _ := col.Value(r.Tasks[i])
		return v
	}

	t.Run("EveryCollectionHasThem", func(t *testing.T) {
		svc, _, home, v := setup(t)
		if home.CreatedName != todo.CreatedColumn || home.UpdatedName != todo.UpdatedColumn {
			t.Errorf("CreateCollection = %+v, want Created and Updated named %q and %q", home, todo.CreatedColumn, todo.UpdatedColumn)
		}
		want := todo.Column{ID: todo.CreatedColumnID, CollectionID: home.ID, Name: "Created", Type: todo.TypeDate, HasTime: true}
		if got := home.Created(); !reflect.DeepEqual(got, want) {
			t.Errorf("Created() = %+v, want %+v", got, want)
		}
		// A view lists them after the custom columns, hidden; they are
		// not custom columns.
		r := mustQuery(t, svc, v.ID)
		if want := withStamps(home, todo.ViewColumn{Column: mustDone(t, svc, home.ID)}); !reflect.DeepEqual(r.Columns, want) {
			t.Errorf("QueryView columns = %+v, want %+v", r.Columns, want)
		}
		if !r.View.Hidden(todo.CreatedColumnID) || !r.View.Hidden(todo.UpdatedColumnID) {
			t.Error("View.Hidden is false for Created or Updated with no entries")
		}
		cols, err := svc.ListColumns(t.Context(), home.ID)
		if err != nil || slices.ContainsFunc(cols, func(c todo.Column) bool { return todo.IsBuiltIn(c.ID) }) {
			t.Errorf("ListColumns = %+v, %v; want custom columns only", cols, err)
		}
	})

	t.Run("Values", func(t *testing.T) {
		svc, clk, home, v := setup(t)
		milk, err := svc.CreateTask(t.Context(), todo.Task{CollectionID: home.ID, Title: "Milk",
			Created: start.AddDate(-1, 0, 0), Updated: start.AddDate(1, 0, 0)}, todo.QueryOptions{}) // ignored
		if err != nil {
			t.Fatalf("CreateTask: %v", err)
		}
		if !milk.Created.Equal(start) || !milk.Updated.Equal(start) {
			t.Errorf("CreateTask times = %v, %v; want both %v", milk.Created, milk.Updated, start)
		}
		clk.advance(90 * time.Minute)
		got, err := svc.UpdateTask(t.Context(), milk.ID, todo.TaskPatch{Title: new("Oat milk")}, todo.QueryOptions{})
		if err != nil {
			t.Fatalf("UpdateTask: %v", err)
		}
		later := start.Add(90 * time.Minute)
		if !got.Created.Equal(start) || !got.Updated.Equal(later) {
			t.Errorf("UpdateTask times = %v, %v; want %v, %v", got.Created, got.Updated, start, later)
		}
		// Shown as Dates with a time of day, to the minute, on the
		// service clock's wall clock.
		r := mustQuery(t, svc, v.ID)
		if got := value(t, r, todo.CreatedColumnID, milk.ID); got != todo.NewDateTime(2026, time.December, 14, 9, 30) {
			t.Errorf("Created value = %v, want 2026-12-14T09:30", got)
		}
		if got := value(t, r, todo.UpdatedColumnID, milk.ID); got != todo.NewDateTime(2026, time.December, 14, 11, 0) {
			t.Errorf("Updated value = %v, want 2026-12-14T11:00", got)
		}
		if tasks := r.Tasks; len(tasks) != 1 || !reflect.DeepEqual(tasks[0], got) {
			t.Errorf("QueryView tasks = %+v, want [%+v]", tasks, got)
		}
	})

	t.Run("UpdatedFollowsTaskChangesOnly", func(t *testing.T) {
		svc, clk, home, v := setup(t)
		done := mustDone(t, svc, home.ID)
		tag := mustAddColumnWith(t, svc, todo.Column{CollectionID: home.ID, Name: "Tag", Type: todo.TypeSelect, Options: labels("a", "b")})
		due := mustAddColumnWith(t, svc, todo.Column{CollectionID: home.ID, Name: "Due", Type: todo.TypeDate, HasTime: true})
		note := mustAddColumn(t, svc, home.ID, "Note", todo.TypeText)
		milk := mustCreateTaskWith(t, svc, todo.Task{CollectionID: home.ID, Title: "Milk", Values: map[todo.ColumnID]todo.Value{
			tag.ID: todo.Select(tag.Options[0].ID), due.ID: todo.NewDateTime(2027, time.January, 4, 9, 30), note.ID: todo.Text("x"),
		}})

		// Checking a task off is a change to its values.
		clk.advance(time.Hour)
		checked, err := svc.UpdateTask(t.Context(), milk.ID, todo.CheckPatch(done.ID, true), todo.QueryOptions{})
		if err != nil {
			t.Fatalf("UpdateTask: %v", err)
		}
		if want := start.Add(time.Hour); !checked.Updated.Equal(want) {
			t.Errorf("after checking, Updated = %v, want %v", checked.Updated, want)
		}

		// So is a change to its body.
		clk.advance(time.Hour)
		written, err := svc.UpdateTask(t.Context(), milk.ID, todo.TaskPatch{Body: new("Oat")}, todo.QueryOptions{})
		if err != nil {
			t.Fatalf("UpdateTask: %v", err)
		}
		if want := start.Add(2 * time.Hour); !written.Updated.Equal(want) {
			t.Errorf("after writing the body, Updated = %v, want %v", written.Updated, want)
		}
		checked = written

		// Column changes, even those that change values, leave it.
		clk.advance(time.Hour)
		steps := map[string]func() error{
			"rename": func() error {
				_, err := svc.UpdateColumn(t.Context(), todo.Column{ID: note.ID, Name: "Memo", Type: todo.TypeText})
				return err
			},
			"rename Updated": func() error {
				_, err := svc.RenameBuiltIn(t.Context(), home.ID, todo.UpdatedColumnID, "Changed")
				return err
			},
			"delete an option": func() error {
				c := mustColumn(t, svc, tag.ID)
				c.Options = c.Options[1:]
				_, err := svc.UpdateColumn(t.Context(), c)
				return err
			},
			"turn time off": func() error {
				c := mustColumn(t, svc, due.ID)
				c.HasTime = false
				_, err := svc.UpdateColumn(t.Context(), c)
				return err
			},
			"retype": func() error {
				_, err := svc.ChangeColumnType(t.Context(), todo.Column{ID: note.ID, Type: todo.TypeNumber})
				return err
			},
			"delete": func() error { return svc.DeleteColumn(t.Context(), done.ID) },
		}
		for _, name := range []string{"rename", "rename Updated", "delete an option", "turn time off", "retype", "delete"} {
			if err := steps[name](); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			tasks := mustQueryTasks(t, svc, v.ID)
			if len(tasks) != 1 || !tasks[0].Updated.Equal(checked.Updated) {
				t.Errorf("after %s, tasks = %+v; want Updated still %v", name, tasks, checked.Updated)
			}
		}
		if got := mustQueryTasks(t, svc, v.ID)[0]; len(got.Values) != 1 {
			t.Errorf("after the column changes, values = %v, want only Due's", got.Values)
		}
	})

	t.Run("SortAndFilter", func(t *testing.T) {
		svc, clk, home, v := setup(t)
		milk := mustCreateTask(t, svc, home.ID, "Milk")
		clk.advance(24 * time.Hour)
		eggs := mustCreateTask(t, svc, home.ID, "Eggs")
		clk.advance(24 * time.Hour)
		mustCreateTask(t, svc, home.ID, "Bread")
		clk.advance(time.Hour)
		if _, err := svc.UpdateTask(t.Context(), milk.ID, todo.TaskPatch{Title: new("Oat milk")}, todo.QueryOptions{}); err != nil {
			t.Fatalf("UpdateTask: %v", err)
		}
		clk.advance(time.Minute)
		if _, err := svc.UpdateTask(t.Context(), eggs.ID, todo.TaskPatch{Title: new("Eggs")}, todo.QueryOptions{}); err != nil {
			t.Fatalf("UpdateTask: %v", err)
		}
		// Now is Wednesday 2026-12-16 10:31.
		for _, tt := range []struct {
			name  string
			sorts []todo.Sort
			cond  todo.Condition
			want  []string
		}{
			{"created, newest first", []todo.Sort{{Column: todo.CreatedColumnID, Desc: true}}, todo.Condition{}, []string{"Bread", "Eggs", "Oat milk"}},
			{"updated, newest first", []todo.Sort{{Column: todo.UpdatedColumnID, Desc: true}}, todo.Condition{}, []string{"Eggs", "Oat milk", "Bread"}},
			{"created today", nil, todo.Condition{Column: todo.CreatedColumnID, Op: todo.OpIs, Date: todo.DateOperand{Relative: todo.RelDay}}, []string{"Bread"}},
			{"created within the past 2 days", nil, todo.Condition{Column: todo.CreatedColumnID, Op: todo.OpWithin, Date: todo.DateOperand{Relative: todo.RelPastDays, Offset: 2}}, []string{"Eggs", "Bread"}},
			{"created before 2026-12-15", nil, todo.Condition{Column: todo.CreatedColumnID, Op: todo.OpBefore, Date: todo.DateOperand{Day: todo.NewDate(2026, time.December, 15)}}, []string{"Oat milk"}},
			{"updated today", nil, todo.Condition{Column: todo.UpdatedColumnID, Op: todo.OpIs, Date: todo.DateOperand{Relative: todo.RelDay}}, []string{"Oat milk", "Eggs", "Bread"}},
		} {
			view := v
			view.Sorts = tt.sorts
			view.Filter = todo.Filter{}
			if tt.cond.Column != 0 {
				view.Filter.Conditions = []todo.Condition{tt.cond}
			}
			mustSaveView(t, svc, view)
			if got := titles(mustQueryTasks(t, svc, v.ID)); !slices.Equal(got, tt.want) {
				t.Errorf("%s: tasks = %v, want %v", tt.name, got, tt.want)
			}
		}
	})

	t.Run("ShownByEntries", func(t *testing.T) {
		svc, _, home, v := setup(t)
		v = mustSaveView(t, svc, v.WithHidden(todo.UpdatedColumnID, false))
		if want := []todo.ColumnEntry{{Column: todo.UpdatedColumnID}}; !reflect.DeepEqual(v.Columns, want) {
			t.Errorf("SaveView entries = %+v, want %+v", v.Columns, want)
		}
		r := mustQuery(t, svc, v.ID)
		want := []todo.ViewColumn{
			{Column: home.Updated()},
			{Column: mustDone(t, svc, home.ID)},
			{Column: home.Created(), Hidden: true},
			{Column: home.Body(), Hidden: true},
		}
		if !reflect.DeepEqual(r.Columns, want) {
			t.Errorf("QueryView columns = %+v, want %+v", r.Columns, want)
		}
	})

	t.Run("Rename", func(t *testing.T) {
		svc, _, home, v := setup(t)
		got, err := svc.RenameBuiltIn(t.Context(), home.ID, todo.CreatedColumnID, " Added ")
		if err != nil {
			t.Fatalf("RenameBuiltIn: %v", err)
		}
		home.CreatedName = "Added"
		if !reflect.DeepEqual(got, home) {
			t.Errorf("RenameBuiltIn = %+v, want %+v", got, home)
		}
		if list := mustList(t, svc); !reflect.DeepEqual(list, []todo.Collection{home}) {
			t.Errorf("ListCollections = %+v, want %+v", list, []todo.Collection{home})
		}
		if c, ok := mustQuery(t, svc, v.ID).FindColumn(todo.CreatedColumnID); !ok || c.Name != "Added" {
			t.Errorf("QueryView Created column = %+v, want it named Added", c)
		}
		// "Created" is free for a custom column now; the built-in names
		// are taken.
		mustAddColumn(t, svc, home.ID, "Created", todo.TypeText)
		for name, tc := range map[string]struct {
			col  todo.ColumnID
			name string
			want error
		}{
			"Title as Updated":        {todo.TitleColumnID, "updated", todo.ErrConflict},
			"Updated as Added":        {todo.UpdatedColumnID, "ADDED", todo.ErrConflict},
			"Updated as a column":     {todo.UpdatedColumnID, "done", todo.ErrConflict},
			"Updated as nothing":      {todo.UpdatedColumnID, " ", todo.ErrInvalid},
			"a custom column":         {mustDone(t, svc, home.ID).ID, "Finished", todo.ErrInvalid},
			"no column":               {0, "Finished", todo.ErrInvalid},
			"in a missing collection": {todo.UpdatedColumnID, "Changed", todo.ErrNotFound},
		} {
			id := home.ID
			if tc.want == todo.ErrNotFound {
				id = 999
			}
			if _, err := svc.RenameBuiltIn(t.Context(), id, tc.col, tc.name); !errors.Is(err, tc.want) {
				t.Errorf("%s: RenameBuiltIn error = %v, want %v", name, err, tc.want)
			}
		}
		for _, name := range []string{"added", "Updated"} {
			if _, err := svc.AddColumn(t.Context(), todo.Column{CollectionID: home.ID, Name: name, Type: todo.TypeText}); !errors.Is(err, todo.ErrConflict) {
				t.Errorf("AddColumn %q: error = %v, want ErrConflict", name, err)
			}
		}
	})

	t.Run("ReadOnly", func(t *testing.T) {
		svc, _, home, v := setup(t)
		milk := mustCreateTask(t, svc, home.ID, "Milk")
		stamp := todo.NewDateTime(2020, time.January, 1, 9, 0)
		for name, err := range map[string]error{
			"CreateTask with a value": func() error {
				_, err := svc.CreateTask(t.Context(), todo.Task{CollectionID: home.ID, Title: "Eggs", Values: map[todo.ColumnID]todo.Value{todo.CreatedColumnID: stamp}}, todo.QueryOptions{})
				return err
			}(),
			"UpdateTask setting": func() error {
				_, err := svc.UpdateTask(t.Context(), milk.ID, todo.TaskPatch{Set: map[todo.ColumnID]todo.Value{todo.UpdatedColumnID: stamp}}, todo.QueryOptions{})
				return err
			}(),
			"UpdateTask clearing": func() error {
				_, err := svc.UpdateTask(t.Context(), milk.ID, todo.TaskPatch{Clear: []todo.ColumnID{todo.CreatedColumnID}}, todo.QueryOptions{})
				return err
			}(),
		} {
			if !errors.Is(err, todo.ErrInvalid) {
				t.Errorf("%s: error = %v, want ErrInvalid", name, err)
			}
		}
		for name, err := range map[string]error{
			"SetDefault": func() error {
				_, err := svc.SetDefault(t.Context(), todo.CreatedColumnID, todo.Default{Value: stamp})
				return err
			}(),
			"UpdateColumn": func() error {
				_, err := svc.UpdateColumn(t.Context(), todo.Column{ID: todo.CreatedColumnID, Name: "X", Type: todo.TypeDate, HasTime: true})
				return err
			}(),
			"ChangeColumnType": func() error {
				_, err := svc.ChangeColumnType(t.Context(), todo.Column{ID: todo.UpdatedColumnID, Type: todo.TypeText})
				return err
			}(),
			"DeleteColumn": svc.DeleteColumn(t.Context(), todo.UpdatedColumnID),
		} {
			if !errors.Is(err, todo.ErrNotFound) {
				t.Errorf("%s: error = %v, want ErrNotFound (not a custom column)", name, err)
			}
		}
		// A view can't check with them.
		bad := v
		bad.Check = todo.Check{Column: todo.UpdatedColumnID}
		if _, err := svc.SaveView(t.Context(), bad); !errors.Is(err, todo.ErrInvalid) {
			t.Errorf("SaveView checking with Updated: error = %v, want ErrInvalid", err)
		}
		if tasks := mustQueryTasks(t, svc, v.ID); !reflect.DeepEqual(tasks, []todo.Task{milk}) {
			t.Errorf("after rejected changes, tasks = %+v, want %+v", tasks, []todo.Task{milk})
		}
	})
}
