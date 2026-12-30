package todotest

import (
	"reflect"
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
)

func testChangeColumnType(t *testing.T, newService func(t *testing.T) todo.Service) {
	setup := func(t *testing.T) (svc todo.Service, c todo.Collection, store, qty todo.Column, v todo.View) {
		t.Helper()
		svc = newService(t)
		c = mustCreateBare(t, svc, "Groceries")
		store = mustAddColumn(t, svc, c.ID, "Store", todo.TypeText)
		qty = mustAddColumn(t, svc, c.ID, "Qty", todo.TypeNumber)
		v = mustSaveView(t, svc, todo.View{Name: "Groceries", Type: todo.ViewTable, Collection: c.ID})
		return svc, c, store, qty, v
	}

	t.Run("ClearsValuesAndKeepsColumn", func(t *testing.T) {
		svc, c, store, qty, v := setup(t)
		milk := mustCreateTaskWith(t, svc, todo.Task{CollectionID: c.ID, Title: "Milk", Values: map[todo.ColumnID]todo.Value{
			store.ID: todo.Text("Aldi"), qty.ID: todo.Number(2),
		}})
		eggs := mustCreateTaskWith(t, svc, todo.Task{CollectionID: c.ID, Title: "Eggs", Values: map[todo.ColumnID]todo.Value{store.ID: todo.Text("Lidl")}})

		// Given option IDs are ignored; the name and collection given
		// are too.
		got, err := svc.ChangeColumnType(t.Context(), todo.Column{
			ID: store.ID, CollectionID: 999, Name: "Shop", Type: todo.TypeSelect,
			Options: []todo.Option{{ID: 7, Label: " Aldi "}, {Label: "Lidl"}},
		})
		if err != nil {
			t.Fatalf("ChangeColumnType: %v", err)
		}
		want := todo.Column{ID: store.ID, CollectionID: c.ID, Name: "Store", Type: todo.TypeSelect,
			Options: []todo.Option{{ID: 1, Label: "Aldi", Color: todo.ColorBlue}, {ID: 2, Label: "Lidl", Color: todo.ColorGreen}}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("ChangeColumnType = %+v, want %+v", got, want)
		}

		r := mustQuery(t, svc, v.ID)
		wantCols := withStamps(c,
			todo.ViewColumn{Column: want},
			todo.ViewColumn{Column: qty},
		)
		if !reflect.DeepEqual(r.Columns, wantCols) {
			t.Errorf("after ChangeColumnType, columns = %+v, want %+v", r.Columns, wantCols)
		}
		milk.Values = map[todo.ColumnID]todo.Value{qty.ID: todo.Number(2)}
		eggs.Values = nil
		if want := []todo.Task{milk, eggs}; !reflect.DeepEqual(r.Tasks, want) {
			t.Errorf("after ChangeColumnType, tasks = %+v, want %+v", r.Tasks, want)
		}

		// The column takes values of its new type only.
		if _, err := svc.UpdateTask(t.Context(), eggs.ID, todo.TaskPatch{Set: map[todo.ColumnID]todo.Value{store.ID: todo.Select(2)}}, todo.QueryOptions{}); err != nil {
			t.Errorf("setting the new type: %v", err)
		}
		if _, err := svc.UpdateTask(t.Context(), eggs.ID, todo.TaskPatch{Set: map[todo.ColumnID]todo.Value{store.ID: todo.Text("x")}}, todo.QueryOptions{}); !isKind(err, todo.ErrInvalid) {
			t.Errorf("setting the old type: error = %v, want ErrInvalid", err)
		}

		// A Date column can have a time.
		got, err = svc.ChangeColumnType(t.Context(), todo.Column{ID: qty.ID, Type: todo.TypeDate, HasTime: true})
		if err != nil {
			t.Fatalf("ChangeColumnType to Date: %v", err)
		}
		if want := (todo.Column{ID: qty.ID, CollectionID: c.ID, Name: "Qty", Type: todo.TypeDate, HasTime: true}); !reflect.DeepEqual(got, want) {
			t.Errorf("ChangeColumnType to Date = %+v, want %+v", got, want)
		}
	})

	t.Run("Rejects", func(t *testing.T) {
		svc, c, store, qty, v := setup(t)
		for _, tt := range []struct {
			name string
			c    todo.Column
			want error
		}{
			{"SameType", todo.Column{ID: store.ID, Type: todo.TypeText}, todo.ErrInvalid},
			{"BadType", todo.Column{ID: store.ID, Type: "colour"}, todo.ErrInvalid},
			{"TimeOnNumber", todo.Column{ID: store.ID, Type: todo.TypeNumber, HasTime: true}, todo.ErrInvalid},
			{"OverdueOnNumber", todo.Column{ID: store.ID, Type: todo.TypeNumber, Overdue: true}, todo.ErrInvalid},
			{"OptionsOnCheckbox", todo.Column{ID: store.ID, Type: todo.TypeCheckbox, Options: []todo.Option{{Label: "a"}}}, todo.ErrInvalid},
			{"BlankOption", todo.Column{ID: store.ID, Type: todo.TypeSelect, Options: []todo.Option{{Label: " "}}}, todo.ErrInvalid},
			{"Missing", todo.Column{ID: 999, Type: todo.TypeText}, todo.ErrNotFound},
		} {
			t.Run(tt.name, func(t *testing.T) {
				if _, err := svc.ChangeColumnType(t.Context(), tt.c); !isKind(err, tt.want) {
					t.Errorf("ChangeColumnType(%+v) error = %v, want %v", tt.c, err, tt.want)
				}
			})
		}
		want := withStamps(c,
			todo.ViewColumn{Column: store},
			todo.ViewColumn{Column: qty},
		)
		if got := mustQuery(t, svc, v.ID).Columns; !reflect.DeepEqual(got, want) {
			t.Errorf("after rejected changes, columns = %+v, want %+v", got, want)
		}
	})

	t.Run("DropsReferences", func(t *testing.T) {
		svc, c, store, qty, v := setup(t)
		v.Filter = todo.Filter{Conditions: []todo.Condition{
			{Column: qty.ID, Op: todo.OpGe, Number: 1},
			{Column: store.ID, Op: todo.OpContains, Text: "a"},
		}}
		v.Sorts = []todo.Sort{{Column: qty.ID, Desc: true}, {Column: todo.TitleColumnID}}
		v.Columns = []todo.ColumnEntry{{Column: qty.ID, Hidden: true}, {Column: store.ID}}
		v = mustSaveView(t, svc, v)
		n := mustSaveView(t, svc, todo.View{Name: "Total", Type: todo.ViewNumber, Collection: c.ID,
			Number: todo.NumberSettings{Aggregate: todo.AggSum, Column: qty.ID}})

		if _, err := svc.ChangeColumnType(t.Context(), todo.Column{ID: qty.ID, Type: todo.TypeText}); err != nil {
			t.Fatalf("ChangeColumnType: %v", err)
		}
		// Filters and sorts on it go; its column entry stays.
		v.Filter.Conditions = v.Filter.Conditions[1:]
		v.Sorts = v.Sorts[1:]
		if got, err := svc.GetView(t.Context(), v.ID); err != nil || !reflect.DeepEqual(got, v) {
			t.Errorf("GetView = %+v, %v;\nwant %+v", got, err, v)
		}
		n.Number.Column = 0
		if got, err := svc.GetView(t.Context(), n.ID); err != nil || !reflect.DeepEqual(got, n) {
			t.Errorf("GetView(Number) = %+v, %v;\nwant %+v", got, err, n)
		}
	})

}
