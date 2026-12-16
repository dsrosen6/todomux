package todotest

import (
	"errors"
	"reflect"
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
)

// testTitleAndDone covers the one built-in column, Title, which a
// collection may rename, and Done, the ordinary Checkbox column every
// collection starts with.
func testTitleAndDone(t *testing.T, newService func(t *testing.T) todo.Service) {
	t.Run("RenameTitle", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		work := mustCreateCollection(t, svc, "Work")
		v := mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewTable, Collection: home.ID})

		got, err := svc.RenameBuiltIn(t.Context(), home.ID, todo.TitleColumnID, "  Name ")
		if err != nil {
			t.Fatalf("RenameBuiltIn: %v", err)
		}
		home.TitleName = "Name"
		if !reflect.DeepEqual(got, home) {
			t.Errorf("RenameBuiltIn = %+v, want %+v", got, home)
		}
		if list := mustList(t, svc); !reflect.DeepEqual(list, []todo.Collection{home, work}) {
			t.Errorf("ListCollections = %+v, want only Home's Title renamed", list)
		}
		r := mustQuery(t, svc, v.ID)
		if c, ok := r.FindColumn(todo.TitleColumnID); r.Collection.TitleName != "Name" || !ok || c.Name != "Name" {
			t.Errorf("QueryView collection = %+v, Title column %+v; want Title named Name", r.Collection, c)
		}

		// "Title" is now free for a custom column; "Name" is taken.
		mustAddColumn(t, svc, home.ID, "Title", todo.TypeText)
		if _, err := svc.AddColumn(t.Context(), todo.Column{CollectionID: home.ID, Name: "name", Type: todo.TypeText}); !errors.Is(err, todo.ErrConflict) {
			t.Errorf("AddColumn named like the Title: error = %v, want ErrConflict", err)
		}
		// A change of case only is a rename.
		if got, err := svc.RenameBuiltIn(t.Context(), home.ID, todo.TitleColumnID, "NAME"); err != nil || got.TitleName != "NAME" {
			t.Errorf("RenameBuiltIn to change case = %+v, %v", got, err)
		}
	})

	t.Run("RenameTitleRejects", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		for name, tc := range map[string]struct {
			id   todo.CollectionID
			name string
			want error
		}{
			"empty":              {home.ID, "  ", todo.ErrInvalid},
			"a column's name":    {home.ID, " DONE ", todo.ErrConflict},
			"missing collection": {999, "Name", todo.ErrNotFound},
		} {
			if _, err := svc.RenameBuiltIn(t.Context(), tc.id, todo.TitleColumnID, tc.name); !errors.Is(err, tc.want) {
				t.Errorf("%s: RenameBuiltIn error = %v, want %v", name, err, tc.want)
			}
		}
		if got := mustList(t, svc)[0].TitleName; got != todo.TitleColumn {
			t.Errorf("after rejected renames, TitleName = %q, want %q", got, todo.TitleColumn)
		}
	})

	t.Run("DoneIsOrdinary", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		done := mustDone(t, svc, home.ID)
		milk := mustCreateTaskWith(t, svc, todo.Task{CollectionID: home.ID, Title: "Milk", Values: map[todo.ColumnID]todo.Value{done.ID: todo.Checkbox(true)}})

		// Renamed, it keeps its values.
		done.Name = "Complete"
		if _, err := svc.UpdateColumn(t.Context(), done); err != nil {
			t.Fatalf("UpdateColumn: %v", err)
		}
		v := mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewChecklist, Collection: home.ID})
		if tasks := mustQueryTasks(t, svc, v.ID); !reflect.DeepEqual(tasks, []todo.Task{milk}) {
			t.Errorf("after renaming Done, tasks = %+v, want %+v", tasks, []todo.Task{milk})
		}
		// Deleted, its values go, and the name is free.
		if err := svc.DeleteColumn(t.Context(), done.ID); err != nil {
			t.Fatalf("DeleteColumn: %v", err)
		}
		milk.Values = nil
		if tasks := mustQueryTasks(t, svc, v.ID); !reflect.DeepEqual(tasks, []todo.Task{milk}) {
			t.Errorf("after deleting Done, tasks = %+v, want %+v", tasks, []todo.Task{milk})
		}
		mustAddColumn(t, svc, home.ID, "Done", todo.TypeText)
	})
}

// testCheck covers a view's check: what its Checklist boxes show.
func testCheck(t *testing.T, newService func(t *testing.T) todo.Service) {
	t.Run("NewViewDefaults", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		done := mustDone(t, svc, home.ID)
		got := mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewChecklist, Collection: home.ID})
		if got.Check != (todo.Check{Column: done.ID}) {
			t.Errorf("new view's check = %+v, want Done (%d)", got.Check, done.ID)
		}

		// Renamed, Done is still the first Checkbox column.
		done.Name = "Complete"
		if _, err := svc.UpdateColumn(t.Context(), done); err != nil {
			t.Fatal(err)
		}
		if got := mustSaveView(t, svc, todo.View{Name: "Second", Type: todo.ViewTable, Collection: home.ID}); got.Check != (todo.Check{Column: done.ID}) {
			t.Errorf("view of a renamed Done checks with %+v, want %d", got.Check, done.ID)
		}

		bare := mustCreateBare(t, svc, "Bare")
		mustAddColumn(t, svc, bare.ID, "Notes", todo.TypeText)
		if got := mustSaveView(t, svc, todo.View{Name: "Bare", Type: todo.ViewChecklist, Collection: bare.ID}); !got.Check.IsZero() {
			t.Errorf("view of a collection with no Checkbox checks with %+v, want none", got.Check)
		}
	})

	t.Run("SavedAndCleared", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		flag := mustAddColumn(t, svc, home.ID, "Flag", todo.TypeCheckbox)
		v := mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewChecklist, Collection: home.ID})

		v.Check = todo.Check{Column: flag.ID}
		v = mustSaveView(t, svc, v)
		if got, err := svc.GetView(t.Context(), v.ID); err != nil || got.Check != v.Check {
			t.Errorf("GetView check = %+v, %v; want Flag", got.Check, err)
		}
		r := mustQuery(t, svc, v.ID)
		if c, ok := r.CheckColumn(); !ok || c.ID != flag.ID {
			t.Errorf("CheckColumn = %+v, %v; want Flag", c, ok)
		}

		// An existing view may check with nothing.
		v.Check = todo.Check{}
		if got := mustSaveView(t, svc, v); !got.Check.IsZero() {
			t.Errorf("saving no check gave %+v", got.Check)
		}
	})

	t.Run("Rejects", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		notes := mustAddColumn(t, svc, home.ID, "Notes", todo.TypeText)
		v := todo.View{Name: "Home", Type: todo.ViewChecklist, Collection: home.ID, Check: todo.Check{Column: notes.ID}}
		if _, err := svc.SaveView(t.Context(), v); !errors.Is(err, todo.ErrInvalid) {
			t.Errorf("SaveView checking with a Text column: error = %v, want ErrInvalid", err)
		}
	})

	t.Run("FollowsColumnChanges", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		work := mustCreateCollection(t, svc, "Work")
		done := mustDone(t, svc, home.ID)
		flag := mustAddColumn(t, svc, home.ID, "Flag", todo.TypeCheckbox)
		a := mustSaveView(t, svc, todo.View{Name: "A", Type: todo.ViewChecklist, Collection: home.ID})
		b := mustSaveView(t, svc, todo.View{Name: "B", Type: todo.ViewTable, Collection: home.ID, Check: todo.Check{Column: flag.ID}})

		// Another collection's column is dropped, like any reference (and
		// a new view then gets its own collection's Done).
		c := mustSaveView(t, svc, todo.View{Name: "C", Type: todo.ViewChecklist, Collection: work.ID, Check: todo.Check{Column: flag.ID}})
		if want := (todo.Check{Column: mustDone(t, svc, work.ID).ID}); c.Check != want {
			t.Errorf("view of Work checking with Home's Flag: check = %+v, want Work's Done %+v", c.Check, want)
		}

		// Deleting the column clears the check of the views using it.
		if err := svc.DeleteColumn(t.Context(), done.ID); err != nil {
			t.Fatal(err)
		}
		if got := mustGetView(t, svc, a.ID); !got.Check.IsZero() {
			t.Errorf("after deleting Done, A checks with %+v, want none", got.Check)
		}
		// Retyping it does too.
		if _, err := svc.ChangeColumnType(t.Context(), todo.Column{ID: flag.ID, Type: todo.TypeText}); err != nil {
			t.Fatal(err)
		}
		if got := mustGetView(t, svc, b.ID); !got.Check.IsZero() {
			t.Errorf("after retyping Flag, B checks with %+v, want none", got.Check)
		}
	})
}

func mustGetView(t *testing.T, svc todo.Service, id todo.ViewID) todo.View {
	t.Helper()
	v, err := svc.GetView(t.Context(), id)
	if err != nil {
		t.Fatalf("GetView: %v", err)
	}
	return v
}
