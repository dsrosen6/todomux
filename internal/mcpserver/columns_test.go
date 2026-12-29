package mcpserver_test

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
)

// collectionNow returns a collection as list_collections gives it.
func (a *assistant) collectionNow(name string) object {
	a.t.Helper()
	for _, c := range list(a.ask("list_collections", nil), "collections") {
		if c["name"] == name {
			return c
		}
	}
	a.t.Fatalf("there is no collection %q", name)
	return nil
}

func columnNames(c object) []string {
	var out []string
	for _, c := range list(c, "columns") {
		out = append(out, c["name"].(string))
	}
	return out
}

// columnNow returns a collection's column as list_collections gives it.
func (a *assistant) columnNow(collection, name string) object {
	a.t.Helper()
	for _, c := range list(a.collectionNow(collection), "columns") {
		if c["name"] == name {
			return c
		}
	}
	a.t.Fatalf("there is no column %q in %s", name, collection)
	return nil
}

func TestCreateCollection(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		status := object{"name": "Status", "type": "status", "default": "To read", "categories": []object{
			{"name": "Not started", "statuses": []string{"To read"}}, {"name": "Complete", "statuses": []string{"Read", "Given up"}}},
			"colors": object{"To read": "pink", "Read": "none", "Given up": "green"}}
		columns := []object{
			{"name": "Author", "type": "text"}, status,
			{"name": "Rating", "type": "select", "options": []string{"★", "★★"}, "colors": object{"★": "gray", "★★": "yellow"}},
			{"name": "Started", "type": "date", "default": "next week"},
			{"name": "Back by", "type": "date", "has_time": true, "overdue": true, "default": "2026-12-20T14:30"},
			{"name": "Pages", "type": "number", "default": 200},
			{"name": "Shelves", "type": "multi_select", "options": []string{"Work", "Home"}, "default": []string{"Home"}, "colors": object{"Work": "none", "Home": "none"}},
		}
		r := a.ask("create_collection", object{"name": " Reading ", "columns": columns,
			"built_in_columns": object{"title": "Book", "body": "Review"}, "default_body": "Why I picked it:"})
		want := object{"name": "Reading", "tasks": 0, "columns": columns, "default_body": "Why I picked it:", "done_when": nil,
			"built_in_columns": object{"title": "Book", "body": "Review", "created": "Created", "updated": "Updated"}}
		wantJSON(t, "Reading", r["collection"], want)
		wantJSON(t, "Reading, listed", a.collectionNow("Reading"), want)
		if r["failed"] != nil || !strings.Contains(r["note"].(string), `with edit_collection, such as "done_when":{"column":"Status","category":"Complete"}`) {
			t.Errorf("create_collection = %v", r)
		}
		if n := len(must(a.svc.ListTrash(t.Context()))(t)); n != 0 {
			t.Errorf("%d in the Trash, want no Done column", n)
		}

		// What is listed can be sent back.
		listed := a.collectionNow("Reading")
		a.ask("create_collection", object{"name": "Copy", "columns": listed["columns"], "built_in_columns": listed["built_in_columns"], "default_body": listed["default_body"]})
		listed["name"] = "Copy"
		wantJSON(t, "Copy", a.collectionNow("Copy"), listed)

		// The Done checkbox.
		for i, tt := range []struct {
			args object
			want []string
		}{
			{object{}, []string{"Done"}},
			{object{"done_checkbox": false}, nil},
			{object{"columns": []object{{"name": "Paid", "type": "checkbox"}}}, []string{"Done", "Paid"}},
			{object{"columns": []object{{"name": "Status", "type": "status"}}}, []string{"Status"}},
			{object{"columns": []object{{"name": "Status", "type": "status"}}, "done_checkbox": true}, []string{"Done", "Status"}},
			{object{"columns": []object{{"name": "Due", "type": "date"}, {"name": "done", "type": "checkbox", "default": true}, {"name": "Status", "type": "status"}}}, []string{"Done", "Due", "Status"}},
			{object{"columns": []object{{"name": "Done", "type": "date"}}}, []string{"Done"}},
		} {
			name := fmt.Sprint("List ", i)
			tt.args["name"] = name
			a.ask("create_collection", tt.args)
			if got := columnNames(a.collectionNow(name)); !slices.Equal(got, tt.want) {
				t.Errorf("create_collection(%v) has columns %q, want %q", tt.args, got, tt.want)
			}
		}
		if got := a.columnNow("List 5", "Done"); got["default"] != true {
			t.Errorf("Done = %v, want the default it was given", got)
		}
		if got := a.columnNow("List 6", "Done"); got["type"] != "date" {
			t.Errorf("Done = %v, want the date asked for", got)
		}

		// Mistakes make nothing, and are all told.
		a.fails("create_collection", object{"name": "reading"}, `"Reading" already exists`)
		a.fails("create_collection", object{"name": "Bad", "columns": []object{
			{"name": "Title", "type": "text"}, {"name": "Stage", "type": "status", "options": []string{"New"}},
			{"name": "Size", "type": "text", "options": []string{"S"}}, {"name": "A", "type": "select", "options": []string{"x"}, "default": "y"},
			{"name": "B", "type": "number", "has_time": true}, {"name": "C", "type": "date", "default": "friday 2pm"},
			{"name": "D", "type": "text", "categories": []object{{"name": "x", "statuses": []string{}}}}, {"name": "E", "type": "text"}, {"name": "e", "type": "text"},
		}}, `"Title" is built in`, `"Stage": a status column's statuses go in categories`, `"Size": only a select`, `no option in A called "y"`,
			`"B": only a date column`, `"C": a default counted from the day`, `"D": only a status column`, `"e" is given twice`, "Nothing was created")
		a.fails("create_collection", object{"name": "Bad", "done_checkbox": true, "columns": []object{{"name": "Done", "type": "date"}}}, "another called", "Nothing was created")
		a.fails("create_collection", object{"name": "Bad", "columns": []object{{"name": "X", "type": "relation"}}}, "enum")
		if n := len(list(a.ask("list_collections", nil), "collections")); n != 9 {
			t.Errorf("%d collections, want 9 and none called Bad", n)
		}

		// What only the service finds wrong leaves the rest done.
		r = a.ask("create_collection", object{"name": "Half", "columns": []object{
			{"name": "Size", "type": "select", "options": []string{"S", "s"}}, {"name": "Due", "type": "date"}}})
		if f := list(r, "failed"); len(f) != 1 || f[0]["item"] != `column "Size"` || !strings.Contains(r["note"].(string), "don't create it again") {
			t.Errorf("create_collection = %v, want only Size to fail", r)
		}
		if got := columnNames(r["collection"].(object)); !slices.Equal(got, []string{"Done", "Due"}) {
			t.Errorf("columns = %q", got)
		}
	})
}

func TestEditCollection(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		newWork(t, a.svc)
		before := a.collectionNow("Work")
		r := a.ask("edit_collection", object{"collection": "work", "name": "Jobs", "built_in_columns": object{"title": "Job", "created": "Added"}, "default_body": "Steps:\n"})
		before["name"], before["default_body"] = "Jobs", "Steps:\n"
		before["built_in_columns"] = object{"title": "Job", "body": "Notes", "created": "Added", "updated": "Updated"}
		wantJSON(t, "Jobs", r["collection"], before)
		wantJSON(t, "Jobs, listed", a.collectionNow("Jobs"), before)
		r = a.ask("edit_collection", object{"collection": "Jobs", "default_body": nil, "built_in_columns": object{"body": "client"}})
		if r["collection"].(object)["default_body"] != nil || len(list(r, "failed")) != 1 {
			t.Errorf("edit_collection = %v, want no default body, and the name that is taken to fail", r)
		}
		a.fails("edit_collection", object{"collection": "Jobs"}, "nothing to change")
		a.fails("edit_collection", object{"collection": "Work", "name": "x"}, "no collection called", `"Jobs"`)
		a.fails("edit_collection", object{"collection": "Jobs", "default_body": 3}, "default_body", "string")
	})
}

func TestDeleteCollections(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		ctx := t.Context()
		w := newWork(t, a.svc)
		v := must(a.svc.SaveView(ctx, todo.View{Name: "All", Type: todo.ViewTable, Collection: w.ID}))(t)
		must(a.svc.SaveCanvas(ctx, todo.Canvas{Name: "Desk", Root: todo.Split{Dir: todo.LeftRight, Ratio: 0.5, A: todo.WidgetNode{ViewID: v.ID}, B: todo.WidgetNode{ViewID: v.ID}}}))(t)
		r := a.ask("delete_collections", object{"collections": []string{"work", "Nope"}})
		wantJSON(t, "moved", r["moved_to_trash"], []object{{"kind": "collection", "id": w.ID, "name": "Work", "deleted": "2026-12-15T10:00", "days_left": 30, "tasks": 3, "views": 1, "widgets_emptied": 2}})
		if len(list(r, "failed")) != 1 {
			t.Errorf("delete_collections = %v, want Nope to fail", r)
		}
		a.ask("restore_from_trash", object{"items": []object{trash("collection", w.ID)}})
		if got := a.collectionNow("Work"); got["tasks"] != 3.0 {
			t.Errorf("restored = %v", got)
		}
	})
}

func TestAddColumns(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		must(a.svc.CreateCollection(t.Context(), "Home"))(t)
		r := a.ask("add_columns", object{"collection": "home", "columns": []object{
			{"name": "Due", "type": "date", "default": " In 3 Days"}, {"name": "done", "type": "text"}, {"name": "Notes", "type": "text"},
			{"name": "Size", "type": "select", "options": []string{"S", "L"}, "default": "l"}}})
		wantJSON(t, "added", r["added"], []object{{"name": "Due", "type": "date", "default": "in 3 days"}, {"name": "Size", "type": "select", "options": []string{"S", "L"}, "default": "L", "colors": object{"S": "blue", "L": "green"}}})
		if f := list(r, "failed"); len(f) != 2 || !strings.Contains(f[1]["error"].(string), "built in") || r["note"] != nil {
			t.Errorf("add_columns = %v", r)
		}
		r = a.ask("add_columns", object{"collection": "Home", "columns": []object{{"name": "Status", "type": "status"}}})
		if note, _ := r["note"].(string); !strings.Contains(note, `checkbox "Done"`) {
			t.Errorf("add_columns = %v, want a note about having both", r)
		}
		if got := len(a.columnNow("Home", "Status")["categories"].([]any)); got != 3 {
			t.Errorf("%d categories, want the usual 3", got)
		}
	})
}

func TestEditColumns(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		w := newWork(t, a.svc)
		before := get(t, a.svc, w.proposal.ID)
		a.ask("edit_columns", object{"collection": "Work", "columns": []object{{"column": "Size", "default": "Small"}}})
		r := a.ask("edit_columns", object{"collection": "Work", "columns": []object{
			{"column": "due", "name": "Deadline", "default": "Tomorrow"}, {"column": "Meeting", "default": "dec 20 2pm"},
			{"column": "Tags", "default": []string{"Errand"}}, {"column": "Est", "default": 0}, {"column": "Size", "default": nil},
			{"column": "Status", "name": "State"}, {"column": "Client"}, {"column": "Title", "name": "Job"}, {"column": "Client", "name": "Est"},
			{"column": "Tags", "name": "Labels", "default": "Nope"}, {"column": "Done", "default": false},
		}})
		failed := list(r, "failed")
		if len(failed) != 4 {
			t.Fatalf("failed = %v, want 4", failed)
		}
		for i, want := range []string{"nothing to change", "edit_collection renames it", `"Est" already exists`, `no option in Tags called "Nope"`} {
			if !strings.Contains(failed[i]["error"].(string), want) {
				t.Errorf("failed[%d] = %v, want it to say %s", i, failed[i], want)
			}
		}
		for name, want := range map[string]any{"Deadline": "tomorrow", "Meeting": "2026-12-20T14:00", "Tags": []any{"Errand"}, "Est": 0.0, "Size": nil, "State": nil, "Done": nil} {
			if got := a.columnNow("Work", name)["default"]; !reflect.DeepEqual(got, want) {
				t.Errorf("default of %s = %v, want %v", name, got, want)
			}
		}
		if got := len(a.columnNow("Work", "State")["categories"].([]any)); got != 3 {
			t.Errorf("a renamed status column has %d categories, want its 3", got)
		}
		if got := get(t, a.svc, w.proposal.ID); !reflect.DeepEqual(got, before) {
			t.Errorf("task = %+v, want it as it was: %+v", got, before)
		}
	})
}

func TestOverdueColumns(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		newWork(t, a.svc)
		edit := func(e object) object { return object{"collection": "Work", "columns": []object{e}} }
		if got := a.columnNow("Work", "Due")["overdue"]; got != nil {
			t.Errorf("overdue = %v before it is set, want none", got)
		}
		a.ask("edit_columns", edit(object{"column": "Due", "overdue": true}))
		if got := a.columnNow("Work", "Due")["overdue"]; got != true {
			t.Errorf("overdue = %v, want true", got)
		}
		// A new name alone leaves it, and both can change at once.
		a.ask("edit_columns", edit(object{"column": "Due", "name": "Deadline"}))
		if got := a.columnNow("Work", "Deadline")["overdue"]; got != true {
			t.Errorf("overdue = %v after a rename, want true", got)
		}
		a.ask("edit_columns", edit(object{"column": "Deadline", "name": "Due", "overdue": false}))
		if got := a.columnNow("Work", "Due")["overdue"]; got != nil {
			t.Errorf("overdue = %v once off, want none", got)
		}

		a.ask("add_columns", object{"collection": "Work", "columns": []object{{"name": "Back by", "type": "date", "overdue": true}}})
		if got := a.columnNow("Work", "Back by")["overdue"]; got != true {
			t.Errorf("overdue of an added column = %v, want true", got)
		}
		a.fails("edit_columns", edit(object{"column": "Client", "overdue": true}), "only a date column has overdue dates")
		a.fails("add_columns", object{"collection": "Work", "columns": []object{{"name": "X", "type": "text", "overdue": true}}}, "only a date column has overdue dates")
	})
}

func TestEditOptions(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		w := newWork(t, a.svc)
		v := must(a.svc.SaveView(t.Context(), todo.View{Name: "Doing", Type: todo.ViewTable, Collection: w.ID, Filter: todo.Filter{
			Conditions: []todo.Condition{{Column: w.status.ID, Op: todo.OpAnyOf, Labels: []string{"Doing"}}}}}))(t)
		r := a.ask("edit_options", object{"collection": "Work", "column": "Status", "changes": []object{
			{"action": "add", "option": "Blocked", "to_category": "in progress"},
			{"action": "add", "option": "Review", "before": "Blocked"},
			{"action": "rename", "option": "doing", "new_name": "Working"},
			{"action": "move", "option": "Cancelled", "before": "Done"},
			{"action": "add", "category": "Paused", "before": "Complete"},
			{"action": "move", "option": "Blocked", "to_category": "Paused"},
			{"action": "rename", "category": "Complete", "new_name": "Finished"},
			{"action": "move", "category": "Not started"},
			{"action": "color", "option": "to do", "color": "purple"},
		}})
		want := object{"name": "Status", "type": "status", "categories": []object{
			{"name": "In progress", "statuses": []string{"Working", "Review"}}, {"name": "Paused", "statuses": []string{"Blocked"}},
			{"name": "Finished", "statuses": []string{"Cancelled", "Done"}}, {"name": "Not started", "statuses": []string{"To do"}}},
			"colors": object{"Working": "blue", "Review": "blue", "Blocked": "orange", "Cancelled": "red", "Done": "green", "To do": "purple"}}
		wantJSON(t, "changed", r["changed"], []object{want})
		wantJSON(t, "Status, listed", a.columnNow("Work", "Status"), want)
		if got := a.ask("read_task", object{"id": w.proposal.ID})["values"].(object)["Status"]; got != "Working" {
			t.Errorf("the task's status = %v, want it renamed", got)
		}
		if got := must(a.svc.GetView(t.Context(), v.ID))(t).Filter.Conditions[0].Labels; !slices.Equal(got, []string{"Working"}) {
			t.Errorf("the view filters by %q, want the new name", got)
		}

		a.ask("edit_options", object{"collection": "Work", "column": "Tags", "changes": []object{
			{"action": "add", "option": "Call", "before": "Deep work"}, {"action": "move", "option": "Deep work"}, {"action": "rename", "option": "Errand", "new_name": "errand"}}})
		wantJSON(t, "Tags", a.columnNow("Work", "Tags")["options"], []string{"Call", "errand", "Deep work"})
		if got := a.ask("read_task", object{"id": w.proposal.ID})["values"].(object)["Tags"]; len(got.([]any)) != 2 {
			t.Errorf("the task's tags = %v, want both", got)
		}

		a.ask("edit_options", object{"collection": "Work", "column": "Tags", "changes": []object{
			{"action": "color", "option": "Errand", "color": "none"}, {"action": "add", "option": "Home", "color": "red"}, {"action": "add", "option": "Plain", "color": "none"}}})
		wantJSON(t, "Tags' colors", a.columnNow("Work", "Tags")["colors"], object{"Call": "orange", "errand": "none", "Deep work": "blue", "Home": "red", "Plain": "none"})

		for _, tt := range []struct {
			column string
			change object
			want   string
		}{
			{"Status", object{"action": "add", "option": "New"}, `with to_category, one of "In progress"`},
			{"Status", object{"action": "add", "option": "done", "to_category": "Paused"}, "called that already"},
			{"Status", object{"action": "add", "category": "paused"}, "called that already"},
			{"Status", object{"action": "add", "option": "X", "to_category": "Nope"}, `no category in Status called "Nope"`},
			{"Status", object{"action": "move", "option": "Nope"}, `no status in Status called "Nope"`},
			{"Status", object{"action": "move", "option": "Done", "to_category": "Paused", "before": "To do"}, `isn't in category "Paused"`},
			{"Status", object{"action": "move", "option": "Done", "category": "Paused"}, "either an option"},
			{"Status", object{"action": "move", "category": "Paused", "to_category": "Finished"}, "use before"},
			{"Status", object{"action": "move", "option": "Done", "before": "done"}, "can't go before itself"},
			{"Status", object{"action": "move", "category": "Paused", "before": "Paused"}, "can't go before itself"},
			{"Status", object{"action": "rename", "option": "Done"}, "needs it"},
			{"Status", object{"action": "color", "option": "Done"}, "needs a color"},
			{"Status", object{"action": "color", "category": "Paused", "color": "red"}, "not categories"},
			{"Status", object{"action": "add", "category": "New", "color": "red"}, "not categories"},
			{"Status", object{"action": "color", "option": "Done", "color": "red", "before": "Cancelled"}, "doesn't move"},
			{"Status", object{"action": "move", "option": "Done", "color": "red"}, "another change"},
			{"Status", object{"action": "color", "option": "Done", "color": "teal"}, "enum"},
			{"Status", object{"action": "rename", "option": "Done", "new_name": "X", "before": "Cancelled"}, "doesn't move"},
			{"Status", object{"action": "rename", "option": "Done", "new_name": "working"}, "listed twice"},
			{"Size", object{"action": "add", "option": "M", "to_category": "x"}, "only a status column"},
			{"Size", object{"action": "delete", "option": "Small"}, "enum"},
			{"Client", object{"action": "add", "option": "M"}, "has no options"},
			{"Notes", object{"action": "add", "option": "M"}, "built in"},
		} {
			a.fails("edit_options", object{"collection": "Work", "column": tt.column, "changes": []object{tt.change}}, tt.want)
		}
		// Together or not at all.
		a.fails("edit_options", object{"collection": "Work", "column": "Size", "changes": []object{{"action": "add", "option": "Huge"}, {"action": "move", "option": "Nope"}}}, "change 2", "Nothing was changed")
		wantJSON(t, "Size", a.columnNow("Work", "Size")["options"], []string{"Small", "Large"})
	})
}

// TestColumnColors gives new columns colors: those left out get theirs, a
// status column's usual categories can have others, and names are found as
// they are everywhere.
func TestColumnColors(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		newWork(t, a.svc)
		add := func(c object) object { return object{"collection": "Work", "columns": []object{c}} }
		a.ask("add_columns", add(object{"name": "State", "type": "status", "colors": object{"doing": "purple"}}))
		wantJSON(t, "State's colors", a.columnNow("Work", "State")["colors"], object{"To do": "gray", "Doing": "purple", "Done": "green", "Cancelled": "red"})
		a.ask("add_columns", add(object{"name": "Area", "type": "select", "options": []string{"A", "B", "C"}, "colors": object{"B": "blue"}}))
		wantJSON(t, "Area's colors", a.columnNow("Work", "Area")["colors"], object{"A": "green", "B": "blue", "C": "orange"})

		for _, tt := range []struct {
			column object
			want   string
		}{
			{object{"name": "X", "type": "select", "options": []string{"A"}, "colors": object{"B": "blue"}}, `no option in X called "B"`},
			{object{"name": "X", "type": "select", "options": []string{"A"}, "colors": object{"A": "blue", "a": "red"}}, "the same option"},
			{object{"name": "X", "type": "select", "options": []string{"A"}, "colors": object{"A": "#FF0000"}}, "enum"},
			{object{"name": "X", "type": "text", "colors": object{"A": "red"}}, "only a select, multi_select or status column"},
		} {
			a.fails("add_columns", add(tt.column), tt.want)
		}
	})
}

// TestColorsKeepDoneWhen gives colors to a status column's usual categories,
// which still marks the collection's tasks done.
func TestColorsKeepDoneWhen(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		status := object{"name": "Status", "type": "status", "colors": object{"Doing": "orange"}}
		complete := object{"column": "Status", "category": "Complete"}
		colors := object{"To do": "gray", "Doing": "orange", "Done": "green", "Cancelled": "red"}
		check := func(name string) {
			t.Helper()
			wantJSON(t, name+"'s done_when", a.collectionNow(name)["done_when"], complete)
			wantJSON(t, name+"'s colors", a.columnNow(name, "Status")["colors"], colors)
		}
		a.ask("create_collection", object{"name": "New", "columns": []object{status}})
		check("New")

		a.ask("create_collection", object{"name": "Added", "done_checkbox": false})
		a.ask("add_columns", object{"collection": "Added", "columns": []object{status}})
		check("Added")

		a.ask("create_collection", object{"name": "Retyped", "done_checkbox": false, "columns": []object{{"name": "Status", "type": "text"}}})
		retype := object{"collection": "Retyped", "column": "Status", "type": "status", "colors": object{"Doing": "orange"}}
		retype["code"] = a.ask("change_column_type", retype)["code"]
		a.ask("change_column_type", retype)
		check("Retyped")
	})
}

func TestChangeColumnType(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		ctx := t.Context()
		w := newWork(t, a.svc)
		const tool = "change_column_type"
		must(a.svc.SaveView(ctx, todo.View{Name: "By size", Type: todo.ViewTable, Collection: w.ID, Sorts: []todo.Sort{{Column: w.size.ID}}}))(t)
		must(a.svc.SaveView(ctx, todo.View{Name: "All", Type: todo.ViewTable, Collection: w.ID, Columns: []todo.ColumnEntry{{Column: w.size.ID}}, Pin: w.size.ID}))(t)
		must(a.svc.SetDefault(ctx, w.size.ID, todo.Default{Value: todo.Select(w.size.Options[0].ID)}))(t)
		args := func(column, typ string, more ...any) object {
			o := object{"collection": "Work", "column": column, "type": typ}
			for i := 0; i < len(more); i += 2 {
				o[more[i].(string)] = more[i+1]
			}
			return o
		}
		r := a.ask(tool, args("Size", "multi_select", "options", []string{"S", "M"}))
		code := r["code"]
		delete(r, "code")
		delete(r, "next")
		wantJSON(t, "first step", r, object{"would": `change column "Size" of Work from Select to Multi-select: this deletes its value from 1 task`,
			"tasks_losing_something": 1, "tasks_in_collection": 3, "default_lost": "Small", "views_losing_a_filter_sort_or_done_when": []string{"By size"}})
		if a.columnNow("Work", "Size")["type"] != "select" {
			t.Fatal("the first step changed the type")
		}
		// Not for another type or other options, nor once something changed.
		a.fails(tool, args("Size", "text", "code", code), "something else")
		again := func() any {
			t.Helper()
			return a.ask(tool, args("Size", "multi_select", "options", []string{"S", "M"}))["code"]
		}
		a.fails(tool, args("Size", "multi_select", "options", []string{"S"}, "code", again()), "something else")
		code = again()
		a.ask("edit_tasks", object{"tasks": []object{{"id": w.call.ID, "values": object{"Size": "Large"}}}})
		a.fails(tool, args("Size", "multi_select", "options", []string{"S", "M"}, "code", code), "changed since")
		code = again()
		a.ask("edit_options", object{"collection": "Work", "column": "Size", "changes": []object{{"action": "add", "option": "Huge"}}})
		a.fails(tool, args("Size", "multi_select", "options", []string{"S", "M"}, "code", code), "changed since")
		r = a.ask(tool, args("Size", "multi_select", "options", []string{"S", "M"}, "code", again()))
		want := object{"name": "Size", "type": "multi_select", "options": []string{"S", "M"}, "colors": object{"S": "blue", "M": "green"}}
		wantJSON(t, "changed", r["changed"], []object{want})
		wantJSON(t, "Size, listed", a.columnNow("Work", "Size"), want)

		// With no values it asks all the same, as the app does.
		if r := a.ask(tool, args("Size", "number")); r["tasks_losing_something"] != 0.0 || r["code"] == nil || !strings.Contains(r["would"].(string), "no task has a value in it") {
			t.Errorf("retyping an empty column = %v", r)
		}

		// The time of day: off with a code while a date has one, then at once.
		a.ask("edit_columns", object{"collection": "Work", "columns": []object{{"column": "Meeting", "default": "2026-12-20T14:30"}}})
		r = a.ask(tool, args("Meeting", "date", "has_time", false))
		if r["tasks_losing_something"] != 1.0 || r["default_lost"] != "2026-12-20T14:30" || !strings.Contains(r["would"].(string), "the dates of 1 task lose their time") {
			t.Errorf("time off, first step = %v", r)
		}
		if got := get(t, a.svc, w.proposal.ID).Values[w.meeting.ID]; !reflect.DeepEqual(got, todo.NewDateTime(2026, 12, 16, 14, 30)) {
			t.Errorf("the first step left %v", got)
		}
		r = a.ask(tool, args("Meeting", "date", "has_time", false, "code", r["code"]))
		wantJSON(t, "time off", r["changed"], []object{{"name": "Meeting", "type": "date", "default": "2026-12-20"}})
		if got := get(t, a.svc, w.proposal.ID).Values[w.meeting.ID]; !reflect.DeepEqual(got, todo.NewDate(2026, 12, 16)) {
			t.Errorf("the date is %v, want it without its time", got)
		}
		a.ask(tool, args("Meeting", "date", "has_time", true))
		if a.columnNow("Work", "Meeting")["has_time"] != true {
			t.Error("the time of day isn't on")
		}
		if r := a.ask(tool, args("Meeting", "date", "has_time", false)); r["changed"] == nil || a.columnNow("Work", "Meeting")["has_time"] != nil {
			t.Errorf("time off with no times = %v, want it done at once", r)
		}

		a.fails(tool, args("Meeting", "date"), "nothing would change")
		a.fails(tool, args("Tags", "multi_select", "options", []string{"x"}), "use edit_options")
		a.fails(tool, args("Title", "number"), "built in")
		a.fails(tool, args("Due", "text", "has_time", true), "only a date column")
	})
}

func TestDeleteColumns(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		w := newWork(t, a.svc)
		must(a.svc.SaveView(t.Context(), todo.View{Name: "Soon", Type: todo.ViewTable, Collection: w.ID, Sorts: []todo.Sort{{Column: w.due.ID}}}))(t)
		r := a.ask("delete_columns", object{"collection": "Work", "columns": []string{"due", "Notes", "Nope"}})
		wantJSON(t, "moved", r["moved_to_trash"], []object{{"kind": "column", "id": w.due.ID, "name": "Due", "collection": "Work",
			"deleted": "2026-12-15T10:00", "days_left": 30, "tasks": 2, "views_losing_a_filter_sort_or_done_when": []string{"Soon"}}})
		if f := list(r, "failed"); len(f) != 2 || !strings.Contains(f[0]["error"].(string), "built in") {
			t.Errorf("failed = %v", f)
		}
		a.ask("restore_from_trash", object{"items": []object{trash("column", w.due.ID)}})
		if got := get(t, a.svc, w.proposal.ID); !reflect.DeepEqual(got.Values, w.proposal.Values) {
			t.Errorf("restored: %v, want %v", got.Values, w.proposal.Values)
		}
	})
}

func TestDeleteOptions(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		ctx := t.Context()
		w := newWork(t, a.svc)
		const tool = "delete_options"
		must(a.svc.SaveView(ctx, todo.View{Name: "Open", Type: todo.ViewTable, Collection: w.ID, Filter: todo.Filter{
			Conditions: []todo.Condition{{Column: w.status.ID, Op: todo.OpAnyOf, Labels: []string{"doing", "To do"}}}}}))(t)
		must(a.svc.SaveView(ctx, todo.View{Name: "Active", Type: todo.ViewTable, Collection: w.ID, Filter: todo.Filter{
			Conditions: []todo.Condition{{Column: w.status.ID, Op: todo.OpInCategory, Labels: []string{"In progress"}}}}}))(t)
		must(a.svc.SaveView(ctx, todo.View{Name: "Finished", Type: todo.ViewTable, Collection: w.ID,
			Check: todo.Check{Column: w.status.ID, Category: w.status.Categories[2].ID}}))(t)
		a.ask("edit_columns", object{"collection": "Work", "columns": []object{{"column": "Status", "default": "Doing"}}})
		a.ask("edit_tasks", object{"tasks": []object{{"id": w.call.ID, "values": object{"Status": "To do"}}}})

		args := object{"collection": "Work", "column": "Status", "options": []string{"to do"}, "categories": []string{"In progress"}}
		r := a.ask(tool, args)
		code := r["code"]
		delete(r, "code")
		delete(r, "next")
		wantJSON(t, "first step", r, object{
			"would":                  `delete from column "Status" of Work the category "In progress" with its statuses, status "To do", which is taken from 2 tasks`,
			"tasks_losing_something": 2, "tasks_in_collection": 3, "tasks_by_option": object{"To do": 1, "Doing": 1}, "default_lost": "Doing",
			"views_losing_a_filter_sort_or_done_when": []string{"Open", "Active"}})
		// Named otherwise, they are the same.
		args = object{"collection": "work", "column": "status", "options": []string{"Doing", "To do", "To do"}, "categories": []string{"in progress"}, "code": code}
		r = a.ask(tool, args)
		want := object{"name": "Status", "type": "status", "categories": []object{{"name": "Not started", "statuses": []string{}}, {"name": "Complete", "statuses": []string{"Done", "Cancelled"}}}, "colors": object{"Done": "green", "Cancelled": "red"}}
		wantJSON(t, "changed", r["changed"], []object{want})
		wantJSON(t, "Status, listed", a.columnNow("Work", "Status"), want)
		if _, has := get(t, a.svc, w.proposal.ID).Values[w.status.ID]; has {
			t.Error("the task still has the deleted status")
		}
		a.fails(tool, args, "no status in Status called")

		// Deleting what no task has asks all the same, as the app does.
		r = a.ask(tool, object{"collection": "Work", "column": "Status", "categories": []string{"Complete"}})
		if r["tasks_losing_something"] != 0.0 || r["code"] == nil || !strings.Contains(r["would"].(string), "which no task has") {
			t.Errorf("deleting an unused category = %v", r)
		}
		wantJSON(t, "views", r["views_losing_a_filter_sort_or_done_when"], []string{"Finished"})

		// Counts that changed since.
		tag := object{"collection": "Work", "column": "Tags", "options": []string{"Errand"}}
		tag["code"] = a.ask(tool, tag)["code"]
		a.ask("edit_tasks", object{"tasks": []object{{"id": w.invoice.ID, "values": object{"Tags": []string{"Errand"}}}}})
		a.fails(tool, tag, "changed since")
		delete(tag, "code")
		tag["code"] = a.ask(tool, tag)["code"]
		a.ask(tool, tag)
		if got := get(t, a.svc, w.proposal.ID).Values[w.tags.ID]; !reflect.DeepEqual(got, todo.MultiSelect{w.tags.Options[0].ID}) {
			t.Errorf("tags = %v, want the other one kept", got)
		}

		a.fails(tool, object{"collection": "Work", "column": "Status", "categories": []string{"Not started", "Complete"}}, "at least one category")
		a.fails(tool, object{"collection": "Work", "column": "Status"}, "nothing to delete")
		a.fails(tool, object{"collection": "Work", "column": "Size", "categories": []string{"x"}}, "has no categories")
		a.fails(tool, object{"collection": "Work", "column": "Size", "options": []string{"Small", "Nope"}}, `"Nope"`, "Nothing was deleted")
	})
}

// TestParallelEdits has an assistant change one column in calls that run
// side by side: none may undo another.
func TestParallelEdits(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		newWork(t, a.svc)
		var wg sync.WaitGroup
		for i := range 8 {
			wg.Go(func() {
				if text, isError := a.call("edit_options", object{"collection": "Work", "column": "Size", "changes": []object{{"action": "add", "option": fmt.Sprint("New ", i)}}}); isError {
					t.Error(text)
				}
			})
		}
		wg.Wait()
		if got := len(a.columnNow("Work", "Size")["options"].([]any)); got != 10 {
			t.Errorf("%d options, want all 10", got)
		}
	})
}

// meddling is a service that another client changes just before a column is
// saved, or that loses the reply of the change numbered lose.
type meddling struct {
	todo.Service
	before      func(todo.Column)
	calls, lose int
}

func (m *meddling) UpdateColumn(ctx context.Context, c todo.Column) (todo.Column, error) {
	if m.before != nil {
		m.before(c)
	}
	return m.Service.UpdateColumn(ctx, c)
}

func (m *meddling) AddColumn(ctx context.Context, c todo.Column) (todo.Column, error) {
	if m.calls++; m.calls == m.lose {
		return todo.Column{}, fmt.Errorf("%w (%w)", todo.ErrUnreachable, todo.ErrMaybeSaved)
	}
	return m.Service.AddColumn(ctx, c)
}

func TestColumnChangedElsewhere(t *testing.T) {
	svc := &meddling{Service: localService(t)}
	w := newWork(t, svc)
	a := connect(t, svc, "")
	add := object{"collection": "Work", "column": "Size", "changes": []object{{"action": "add", "option": "Huge"}}}
	theirs := func(opts ...todo.Option) {
		svc.before = func(todo.Column) {
			c := w.size
			c.Options = opts
			must(svc.Service.UpdateColumn(t.Context(), c))(t)
		}
	}
	// They added one: it goes again, which the reply says.
	theirs(append(slices.Clone(w.size.Options), todo.Option{Label: "Tiny"})...)
	r := list(a.ask("edit_options", add), "changed")
	if w, _ := r[0]["warning"].(string); !strings.Contains(w, "added there is gone") {
		t.Errorf("edit_options = %v, want a warning", r)
	}
	// They deleted one: nothing is saved.
	theirs(w.size.Options[0])
	a.fails("edit_options", object{"collection": "Work", "column": "Size", "changes": []object{{"action": "move", "option": "Small"}}}, "from somewhere else", "nothing was changed")
	svc.before = nil
	wantJSON(t, "Size", a.columnNow("Work", "Size")["options"], []string{"Small"})
	if r := list(a.ask("edit_options", add), "changed"); r[0]["warning"] != nil {
		t.Errorf("edit_options = %v, want no warning", r)
	}
}

// noDefaults is a service that can't save a column's default.
type noDefaults struct{ todo.Service }

func (noDefaults) SetDefault(context.Context, todo.ColumnID, todo.Default) (todo.Collection, error) {
	return todo.Collection{}, todo.Conflictf("the default can't be saved now")
}

// TestDefaultFailsAfterEdit checks that an edit whose default can't be saved
// says all that was.
func TestDefaultFailsAfterEdit(t *testing.T) {
	svc := noDefaults{localService(t)}
	newWork(t, svc)
	a := connect(t, svc, "")
	for _, tt := range []struct {
		edit object
		want string
	}{
		{object{"column": "Due", "name": "Deadline", "overdue": true}, `it was renamed to "Deadline" and overdue was set, but setting its default failed: the default can't be saved now`},
		{object{"column": "Deadline", "name": "Due"}, `it was renamed to "Due", but setting its default failed`},
		{object{"column": "Due", "overdue": false}, "overdue was set, but setting its default failed"},
	} {
		tt.edit["default"] = "2026-12-20"
		a.fails("edit_columns", object{"collection": "Work", "columns": []object{tt.edit}}, tt.want)
	}
}

func TestLostServerWhileCreating(t *testing.T) {
	svc := &meddling{Service: localService(t), lose: 2}
	a := connect(t, svc, "")
	r := a.ask("create_collection", object{"name": "Trip", "default_body": "x", "columns": []object{
		{"name": "Where", "type": "text"}, {"name": "When", "type": "date"}, {"name": "Cost", "type": "number"}}})
	wantJSON(t, "succeeded", r["succeeded"], []string{`collection "Trip"`, `column "Where"`})
	wantJSON(t, "may_have_been_saved", r["may_have_been_saved"], []string{`column "When"`})
	wantJSON(t, "not_tried", r["not_tried"], []string{`column "Cost"`, "default_body"})
	if svc.calls != 2 {
		t.Errorf("%d columns sent, want 2", svc.calls)
	}
}

// TestChangeToOwnType checks that only a column with options or statuses
// is said to have them.
func TestChangeToOwnType(t *testing.T) {
	a := connect(t, localService(t), "")
	newWork(t, a.svc)
	for column, tt := range map[string]struct {
		typ        string
		hasOptions bool
	}{
		"Client": {"text", false}, "Est": {"number", false}, "Done": {"checkbox", false}, "Due": {"date", false},
		"Size": {"select", true}, "Tags": {"multi_select", true}, "Status": {"status", true},
	} {
		text, isError := a.call("change_column_type", object{"collection": "Work", "column": column, "type": tt.typ})
		if !isError || !strings.Contains(text, "column already") || strings.Contains(text, "edit_options") != tt.hasOptions {
			t.Errorf("%s to its own type: %s, want edit_options named: %t", column, text, tt.hasOptions)
		}
	}
}
