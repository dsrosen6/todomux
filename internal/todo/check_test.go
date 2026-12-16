package todo_test

import (
	"reflect"
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
)

func TestDefaultCheck(t *testing.T) {
	text := todo.Column{ID: 1, Name: "Done", Type: todo.TypeText}
	urgent := todo.Column{ID: 2, Name: "Urgent", Type: todo.TypeCheckbox}
	done := todo.Column{ID: 3, Name: "done", Type: todo.TypeCheckbox}
	for name, tc := range map[string]struct {
		cols []todo.Column
		want todo.Check
	}{
		"none":                 {nil, todo.Check{}},
		"no checkbox":          {[]todo.Column{text}, todo.Check{}},
		"first checkbox":       {[]todo.Column{text, urgent}, todo.Check{Column: 2}},
		"Done ignoring case":   {[]todo.Column{text, urgent, done}, todo.Check{Column: 3}},
		"only a Checkbox Done": {[]todo.Column{text}, todo.Check{}},
	} {
		if got := todo.DefaultCheck(tc.cols); got != tc.want {
			t.Errorf("%s: DefaultCheck = %+v, want %+v", name, got, tc.want)
		}
	}
}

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
