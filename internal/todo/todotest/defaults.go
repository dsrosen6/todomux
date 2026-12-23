package todotest

import (
	"errors"
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/dsrosen6/todomux/internal/todo"
)

// testDefaults covers a collection's default task: what each custom
// column starts as in a new task.
func testDefaults(t *testing.T, newService func(t *testing.T) todo.Service) {
	// cols are a collection's columns of each type.
	type cols struct {
		text, num, box, date, timed, sel, multi todo.Column
	}
	setup := func(t *testing.T) (todo.Service, todo.Collection, cols) {
		t.Helper()
		svc := newService(t)
		c := mustCreateBare(t, svc, "Work")
		var cs cols
		cs.text = mustAddColumn(t, svc, c.ID, "Memo", todo.TypeText)
		cs.num = mustAddColumn(t, svc, c.ID, "Points", todo.TypeNumber)
		cs.box = mustAddColumn(t, svc, c.ID, "Done", todo.TypeCheckbox)
		cs.date = mustAddColumn(t, svc, c.ID, "Due", todo.TypeDate)
		cs.timed = mustAddColumnWith(t, svc, todo.Column{CollectionID: c.ID, Name: "Meeting", Type: todo.TypeDate, HasTime: true})
		cs.sel = mustAddColumnWith(t, svc, todo.Column{CollectionID: c.ID, Name: "Priority", Type: todo.TypeSelect, Options: labels("Low", "High")})
		cs.multi = mustAddColumnWith(t, svc, todo.Column{CollectionID: c.ID, Name: "Tags", Type: todo.TypeMultiSelect, Options: labels("home", "work", "fun")})
		return svc, c, cs
	}
	set := func(t *testing.T, svc todo.Service, col todo.ColumnID, d todo.Default) todo.Collection {
		t.Helper()
		c, err := svc.SetDefault(t.Context(), col, d)
		if err != nil {
			t.Fatalf("SetDefault(%d, %+v): %v", col, d, err)
		}
		return c
	}
	defaultsOf := func(t *testing.T, svc todo.Service, id todo.CollectionID) map[todo.ColumnID]todo.Default {
		t.Helper()
		for _, c := range mustList(t, svc) {
			if c.ID == id {
				return c.Defaults
			}
		}
		t.Fatalf("collection %d not listed", id)
		return nil
	}

	t.Run("NewTasksStartWithThem", func(t *testing.T) {
		svc, c, cs := setup(t)
		want := map[todo.ColumnID]todo.Default{
			cs.text.ID:  {Value: todo.Text("see wiki")},
			cs.num.ID:   {Value: todo.Number(3)},
			cs.box.ID:   {Value: todo.Checkbox(true)},
			cs.date.ID:  {Value: todo.NewDate(2027, time.January, 4)},
			cs.timed.ID: {Value: todo.NewDateTime(2027, time.January, 4, 9, 30)},
			cs.sel.ID:   {Value: todo.Select(cs.sel.Options[1].ID)},
			cs.multi.ID: {Value: todo.MultiSelect{cs.multi.Options[0].ID, cs.multi.Options[2].ID}},
		}
		var got todo.Collection
		for id, d := range want {
			got = set(t, svc, id, d)
		}
		if got.ID != c.ID || got.Name != c.Name || !reflect.DeepEqual(got.Defaults, want) {
			t.Errorf("SetDefault returned %+v, want Work with defaults %+v", got, want)
		}
		if d := defaultsOf(t, svc, c.ID); !reflect.DeepEqual(d, want) {
			t.Errorf("ListCollections defaults = %+v, want %+v", d, want)
		}

		task := mustCreateTask(t, svc, c.ID, "Plan")
		values := map[todo.ColumnID]todo.Value{}
		for id, d := range want {
			values[id] = d.Value
		}
		if !reflect.DeepEqual(task.Values, values) {
			t.Errorf("new task values = %v, want the defaults %v", task.Values, values)
		}
		v := mustSaveView(t, svc, todo.View{Name: "Work", Type: todo.ViewTable, Collection: c.ID})
		if r := mustQuery(t, svc, v.ID); !reflect.DeepEqual(r.Collection.Defaults, want) || !reflect.DeepEqual(r.Tasks[0].Values, values) {
			t.Errorf("QueryView = collection %+v, tasks %+v; want the defaults", r.Collection, r.Tasks)
		}
	})

	t.Run("GivenValuesOverride", func(t *testing.T) {
		svc, c, cs := setup(t)
		set(t, svc, cs.text.ID, todo.Default{Value: todo.Text("see wiki")})
		set(t, svc, cs.num.ID, todo.Default{Value: todo.Number(3)})
		set(t, svc, cs.box.ID, todo.Default{Value: todo.Checkbox(true)})
		set(t, svc, cs.sel.ID, todo.Default{Value: todo.Select(cs.sel.Options[0].ID)})

		task := mustCreateTaskWith(t, svc, todo.Task{CollectionID: c.ID, Title: "Plan", Values: values{
			cs.text.ID: todo.Text("mine"),        // overrides
			cs.num.ID:  nil,                      // starts empty
			cs.box.ID:  todo.Checkbox(false),     // starts empty
			cs.sel.ID:  todo.Select(0),           // starts empty
			cs.date.ID: todo.NewDate(2027, 1, 1), // no default
		}})
		want := values{cs.text.ID: todo.Text("mine"), cs.date.ID: todo.NewDate(2027, 1, 1)}
		if !reflect.DeepEqual(task.Values, want) {
			t.Errorf("task values = %v, want %v", task.Values, want)
		}
		// UpdateTask still takes no nil values.
		if _, err := svc.UpdateTask(t.Context(), task.ID, todo.TaskPatch{Set: values{cs.text.ID: nil}}, todo.QueryOptions{}); !errors.Is(err, todo.ErrInvalid) {
			t.Errorf("UpdateTask with a nil value: error = %v, want ErrInvalid", err)
		}
		// Updating a task never applies defaults.
		got, err := svc.UpdateTask(t.Context(), task.ID, todo.TaskPatch{Clear: []todo.ColumnID{cs.text.ID}}, todo.QueryOptions{})
		if err != nil || !reflect.DeepEqual(got.Values, values{cs.date.ID: todo.NewDate(2027, 1, 1)}) {
			t.Errorf("UpdateTask clearing Memo = %+v, %v; want Memo empty", got, err)
		}
	})

	// "-0" is a number to Go and to JSON, but not to a reader.
	t.Run("NegativeZeroIsZero", func(t *testing.T) {
		svc, c, cs := setup(t)
		zero := func(what string, v todo.Value) {
			t.Helper()
			if n, ok := v.(todo.Number); !ok || n != 0 || math.Signbit(float64(n)) {
				t.Errorf("%s = %v, want 0", what, v)
			}
		}
		negative := todo.Number(math.Copysign(0, -1))
		zero("the default SetDefault returns", set(t, svc, cs.num.ID, todo.Default{Value: negative}).Defaults[cs.num.ID].Value)
		zero("the default listed", defaultsOf(t, svc, c.ID)[cs.num.ID].Value)
		zero("a new task's default", mustCreateTask(t, svc, c.ID, "Plan").Values[cs.num.ID])

		task := mustCreateTaskWith(t, svc, todo.Task{CollectionID: c.ID, Title: "Do", Values: values{cs.num.ID: negative}})
		zero("the value CreateTask returns", task.Values[cs.num.ID])
		task, err := svc.UpdateTask(t.Context(), task.ID, todo.TaskPatch{Set: values{cs.num.ID: negative}}, todo.QueryOptions{})
		if err != nil {
			t.Fatalf("UpdateTask: %v", err)
		}
		zero("the value UpdateTask returns", task.Values[cs.num.ID])
		if task, err = svc.GetTask(t.Context(), task.ID, todo.QueryOptions{}); err != nil {
			t.Fatalf("GetTask: %v", err)
		}
		zero("the value stored", task.Values[cs.num.ID])
	})

	t.Run("RelativeDay", func(t *testing.T) {
		svc, c, cs := setup(t)
		got := set(t, svc, cs.date.ID, todo.Default{Day: "  Tomorrow "})
		set(t, svc, cs.timed.ID, todo.Default{Day: "today"})
		if d := got.Defaults[cs.date.ID]; d != (todo.Default{Day: "tomorrow"}) {
			t.Errorf("stored default = %+v, want Day %q", d, "tomorrow")
		}
		before := time.Now()
		task := mustCreateTask(t, svc, c.ID, "Plan")
		after := time.Now()
		// The day is the creation day; allow for midnight passing.
		ok := func(v todo.Value, offset int) bool {
			for _, now := range []time.Time{before, after} {
				y, m, d := now.Date()
				if reflect.DeepEqual(v, todo.NewDate(y, m, d+offset)) {
					return true
				}
			}
			return false
		}
		if !ok(task.Values[cs.date.ID], 1) || !ok(task.Values[cs.timed.ID], 0) {
			t.Errorf("task values = %v, want Due tomorrow and Meeting today (no time)", task.Values)
		}
	})

	t.Run("Clear", func(t *testing.T) {
		svc, c, cs := setup(t)
		set(t, svc, cs.text.ID, todo.Default{Value: todo.Text("x")})
		set(t, svc, cs.box.ID, todo.Default{Value: todo.Checkbox(true)})
		set(t, svc, cs.date.ID, todo.Default{Day: "today"})

		set(t, svc, cs.text.ID, todo.Default{Value: todo.Text("")})
		set(t, svc, cs.box.ID, todo.Default{Value: todo.Checkbox(false)})
		got := set(t, svc, cs.date.ID, todo.Default{})
		if got.Defaults != nil {
			t.Errorf("after clearing every default, Defaults = %+v, want nil", got.Defaults)
		}
		if task := mustCreateTask(t, svc, c.ID, "Plan"); task.Values != nil {
			t.Errorf("new task values = %v, want none", task.Values)
		}
	})

	t.Run("Rejects", func(t *testing.T) {
		svc, c, cs := setup(t)
		set(t, svc, cs.text.ID, todo.Default{Value: todo.Text("keep")})
		for name, tc := range map[string]struct {
			col  todo.ColumnID
			d    todo.Default
			want error
		}{
			"wrong type":           {cs.text.ID, todo.Default{Value: todo.Number(1)}, todo.ErrInvalid},
			"NaN":                  {cs.num.ID, todo.Default{Value: todo.Number(math.NaN())}, todo.ErrInvalid},
			"time in a date":       {cs.date.ID, todo.Default{Value: todo.NewDateTime(2027, 1, 1, 9, 0)}, todo.ErrInvalid},
			"unknown option":       {cs.sel.ID, todo.Default{Value: todo.Select(99)}, todo.ErrInvalid},
			"unknown multi option": {cs.multi.ID, todo.Default{Value: todo.MultiSelect{99}}, todo.ErrInvalid},
			"day not a date":       {cs.text.ID, todo.Default{Day: "today"}, todo.ErrInvalid},
			"day and value":        {cs.date.ID, todo.Default{Day: "today", Value: todo.NewDate(2027, 1, 1)}, todo.ErrInvalid},
			"fixed day as words":   {cs.date.ID, todo.Default{Day: "dec 20"}, todo.ErrInvalid},
			"ISO day as words":     {cs.date.ID, todo.Default{Day: "2027-01-01"}, todo.ErrInvalid},
			"range":                {cs.date.ID, todo.Default{Day: "past 7 days"}, todo.ErrInvalid},
			"nonsense":             {cs.date.ID, todo.Default{Day: "someday"}, todo.ErrInvalid},
			"missing column":       {999, todo.Default{Value: todo.Text("x")}, todo.ErrNotFound},
		} {
			if _, err := svc.SetDefault(t.Context(), tc.col, tc.d); !errors.Is(err, tc.want) {
				t.Errorf("%s: SetDefault error = %v, want %v", name, err, tc.want)
			}
		}
		if d := defaultsOf(t, svc, c.ID); !reflect.DeepEqual(d, map[todo.ColumnID]todo.Default{cs.text.ID: {Value: todo.Text("keep")}}) {
			t.Errorf("after rejected defaults, defaults = %+v, want only Memo", d)
		}
	})

	t.Run("FollowColumnChanges", func(t *testing.T) {
		svc, c, cs := setup(t)
		set(t, svc, cs.text.ID, todo.Default{Value: todo.Text("x")})
		set(t, svc, cs.num.ID, todo.Default{Value: todo.Number(3)})
		set(t, svc, cs.box.ID, todo.Default{Value: todo.Checkbox(true)})
		set(t, svc, cs.date.ID, todo.Default{Day: "today"})
		set(t, svc, cs.timed.ID, todo.Default{Value: todo.NewDateTime(2027, 1, 4, 9, 30)})
		set(t, svc, cs.sel.ID, todo.Default{Value: todo.Select(cs.sel.Options[1].ID)})
		set(t, svc, cs.multi.ID, todo.Default{Value: todo.MultiSelect{cs.multi.Options[0].ID, cs.multi.Options[2].ID}})

		// Renaming keeps a default.
		renamed := cs.text
		renamed.Name = "Description"
		if _, err := svc.UpdateColumn(t.Context(), renamed); err != nil {
			t.Fatalf("UpdateColumn: %v", err)
		}
		// Deleting a column, or changing its type, drops it.
		if err := svc.DeleteColumn(t.Context(), cs.num.ID); err != nil {
			t.Fatalf("DeleteColumn: %v", err)
		}
		if _, err := svc.ChangeColumnType(t.Context(), todo.Column{ID: cs.box.ID, Type: todo.TypeText}); err != nil {
			t.Fatalf("ChangeColumnType: %v", err)
		}
		// Deleting the chosen Select option clears it; a Multi-select
		// loses just the deleted option.
		sel := cs.sel
		sel.Options = sel.Options[:1]
		if _, err := svc.UpdateColumn(t.Context(), sel); err != nil {
			t.Fatalf("UpdateColumn(Priority): %v", err)
		}
		multi := cs.multi
		multi.Options = multi.Options[1:]
		if _, err := svc.UpdateColumn(t.Context(), multi); err != nil {
			t.Fatalf("UpdateColumn(Tags): %v", err)
		}
		// Turning a Date column's time off cuts the time.
		timed := cs.timed
		timed.HasTime = false
		if _, err := svc.UpdateColumn(t.Context(), timed); err != nil {
			t.Fatalf("UpdateColumn(Meeting): %v", err)
		}

		want := map[todo.ColumnID]todo.Default{
			cs.text.ID:  {Value: todo.Text("x")},
			cs.date.ID:  {Day: "today"},
			cs.timed.ID: {Value: todo.NewDate(2027, 1, 4)},
			cs.multi.ID: {Value: todo.MultiSelect{cs.multi.Options[2].ID}},
		}
		if d := defaultsOf(t, svc, c.ID); !reflect.DeepEqual(d, want) {
			t.Errorf("defaults after column changes = %+v, want %+v", d, want)
		}

		// A new column starts with no default.
		again := mustAddColumn(t, svc, c.ID, "Points", todo.TypeNumber)
		task := mustCreateTask(t, svc, c.ID, "Plan")
		if _, ok := task.Values[again.ID]; ok {
			t.Errorf("new task has a value in a new column: %v", task.Values)
		}
	})

	t.Run("Event", func(t *testing.T) {
		svc, c, cs := setup(t)
		events := svc.Subscribe(t.Context())
		set(t, svc, cs.text.ID, todo.Default{Value: todo.Text("x")})
		wantEvent(t, events, todo.Event{Kind: todo.CollectionUpdated, CollectionID: c.ID})
	})
}
