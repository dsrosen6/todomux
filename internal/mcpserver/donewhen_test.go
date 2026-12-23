package mcpserver_test

import (
	"strings"
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
)

// TestCreateCollectionDoneWhen checks what marks a new collection's tasks
// done: what the assistant says, else what todomux made for it.
func TestCreateCollectionDoneWhen(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		own := object{"name": "Stage", "type": "status", "categories": []object{
			{"name": "Open", "statuses": []string{"New"}}, {"name": "Shut", "statuses": []string{"Won", "Lost"}}}}
		usual := object{"name": "Status", "type": "status"}
		paid := object{"name": "Paid", "type": "checkbox"}
		for name, tt := range map[string]struct {
			args object
			want any
			// note is what the reply says when nothing is set, or "".
			note string
		}{
			"checkbox":              {object{}, object{"column": "Done"}, ""},
			"checkbox given":        {object{"columns": []object{{"name": "done", "type": "checkbox"}, paid}}, object{"column": "Done"}, ""},
			"usual status":          {object{"columns": []object{usual}}, object{"column": "Status", "category": "Complete"}, ""},
			"both":                  {object{"columns": []object{usual}, "done_checkbox": true}, object{"column": "Done"}, ""},
			"both, the status":      {object{"columns": []object{usual}, "done_checkbox": true, "done_when": object{"column": "status", "status": "cancelled"}}, object{"column": "Status", "status": "Cancelled"}, ""},
			"own categories":        {object{"columns": []object{paid, own}}, nil, `"done_when":{"column":"Stage","category":"Shut"}`}, // Done is left out for a status
			"own categories, given": {object{"columns": []object{own}, "done_when": object{"column": "Stage", "category": "shut"}}, object{"column": "Stage", "category": "Shut"}, ""},
			"none, given":           {object{"columns": []object{usual}, "done_when": nil}, nil, ""},
			"nothing could":         {object{"columns": []object{{"name": "Due", "type": "date"}}, "done_checkbox": false}, nil, ""},
			"a checkbox could":      {object{"columns": []object{paid}, "done_checkbox": false}, nil, `"done_when":{"column":"Paid"}`},
			"a status could":        {object{"columns": []object{paid, own}, "done_checkbox": false}, nil, `"done_when":{"column":"Stage","category":"Shut"}`},
		} {
			tt.args["name"] = name
			r := a.ask("create_collection", tt.args)
			if r["failed"] != nil {
				t.Errorf("%s: failed = %v", name, r["failed"])
			}
			got, given := r["collection"].(object)["done_when"]
			wantJSON(t, name, got, tt.want)
			if !given {
				t.Errorf("%s: done_when is left out, want null", name)
			}
			wantJSON(t, name+", listed", a.collectionNow(name)["done_when"], tt.want)
			note := r["note"].(string)
			if strings.Contains(note, "Nothing marks tasks") != (tt.note != "") || !strings.Contains(note, tt.note) {
				t.Errorf("%s: note = %q, want it to say %q", name, note, tt.note)
			}
		}
		for _, tt := range []struct {
			done object
			want string
		}{
			{object{"column": "Nope"}, `no column in Bad called "Nope"`},
			{object{"column": "Stage"}, `nothing says what in "Stage" means done: give either a status or a category, not both. Its statuses: "New", "Won", "Lost". Its categories: "Open", "Shut"`},
			{object{"column": "Stage", "status": "Won", "category": "Shut"}, `"Stage" is given both a status and a category: give either a status or a category, not both. Its statuses: "New", "Won", "Lost". Its categories: "Open", "Shut"`},
			{object{"column": "Stage", "category": "Nope"}, `"Nope"`},
			{object{"column": "Done"}, `"Done"`}, // left out for the status
			{object{"column": "Title"}, "can't mark tasks done"},
		} {
			a.fails("create_collection", object{"name": "Bad", "columns": []object{own}, "done_when": tt.done}, "done_when", tt.want, "Nothing was created")
		}
	})
}

func TestEditCollectionDoneWhen(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		ctx := t.Context()
		w := newWork(t, a.svc)
		old := must(a.svc.SaveView(ctx, todo.View{Name: "Old", Type: todo.ViewTable, Collection: w.ID}))(t)
		complete := object{"column": "Status", "category": "Complete"}
		r := a.ask("edit_collection", object{"collection": "Work", "done_when": object{"column": "status", "category": "complete"}})
		wantJSON(t, "changed", r["changed"], []string{"done_when"})
		wantJSON(t, "done_when", r["collection"].(object)["done_when"], complete)
		if got := must(a.svc.GetView(ctx, old.ID))(t); got.Check != old.Check {
			t.Errorf("the view's check = %+v, want it left alone", got.Check)
		}
		wantJSON(t, "a new view", list(a.ask("create_views", object{"views": []object{{"name": "New", "type": "checklist", "collection": "Work"}}}), "created")[0]["done_when"], complete)

		// Every tool that says done goes by it.
		done := list(a.ask("complete_tasks", object{"ids": []any{w.call.ID}}), "changed")
		if status := a.ask("read_task", object{"id": w.call.ID}); done[0]["done"] != true || status["done"] != true || status["values"].(object)["Status"] != "Done" {
			t.Errorf("complete_tasks = %v, and the task is %v; want its status Done", done, status)
		}
		found := a.ask("find_tasks", object{"collection": "Work"})
		wantJSON(t, "find_tasks", found["done_when"], complete)
		if got := list(found, "tasks"); got[1]["done"] != false || got[2]["done"] != true {
			t.Errorf("find_tasks = %v, want the ticked Invoice not done", got)
		}
		if got := list(a.ask("add_tasks", object{"collection": "Work", "tasks": []object{{"title": "X", "values": object{"Status": "Cancelled"}}}}), "added"); got[0]["done"] != true {
			t.Errorf("add_tasks = %v, want it done", got)
		}

		r = a.ask("edit_collection", object{"collection": "Work", "done_when": nil})
		if v, given := r["collection"].(object)["done_when"]; v != nil || !given {
			t.Errorf("done_when = %v, want null", v)
		}
		a.fails("complete_tasks", object{"ids": []any{w.call.ID}}, "nothing marks tasks done in Work", "edit_collection", `"Done", "Status"`)
		a.fails("edit_collection", object{"collection": "Work", "name": "Job", "done_when": object{"column": "Due"}}, "can't mark tasks done", "Nothing was changed")
		for _, done := range []object{{"column": "Status"}, {"column": "Status", "status": "Done", "category": "Complete"}} {
			a.fails("edit_collection", object{"collection": "Work", "done_when": done}, "give either a status or a category, not both", `"To do", "Doing", "Done", "Cancelled"`, `"Complete"`, "Nothing was changed")
		}
		a.collectionNow("Work")
	})
}

// TestDoneWhenFollowsColumns checks that what a change does to a
// collection's done_when is said before or after it.
func TestDoneWhenFollowsColumns(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		ctx := t.Context()
		c := must(a.svc.CreateCollection(ctx, "Home"))(t)
		add := func(c object) string {
			t.Helper()
			note, _ := a.ask("add_columns", object{"collection": "Home", "columns": []object{c}})["note"].(string)
			return note
		}
		now := func(want any) {
			t.Helper()
			wantJSON(t, "done_when", a.collectionNow("Home")["done_when"], want)
		}
		if note := add(object{"name": "Status", "type": "status"}); !strings.Contains(note, `still has its checkbox "Done"`) {
			t.Errorf("note = %q, want it to say that the checkbox stays", note)
		}
		now(object{"column": "Done"})

		r := list(a.ask("delete_columns", object{"collection": "Home", "columns": []string{"Status", "Done"}}), "moved_to_trash")
		wantJSON(t, "lost with Done", r[1]["collection_done_when_lost"], object{"column": "Done"})
		if r[0]["collection_done_when_lost"] != nil {
			t.Errorf("deleted = %v, want nothing lost with Status", r[0])
		}
		now(nil)
		a.ask("restore_from_trash", object{"items": []object{trash("column", c.Check.Column)}})
		now(object{"column": "Done"})

		// Retyping it loses it, and a status then takes over.
		retype := object{"collection": "Home", "column": "Done", "type": "status"}
		first := a.ask("change_column_type", retype)
		wantJSON(t, "lost by retyping", first["collection_done_when_lost"], object{"column": "Done"})
		retype["code"] = first["code"]
		wantJSON(t, "set by retyping", list(a.ask("change_column_type", retype), "changed")[0]["collection_done_when_now"], object{"column": "Done", "category": "Complete"})
		now(object{"column": "Done", "category": "Complete"})

		// Deleting the category does too.
		del := object{"collection": "Home", "column": "Done", "categories": []string{"Complete"}}
		first = a.ask("delete_options", del)
		wantJSON(t, "lost by deleting", first["collection_done_when_lost"], object{"column": "Done", "category": "Complete"})
		// Not once another is chosen: that isn't what was described.
		a.ask("edit_collection", object{"collection": "Home", "done_when": object{"column": "Done", "status": "Doing"}})
		del["code"] = first["code"]
		a.fails("delete_options", del, "changed since")
		delete(del, "code")
		if first = a.ask("delete_options", del); first["collection_done_when_lost"] != nil {
			t.Errorf("first step = %v, want nothing lost", first)
		}
		del["code"] = first["code"]
		a.ask("delete_options", del)
		now(object{"column": "Done", "status": "Doing"})

		// A status added while there is none: the usual one marks tasks done,
		// one with its own categories doesn't, and either is said.
		a.ask("edit_collection", object{"collection": "Home", "done_when": nil})
		if note := add(object{"name": "Stage", "type": "status", "categories": []object{{"name": "Shut", "statuses": []string{"Won"}}}}); !strings.Contains(note, "Nothing marks tasks of Home done yet") {
			t.Errorf("note = %q, want it to say that nothing is set", note)
		}
		now(nil)
		if note := add(object{"name": "Progress", "type": "status"}); !strings.Contains(note, `"Complete" of "Progress" marks the tasks of Home done from now`) {
			t.Errorf("note = %q, want it to say what was set", note)
		}
		now(object{"column": "Progress", "category": "Complete"})
	})
}

// TestDoneWhenLostWithStatuses checks that every way to delete a status or
// category that a Done when names says first what is turned off, the
// collection's own and its views', and that moving statuses says nothing.
func TestDoneWhenLostWithStatuses(t *testing.T) {
	status, category := object{"column": "Status", "status": "Done"}, object{"column": "Status", "category": "Complete"}
	const lostViews, lostOwn = "views_losing_a_filter_sort_or_done_when", "collection_done_when_lost"
	for name, tt := range map[string]struct {
		done  object
		moves []object // made first
		del   object
		lost  bool
	}{
		"its status":             {done: status, del: object{"options": []string{"Done"}}, lost: true},
		"its category":           {done: category, del: object{"categories": []string{"Complete"}}, lost: true},
		"its status's category":  {done: status, del: object{"categories": []string{"Complete"}}, lost: true},
		"a status in its categ.": {done: category, del: object{"options": []string{"Done"}}},
		"another category":       {done: category, del: object{"categories": []string{"In progress"}}},
		"its category, merged": {done: category, moves: []object{
			{"action": "move", "option": "Done", "to_category": "In progress"},
			{"action": "move", "option": "Cancelled", "to_category": "In progress"},
		}, del: object{"categories": []string{"Complete"}}, lost: true},
		"its status, moved": {done: status, moves: []object{
			{"action": "move", "option": "Done", "to_category": "In progress"},
			{"action": "move", "option": "Cancelled", "to_category": "In progress"},
		}, del: object{"categories": []string{"Complete"}}},
	} {
		t.Run(name, func(t *testing.T) {
			everywhere(t, func(t *testing.T, a *assistant) {
				a.ask("create_collection", object{"name": "Home", "columns": []object{{"name": "Status", "type": "status"}}, "done_when": tt.done})
				a.ask("create_views", object{"views": []object{
					{"name": "One", "type": "checklist", "collection": "Home", "done_when": tt.done},
					{"name": "Two", "type": "table", "collection": "Home", "done_when": tt.done},
					{"name": "None", "type": "table", "collection": "Home", "done_when": nil},
				}})
				if tt.moves != nil {
					a.ask("edit_options", object{"collection": "Home", "column": "Status", "changes": tt.moves})
					wantJSON(t, "done_when after moving", a.collectionNow("Home")["done_when"], tt.done)
				}
				del := object{"collection": "Home", "column": "Status"}
				for k, v := range tt.del {
					del[k] = v
				}
				first := a.ask("delete_options", del)
				var after any = tt.done
				if tt.lost {
					after = nil
					wantJSON(t, "the collection's", first[lostOwn], tt.done)
					wantJSON(t, "views", first[lostViews], []string{"One", "Two"})
				} else if first[lostOwn] != nil || first[lostViews] != nil {
					t.Errorf("first step = %v, want no Done when lost", first)
				}
				wantJSON(t, "done_when before the second step", a.collectionNow("Home")["done_when"], tt.done)
				del["code"] = first["code"]
				a.ask("delete_options", del)
				wantJSON(t, "done_when", a.collectionNow("Home")["done_when"], after)
			})
		})
	}
}
