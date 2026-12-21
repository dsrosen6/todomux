package todotest

import (
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
)

// testControlCharacters covers what the service does with control
// characters, which a client would otherwise write to a terminal as they
// are: in what is shown on one line escape sequences go and each run of the
// others becomes a space, and text of several lines keeps its line breaks
// and tabs and loses the rest.
func testControlCharacters(t *testing.T, newService func(t *testing.T) todo.Service) {
	const (
		raw  = " a\x1b[41mb\r\nc\td\x07 "
		line = "ab c d" // trimmed, as names and titles are
		kept = " ab c d  "
	)
	t.Run("Names", func(t *testing.T) {
		svc := newService(t)
		c, err := svc.CreateCollection(t.Context(), raw)
		if err != nil || c.Name != line {
			t.Fatalf("CreateCollection = %q, %v; want %q", c.Name, err, line)
		}
		if c, err = svc.RenameCollection(t.Context(), c.ID, "x\ny"); err != nil || c.Name != "x y" {
			t.Errorf("RenameCollection = %q, %v; want %q", c.Name, err, "x y")
		}
		if c, err = svc.RenameBuiltIn(t.Context(), c.ID, todo.TitleColumnID, "Ta\x07sk"); err != nil || c.TitleName != "Ta sk" {
			t.Errorf("RenameBuiltIn = %q, %v; want %q", c.TitleName, err, "Ta sk")
		}
		col, err := svc.AddColumn(t.Context(), todo.Column{CollectionID: c.ID, Name: raw, Type: todo.TypeSelect, Options: []todo.Option{{Label: raw}}})
		if err != nil || col.Name != line || col.Options[0].Label != line {
			t.Errorf("AddColumn = %+v, %v; want the name and the option %q", col, err, line)
		}
		st, err := svc.AddColumn(t.Context(), todo.Column{CollectionID: c.ID, Name: "Status", Type: todo.TypeStatus,
			Categories: []todo.Category{{Name: raw, Statuses: []todo.Option{{Label: raw}}}}})
		if err != nil || st.Categories[0].Name != line || st.Categories[0].Statuses[0].Label != line {
			t.Errorf("AddColumn = %+v, %v; want the category and the status %q", st, err, line)
		}
		v, err := svc.SaveView(t.Context(), todo.View{Name: raw, Type: todo.ViewNumber, Collection: c.ID,
			Number: todo.NumberSettings{Title: raw, Prefix: raw, Suffix: raw},
			Filter: todo.Filter{Conditions: []todo.Condition{
				{Column: todo.TitleColumnID, Op: todo.OpContains, Text: raw},
				{Group: &todo.Filter{Conditions: []todo.Condition{{Column: col.ID, Op: todo.OpAnyOf, Labels: []string{"a\x1b[41mb\r\nc\td\x07"}}}}},
			}}})
		if err != nil {
			t.Fatal(err)
		}
		// A number's prefix and suffix and a filter's text keep their spaces.
		if v.Name != line || v.Number.Title != kept || v.Number.Prefix != kept || v.Number.Suffix != kept {
			t.Errorf("SaveView = %q, %+v; want the name %q and the rest %q", v.Name, v.Number, line, kept)
		}
		if got := v.Filter.Conditions[0].Text; got != kept {
			t.Errorf("the filter's text = %q, want %q", got, kept)
		}
		if got := v.Filter.Conditions[1].Group.Conditions[0].Labels[0]; got != line {
			t.Errorf("the filter's label = %q, want %q", got, line)
		}
		cv, err := svc.SaveCanvas(t.Context(), todo.Canvas{Name: raw, Root: todo.WidgetNode{ViewID: v.ID, TitleOverride: raw}})
		if err != nil || cv.Name != line || cv.Root.(todo.WidgetNode).TitleOverride != kept {
			t.Errorf("SaveCanvas = %+v, %v; want the name %q and the title %q", cv, err, line, kept)
		}
	})

	t.Run("Tasks", func(t *testing.T) {
		svc := newService(t)
		c := mustCreateCollection(t, svc, "Home")
		notes, err := svc.AddColumn(t.Context(), todo.Column{CollectionID: c.ID, Name: "Where", Type: todo.TypeText})
		if err != nil {
			t.Fatal(err)
		}
		const (
			text  = " one\r\ntwo\x1b[41m\tthree\rfour\x07 "
			lines = " one\ntwo\tthree\nfour "
		)
		task, err := svc.CreateTask(t.Context(), todo.Task{CollectionID: c.ID, Title: raw, Body: text,
			Values: map[todo.ColumnID]todo.Value{notes.ID: todo.Text(text)}}, todo.QueryOptions{})
		if err != nil || task.Title != line || task.Body != lines || task.Values[notes.ID] != todo.Text(lines) {
			t.Fatalf("CreateTask = %+v, %v; want the title %q, and the body and the text %q", task, err, line, lines)
		}
		task, err = svc.UpdateTask(t.Context(), task.ID, todo.TaskPatch{Title: new("x\x07y"), Body: new("b\x07\n"),
			Set: map[todo.ColumnID]todo.Value{notes.ID: todo.Text("t\x00")}}, todo.QueryOptions{})
		if err != nil || task.Title != "x y" || task.Body != "b\n" || task.Values[notes.ID] != todo.Text("t") {
			t.Errorf("UpdateTask = %+v, %v; want %q, %q and %q", task, err, "x y", "b\n", "t")
		}
		// Nothing but control characters is nothing.
		if _, err := svc.CreateTask(t.Context(), todo.Task{CollectionID: c.ID, Title: "\x1b\n"}, todo.QueryOptions{}); err == nil {
			t.Error("CreateTask took a title of control characters only")
		}
		if task, err = svc.UpdateTask(t.Context(), task.ID, todo.TaskPatch{Set: map[todo.ColumnID]todo.Value{notes.ID: todo.Text("\x1b")}}, todo.QueryOptions{}); err != nil || task.Values[notes.ID] != nil {
			t.Errorf("UpdateTask = %+v, %v; want the text emptied", task, err)
		}
		if c, err = svc.SetBodyDefault(t.Context(), c.ID, text); err != nil || c.BodyDefault != lines {
			t.Errorf("SetBodyDefault = %q, %v; want %q", c.BodyDefault, err, lines)
		}
		if c, err = svc.SetDefault(t.Context(), notes.ID, todo.Default{Value: todo.Text(text)}); err != nil {
			t.Fatal(err)
		}
		if d := c.Defaults[notes.ID]; d.Value != todo.Text(lines) {
			t.Errorf("SetDefault = %+v, want %q", d, lines)
		}
	})
}
