package todotest

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
)

// testBody covers the body, the built-in Text column holding each task's
// free text.
func testBody(t *testing.T, newService func(t *testing.T) todo.Service) {
	setup := func(t *testing.T) (todo.Service, todo.Collection, todo.View) {
		t.Helper()
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		v := mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewTable, Collection: home.ID})
		return svc, home, v
	}

	t.Run("EveryCollectionHasIt", func(t *testing.T) {
		svc, home, v := setup(t)
		if home.BodyName != todo.BodyColumn || home.BodyDefault != "" {
			t.Errorf("CreateCollection = %+v, want the body named %q with no default", home, todo.BodyColumn)
		}
		want := todo.Column{ID: todo.BodyColumnID, CollectionID: home.ID, Name: "Notes", Type: todo.TypeText}
		if got := home.Body(); !reflect.DeepEqual(got, want) {
			t.Errorf("Body() = %+v, want %+v", got, want)
		}
		// A view lists it last, hidden; it is not a custom column.
		r := mustQuery(t, svc, v.ID)
		if got := r.Columns[len(r.Columns)-1]; !reflect.DeepEqual(got, todo.ViewColumn{Column: want, Hidden: true}) {
			t.Errorf("QueryView's last column = %+v, want the body, hidden", got)
		}
		if !r.View.Hidden(todo.BodyColumnID) {
			t.Error("View.Hidden is false for the body with no entry")
		}
		cols, err := svc.ListColumns(t.Context(), home.ID)
		if err != nil || slices.ContainsFunc(cols, func(c todo.Column) bool { return c.ID == todo.BodyColumnID }) {
			t.Errorf("ListColumns = %+v, %v; want custom columns only", cols, err)
		}
	})

	t.Run("Values", func(t *testing.T) {
		svc, home, v := setup(t)
		// Stored exactly as given, line breaks and spaces included.
		const text = "  Whole milk.\n\nNot the oat one. "
		milk := mustCreateTaskWith(t, svc, todo.Task{CollectionID: home.ID, Title: "Milk", Body: text})
		eggs := mustCreateTask(t, svc, home.ID, "Eggs")
		if milk.Body != text || eggs.Body != "" {
			t.Errorf("CreateTask bodies = %q and %q, want %q and none", milk.Body, eggs.Body, text)
		}
		if got, err := svc.GetTask(t.Context(), milk.ID, todo.QueryOptions{}); err != nil || got.Body != text {
			t.Errorf("GetTask = %+v, %v; want body %q", got, err, text)
		}
		col, _ := mustQuery(t, svc, v.ID).FindColumn(todo.BodyColumnID)
		if got, ok := col.Value(milk); got != todo.Text(text) || !ok {
			t.Errorf("Value = %v, %v; want %q", got, ok, text)
		}
		if got, ok := col.Value(eggs); got != todo.Text("") || ok {
			t.Errorf("Value of no body = %v, %v; want empty", got, ok)
		}

		// UpdateTask sets it, leaves it alone when the patch doesn't, and
		// "" empties it.
		got, err := svc.UpdateTask(t.Context(), eggs.ID, todo.TaskPatch{Body: new("A dozen")}, todo.QueryOptions{})
		if err != nil || got.Body != "A dozen" {
			t.Fatalf("UpdateTask = %+v, %v; want body %q", got, err, "A dozen")
		}
		if got, err = svc.UpdateTask(t.Context(), eggs.ID, todo.TaskPatch{Title: new("Free-range eggs")}, todo.QueryOptions{}); err != nil || got.Body != "A dozen" {
			t.Errorf("UpdateTask of the title = %+v, %v; want the body kept", got, err)
		}
		if got, err = svc.UpdateTask(t.Context(), eggs.ID, todo.TaskPatch{Body: new("")}, todo.QueryOptions{}); err != nil || got.Body != "" {
			t.Errorf("UpdateTask emptying = %+v, %v; want no body", got, err)
		}
		if tasks := mustQueryTasks(t, svc, v.ID); tasks[0].Body != text || tasks[1].Body != "" {
			t.Errorf("QueryView bodies = %q and %q, want %q and none", tasks[0].Body, tasks[1].Body, text)
		}

		// It is not a custom value.
		for name, err := range map[string]error{
			"CreateTask with a value": func() error {
				_, err := svc.CreateTask(t.Context(), todo.Task{CollectionID: home.ID, Title: "Bread",
					Values: map[todo.ColumnID]todo.Value{todo.BodyColumnID: todo.Text("Rye")}}, todo.QueryOptions{})
				return err
			}(),
			"UpdateTask setting": func() error {
				_, err := svc.UpdateTask(t.Context(), milk.ID, todo.TaskPatch{Set: map[todo.ColumnID]todo.Value{todo.BodyColumnID: todo.Text("Rye")}}, todo.QueryOptions{})
				return err
			}(),
			"UpdateTask clearing": func() error {
				_, err := svc.UpdateTask(t.Context(), milk.ID, todo.TaskPatch{Clear: []todo.ColumnID{todo.BodyColumnID}}, todo.QueryOptions{})
				return err
			}(),
		} {
			if !errors.Is(err, todo.ErrInvalid) {
				t.Errorf("%s: error = %v, want ErrInvalid", name, err)
			}
		}
	})

	t.Run("Rename", func(t *testing.T) {
		svc, home, v := setup(t)
		got, err := svc.RenameBuiltIn(t.Context(), home.ID, todo.BodyColumnID, " Details ")
		if err != nil {
			t.Fatalf("RenameBuiltIn: %v", err)
		}
		home.BodyName = "Details"
		if !reflect.DeepEqual(got, home) {
			t.Errorf("RenameBuiltIn = %+v, want %+v", got, home)
		}
		if list := mustList(t, svc); !reflect.DeepEqual(list, []todo.Collection{home}) {
			t.Errorf("ListCollections = %+v, want %+v", list, []todo.Collection{home})
		}
		if c, ok := mustQuery(t, svc, v.ID).FindColumn(todo.BodyColumnID); !ok || c.Name != "Details" {
			t.Errorf("QueryView body column = %+v, want it named Details", c)
		}
		// "Notes" is free for a custom column now; the body's name is
		// taken, and it can't take another column's.
		mustAddColumn(t, svc, home.ID, "Notes", todo.TypeText)
		if _, err := svc.AddColumn(t.Context(), todo.Column{CollectionID: home.ID, Name: "details", Type: todo.TypeText}); !errors.Is(err, todo.ErrConflict) {
			t.Errorf("AddColumn %q: error = %v, want ErrConflict", "details", err)
		}
		for _, name := range []string{"notes", "Done", "title"} {
			if _, err := svc.RenameBuiltIn(t.Context(), home.ID, todo.BodyColumnID, name); !errors.Is(err, todo.ErrConflict) {
				t.Errorf("RenameBuiltIn to %q: error = %v, want ErrConflict", name, err)
			}
		}
	})

	t.Run("CantBeDeletedOrRetyped", func(t *testing.T) {
		svc, home, v := setup(t)
		milk := mustCreateTaskWith(t, svc, todo.Task{CollectionID: home.ID, Title: "Milk", Body: "Oat"})
		for name, err := range map[string]error{
			"SetDefault": func() error {
				_, err := svc.SetDefault(t.Context(), todo.BodyColumnID, todo.Default{Value: todo.Text("Hi")})
				return err
			}(),
			"UpdateColumn": func() error {
				_, err := svc.UpdateColumn(t.Context(), todo.Column{ID: todo.BodyColumnID, Name: "X", Type: todo.TypeText})
				return err
			}(),
			"ChangeColumnType": func() error {
				_, err := svc.ChangeColumnType(t.Context(), todo.Column{ID: todo.BodyColumnID, Type: todo.TypeNumber})
				return err
			}(),
			"DeleteColumn": svc.DeleteColumn(t.Context(), todo.BodyColumnID),
		} {
			if !errors.Is(err, todo.ErrNotFound) {
				t.Errorf("%s: error = %v, want ErrNotFound (not a custom column)", name, err)
			}
		}
		if tasks := mustQueryTasks(t, svc, v.ID); !reflect.DeepEqual(tasks, []todo.Task{milk}) {
			t.Errorf("after rejected changes, tasks = %+v, want %+v", tasks, []todo.Task{milk})
		}
	})

	t.Run("ShownByEntries", func(t *testing.T) {
		svc, home, v := setup(t)
		v = mustSaveView(t, svc, v.WithHidden(todo.BodyColumnID, false))
		if want := []todo.ColumnEntry{{Column: todo.BodyColumnID}}; !reflect.DeepEqual(v.Columns, want) {
			t.Errorf("SaveView entries = %+v, want %+v", v.Columns, want)
		}
		r := mustQuery(t, svc, v.ID)
		if !reflect.DeepEqual(r.Columns[0], todo.ViewColumn{Column: home.Body()}) {
			t.Errorf("QueryView's first column = %+v, want the body, shown", r.Columns[0])
		}
	})

	t.Run("Wraps", func(t *testing.T) {
		// A Table may wrap it, as any Text column.
		svc, _, v := setup(t)
		v = mustSaveView(t, svc, v.WithHidden(todo.BodyColumnID, false).WithWrap(todo.BodyColumnID, 3))
		if got := mustGetView(t, svc, v.ID).Wrap(todo.BodyColumnID); got != 3 {
			t.Errorf("body's wrap = %v, want 3 lines", got)
		}
	})

	t.Run("Filters", func(t *testing.T) {
		svc, home, v := setup(t)
		mustCreateTaskWith(t, svc, todo.Task{CollectionID: home.ID, Title: "Milk", Body: "Get the OAT one.\nTwo cartons."})
		mustCreateTaskWith(t, svc, todo.Task{CollectionID: home.ID, Title: "Eggs", Body: "Free-range"})
		mustCreateTask(t, svc, home.ID, "Bread")
		for _, tt := range []struct {
			name string
			cond todo.Condition
			want []string
		}{
			{"contains", todo.Condition{Column: todo.BodyColumnID, Op: todo.OpContains, Text: "oat"}, []string{"Milk"}},
			{"contains on a later line", todo.Condition{Column: todo.BodyColumnID, Op: todo.OpContains, Text: "cartons"}, []string{"Milk"}},
			{"does not contain", todo.Condition{Column: todo.BodyColumnID, Op: todo.OpNotContains, Text: "oat"}, []string{"Eggs", "Bread"}},
			{"is", todo.Condition{Column: todo.BodyColumnID, Op: todo.OpIs, Text: "free-range"}, []string{"Eggs"}},
			{"is empty", todo.Condition{Column: todo.BodyColumnID, Op: todo.OpEmpty}, []string{"Bread"}},
			{"is not empty", todo.Condition{Column: todo.BodyColumnID, Op: todo.OpNotEmpty}, []string{"Milk", "Eggs"}},
		} {
			view := v
			view.Filter = todo.Filter{Conditions: []todo.Condition{tt.cond}}
			mustSaveView(t, svc, view)
			if got := titles(mustQueryTasks(t, svc, v.ID)); !slices.Equal(got, tt.want) {
				t.Errorf("%s: tasks = %v, want %v", tt.name, got, tt.want)
			}
		}
	})

	t.Run("NotSortedOrChecked", func(t *testing.T) {
		svc, _, v := setup(t)
		if (todo.Collection{}).Body().Sortable() {
			t.Error("Body().Sortable() = true, want false")
		}
		sorted := v
		sorted.Sorts = []todo.Sort{{Column: todo.BodyColumnID}}
		if _, err := svc.SaveView(t.Context(), sorted); !errors.Is(err, todo.ErrInvalid) {
			t.Errorf("SaveView sorting by the body: error = %v, want ErrInvalid", err)
		}
		checked := v
		checked.Check = todo.Check{Column: todo.BodyColumnID}
		if _, err := svc.SaveView(t.Context(), checked); !errors.Is(err, todo.ErrInvalid) {
			t.Errorf("SaveView checking with the body: error = %v, want ErrInvalid", err)
		}
	})

	t.Run("Default", func(t *testing.T) {
		svc, home, v := setup(t)
		events := svc.Subscribe(t.Context())
		const template = "Where:\nWhy:\n"
		got, err := svc.SetBodyDefault(t.Context(), home.ID, template)
		if err != nil {
			t.Fatalf("SetBodyDefault: %v", err)
		}
		home.BodyDefault = template
		if !reflect.DeepEqual(got, home) {
			t.Errorf("SetBodyDefault = %+v, want %+v", got, home)
		}
		wantEvent(t, events, todo.Event{Kind: todo.CollectionUpdated, CollectionID: home.ID})
		if list := mustList(t, svc); !reflect.DeepEqual(list, []todo.Collection{home}) {
			t.Errorf("ListCollections = %+v, want %+v", list, []todo.Collection{home})
		}

		// New tasks start with it, unless given a body.
		milk := mustCreateTask(t, svc, home.ID, "Milk")
		eggs := mustCreateTaskWith(t, svc, todo.Task{CollectionID: home.ID, Title: "Eggs", Body: "A dozen"})
		if milk.Body != template || eggs.Body != "A dozen" {
			t.Errorf("bodies = %q and %q, want the default and %q", milk.Body, eggs.Body, "A dozen")
		}
		// It is the task's own: changing the default leaves it.
		if _, err := svc.SetBodyDefault(t.Context(), home.ID, ""); err != nil {
			t.Fatalf("SetBodyDefault clearing: %v", err)
		}
		if tasks := mustQueryTasks(t, svc, v.ID); tasks[0].Body != template {
			t.Errorf("after clearing the default, Milk's body = %q, want it kept", tasks[0].Body)
		}
		if got := mustCreateTask(t, svc, home.ID, "Bread"); got.Body != "" {
			t.Errorf("after clearing, a new task's body = %q, want none", got.Body)
		}
		if _, err := svc.SetBodyDefault(t.Context(), 999, "Hi"); !errors.Is(err, todo.ErrNotFound) {
			t.Errorf("SetBodyDefault in a missing collection: error = %v, want ErrNotFound", err)
		}
	})
}
