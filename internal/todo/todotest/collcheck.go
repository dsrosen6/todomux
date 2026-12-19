package todotest

import (
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/dsrosen6/todomux/internal/todo"
)

// testCollectionCheck covers a collection's own check, its "Done when",
// which new views start with.
func testCollectionCheck(t *testing.T, newService func(t *testing.T) todo.Service) {
	t.Run("NewCollection", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		done := mustDone(t, svc, home.ID)
		if want := (todo.Check{Column: done.ID}); home.Check != want {
			t.Errorf("CreateCollection check = %+v, want its Done %+v", home.Check, want)
		}
		wantCheck(t, svc, home.ID, home.Check)

		// It is kept by ID.
		done.Name = "Finished"
		if _, err := svc.UpdateColumn(t.Context(), done); err != nil {
			t.Fatal(err)
		}
		mustAddColumn(t, svc, home.ID, "Done", todo.TypeCheckbox)
		wantCheck(t, svc, home.ID, home.Check)
	})

	t.Run("Set", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		other := mustCreateCollection(t, svc, "Other")
		flag := mustAddColumn(t, svc, home.ID, "Flag", todo.TypeCheckbox)
		status := mustAddColumn(t, svc, home.ID, "Status", todo.TypeStatus)
		mustCreateTask(t, svc, home.ID, "Milk")
		events := svc.Subscribe(t.Context())
		for _, c := range []todo.Check{
			{Column: flag.ID},
			{Column: status.ID, Status: status.Statuses()[1].ID},
			{Column: status.ID, Category: status.Categories[0].ID},
			{},
		} {
			got := mustSetCheck(t, svc, home.ID, c)
			wantEvent(t, events, todo.Event{Kind: todo.CollectionUpdated, CollectionID: home.ID})
			if got.ID != home.ID || got.Name != "Home" || got.TaskCount != 1 || got.Check != c {
				t.Errorf("SetCheck = %+v, want Home with check %+v", got, c)
			}
			wantCheck(t, svc, home.ID, c)
		}
		wantCheck(t, svc, other.ID, other.Check)
	})

	t.Run("Rejects", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		other := mustCreateCollection(t, svc, "Other")
		memo := mustAddColumn(t, svc, home.ID, "Memo", todo.TypeText)
		status := mustAddColumn(t, svc, home.ID, "Status", todo.TypeStatus)
		for what, tc := range map[string]struct {
			id    todo.CollectionID
			check todo.Check
			want  error
		}{
			"a Text column":                 {home.ID, todo.Check{Column: memo.ID}, todo.ErrInvalid},
			"a Status column by itself":     {home.ID, todo.Check{Column: status.ID}, todo.ErrInvalid},
			"a status that isn't there":     {home.ID, todo.Check{Column: status.ID, Status: 99}, todo.ErrInvalid},
			"a status and a category":       {home.ID, todo.Check{Column: status.ID, Status: 1, Category: 1}, todo.ErrInvalid},
			"a status of a checkbox":        {home.ID, todo.Check{Column: home.Check.Column, Status: 1}, todo.ErrInvalid},
			"a status of no column":         {home.ID, todo.Check{Status: 1}, todo.ErrInvalid},
			"another collection's checkbox": {home.ID, other.Check, todo.ErrInvalid},
			"the body":                      {home.ID, todo.Check{Column: todo.BodyColumnID}, todo.ErrInvalid},
			"Created":                       {home.ID, todo.Check{Column: todo.CreatedColumnID}, todo.ErrInvalid},
			"a missing collection":          {999, todo.Check{}, todo.ErrNotFound},
		} {
			if _, err := svc.SetCheck(t.Context(), tc.id, tc.check); !errors.Is(err, tc.want) {
				t.Errorf("SetCheck with %s: error = %v, want %v", what, err, tc.want)
			}
		}
		wantCheck(t, svc, home.ID, home.Check)
	})

	t.Run("NewViewsStartWithIt", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		status := mustAddColumn(t, svc, home.ID, "Status", todo.TypeStatus)
		complete := todo.Check{Column: status.ID, Category: status.Categories[2].ID}
		old := mustSaveView(t, svc, todo.View{Name: "Old", Type: todo.ViewChecklist, Collection: home.ID})
		if old.Check != home.Check {
			t.Errorf("new view's check = %+v, want the collection's %+v", old.Check, home.Check)
		}

		mustSetCheck(t, svc, home.ID, complete)
		if got := mustGetView(t, svc, old.ID); got.Check != home.Check {
			t.Errorf("an existing view's check became %+v, want it left as %+v", got.Check, home.Check)
		}
		own := mustSaveView(t, svc, todo.View{Name: "Own", Type: todo.ViewChecklist, Collection: home.ID, Check: home.Check})
		if own.Check != home.Check {
			t.Errorf("a new view given a check has %+v, want %+v", own.Check, home.Check)
		}
		v := mustSaveView(t, svc, todo.View{Name: "New", Type: todo.ViewTable, Collection: home.ID})
		if v.Check != complete {
			t.Errorf("new view's check = %+v, want %+v", v.Check, complete)
		}
		// Each view is changed by itself.
		v.Check = todo.Check{}
		if got := mustSaveView(t, svc, v); !got.Check.IsZero() {
			t.Errorf("saving no check gave %+v", got.Check)
		}
		wantCheck(t, svc, home.ID, complete)

		mustSetCheck(t, svc, home.ID, todo.Check{})
		if got := mustSaveView(t, svc, todo.View{Name: "None", Type: todo.ViewChecklist, Collection: home.ID}); !got.Check.IsZero() {
			t.Errorf("view of a collection with no check has %+v, want none", got.Check)
		}
	})

	// It sets itself only to the Complete category of a Status column whose
	// categories the service filled in, and only while there is none.
	t.Run("SetsItself", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		mustAddColumn(t, svc, home.ID, "Status", todo.TypeStatus)
		wantCheck(t, svc, home.ID, home.Check)

		mustSetCheck(t, svc, home.ID, todo.Check{})
		mustAddColumn(t, svc, home.ID, "Finished", todo.TypeCheckbox)
		mustAddColumn(t, svc, home.ID, "Memo", todo.TypeText)
		mustAddColumnWith(t, svc, todo.Column{CollectionID: home.ID, Name: "Own", Type: todo.TypeStatus, Categories: todo.DefaultCategories()})
		wantCheck(t, svc, home.ID, todo.Check{})

		stage := mustAddColumn(t, svc, home.ID, "Stage", todo.TypeStatus)
		complete := todo.Check{Column: stage.ID, Category: stage.Categories[2].ID}
		if name := stage.Categories[2].Name; name != todo.CategoryComplete {
			t.Fatalf("the last default category is %q", name)
		}
		wantCheck(t, svc, home.ID, complete)
		mustAddColumn(t, svc, home.ID, "Another", todo.TypeStatus)
		wantCheck(t, svc, home.ID, complete)

		// One whose column is in the Trash is none.
		work := mustCreateBare(t, svc, "Work")
		stage = mustAddColumn(t, svc, work.ID, "Stage", todo.TypeStatus)
		complete = todo.Check{Column: stage.ID, Category: stage.Categories[2].ID}
		wantCheck(t, svc, work.ID, complete)
		for _, e := range mustListTrash(t, svc) {
			if _, err := svc.Restore(t.Context(), e.TrashRef); err != nil {
				t.Fatal(err)
			}
		}
		wantCheck(t, svc, work.ID, complete)
	})

	t.Run("FollowsItsColumn", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		status := mustAddColumn(t, svc, home.ID, "Status", todo.TypeStatus)
		update := func(edit func(cats []todo.Category) []todo.Category) {
			t.Helper()
			status.Categories = edit(cloneCategories(status.Categories))
			got, err := svc.UpdateColumn(t.Context(), status)
			if err != nil {
				t.Fatal(err)
			}
			status = got
		}

		// A category, renamed and moved, then deleted.
		c := todo.Check{Column: status.ID, Category: status.Categories[2].ID}
		mustSetCheck(t, svc, home.ID, c)
		update(func(cats []todo.Category) []todo.Category {
			cats[2].Name = "Over"
			slices.Reverse(cats)
			return cats
		})
		wantCheck(t, svc, home.ID, c)
		update(func(cats []todo.Category) []todo.Category { return cats[1:] })
		wantCheck(t, svc, home.ID, todo.Check{})

		// A status: deleting another leaves it.
		statuses := status.Statuses()
		c = todo.Check{Column: status.ID, Status: statuses[0].ID}
		mustSetCheck(t, svc, home.ID, c)
		update(func(cats []todo.Category) []todo.Category { return cats[:1] })
		wantCheck(t, svc, home.ID, c)
		update(func(cats []todo.Category) []todo.Category { cats[0].Statuses = nil; return cats })
		wantCheck(t, svc, home.ID, todo.Check{})

		// Retyping the column. Back to a checkbox, it isn't what it was.
		done := mustDone(t, svc, home.ID)
		memo := mustAddColumn(t, svc, home.ID, "Memo", todo.TypeText)
		mustSetCheck(t, svc, home.ID, todo.Check{Column: done.ID})
		retype := func(id todo.ColumnID, typ todo.ColumnType, cats ...todo.Category) todo.Column {
			t.Helper()
			c, err := svc.ChangeColumnType(t.Context(), todo.Column{ID: id, Type: typ, Categories: cats})
			if err != nil {
				t.Fatal(err)
			}
			return c
		}
		retype(memo.ID, todo.TypeNumber)
		wantCheck(t, svc, home.ID, todo.Check{Column: done.ID})
		retype(done.ID, todo.TypeText)
		wantCheck(t, svc, home.ID, todo.Check{})
		retype(done.ID, todo.TypeCheckbox)
		wantCheck(t, svc, home.ID, todo.Check{})

		// Retyping to Status is adding one.
		mustSetCheck(t, svc, home.ID, todo.Check{Column: done.ID})
		retype(memo.ID, todo.TypeStatus)
		wantCheck(t, svc, home.ID, todo.Check{Column: done.ID})
		retype(memo.ID, todo.TypeNumber)
		got := retype(done.ID, todo.TypeStatus)
		wantCheck(t, svc, home.ID, todo.Check{Column: done.ID, Category: got.Categories[2].ID})
		retype(done.ID, todo.TypeText)
		retype(done.ID, todo.TypeStatus, todo.DefaultCategories()...)
		wantCheck(t, svc, home.ID, todo.Check{})
	})

	t.Run("Trash", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		done := home.Check.Column
		mustDelete(t, svc, done)
		wantCheck(t, svc, home.ID, todo.Check{})
		if v := mustSaveView(t, svc, todo.View{Name: "New", Type: todo.ViewChecklist, Collection: home.ID}); !v.Check.IsZero() {
			t.Errorf("new view checks with %+v, want nothing in the Trash", v.Check)
		}
		if _, err := svc.SetCheck(t.Context(), home.ID, home.Check); !errors.Is(err, todo.ErrInvalid) {
			t.Errorf("SetCheck with a deleted column: error = %v, want ErrInvalid", err)
		}

		// Other changes to the collection don't lose it.
		memo := mustAddColumn(t, svc, home.ID, "Memo", todo.TypeText)
		if _, err := svc.RenameCollection(t.Context(), home.ID, "House"); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.RenameBuiltIn(t.Context(), home.ID, todo.TitleColumnID, "Chore"); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.SetBodyDefault(t.Context(), home.ID, "How:"); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.SetDefault(t.Context(), memo.ID, todo.Default{Value: todo.Text("x")}); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.ChangeColumnType(t.Context(), todo.Column{ID: memo.ID, Type: todo.TypeNumber}); err != nil {
			t.Fatal(err)
		}
		mustDelete(t, svc, memo.ID)
		mustRestore(t, svc, done)
		wantCheck(t, svc, home.ID, home.Check)

		// With the collection, and while the collection is there too.
		mustDelete(t, svc, home.ID)
		mustRestore(t, svc, home.ID)
		wantCheck(t, svc, home.ID, home.Check)
		mustDelete(t, svc, done)
		mustDelete(t, svc, home.ID)
		mustRestore(t, svc, home.ID)
		wantCheck(t, svc, home.ID, todo.Check{})
		mustRestore(t, svc, done)
		wantCheck(t, svc, home.ID, home.Check)

		// Another chosen since stays, and so does none.
		flag := mustAddColumn(t, svc, home.ID, "Flag", todo.TypeCheckbox)
		for _, c := range []todo.Check{{Column: flag.ID}, {}} {
			mustSetCheck(t, svc, home.ID, home.Check)
			mustDelete(t, svc, done)
			mustSetCheck(t, svc, home.ID, c)
			mustRestore(t, svc, done)
			wantCheck(t, svc, home.ID, c)
		}

		// Deleted for good, it is gone.
		mustSetCheck(t, svc, home.ID, home.Check)
		mustDelete(t, svc, done)
		if err := svc.DeleteForGood(t.Context(), todo.InTrash(done)); err != nil {
			t.Fatal(err)
		}
		wantCheck(t, svc, home.ID, todo.Check{})
	})
}

// testCheckDays checks that a collection's check comes back with its
// column for as long as that can be restored, and then is gone.
func testCheckDays(t *testing.T, newService func(t *testing.T, now func() time.Time) todo.Service) {
	clk := &clock{t: time.Date(2026, time.December, 14, 9, 30, 15, 0, time.UTC)}
	svc := newService(t, clk.now)
	home := mustCreateCollection(t, svc, "Home")
	mustDelete(t, svc, home.Check.Column)
	clk.advance(29 * 24 * time.Hour)
	mustRestore(t, svc, home.Check.Column)
	wantCheck(t, svc, home.ID, home.Check)
	mustDelete(t, svc, home.Check.Column)
	clk.advance(30 * 24 * time.Hour)
	mustListTrash(t, svc)
	if got := mustList(t, svc); !reflect.DeepEqual(got[0].Check, todo.Check{}) {
		t.Errorf("check after 30 days = %+v, want none", got[0].Check)
	}
}

func mustSetCheck(t *testing.T, svc todo.Service, id todo.CollectionID, c todo.Check) todo.Collection {
	t.Helper()
	got, err := svc.SetCheck(t.Context(), id, c)
	if err != nil {
		t.Fatalf("SetCheck(%+v): %v", c, err)
	}
	return got
}

// wantCheck checks what ListCollections gives as a collection's check.
func wantCheck(t *testing.T, svc todo.Service, id todo.CollectionID, want todo.Check) {
	t.Helper()
	for _, c := range mustList(t, svc) {
		if c.ID == id {
			if c.Check != want {
				t.Errorf("check of %s = %+v, want %+v", c.Name, c.Check, want)
			}
			return
		}
	}
	t.Fatalf("collection %d not listed", id)
}
