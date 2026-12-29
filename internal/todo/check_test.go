package todo_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/dsrosen6/todomux/internal/todo"
)

func TestViewResultCheck(t *testing.T) {
	box := todo.ViewColumn{Column: todo.Column{ID: 3, Type: todo.TypeCheckbox}}
	note := todo.ViewColumn{Column: todo.Column{ID: 4, Type: todo.TypeText}}
	checked := todo.Task{ID: 1, Values: map[todo.ColumnID]todo.Value{3: todo.Checkbox(true), 4: todo.Text("x")}}
	open := todo.Task{ID: 2}
	r := todo.ViewResult{View: todo.View{Check: todo.Check{Column: 3}}, Columns: []todo.ViewColumn{box, note}}

	if !r.Checked(checked) || r.Checked(open) {
		t.Errorf("Checked = %v, %v; want true, false", r.Checked(checked), r.Checked(open))
	}
	p, ok := r.ToggleCheck(checked)
	if !ok || !reflect.DeepEqual(p, todo.TaskPatch{Clear: []todo.ColumnID{3}}) {
		t.Errorf("ToggleCheck(checked) = %+v, %v; want a clear", p, ok)
	}
	if got := checked.Apply(p); r.Checked(got) || got.Values[4] != todo.Text("x") {
		t.Errorf("after unchecking, task = %+v", got)
	}
	p, _ = r.ToggleCheck(open)
	if got := open.Apply(p); !r.Checked(got) {
		t.Errorf("after checking, task = %+v, want checked", got)
	}

	for name, v := range map[string]todo.View{
		"no check":       {},
		"not a checkbox": {Check: todo.Check{Column: 4}},
		"missing column": {Check: todo.Check{Column: 9}},
	} {
		r := todo.ViewResult{View: v, Columns: []todo.ViewColumn{box, note}}
		if _, ok := r.CheckColumn(); ok {
			t.Errorf("%s: CheckColumn ok", name)
		}
		if _, ok := r.ToggleCheck(checked); ok || r.Checked(checked) {
			t.Errorf("%s: ToggleCheck ok or Checked", name)
		}
	}
}

func TestTaskApply(t *testing.T) {
	task := todo.Task{Title: "Milk", Values: map[todo.ColumnID]todo.Value{1: todo.Text("a"), 2: todo.Checkbox(true)}}
	got := task.Apply(todo.TaskPatch{
		Title: new("Oat milk"),
		Clear: []todo.ColumnID{1},
		Set:   map[todo.ColumnID]todo.Value{2: todo.Checkbox(false), 3: todo.Number(4)},
	})
	want := todo.Task{Title: "Oat milk", Values: map[todo.ColumnID]todo.Value{3: todo.Number(4)}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Apply = %+v, want %+v", got, want)
	}
	if len(task.Values) != 2 || task.Title != "Milk" {
		t.Errorf("Apply changed the original task: %+v", task)
	}
}

func TestCollectionTitle(t *testing.T) {
	if got := (todo.Collection{ID: 1}).Title(); got.Name != todo.TitleColumn || got.ID != todo.TitleColumnID {
		t.Errorf("Title of a collection with no TitleName = %+v", got)
	}
	r := todo.ViewResult{Collection: todo.Collection{ID: 1, TitleName: "Name"}}
	if c, ok := r.FindColumn(todo.TitleColumnID); !ok || c.Name != "Name" || c.Type != todo.TypeText {
		t.Errorf("FindColumn(Title) = %+v, %v", c, ok)
	}
}

func TestViewResultOverdue(t *testing.T) {
	const done, shipped, due, at = 3, 4, 5, 6
	col := func(id todo.ColumnID, typ todo.ColumnType) todo.ViewColumn {
		return todo.ViewColumn{Column: todo.Column{ID: id, Type: typ, Overdue: typ == todo.TypeDate}}
	}
	columns := []todo.ViewColumn{col(done, todo.TypeCheckbox), col(shipped, todo.TypeCheckbox), col(due, todo.TypeDate), col(at, todo.TypeDate)}
	none, byDone, byShipped := todo.Check{}, todo.Check{Column: done}, todo.Check{Column: shipped}
	today := todo.NewDate(2026, 12, 29)
	yesterday := todo.NewDate(2026, 12, 28)
	for _, tt := range []struct {
		name             string
		view, collection todo.Check
		column           todo.ColumnID
		value            todo.Value
		ticked           todo.ColumnID
		off              bool
		want             bool
	}{
		{name: "yesterday", column: due, value: yesterday, want: true},
		{name: "turned off", column: due, value: yesterday, off: true},
		{name: "today", column: due, value: today},
		{name: "tomorrow", column: due, value: todo.NewDate(2026, 12, 30)},
		{name: "no date", column: due},
		{name: "earlier today", column: at, value: todo.NewDateTime(2026, 12, 29, 0, 1)},
		{name: "late yesterday", column: at, value: todo.NewDateTime(2026, 12, 28, 23, 59), want: true},
		{name: "not done in the view", view: byDone, column: due, value: yesterday, want: true},
		{name: "done in the view", view: byDone, column: due, value: yesterday, ticked: done},
		{name: "done in the collection", collection: byDone, column: due, value: yesterday, ticked: done},
		{name: "done in the collection but not the view", view: byShipped, collection: byDone, column: due, value: yesterday, ticked: done, want: true},
		{name: "nothing says what is done", view: none, collection: none, column: due, value: yesterday, ticked: done, want: true},
	} {
		c, _ := todo.FindColumn(columns, tt.column)
		c.Overdue = !tt.off
		task := todo.Task{Values: map[todo.ColumnID]todo.Value{}}
		if tt.value != nil {
			task.Values[tt.column] = tt.value
		}
		if tt.ticked != 0 {
			task.Values[tt.ticked] = todo.Checkbox(true)
		}
		r := todo.ViewResult{View: todo.View{Check: tt.view}, Collection: todo.Collection{Check: tt.collection}, Columns: columns}
		if got := r.Overdue(c.Column, task, today); got != tt.want {
			t.Errorf("%s: Overdue = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestToday(t *testing.T) {
	now := time.Date(2026, 12, 29, 2, 0, 0, 0, time.UTC)
	for zone, want := range map[*time.Location]todo.Date{
		nil: todo.NewDate(2026, 12, 29), time.FixedZone("UTC-6", -6*60*60): todo.NewDate(2026, 12, 28),
	} {
		if got := (todo.QueryOptions{Zone: zone}).Today(now); got != want {
			t.Errorf("Today in %v = %v, want %v", zone, got, want)
		}
	}
}
