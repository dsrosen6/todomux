package mcpserver_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
)

// viewNow returns a view as list_views gives it.
func (a *assistant) viewNow(name string) object {
	a.t.Helper()
	for _, v := range list(a.ask("list_views", nil), "views") {
		if v["name"] == name {
			return v
		}
	}
	a.t.Fatalf("there is no view %q", name)
	return nil
}

// hiddenSorted returns v with its hidden columns in order of name, for a
// test that isn't about their places.
func hiddenSorted(v object) object {
	v = maps.Clone(v)
	var names []string
	switch hidden := v["hidden_columns"].(type) {
	case []string:
		names = slices.Clone(hidden)
	case []any:
		for _, n := range hidden {
			names = append(names, n.(string))
		}
	default:
		return v
	}
	slices.Sort(names)
	list := []any{}
	for _, n := range names {
		list = append(list, n)
	}
	v["hidden_columns"] = list
	return v
}

// editView makes one edit, which must work, and returns the view with what
// else the reply says of it.
func (a *assistant) editView(name string, edit object) object {
	a.t.Helper()
	edit["view"] = name
	r := a.ask("edit_views", object{"views": []object{edit}})
	return list(r, "edited")[0]
}

// editFails makes one edit, which must fail saying each of want.
func (a *assistant) editFails(name string, edit object, want ...string) {
	a.t.Helper()
	edit["view"] = name
	a.fails("edit_views", object{"views": []object{edit}}, want...)
}

// fullViews are views with every setting, as tools give and take them.
func fullViews() []object {
	return []object{
		{"name": "Week", "type": "table", "collection": "Work",
			"filter": object{"match": "any", "conditions": []object{
				{"column": "Due", "operator": "within", "value": "this week"}, {"column": "Due", "operator": "is", "value": "2026-12-20"},
				{"column": "Client", "operator": "contains", "value": "Acme"}, {"column": "Title", "operator": "not_empty"},
				{"match": "all", "conditions": []object{{"column": "Est", "operator": "ge", "value": 1.5}, {"column": "Status", "operator": "in_category", "value": []string{"Complete"}}}},
			}},
			"sort":      []object{{"column": "Due", "descending": true}, {"column": "Title"}},
			"done_when": object{"column": "Status", "status": "Done"},
			"columns":   []string{"Due", "Created", "Tags", "Client"}, "hidden_columns": []string{"Done", "Est", "Meeting", "Size", "Status", "Notes", "Updated"},
			"widths": object{"Title": 30, "Due": 12, "Est": 5}, "wrap": object{"Title": "full", "Tags": 3, "Notes": 20}, "pinned": "Created"},
		{"name": "Titles", "type": "table", "collection": "Work", "done_when": nil, "columns": []string{},
			"hidden_columns": []string{"Done", "Client", "Est", "Due", "Meeting", "Size", "Tags", "Status", "Notes", "Created", "Updated"}, "pinned": "Title"},
		{"name": "List", "type": "checklist", "collection": "Work", "done_when": object{"column": "Status", "category": "Complete"}, "wrap": object{"Title": 2}},
		{"name": "Plain", "type": "checklist", "collection": "Work", "done_when": nil},
		{"name": "Hours", "type": "number", "collection": "Work", "filter": object{"match": "all", "conditions": []object{{"column": "Done", "operator": "unchecked"}}},
			"number": object{"aggregate": "sum", "column": "Est", "title": "Left", "prefix": "~", "suffix": " h", "style": "thin"}},
		{"name": "Count", "type": "number", "collection": "Work", "number": object{"aggregate": "count", "style": "default"}},
	}
}

func TestCreateViews(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		newWork(t, a.svc)
		r := a.ask("create_views", object{"views": fullViews()})
		wantJSON(t, "created", r["created"], fullViews())
		wantJSON(t, "listed", a.ask("list_views", nil)["views"], fullViews())
		if note, _ := r["note"].(string); !strings.Contains(note, "on no canvas") || !strings.Contains(note, "Show view") || strings.Contains(note, "Nothing marks") {
			t.Errorf("note = %q", note)
		}

		// What is listed can be sent back, to make another and to change nothing.
		before := must(a.svc.ListViews(t.Context()))(t)
		listed := list(a.ask("list_views", nil), "views")
		for _, v := range listed {
			if got := a.editView(v["name"].(string), maps.Clone(v)); got["unchanged"] != true {
				t.Errorf("%v sent back to edit_views = %v, want it unchanged", v["name"], got)
			}
			v["name"] = v["name"].(string) + " again"
		}
		if got := must(a.svc.ListViews(t.Context()))(t); !reflect.DeepEqual(got, before) {
			t.Errorf("views = %+v, want them as they were: %+v", got, before)
		}
		wantJSON(t, "made again", a.ask("create_views", object{"views": listed})["created"], listed)

		// A view with only what it needs.
		r = a.ask("create_views", object{"views": []object{{"name": " All ", "type": "table", "collection": "work"}, {"name": "One", "type": "number", "collection": "Work"}}})
		wantJSON(t, "All", r["created"], []object{
			{"name": "All", "type": "table", "collection": "Work", "done_when": object{"column": "Done"},
				"columns": []string{"Done", "Client", "Est", "Due", "Meeting", "Size", "Tags", "Status"}, "hidden_columns": []string{"Created", "Updated", "Notes"}},
			{"name": "One", "type": "number", "collection": "Work", "number": object{"aggregate": "count", "style": "default"}}})

		a.ask("create_collection", object{"name": "Books", "done_when": nil, "columns": []object{{"name": "Status", "type": "status"}, {"name": "Pages", "type": "number"}}})
		r = a.ask("create_views", object{"views": []object{
			{"name": "Reading", "type": "checklist", "collection": "Books"},
			{"name": "Pages", "type": "number", "collection": "Books", "number": object{"aggregate": "avg"}}, // the only column there is
			{"name": "reading", "type": "table", "collection": "Books"}, {"name": "X", "type": "table", "collection": "Nope"},
		}})
		made := list(r, "created")
		if len(made) != 2 || made[0]["done_when"] != nil || made[1]["number"].(object)["column"] != "Pages" {
			t.Errorf("created = %v", made)
		}
		if note := r["note"].(string); !strings.Contains(note, `Nothing marks tasks done in "Reading"`) {
			t.Errorf("note = %q, want it to say that nothing ticks", note)
		}
		if f := list(r, "failed"); len(f) != 2 || !strings.Contains(f[0]["error"].(string), "already exists") || !strings.Contains(f[1]["error"].(string), `no collection called "Nope"`) {
			t.Errorf("failed = %v", f)
		}
	})
}

func TestEditViews(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		newWork(t, a.svc)
		a.ask("create_views", object{"views": fullViews()})
		week := fullViews()[0]
		edit := func(edit object, changed object) {
			t.Helper()
			maps.Copy(week, changed)
			for k, v := range week {
				if v == nil && k != "done_when" {
					delete(week, k)
				}
			}
			wantJSON(t, fmt.Sprint(edit), hiddenSorted(a.editView("Week", edit)), hiddenSorted(week))
			wantJSON(t, fmt.Sprint(edit, ", listed"), hiddenSorted(a.viewNow("Week")), hiddenSorted(week))
		}
		// Each changes what it names and nothing else.
		edit(object{"hidden_columns": []string{"tags"}}, object{"columns": []string{"Due", "Created", "Client"},
			"hidden_columns": []string{"Done", "Est", "Meeting", "Size", "Tags", "Status", "Notes", "Updated"}})
		edit(object{"show_columns": []string{"Tags", "Est"}}, object{"columns": []string{"Due", "Created", "Tags", "Client", "Est"},
			"hidden_columns": []string{"Done", "Meeting", "Size", "Status", "Notes", "Updated"}})
		edit(object{"move_columns": []object{{"column": "Client", "before": "Created"}, {"column": "Due"}}}, object{"columns": []string{"Client", "Created", "Tags", "Est", "Due"}})
		edit(object{"widths": object{"Title": nil, "Est": 7}}, object{"widths": object{"Est": 7, "Due": 12}})
		edit(object{"wrap": object{"Title": 4, "Tags": nil, "Notes": "off", "Client": "full"}}, object{"wrap": object{"Title": 4, "Client": "full"}})
		edit(object{"pinned": "title"}, object{"pinned": "Title"})
		edit(object{"pinned": nil}, object{"pinned": nil})
		edit(object{"pinned": "Est"}, object{"pinned": "Est"})
		edit(object{"columns": []string{"Title", "Status", "Due"}, "pinned": "Status"}, object{"columns": []string{"Status", "Due"}, "pinned": "Status",
			"hidden_columns": []string{"Client", "Est", "Created", "Tags", "Done", "Meeting", "Size", "Notes", "Updated"}})
		edit(object{"sort": []object{{"column": "Est"}}}, object{"sort": []object{{"column": "Est"}}})
		edit(object{"sort": nil}, object{"sort": nil})
		edit(object{"done_when": object{"column": "done"}}, object{"done_when": object{"column": "Done"}})
		edit(object{"done_when": nil}, object{"done_when": nil})
		edit(object{"filter": object{"conditions": []object{{"column": "Due", "operator": "is", "value": "next friday"}}}},
			object{"filter": object{"match": "all", "conditions": []object{{"column": "Due", "operator": "is", "value": "2026-12-25"}}}})
		edit(object{"filter": nil}, object{"filter": nil})
		a.editView("Week", object{"name": "This week"})
		week["name"] = "This week"
		wantJSON(t, "renamed", hiddenSorted(a.viewNow("This week")), hiddenSorted(week))

		hours := fullViews()[4]
		number := hours["number"].(object)
		for _, tt := range []struct{ edit, changed object }{
			{object{"style": "default"}, object{"style": "default"}},
			{object{"style": "plain", "prefix": nil}, object{"style": "plain", "prefix": nil}},
			{object{"style": nil, "suffix": " hours", "title": "To do "}, object{"style": "default", "suffix": " hours", "title": "To do"}},
			{object{"aggregate": "max"}, object{"aggregate": "max"}},
			{object{"aggregate": "count"}, object{"aggregate": "count", "column": nil}},
			{object{"aggregate": "min"}, object{"aggregate": "min", "column": "Est"}}, // it kept its column
		} {
			maps.Copy(number, tt.changed)
			maps.DeleteFunc(number, func(_ string, v any) bool { return v == nil })
			wantJSON(t, fmt.Sprint(tt.edit), a.editView("Hours", object{"number": tt.edit}), hours)
		}
		// One with no column, which the app can save, shows so, in a form that
		// can be sent back, with something else changed too.
		views := must(a.svc.ListViews(t.Context()))(t)
		v := views[slices.IndexFunc(views, func(v todo.View) bool { return v.Name == "Hours" })]
		v.Number.Column = 0
		must(a.svc.SaveView(t.Context(), v))(t)
		listed := a.viewNow("Hours")
		if got, ok := listed["number"].(object)["column"]; !ok || got != nil {
			t.Errorf("with no column = %v, want it null", listed)
		}
		if got := a.editView("Hours", listed); got["unchanged"] != true {
			t.Errorf("sent back = %v", got)
		}
		listed["number"].(object)["title"] = "Left"
		if got := a.editView("Hours", listed)["number"].(object); got["title"] != "Left" || got["column"] != nil {
			t.Errorf("sent back with a title = %v", got)
		}
		if got := a.ask("read_view", object{"view": "Hours"}); got["number"] != nil || !strings.Contains(got["shown"].(string), "no number column is chosen") {
			t.Errorf("read_view = %v, want no value", got)
		}

		// Another type keeps what it doesn't show.
		was := a.viewNow("This week")
		if got := a.editView("This week", object{"type": "checklist"}); got["columns"] != nil || got["wrap"].(object)["Title"] != 4.0 {
			t.Errorf("as a checklist = %v", got)
		}
		wantJSON(t, "a table again", a.editView("This week", object{"type": "table"}), was)
	})
}

func TestViewMistakes(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		newWork(t, a.svc)
		a.ask("create_views", object{"views": fullViews()})
		before := must(a.svc.ListViews(t.Context()))(t)
		for _, tt := range []struct {
			view string
			edit object
			want []string
		}{
			{"Week", object{}, []string{"nothing to change"}},
			{"Nope", object{"name": "x"}, []string{`no view called "Nope"`, `"Week"`}},
			{"Week", object{"name": "hours"}, []string{"already exists"}},
			{"Week", object{"collection": "Nope"}, []string{`there is "Work"`}},
			{"Week", object{"type": "board"}, []string{"enum"}},
			{"Week", object{"columns": nil}, []string{"columns"}},
			{"Week", object{"sort": []object{{"column": "Tags"}}, "done_when": object{"column": "Status"}, "hidden_columns": []string{"Nope"}},
				[]string{"can't be sorted", `Its categories: "Not started"`, `no column in Work called "Nope"`, "Nothing was changed"}},
			{"Week", object{"filter": object{"conditions": []object{{"column": "Est", "operator": "is"}}}}, []string{`"eq"`}},
			{"Week", object{"done_when": object{"column": "Due"}}, []string{"can't mark tasks done", `"Done", "Status"`}},
			{"Week", object{"hidden_columns": []string{"Title"}}, []string{"the title always shows"}},
			{"Week", object{"columns": []string{"Due", "Title"}}, []string{"the title always shows"}},
			{"Week", object{"columns": []string{"Due", "due"}}, []string{`"Due" twice`}},
			{"Week", object{"columns": []string{"Due"}, "hidden_columns": []string{"Due"}}, []string{"both hidden and shown"}},
			{"Week", object{"move_columns": []object{{"column": "Due", "before": "Due"}}}, []string{"before itself"}},
			{"Week", object{"pinned": "Size"}, []string{`"Size" is hidden`}},
			{"Week", object{"widths": object{"Due": 2}}, []string{"minimum"}},
			{"Week", object{"wrap": object{"Due": "full"}}, []string{"doesn't wrap", "multi_select"}},
			{"Week", object{"wrap": object{"Client": 21}}, []string{"from 2 to 20"}},
			{"Week", object{"wrap": object{"Client": "yes"}}, []string{`"off", "full"`}},
			{"Week", object{"number": object{"style": "thin"}}, []string{"number is for a number view, and this one is a table"}},
			{"List", object{"columns": []string{"Due"}, "pinned": "Title"}, []string{"columns is for a table", "pinned is for a table"}},
			{"List", object{"wrap": object{"Client": "full"}}, []string{`only "Title"`}},
			{"Hours", object{"done_when": nil}, []string{"checklist or table"}},
			{"Hours", object{"number": object{"column": "Due"}}, []string{"needs a number column", `"Est"`}},
			{"Hours", object{"number": object{"column": nil}}, []string{"works on a number column, so choose one", `"Est"`}},
			{"Hours", object{"number": object{"aggregate": "avg", "column": nil}}, []string{"Average works on a number column", `"Est"`}},
			{"Count", object{"number": object{"aggregate": "sum", "column": nil}}, []string{"Sum works on a number column", `"Est"`}},
			{"Hours", object{"number": object{"style": "big"}}, []string{"enum"}},
			{"Count", object{"number": object{"column": "Est"}}, []string{"takes no column", `"sum"`}},
		} {
			a.editFails(tt.view, tt.edit, tt.want...)
		}
		if got := must(a.svc.ListViews(t.Context()))(t); !reflect.DeepEqual(got, before) {
			t.Errorf("views = %+v, want none changed: %+v", got, before)
		}
		a.ask("add_columns", object{"collection": "Work", "columns": []object{{"name": "Cost", "type": "number"}}})
		a.editFails("Count", object{"number": object{"aggregate": "sum"}}, "name it in column", `"Est", "Cost"`)
		a.ask("create_collection", object{"name": "Home"})
		a.fails("create_views", object{"views": []object{{"name": "X", "type": "number", "collection": "Home", "number": object{"aggregate": "sum"}}}}, "has none (add_columns")
		for _, aggregate := range []string{"sum", "avg", "min", "max"} {
			a.fails("create_views", object{"views": []object{{"name": "X", "type": "number", "collection": "Work", "number": object{"aggregate": aggregate, "column": nil}}}}, "choose one and name it in column", `"Est", "Cost"`)
		}
		// Moving to another collection drops the column, and null doesn't do for it.
		a.editFails("Hours", object{"collection": "Home", "number": object{"column": nil}}, "has none (add_columns")
	})
}

func TestMoveViewToAnotherCollection(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		newWork(t, a.svc)
		a.ask("create_views", object{"views": fullViews()})
		a.ask("create_collection", object{"name": "Home", "columns": []object{{"name": "Due", "type": "date"}}})
		got := a.editView("Week", object{"collection": "Home", "sort": []object{{"column": "Due"}}})
		dropped := got["dropped"]
		delete(got, "dropped")
		wantJSON(t, "dropped", dropped, object{
			"filter_conditions": []object{
				{"column": "Due", "operator": "within", "value": "this week"}, {"column": "Due", "operator": "is", "value": "2026-12-20"},
				{"column": "Client", "operator": "contains", "value": "Acme"},
				{"column": "Est", "operator": "ge", "value": 1.5}, {"column": "Status", "operator": "in_category", "value": []string{"Complete"}}},
			"done_when": object{"column": "Status", "status": "Done"},
			"layout": object{"columns": []string{"Due", "Tags", "Client"}, "hidden_columns": []string{"Done", "Est", "Meeting", "Size", "Status"},
				"widths": object{"Due": 12, "Est": 5}, "wrap": object{"Tags": 3}}})
		wantJSON(t, "Week", got, object{"name": "Week", "type": "table", "collection": "Home", "sort": []object{{"column": "Due"}}, "done_when": object{"column": "Done"},
			"filter":  object{"match": "any", "conditions": []object{{"column": "Title", "operator": "not_empty"}, {"match": "all"}}},
			"columns": []string{"Created", "Done", "Due"}, "hidden_columns": []string{"Notes", "Updated"},
			"widths": object{"Title": 30}, "wrap": object{"Title": "full", "Notes": 20}, "pinned": "Created"})
		if got := a.editView("Week", a.viewNow("Week")); got["unchanged"] != true {
			t.Errorf("sent back = %v", got)
		}
		if got := a.editView("Hours", object{"collection": "Home"}); got["dropped"].(object)["number_column"] != "Est" || got["number"].(object)["column"] != nil {
			t.Errorf("Hours = %v", got)
		}
		if got := a.editView("Count", object{"collection": "Home"}); got["dropped"] != nil || got["collection"] != "Home" {
			t.Errorf("Count = %v, want nothing dropped", got)
		}
	})
}

func TestMoveViews(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		for _, name := range []string{"Home", "Work"} {
			a.ask("create_collection", object{"name": name})
		}
		view := func(name, collection string) object {
			return object{"name": name, "type": "table", "collection": collection}
		}
		a.ask("create_views", object{"views": []object{
			view("A", "Home"), view("X", "Work"), view("B", "Home"), view("C", "Home"), view("Y", "Work"), view("D", "Home")}})
		order := func(home, work string) {
			t.Helper()
			names := map[any][]string{}
			for _, v := range list(a.ask("list_views", nil), "views") {
				names[v["collection"]] = append(names[v["collection"]], v["name"].(string))
			}
			if got := strings.Join(names["Home"], " "); got != home {
				t.Errorf("list_views has Home's in the order %s, want %s", got, home)
			}
			if got := strings.Join(names["Work"], " "); got != work {
				t.Errorf("list_views has Work's in the order %s, want %s", got, work)
			}
		}
		order("A B C D", "X Y")

		a.editView("D", object{"before": "a"})
		order("D A B C", "X Y")
		a.editView("D", object{"before": nil})
		order("A B C D", "X Y")
		for _, tt := range []struct {
			view   string
			before any
		}{{"B", "C"}, {"B", "B"}, {"D", nil}} {
			if r := a.editView(tt.view, object{"before": tt.before}); r["unchanged"] != true {
				t.Errorf("moving %s before %v, where it is: %v, want it unchanged", tt.view, tt.before, r)
			}
		}

		// The whole order in one call, as the description says.
		a.ask("edit_views", object{"views": []object{
			{"view": "C", "before": nil}, {"view": "A", "before": nil}, {"view": "D", "before": nil}, {"view": "B", "before": nil}}})
		order("C A D B", "X Y")

		// Along with other changes, which aren't made if it can't be moved.
		if r := a.editView("B", object{"name": "Bee", "before": "A"}); r["name"] != "Bee" || r["unchanged"] != nil {
			t.Errorf("renaming and moving: %v", r)
		}
		order("C Bee A D", "X Y")
		fails := func(edit object, want ...string) {
			t.Helper()
			edit["name"] = "No"
			a.editFails("Bee", edit, append(want, "Nothing was changed")...)
		}
		fails(object{"before": "Nope"}, `no view called "Nope"`)
		fails(object{"before": "X"}, `the same collection`, `is of another`)
		a.ask("delete_views", object{"views": []string{"D"}})
		fails(object{"before": "D"}, "Trash")

		// To a place in another collection.
		a.editView("A", object{"collection": "Work"})
		order("C Bee", "X Y A")
		a.editView("C", object{"collection": "Work", "before": "Y"})
		order("Bee", "X C Y A")

		// A locked view moves, and a copy goes after its original.
		a.ask("set_locks", object{"views": []string{"X"}, "locked": true})
		a.editView("X", object{"before": nil})
		a.ask("duplicate_views", object{"views": []string{"C"}})
		order("Bee", "C C copy Y A X")
	})
}

func TestDuplicateAndDeleteViews(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		ctx := t.Context()
		newWork(t, a.svc)
		a.ask("create_views", object{"views": fullViews()})
		views := must(a.svc.ListViews(ctx))(t)
		r := a.ask("duplicate_views", object{"views": []string{"week", "Week", "Nope"}})
		first, second := fullViews()[0], fullViews()[0]
		first["name"], second["name"] = "Week copy", "Week copy 2"
		wantJSON(t, "copies", r["created"], []object{first, second})
		if len(list(r, "failed")) != 1 || !strings.Contains(r["note"].(string), "on no canvas") {
			t.Errorf("duplicate_views = %v", r)
		}

		week, hours := views[0].ID, views[4].ID
		must(a.svc.SaveCanvas(ctx, todo.Canvas{Name: "Desk", Root: todo.Split{Dir: todo.LeftRight, Ratio: 0.5,
			A: todo.WidgetNode{ViewID: week}, B: todo.Split{Dir: todo.TopBottom, Ratio: 0.5, A: todo.WidgetNode{ViewID: week, TitleOverride: "Soon"}, B: todo.WidgetNode{ViewID: hours}}}}))(t)
		must(a.svc.SaveCanvas(ctx, todo.Canvas{Name: "Other", Root: todo.WidgetNode{ViewID: week}}))(t)
		canvases := a.ask("list_canvases", nil)
		r = a.ask("delete_views", object{"views": []string{"Week", "Plain", "Nope"}})
		gone := func(id todo.ViewID, name string) object {
			return object{"kind": "view", "id": id, "name": name, "collection": "Work", "deleted": "2026-12-15T10:00", "days_left": 30}
		}
		one := gone(week, "Week")
		one["emptied"] = []object{{"canvas": "Desk", "widget": "Week"}, {"canvas": "Desk", "widget": "Soon"}, {"canvas": "Other", "widget": "Week"}}
		wantJSON(t, "moved", r["moved_to_trash"], []object{one, gone(views[3].ID, "Plain")})
		if len(list(r, "failed")) != 1 {
			t.Errorf("delete_views = %v", r)
		}
		a.ask("restore_from_trash", object{"items": []object{trash("view", week)}})
		wantJSON(t, "Week, restored", a.viewNow("Week"), fullViews()[0])
		wantJSON(t, "canvases", a.ask("list_canvases", nil), canvases)
	})
}

// TestViewKeepsTrashedColumns checks that a view gets back what it had of
// a deleted column unless it has really been edited since.
func TestViewKeepsTrashedColumns(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		w := newWork(t, a.svc)
		a.ask("create_views", object{"views": fullViews()})
		a.ask("delete_columns", object{"collection": "Work", "columns": []string{"Due"}})
		listed := a.viewNow("Week")
		if listed["sort"].([]any)[0].(object)["column"] != "Title" {
			t.Fatalf("Week = %v, want no Due", listed)
		}
		a.editView("Week", listed)
		a.editView("Week", object{"name": "Later", "hidden_columns": []string{"Est"}, "sort": listed["sort"]})
		a.ask("restore_from_trash", object{"items": []object{trash("column", w.due.ID)}})
		want := fullViews()[0]
		want["name"] = "Later"
		wantJSON(t, "Later", a.viewNow("Later"), want)
	})
}

// TestPinOnHiddenColumn has a pin the app can set and no tool can name.
func TestPinOnHiddenColumn(t *testing.T) {
	a := connect(t, localService(t), "")
	w := newWork(t, a.svc)
	v := must(a.svc.SaveView(t.Context(), todo.View{Name: "V", Type: todo.ViewTable, Collection: w.ID, Pin: w.est.ID,
		Columns: []todo.ColumnEntry{{Column: w.client.ID}, {Column: w.est.ID, Hidden: true}}}))(t)
	if got := a.viewNow("V"); got["pinned"] != "Client" || a.editView("V", got)["unchanged"] != true {
		t.Errorf("V = %v, want it pinned to Client", got)
	}
	// The place of hidden columns counts, and can be changed.
	a.editView("V", object{"move_columns": []object{{"column": "Size", "before": "Client"}}, "hidden_columns": []string{"Size"}})
	a.editView("V", object{"move_columns": []object{{"column": "Size"}}})
	if got := must(a.svc.GetView(t.Context(), v.ID))(t).Columns; got[len(got)-1].Column != w.size.ID || !got[len(got)-1].Hidden {
		t.Errorf("columns = %+v, want Size last and hidden", got)
	}
}

// TestParallelViewEdits has an assistant change one view in calls that run
// side by side: none may undo another.
func TestParallelViewEdits(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		newWork(t, a.svc)
		a.ask("create_views", object{"views": []object{{"name": "All", "type": "table", "collection": "Work"}}})
		columns := a.viewNow("All")["columns"].([]any)
		var wg sync.WaitGroup
		for _, c := range columns {
			wg.Go(func() {
				if text, isError := a.call("edit_views", object{"views": []object{{"view": "All", "hidden_columns": []any{c}}}}); isError {
					t.Error(text)
				}
			})
		}
		wg.Wait()
		if got := a.viewNow("All")["columns"].([]any); len(got) != 0 {
			t.Errorf("columns = %v, want all hidden", got)
		}
	})
}

// busyViews is a service that another client changes just before a view is
// read to be changed, and whose saves of views from number at on fail with
// err.
type busyViews struct {
	todo.Service
	before    func()
	at, saves int
	err       error
}

func (b *busyViews) GetView(ctx context.Context, id todo.ViewID) (todo.View, error) {
	if b.before != nil {
		b.before()
	}
	return b.Service.GetView(ctx, id)
}

func (b *busyViews) SaveView(ctx context.Context, v todo.View) (todo.View, error) {
	if b.saves++; b.at > 0 && b.saves >= b.at {
		return todo.View{}, b.err
	}
	return b.Service.SaveView(ctx, v)
}

func TestViewChangedElsewhere(t *testing.T) {
	svc := &busyViews{Service: localService(t)}
	w := newWork(t, svc)
	a := connect(t, svc, "")
	home := must(svc.CreateCollection(t.Context(), "Home"))(t)
	v := must(svc.SaveView(t.Context(), todo.View{Name: "All", Type: todo.ViewTable, Collection: w.ID}))(t)
	theirs := func(v todo.View) func() { return func() { must(svc.Service.SaveView(t.Context(), v))(t) } }
	sorted := v
	sorted.Sorts = []todo.Sort{{Column: w.due.ID}}
	svc.before = theirs(sorted)
	if got := a.editView("All", object{"hidden_columns": []string{"Est"}}); len(got["sort"].([]any)) != 1 || !slices.Contains(got["hidden_columns"].([]any), any("Est")) {
		t.Errorf("All = %v, want both changes", got)
	}
	moved := v
	moved.Collection, moved.Check = home.ID, todo.Check{}
	svc.before = theirs(moved)
	a.editFails("All", object{"hidden_columns": []string{"Due"}}, "from somewhere else", "nothing was changed")
}

func TestLostServerWhileChangingViews(t *testing.T) {
	svc := &busyViews{Service: localService(t), at: 2, err: fmt.Errorf("%w (%w)", todo.ErrUnreachable, todo.ErrMaybeSaved)}
	newWork(t, svc)
	a := connect(t, svc, "")
	views := []object{{"name": "A", "type": "table", "collection": "Work"}, {"name": "B", "type": "table", "collection": "Work"}, {"name": "C", "type": "table", "collection": "Work"}}
	r := a.ask("create_views", object{"views": views})
	wantJSON(t, "may_have_been_saved", r["may_have_been_saved"], []string{"B"})
	wantJSON(t, "not_tried", r["not_tried"], []string{"C"})
	if len(list(r, "created")) != 1 || !strings.Contains(r["note"].(string), "list_views") || svc.saves != 2 {
		t.Errorf("create_views = %v after %d saves", r, svc.saves)
	}

	// Without what marks tasks done, a view is saved twice: the first stands.
	svc.at, svc.saves, svc.err = 2, 0, errors.New("no more room")
	r = a.ask("create_views", object{"views": []object{{"name": "D", "type": "checklist", "collection": "Work", "done_when": nil}}})
	if d := list(r, "created")[0]; d["done_when"] == nil || !strings.Contains(d["warning"].(string), "no more room") {
		t.Errorf("created = %v, want a warning", d)
	}
}
