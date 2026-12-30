package todotest

import (
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/dsrosen6/todomux/internal/todo"
)

func testColumns(t *testing.T, newService func(t *testing.T) todo.Service) {
	// setup returns a service holding the empty collection Groceries,
	// without its Done column, and a Table view of it.
	setup := func(t *testing.T) (todo.Service, todo.Collection, todo.View) {
		t.Helper()
		svc := newService(t)
		c := mustCreateBare(t, svc, "Groceries")
		v := mustSaveView(t, svc, todo.View{Name: "Groceries", Type: todo.ViewTable, Collection: c.ID})
		return svc, c, v
	}

	t.Run("Add", func(t *testing.T) {
		svc, c, v := setup(t)
		store, err := svc.AddColumn(t.Context(), todo.Column{ID: 999, CollectionID: c.ID, Name: " Store ", Type: todo.TypeText})
		if err != nil {
			t.Fatalf("AddColumn: %v", err)
		}
		if store.ID == 0 || store.ID == 999 {
			t.Errorf("AddColumn returned ID %d, want a new ID", store.ID)
		}
		want := todo.Column{ID: store.ID, CollectionID: c.ID, Name: "Store", Type: todo.TypeText}
		if !reflect.DeepEqual(store, want) {
			t.Errorf("AddColumn = %+v, want %+v", store, want)
		}
		qty := mustAddColumn(t, svc, c.ID, "Qty", todo.TypeNumber)
		got := mustAddColumn(t, svc, c.ID, "Got", todo.TypeCheckbox)

		// The view shows them in the order they were added.
		wantCols := withStamps(c,
			todo.ViewColumn{Column: store},
			todo.ViewColumn{Column: qty},
			todo.ViewColumn{Column: got},
		)
		if cols := mustQuery(t, svc, v.ID).Columns; !reflect.DeepEqual(cols, wantCols) {
			t.Errorf("QueryView columns = %+v, want %+v", cols, wantCols)
		}
		// So does ListColumns, with no other collection's.
		other := mustCreateCollection(t, svc, "Hardware")
		mustAddColumn(t, svc, other.ID, "Aisle", todo.TypeText)
		if cols, err := svc.ListColumns(t.Context(), c.ID); err != nil || !reflect.DeepEqual(cols, []todo.Column{store, qty, got}) {
			t.Errorf("ListColumns = %+v, %v; want %+v", cols, err, []todo.Column{store, qty, got})
		}
	})

	t.Run("ListColumns", func(t *testing.T) {
		svc := newService(t)
		c := mustCreateCollection(t, svc, "Groceries")
		cols, err := svc.ListColumns(t.Context(), c.ID)
		if err != nil || len(cols) != 1 || cols[0].Name != todo.DoneColumn || cols[0].Type != todo.TypeCheckbox {
			t.Errorf("ListColumns of a new collection = %+v, %v; want a Checkbox named Done", cols, err)
		}
		if _, err := svc.ListColumns(t.Context(), 999); !isKind(err, todo.ErrNotFound) {
			t.Errorf("ListColumns(999) error = %v, want ErrNotFound", err)
		}
	})

	t.Run("AddRejects", func(t *testing.T) {
		tests := []struct {
			name string
			col  todo.Column
			want error
		}{
			{"EmptyName", todo.Column{Name: "  ", Type: todo.TypeText}, todo.ErrInvalid},
			{"Title", todo.Column{Name: "title", Type: todo.TypeText}, todo.ErrConflict},
			{"DuplicateName", todo.Column{Name: " store", Type: todo.TypeNumber}, todo.ErrConflict},
			{"UnknownType", todo.Column{Name: "Price", Type: "money"}, todo.ErrInvalid},
			{"NoType", todo.Column{Name: "Price"}, todo.ErrInvalid},
			{"HasTimeOnText", todo.Column{Name: "Price", Type: todo.TypeText, HasTime: true}, todo.ErrInvalid},
			{"OverdueOnText", todo.Column{Name: "Price", Type: todo.TypeText, Overdue: true}, todo.ErrInvalid},
			{"OptionsOnNumber", todo.Column{Name: "Price", Type: todo.TypeNumber, Options: []todo.Option{{Label: "1"}}}, todo.ErrInvalid},
			{"MissingCollection", todo.Column{CollectionID: 999, Name: "Price", Type: todo.TypeText}, todo.ErrNotFound},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				svc, c, v := setup(t)
				store := mustAddColumn(t, svc, c.ID, "Store", todo.TypeText)
				if tt.col.CollectionID == 0 {
					tt.col.CollectionID = c.ID
				}
				if _, err := svc.AddColumn(t.Context(), tt.col); !isKind(err, tt.want) {
					t.Errorf("AddColumn(%+v) error = %v, want %v", tt.col, err, tt.want)
				}
				want := withStamps(c, todo.ViewColumn{Column: store})
				if cols := mustQuery(t, svc, v.ID).Columns; !reflect.DeepEqual(cols, want) {
					t.Errorf("after a rejected AddColumn, columns = %+v, want %+v", cols, want)
				}
			})
		}
	})

	t.Run("SameNameInAnotherCollection", func(t *testing.T) {
		svc, c, _ := setup(t)
		work := mustCreateCollection(t, svc, "Work")
		mustAddColumn(t, svc, c.ID, "Memo", todo.TypeText)
		mustAddColumn(t, svc, work.ID, "Memo", todo.TypeText)
	})

	t.Run("Rename", func(t *testing.T) {
		svc, c, v := setup(t)
		store := mustAddColumn(t, svc, c.ID, "Store", todo.TypeText)
		milk := mustCreateTaskWith(t, svc, todo.Task{CollectionID: c.ID, Title: "Milk", Values: map[todo.ColumnID]todo.Value{store.ID: todo.Text("Aldi")}})

		renamed := store
		renamed.Name = " Shop "
		renamed.CollectionID = 999 // ignored
		got, err := svc.UpdateColumn(t.Context(), renamed)
		if err != nil {
			t.Fatalf("UpdateColumn: %v", err)
		}
		want := todo.Column{ID: store.ID, CollectionID: c.ID, Name: "Shop", Type: todo.TypeText}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("UpdateColumn = %+v, want %+v", got, want)
		}
		r := mustQuery(t, svc, v.ID)
		if wantCols := withStamps(c, todo.ViewColumn{Column: want}); !reflect.DeepEqual(r.Columns, wantCols) {
			t.Errorf("after rename, columns = %+v, want %+v", r.Columns, wantCols)
		}
		// Renaming touches no values.
		if !reflect.DeepEqual(r.Tasks, []todo.Task{milk}) {
			t.Errorf("after rename, tasks = %+v, want %+v", r.Tasks, []todo.Task{milk})
		}

		// A change of case only is a rename too.
		want.Name = "SHOP"
		if got, err := svc.UpdateColumn(t.Context(), want); err != nil || got.Name != "SHOP" {
			t.Errorf("UpdateColumn to change case = %+v, %v; want name SHOP", got, err)
		}
	})

	t.Run("Overdue", func(t *testing.T) {
		svc, c, v := setup(t)
		due := mustAddColumn(t, svc, c.ID, "Due", todo.TypeDate)
		if due.Overdue {
			t.Errorf("a new Date column = %+v, want Overdue off", due)
		}
		milk := mustCreateTaskWith(t, svc, todo.Task{CollectionID: c.ID, Title: "Milk", Values: map[todo.ColumnID]todo.Value{due.ID: todo.NewDate(2020, 1, 2)}})
		due.Overdue = true
		if got, err := svc.UpdateColumn(t.Context(), due); err != nil || !reflect.DeepEqual(got, due) {
			t.Errorf("UpdateColumn = %+v, %v; want %+v", got, err, due)
		}
		back := mustAddColumnWith(t, svc, todo.Column{CollectionID: c.ID, Name: "Back by", Type: todo.TypeDate, HasTime: true, Overdue: true})
		r := mustQuery(t, svc, v.ID)
		if want := withStamps(c, todo.ViewColumn{Column: due}, todo.ViewColumn{Column: back}); !back.Overdue || !reflect.DeepEqual(r.Columns, want) {
			t.Errorf("columns = %+v, want %+v", r.Columns, want)
		}
		if !reflect.DeepEqual(r.Tasks, []todo.Task{milk}) {
			t.Errorf("tasks = %+v, want %+v as it was", r.Tasks, milk)
		}
	})

	t.Run("UpdateRejects", func(t *testing.T) {
		tests := []struct {
			name   string
			change func(c *todo.Column)
			want   error
		}{
			{"EmptyName", func(c *todo.Column) { c.Name = "" }, todo.ErrInvalid},
			{"TitleName", func(c *todo.Column) { c.Name = "title" }, todo.ErrConflict},
			{"TakenName", func(c *todo.Column) { c.Name = "qty" }, todo.ErrConflict},
			{"TypeChange", func(c *todo.Column) { c.Type = todo.TypeNumber }, todo.ErrInvalid},
			{"Missing", func(c *todo.Column) { c.ID = 999 }, todo.ErrNotFound},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				svc, c, v := setup(t)
				store := mustAddColumn(t, svc, c.ID, "Store", todo.TypeText)
				qty := mustAddColumn(t, svc, c.ID, "Qty", todo.TypeNumber)
				changed := store
				tt.change(&changed)
				if _, err := svc.UpdateColumn(t.Context(), changed); !isKind(err, tt.want) {
					t.Errorf("UpdateColumn(%+v) error = %v, want %v", changed, err, tt.want)
				}
				want := withStamps(c,
					todo.ViewColumn{Column: store},
					todo.ViewColumn{Column: qty},
				)
				if cols := mustQuery(t, svc, v.ID).Columns; !reflect.DeepEqual(cols, want) {
					t.Errorf("after a rejected UpdateColumn, columns = %+v, want %+v", cols, want)
				}
			})
		}
	})

	t.Run("DeleteRemovesValues", func(t *testing.T) {
		svc, c, v := setup(t)
		store := mustAddColumn(t, svc, c.ID, "Store", todo.TypeText)
		qty := mustAddColumn(t, svc, c.ID, "Qty", todo.TypeNumber)
		milk := mustCreateTaskWith(t, svc, todo.Task{CollectionID: c.ID, Title: "Milk", Values: map[todo.ColumnID]todo.Value{
			store.ID: todo.Text("Aldi"), qty.ID: todo.Number(2),
		}})
		eggs := mustCreateTaskWith(t, svc, todo.Task{CollectionID: c.ID, Title: "Eggs", Values: map[todo.ColumnID]todo.Value{store.ID: todo.Text("Lidl")}})

		if err := svc.DeleteColumn(t.Context(), store.ID); err != nil {
			t.Fatalf("DeleteColumn: %v", err)
		}
		r := mustQuery(t, svc, v.ID)
		if want := withStamps(c, todo.ViewColumn{Column: qty}); !reflect.DeepEqual(r.Columns, want) {
			t.Errorf("after DeleteColumn, columns = %+v, want %+v", r.Columns, want)
		}
		milk.Values = map[todo.ColumnID]todo.Value{qty.ID: todo.Number(2)}
		eggs.Values = nil
		if want := []todo.Task{milk, eggs}; !reflect.DeepEqual(r.Tasks, want) {
			t.Errorf("after DeleteColumn, tasks = %+v, want %+v", r.Tasks, want)
		}

		// A new column with the same name starts empty: the old values
		// are gone, not hidden.
		again := mustAddColumn(t, svc, c.ID, "Store", todo.TypeText)
		for _, task := range mustQuery(t, svc, v.ID).Tasks {
			if v, ok := task.Values[again.ID]; ok {
				t.Errorf("task %q has %v in a new column", task.Title, v)
			}
		}
		if err := svc.DeleteColumn(t.Context(), store.ID); !isKind(err, todo.ErrNotFound) {
			t.Errorf("deleting a column twice: error = %v, want ErrNotFound", err)
		}
		if _, err := svc.UpdateTask(t.Context(), milk.ID, todo.TaskPatch{Set: map[todo.ColumnID]todo.Value{store.ID: todo.Text("x")}}, todo.QueryOptions{}); !isKind(err, todo.ErrInvalid) {
			t.Errorf("setting a deleted column: error = %v, want ErrInvalid", err)
		}
	})

	t.Run("DeleteMissing", func(t *testing.T) {
		svc := newService(t)
		if err := svc.DeleteColumn(t.Context(), 999); !isKind(err, todo.ErrNotFound) {
			t.Errorf("DeleteColumn(999) error = %v, want ErrNotFound", err)
		}
	})
}

func testValues(t *testing.T, newService func(t *testing.T) todo.Service) {
	// setup returns a service holding Groceries with Text, Number and
	// Checkbox columns, a Table view of it, and the columns.
	setup := func(t *testing.T) (svc todo.Service, c todo.Collection, v todo.View, text, num, box todo.Column) {
		t.Helper()
		svc = newService(t)
		c = mustCreateCollection(t, svc, "Groceries")
		text = mustAddColumn(t, svc, c.ID, "Store", todo.TypeText)
		num = mustAddColumn(t, svc, c.ID, "Qty", todo.TypeNumber)
		box = mustAddColumn(t, svc, c.ID, "Urgent", todo.TypeCheckbox)
		v = mustSaveView(t, svc, todo.View{Name: "Groceries", Type: todo.ViewTable, Collection: c.ID})
		return svc, c, v, text, num, box
	}

	t.Run("RoundTrip", func(t *testing.T) {
		tests := []struct {
			name   string
			values func(text, num, box todo.ColumnID) map[todo.ColumnID]todo.Value
		}{
			{"Text", func(text, _, _ todo.ColumnID) map[todo.ColumnID]todo.Value {
				return map[todo.ColumnID]todo.Value{text: todo.Text(` Aldi "Süd" `)}
			}},
			{"TextLines", func(text, _, _ todo.ColumnID) map[todo.ColumnID]todo.Value {
				return map[todo.ColumnID]todo.Value{text: todo.Text("Aldi\nthen Lidl\n\n  bring bags \n")}
			}},
			{"Number", func(_, num, _ todo.ColumnID) map[todo.ColumnID]todo.Value {
				return map[todo.ColumnID]todo.Value{num: todo.Number(-2.5)}
			}},
			{"NumberZero", func(_, num, _ todo.ColumnID) map[todo.ColumnID]todo.Value {
				return map[todo.ColumnID]todo.Value{num: todo.Number(0)}
			}},
			{"Checkbox", func(_, _, box todo.ColumnID) map[todo.ColumnID]todo.Value {
				return map[todo.ColumnID]todo.Value{box: todo.Checkbox(true)}
			}},
			{"All", func(text, num, box todo.ColumnID) map[todo.ColumnID]todo.Value {
				return map[todo.ColumnID]todo.Value{text: todo.Text("Aldi"), num: todo.Number(1e6), box: todo.Checkbox(true)}
			}},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				svc, c, v, text, num, box := setup(t)
				values := tt.values(text.ID, num.ID, box.ID)

				// Through CreateTask.
				created := mustCreateTaskWith(t, svc, todo.Task{CollectionID: c.ID, Title: "Milk", Values: values})
				if !reflect.DeepEqual(created.Values, values) {
					t.Errorf("CreateTask values = %v, want %v", created.Values, values)
				}
				// Through UpdateTask.
				eggs := mustCreateTask(t, svc, c.ID, "Eggs")
				updated, err := svc.UpdateTask(t.Context(), eggs.ID, todo.TaskPatch{Set: values}, todo.QueryOptions{})
				if err != nil {
					t.Fatalf("UpdateTask: %v", err)
				}
				if !reflect.DeepEqual(updated.Values, values) {
					t.Errorf("UpdateTask values = %v, want %v", updated.Values, values)
				}
				if got, want := mustQueryTasks(t, svc, v.ID), []todo.Task{created, updated}; !reflect.DeepEqual(got, want) {
					t.Errorf("QueryView tasks = %+v, want %+v", got, want)
				}
			})
		}
	})

	t.Run("EmptyValuesAreNotStored", func(t *testing.T) {
		svc, c, v, text, num, box := setup(t)
		milk := mustCreateTaskWith(t, svc, todo.Task{CollectionID: c.ID, Title: "Milk", Values: map[todo.ColumnID]todo.Value{
			text.ID: todo.Text(""), box.ID: todo.Checkbox(false), num.ID: todo.Number(3),
		}})
		if want := map[todo.ColumnID]todo.Value{num.ID: todo.Number(3)}; !reflect.DeepEqual(milk.Values, want) {
			t.Errorf("CreateTask with empty values = %v, want only %v", milk.Values, want)
		}

		// Setting an empty value clears it.
		milk, err := svc.UpdateTask(t.Context(), milk.ID, todo.TaskPatch{Set: map[todo.ColumnID]todo.Value{box.ID: todo.Checkbox(true), text.ID: todo.Text("Aldi")}}, todo.QueryOptions{})
		if err != nil {
			t.Fatalf("UpdateTask: %v", err)
		}
		milk, err = svc.UpdateTask(t.Context(), milk.ID, todo.TaskPatch{Set: map[todo.ColumnID]todo.Value{box.ID: todo.Checkbox(false), text.ID: todo.Text("")}}, todo.QueryOptions{})
		if err != nil {
			t.Fatalf("UpdateTask: %v", err)
		}
		if want := map[todo.ColumnID]todo.Value{num.ID: todo.Number(3)}; !reflect.DeepEqual(milk.Values, want) {
			t.Errorf("after setting empty values, values = %v, want %v", milk.Values, want)
		}
		if got := mustQueryTasks(t, svc, v.ID); !reflect.DeepEqual(got, []todo.Task{milk}) {
			t.Errorf("QueryView tasks = %+v, want %+v", got, []todo.Task{milk})
		}
	})

	t.Run("Clear", func(t *testing.T) {
		svc, c, v, text, num, box := setup(t)
		milk := mustCreateTaskWith(t, svc, todo.Task{CollectionID: c.ID, Title: "Milk", Values: map[todo.ColumnID]todo.Value{
			text.ID: todo.Text("Aldi"), num.ID: todo.Number(3), box.ID: todo.Checkbox(true),
		}})
		got, err := svc.UpdateTask(t.Context(), milk.ID, todo.TaskPatch{Clear: []todo.ColumnID{text.ID, box.ID}, Title: new("Oat milk")}, todo.QueryOptions{})
		if err != nil {
			t.Fatalf("UpdateTask: %v", err)
		}
		milk.Title = "Oat milk"
		milk.Values = map[todo.ColumnID]todo.Value{num.ID: todo.Number(3)}
		milk.Updated = got.Updated // see testStamps
		if !reflect.DeepEqual(got, milk) {
			t.Errorf("UpdateTask = %+v, want %+v", got, milk)
		}
		got, err = svc.UpdateTask(t.Context(), milk.ID, todo.TaskPatch{Clear: []todo.ColumnID{num.ID, text.ID}}, todo.QueryOptions{})
		if err != nil {
			t.Fatalf("UpdateTask: %v", err)
		}
		milk.Values = nil
		milk.Updated = got.Updated
		if !reflect.DeepEqual(got, milk) {
			t.Errorf("UpdateTask clearing every value = %+v, want %+v", got, milk)
		}
		if tasks := mustQueryTasks(t, svc, v.ID); !reflect.DeepEqual(tasks, []todo.Task{milk}) {
			t.Errorf("QueryView tasks = %+v, want %+v", tasks, []todo.Task{milk})
		}
	})

	t.Run("PatchKeepsOtherValues", func(t *testing.T) {
		svc, c, _, text, num, _ := setup(t)
		milk := mustCreateTaskWith(t, svc, todo.Task{CollectionID: c.ID, Title: "Milk", Values: map[todo.ColumnID]todo.Value{text.ID: todo.Text("Aldi")}})
		got, err := svc.UpdateTask(t.Context(), milk.ID, todo.TaskPatch{Title: new("Oat milk"), Set: map[todo.ColumnID]todo.Value{num.ID: todo.Number(2)}}, todo.QueryOptions{})
		if err != nil {
			t.Fatalf("UpdateTask: %v", err)
		}
		if want := map[todo.ColumnID]todo.Value{text.ID: todo.Text("Aldi"), num.ID: todo.Number(2)}; !reflect.DeepEqual(got.Values, want) {
			t.Errorf("UpdateTask values = %v, want %v", got.Values, want)
		}
		// A title-only patch keeps the values too.
		got, err = svc.UpdateTask(t.Context(), milk.ID, todo.TaskPatch{Title: new("Milk")}, todo.QueryOptions{})
		if err != nil {
			t.Fatalf("UpdateTask: %v", err)
		}
		if len(got.Values) != 2 {
			t.Errorf("after a title-only patch, values = %v, want both kept", got.Values)
		}
	})

	t.Run("Rejects", func(t *testing.T) {
		tests := []struct {
			name  string
			value func(text, num, box, other todo.ColumnID) map[todo.ColumnID]todo.Value
		}{
			{"WrongType", func(text, _, _, _ todo.ColumnID) map[todo.ColumnID]todo.Value {
				return map[todo.ColumnID]todo.Value{text: todo.Number(1)}
			}},
			{"NaN", func(_, num, _, _ todo.ColumnID) map[todo.ColumnID]todo.Value {
				return map[todo.ColumnID]todo.Value{num: todo.Number(math.NaN())}
			}},
			{"Inf", func(_, num, _, _ todo.ColumnID) map[todo.ColumnID]todo.Value {
				return map[todo.ColumnID]todo.Value{num: todo.Number(math.Inf(1))}
			}},
			{"OtherCollectionsColumn", func(_, _, _, other todo.ColumnID) map[todo.ColumnID]todo.Value {
				return map[todo.ColumnID]todo.Value{other: todo.Text("x")}
			}},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				svc, c, v, text, num, box := setup(t)
				work := mustCreateCollection(t, svc, "Work")
				other := mustAddColumn(t, svc, work.ID, "Memo", todo.TypeText)
				values := tt.value(text.ID, num.ID, box.ID, other.ID)

				if _, err := svc.CreateTask(t.Context(), todo.Task{CollectionID: c.ID, Title: "Milk", Values: values}, todo.QueryOptions{}); !isKind(err, todo.ErrInvalid) {
					t.Errorf("CreateTask error = %v, want ErrInvalid", err)
				}
				eggs := mustCreateTask(t, svc, c.ID, "Eggs")
				if _, err := svc.UpdateTask(t.Context(), eggs.ID, todo.TaskPatch{Set: values}, todo.QueryOptions{}); !isKind(err, todo.ErrInvalid) {
					t.Errorf("UpdateTask error = %v, want ErrInvalid", err)
				}
				if tasks := mustQueryTasks(t, svc, v.ID); !reflect.DeepEqual(tasks, []todo.Task{eggs}) {
					t.Errorf("after rejected values, tasks = %+v, want %+v", tasks, []todo.Task{eggs})
				}
			})
		}
	})

	t.Run("ClearOtherCollectionsColumn", func(t *testing.T) {
		svc, c, _, _, _, _ := setup(t)
		work := mustCreateCollection(t, svc, "Work")
		other := mustAddColumn(t, svc, work.ID, "Memo", todo.TypeText)
		milk := mustCreateTask(t, svc, c.ID, "Milk")
		if _, err := svc.UpdateTask(t.Context(), milk.ID, todo.TaskPatch{Clear: []todo.ColumnID{other.ID}}, todo.QueryOptions{}); !isKind(err, todo.ErrInvalid) {
			t.Errorf("UpdateTask clearing another collection's column: error = %v, want ErrInvalid", err)
		}
	})
}

func mustAddColumn(t *testing.T, svc todo.Service, id todo.CollectionID, name string, typ todo.ColumnType) todo.Column {
	t.Helper()
	c, err := svc.AddColumn(t.Context(), todo.Column{CollectionID: id, Name: name, Type: typ})
	if err != nil {
		t.Fatalf("AddColumn(%q): %v", name, err)
	}
	return c
}

func mustCreateTaskWith(t *testing.T, svc todo.Service, task todo.Task) todo.Task {
	t.Helper()
	got, err := svc.CreateTask(t.Context(), task, todo.QueryOptions{})
	if err != nil {
		t.Fatalf("CreateTask(%+v): %v", task, err)
	}
	return got
}

func mustQuery(t *testing.T, svc todo.Service, id todo.ViewID) todo.ViewResult {
	t.Helper()
	r, err := svc.QueryView(t.Context(), id, todo.QueryOptions{})
	if err != nil {
		t.Fatalf("QueryView: %v", err)
	}
	return r
}

// mustDone returns the Checkbox column named Done that every new
// collection starts with.
func mustDone(t *testing.T, svc todo.Service, id todo.CollectionID) todo.Column {
	t.Helper()
	cols, err := svc.ListColumns(t.Context(), id)
	if err != nil {
		t.Fatalf("ListColumns: %v", err)
	}
	for _, c := range cols {
		if c.Name == todo.DoneColumn && c.Type == todo.TypeCheckbox {
			return c
		}
	}
	t.Fatalf("collection %d has no Done column: %+v", id, cols)
	return todo.Column{}
}

// done returns the values of a task checked in column c.
func done(c todo.Column) map[todo.ColumnID]todo.Value {
	return map[todo.ColumnID]todo.Value{c.ID: todo.Checkbox(true)}
}

// mustCreateBare creates a collection without the Done column it starts
// with, for tests about other columns.
func mustCreateBare(t *testing.T, svc todo.Service, name string) todo.Collection {
	t.Helper()
	c := mustCreateCollection(t, svc, name)
	if err := svc.DeleteColumn(t.Context(), mustDone(t, svc, c.ID).ID); err != nil {
		t.Fatalf("DeleteColumn(Done): %v", err)
	}
	return c
}

// testFirstDay covers the day an empty Date holds, which is refused where a
// Date can say that it was given.
func testFirstDay(t *testing.T, newService func(t *testing.T) todo.Service) {
	svc := newService(t)
	home := mustCreateCollection(t, svc, "Home")
	at := mustAddColumnWith(t, svc, todo.Column{CollectionID: home.ID, Name: "At", Type: todo.TypeDate, HasTime: true})
	for _, d := range []todo.Date{todo.NewDateTime(1, time.January, 1, 0, 0), todo.NewDateTime(1, time.January, 1, 14, 30)} {
		values := map[todo.ColumnID]todo.Value{at.ID: d}
		if got, err := svc.CreateTask(t.Context(), todo.Task{CollectionID: home.ID, Title: "Milk", Values: values}, todo.QueryOptions{}); !isKind(err, todo.ErrInvalid) {
			t.Errorf("CreateTask with %v = %+v, %v; want ErrInvalid", d, got, err)
		}
		if got, err := svc.SetDefault(t.Context(), at.ID, todo.Default{Value: d}); !isKind(err, todo.ErrInvalid) {
			t.Errorf("SetDefault of %v = %+v, %v; want ErrInvalid", d, got, err)
		}
	}
	next := map[todo.ColumnID]todo.Value{at.ID: todo.NewDate(1, time.January, 2)}
	if got := mustCreateTaskWith(t, svc, todo.Task{CollectionID: home.ID, Title: "Milk", Values: next}); !reflect.DeepEqual(got.Values, next) {
		t.Errorf("values = %v, want %v", got.Values, next)
	}
}
