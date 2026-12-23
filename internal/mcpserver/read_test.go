package mcpserver_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
)

func TestListCollections(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		ctx := t.Context()
		w := newWork(t, a.svc)
		must(a.svc.RenameBuiltIn(ctx, w.ID, todo.TitleColumnID, "Job"))(t)
		must(a.svc.SetDefault(ctx, w.due.ID, todo.Default{Day: "in 3 days"}))(t)
		must(a.svc.SetDefault(ctx, w.size.ID, todo.Default{Value: todo.Select(w.size.Options[0].ID)}))(t)
		must(a.svc.SetBodyDefault(ctx, w.ID, "Steps:"))(t)
		got := list(a.ask("list_collections", nil), "collections")
		wantJSON(t, "Work", got[0], object{
			"name": "Work", "tasks": 3, "default_body": "Steps:", "done_when": object{"column": "Done"},
			"built_in_columns": object{"title": "Job", "body": "Notes", "created": "Created", "updated": "Updated"},
			"columns": []object{
				{"name": "Done", "type": "checkbox"}, {"name": "Client", "type": "text"}, {"name": "Est", "type": "number"},
				{"name": "Due", "type": "date", "default": "in 3 days"}, {"name": "Meeting", "type": "date", "has_time": true},
				{"name": "Size", "type": "select", "options": []string{"Small", "Large"}, "default": "Small", "colors": object{"Small": "blue", "Large": "green"}},
				{"name": "Tags", "type": "multi_select", "options": []string{"Deep work", "Errand"}, "colors": object{"Deep work": "blue", "Errand": "green"}},
				{"name": "Status", "type": "status", "categories": []object{
					{"name": "Not started", "statuses": []string{"To do"}}, {"name": "In progress", "statuses": []string{"Doing"}},
					{"name": "Complete", "statuses": []string{"Done", "Cancelled"}}}, "colors": object{"To do": "gray", "Doing": "blue", "Done": "green", "Cancelled": "red"}},
			},
		})
	})
}

func TestViewsAndCanvases(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		ctx := t.Context()
		w := newWork(t, a.svc)
		week := must(a.svc.SaveView(ctx, todo.View{Name: "This week", Type: todo.ViewTable, Collection: w.ID,
			Sorts: []todo.Sort{{Column: w.due.ID, Desc: true}},
			Columns: []todo.ColumnEntry{{Column: todo.CreatedColumnID}, {Column: w.due.ID}, {Column: w.est.ID}, {Column: w.status.ID}, {Column: w.tags.ID},
				{Column: w.client.ID, Hidden: true}, {Column: w.done.ID, Hidden: true}, {Column: w.meeting.ID, Hidden: true}, {Column: w.size.ID, Hidden: true}},
			Filter: todo.Filter{Join: todo.Or, Conditions: []todo.Condition{
				{Column: w.due.ID, Op: todo.OpWithin, Date: todo.DateOperand{Relative: todo.RelWeek}},
				{Group: &todo.Filter{Conditions: []todo.Condition{{Column: w.est.ID, Op: todo.OpGe, Number: 0}, {Column: w.status.ID, Op: todo.OpInCategory, Labels: []string{"Complete"}}}}},
			}},
			Check: todo.Check{Column: w.status.ID, Category: w.status.Categories[1].ID}}))(t)
		must(a.svc.SaveView(ctx, todo.View{Name: "Open", Type: todo.ViewChecklist, Collection: w.ID, Check: todo.Check{Column: w.done.ID}}))(t)
		must(a.svc.SaveView(ctx, todo.View{Name: "Hours", Type: todo.ViewNumber, Collection: w.ID,
			Number: todo.NumberSettings{Aggregate: todo.AggSum, Column: w.est.ID, Suffix: " h", Title: "Left", Style: todo.NumberThin}}))(t)
		must(a.svc.SaveCanvas(ctx, todo.Canvas{Name: "Desk", Root: todo.Split{Dir: todo.LeftRight, Ratio: 0.25,
			A: todo.WidgetNode{ViewID: week.ID, TitleOverride: "Week"}, B: todo.WidgetNode{}}}))(t)
		must(a.svc.SaveCanvas(ctx, todo.Canvas{Name: "Bare"}))(t)

		filter := object{"match": "any", "conditions": []object{
			{"column": "Due", "operator": "within", "value": "this week"},
			{"match": "all", "conditions": []object{{"column": "Est", "operator": "ge", "value": 0}, {"column": "Status", "operator": "in_category", "value": []string{"Complete"}}}},
		}}
		views := a.ask("list_views", nil)["views"]
		wantJSON(t, "views", views, []object{
			{"name": "This week", "type": "table", "collection": "Work", "filter": filter,
				"sort": []object{{"column": "Due", "descending": true}}, "done_when": object{"column": "Status", "category": "In progress"},
				"columns":        []string{"Created", "Due", "Est", "Status", "Tags"},
				"hidden_columns": []string{"Client", "Done", "Meeting", "Size", "Updated", "Notes"}},
			{"name": "Open", "type": "checklist", "collection": "Work", "done_when": object{"column": "Done"}},
			{"name": "Hours", "type": "number", "collection": "Work", "number": object{"aggregate": "sum", "column": "Est", "title": "Left", "suffix": " h", "style": "thin"}},
		})
		wantJSON(t, "canvases", a.ask("list_canvases", nil)["canvases"], []object{
			{"name": "Desk", "layout": object{"left_to_right": []object{
				{"widget": 1, "view": "This week", "title": "Week", "share": 0.25}, {"widget": 2, "view": nil, "share": 0.75}}}},
			{"name": "Bare", "layout": nil},
		})

		// A view as its widget shows it, and its filter sent back.
		proposal := object{"id": w.proposal.ID, "title": "Write proposal", "done": true, "has_body": true, "created": "2026-12-15T10:00",
			"values": object{"Due": "2026-12-18", "Est": 2.5, "Status": "Doing", "Tags": []string{"Deep work", "Errand"}}}
		wantJSON(t, "read_view This week", a.ask("read_view", object{"view": "this WEEK"}), object{
			"view": "This week", "collection": "Work", "total": 1, "showing": "1-1", "left_out": 2,
			"done_when": object{"column": "Status", "category": "In progress"}, "tasks": []object{proposal}})
		if got := titles(a.ask("find_tasks", object{"collection": "Work", "filter": filter})); !slices.Equal(got, []string{"Write proposal"}) {
			t.Errorf("find_tasks with the view's filter = %q", got)
		}
		wantJSON(t, "read_view Open", a.ask("read_view", object{"view": "Open"})["tasks"], []object{
			{"id": w.proposal.ID, "title": "Write proposal", "done": false, "has_body": true},
			{"id": w.invoice.ID, "title": "Invoice", "done": true},
			{"id": w.call.ID, "title": "Call back", "done": false}})
		wantJSON(t, "read_view Open with a column", a.ask("read_view", object{"view": "Open", "columns": []string{"due"}, "offset": 1})["tasks"], []object{
			{"id": w.invoice.ID, "title": "Invoice", "done": true, "values": object{"Due": "2026-12-25"}},
			{"id": w.call.ID, "title": "Call back", "done": false}})
		hours := a.ask("read_view", object{"view": "Hours"})
		if hours["number"] != 2.5 || hours["shown"] != "2.5 h" || hours["title"] != "Left" || hours["tasks"] != nil {
			t.Errorf("read_view Hours = %v", hours)
		}
		a.fails("read_view", object{"view": "Nope"}, `no view called "Nope"`, `"This week", "Open", "Hours"`)
	})
}

// TestReadViewRoundsWhatItShows checks that shown is the number as the app
// draws it, with the exact one beside it.
func TestReadViewRoundsWhatItShows(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		for i, tt := range []struct {
			value float64
			shown string
		}{
			{2.123456789, "<2.12>"},
			{2.999, "<3>"},
			{-0.004, "<0>"},
		} {
			c := must(a.svc.CreateCollection(t.Context(), fmt.Sprintf("Work %d", i)))(t)
			est := must(a.svc.AddColumn(t.Context(), todo.Column{CollectionID: c.ID, Name: "Est", Type: todo.TypeNumber}))(t)
			must(a.svc.CreateTask(t.Context(), todo.Task{CollectionID: c.ID, Title: "Plan", Values: map[todo.ColumnID]todo.Value{est.ID: todo.Number(tt.value)}}, todo.QueryOptions{}))(t)
			v := must(a.svc.SaveView(t.Context(), todo.View{Name: fmt.Sprintf("Average %d", i), Type: todo.ViewNumber, Collection: c.ID,
				Number: todo.NumberSettings{Aggregate: todo.AggAvg, Column: est.ID, Prefix: "<", Suffix: ">"}}))(t)
			if got := a.ask("read_view", object{"view": v.Name}); got["shown"] != tt.shown || got["number"] != tt.value {
				t.Errorf("read_view = %v, want %v shown as %q", got, tt.value, tt.shown)
			}
		}
	})
}

func TestFindTasks(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		w := newWork(t, a.svc)
		find := func(args object) []string {
			t.Helper()
			args["collection"] = "work"
			return titles(a.ask("find_tasks", args))
		}
		cond := func(column, op string, value any) object {
			c := object{"column": column, "operator": op}
			if value != nil {
				c["value"] = value
			}
			return object{"filter": object{"conditions": []object{c}}}
		}
		const proposal, invoice, call = "Write proposal", "Invoice", "Call back"
		for _, tt := range []struct {
			args object
			want []string
		}{
			{object{}, []string{proposal, invoice, call}},
			{object{"search": "émile BUDGET"}, []string{proposal}},
			{object{"sort": []object{{"column": "Due", "descending": true}}}, []string{invoice, proposal, call}},
			{object{"sort": []object{{"column": "title"}}}, []string{call, invoice, proposal}},
			{cond("Title", "contains", "CALL"), []string{call}},
			{cond("Notes", "not_empty", nil), []string{proposal}},
			{cond("Created", "is", "today"), []string{proposal, invoice, call}},
			{cond("Due", "is", "next friday"), []string{invoice}},
			{cond("Due", "on_or_before", "2026-12-18"), []string{proposal}},
			{cond("Due", "within", "next 30 days"), []string{proposal, invoice}},
			{cond("Est", "gt", 2), []string{proposal}},
			{cond("Done", "unchecked", nil), []string{proposal, call}},
			{cond("Size", "any_of", []string{"large"}), []string{proposal}},
			{cond("Size", "any_of", "large"), []string{proposal}},
			{cond("Tags", "none_of", []string{"Errand"}), []string{invoice, call}},
			{cond("Status", "in_category", []string{"in progress"}), []string{proposal}},
		} {
			if got := find(tt.args); !slices.Equal(got, tt.want) {
				t.Errorf("find_tasks(%v) = %q, want %q", tt.args, got, tt.want)
			}
		}
		got := a.ask("find_tasks", object{"collection": "Work", "search": "proposal"})
		wantJSON(t, "a task found", got["tasks"], []object{{"id": w.proposal.ID, "title": proposal, "done": false, "has_body": true, "values": proposalValues}})

		in := func(args object) object { args["collection"] = "Work"; return args }
		a.fails("find_tasks", object{"collection": "Wrok"}, `no collection called "Wrok"`, `"Work"`)
		a.fails("find_tasks", in(cond("Dew", "is", "today")), `no column in Work called "Dew"`, `"Title"`, `"Due"`, `"Notes"`)
		a.fails("find_tasks", in(cond("Est", "contains", "2")), "Number", `"eq"`)
		a.fails("find_tasks", in(cond("Due", "is", "this week")), "takes a day")
		a.fails("find_tasks", in(cond("Due", "within", "today")), "takes a range", "past 7 days")
		a.fails("find_tasks", in(cond("Due", "is", "12/5")), "takes a day")
		a.fails("find_tasks", in(cond("Due", "is", "0001-01-01")), `column "Due": 0001-01-01 can't be used as a date`)
		a.fails("find_tasks", in(cond("Status", "any_of", []string{"Complete"})), `"To do", "Doing", "Done", "Cancelled"`)
		a.fails("find_tasks", in(cond("Status", "in_category", []string{"Done"})), `"Not started", "In progress", "Complete"`)
		a.fails("find_tasks", in(cond("Tags", "any_of", nil)), "list of names")
		a.fails("find_tasks", in(object{"sort": []object{{"column": "Tags"}}}), "can't be sorted", `"Due"`)
		a.fails("find_tasks", in(object{"columns": []string{"Price"}}), `"Price"`, `"Est"`)
		if got := a.ask("find_tasks", in(object{"columns": []string{"Est", "est", "Due"}})); len(titles(got)) == 0 {
			t.Errorf("find_tasks with a column named twice = %v, want the tasks", got)
		}
		a.fails("find_tasks", in(object{"offset": 3}), "past the end")
		a.fails("find_tasks", in(cond("Due", "equals", "today")), "enum")
		if vs := must(a.svc.ListViews(t.Context()))(t); len(vs) != 0 {
			t.Errorf("views = %+v, want none saved", vs)
		}
	})
}

func TestPages(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		ctx := t.Context()
		c := must(a.svc.CreateCollection(ctx, "Home"))(t)
		note := must(a.svc.AddColumn(ctx, todo.Column{CollectionID: c.ID, Name: "Note", Type: todo.TypeText}))(t)
		for i := range 120 {
			task := todo.Task{CollectionID: c.ID, Title: fmt.Sprintf("Task %d", i+1)}
			if i == 0 {
				task.Values = map[todo.ColumnID]todo.Value{note.ID: todo.Text(strings.Repeat("long ", 200))}
			}
			must(a.svc.CreateTask(ctx, task, todo.QueryOptions{}))(t)
		}
		var got []string
		offset, calls := any(nil), 0
		for {
			args := object{"collection": "Home"}
			if offset != nil {
				args["offset"] = offset
			}
			r := a.ask("find_tasks", args)
			calls++
			if r["total"] != 120.0 {
				t.Fatalf("total = %v", r["total"])
			}
			if calls == 1 {
				first := list(r, "tasks")[0]
				wantJSON(t, "a task with a long value", first["too_long"], []string{"Note"})
				if r["showing"] != "1-50" || !strings.Contains(r["more"].(string), "70 more") || !strings.Contains(r["more"].(string), "offset 50 yourself") {
					t.Errorf("first page = %v, %v", r["showing"], r["more"])
				}
			}
			got = append(got, titles(r)...)
			if offset = r["next_offset"]; offset == nil {
				break
			}
		}
		if calls != 3 || len(got) != 120 || got[0] != "Task 1" || got[119] != "Task 120" {
			t.Errorf("%d tasks in %d calls, want 120 in 3: %q", len(got), calls, got)
		}

		// Tasks with much in them make for shorter pages, not longer replies.
		for _, task := range must(a.svc.QueryCollection(ctx, c.ID, todo.QueryOptions{}))(t).Tasks {
			must(a.svc.UpdateTask(ctx, task.ID, todo.TaskPatch{Title: new(strings.Repeat("x", 2000))}, todo.QueryOptions{}))(t)
		}
		text, _ := a.call("find_tasks", object{"collection": "Home"})
		if r := a.read(text); len(text) > 40_000 || len(titles(r)) < 10 || r["next_offset"] != float64(len(titles(r))) {
			t.Errorf("a page of long tasks is %d bytes with %d tasks, next_offset %v", len(text), len(titles(r)), r["next_offset"])
		}
	})
}

func TestReadTask(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		w := newWork(t, a.svc)
		must(a.svc.SaveView(t.Context(), todo.View{Name: "All", Type: todo.ViewTable, Collection: w.ID}))(t)
		must(a.svc.SaveView(t.Context(), todo.View{Name: "Ticked", Type: todo.ViewTable, Collection: w.ID,
			Filter: todo.Filter{Conditions: []todo.Condition{{Column: w.done.ID, Op: todo.OpChecked}}}}))(t)
		long := strings.Repeat("A long line.\n", 5000)
		must(a.svc.UpdateTask(t.Context(), w.proposal.ID, todo.TaskPatch{Body: &long}, todo.QueryOptions{}))(t)
		wantJSON(t, "read_task", a.ask("read_task", object{"id": w.proposal.ID}), object{
			"id": w.proposal.ID, "collection": "Work", "title": "Write proposal", "body": long, "done": false, "values": proposalValues,
			"created": "2026-12-15T10:00", "updated": "2026-12-15T10:00", "views": []string{"All"}})
		a.fails("read_task", object{"id": 999}, "there is no task 999")
	})
}

// TestInTrash asks for what is in the Trash, by ID and by name.
func TestInTrash(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		w, ctx := newWork(t, a.svc), t.Context()
		old := must(a.svc.SaveView(ctx, todo.View{Name: "Old", Type: todo.ViewTable, Collection: w.ID}))(t)
		must(a.svc.SaveView(ctx, todo.View{Name: "Kept", Type: todo.ViewTable, Collection: w.ID}))(t)
		home := must(a.svc.CreateCollection(ctx, "Home"))(t)
		must(a.svc.SaveCanvas(ctx, todo.Canvas{Name: "Main", Root: todo.WidgetNode{}}))(t)
		plans := must(a.svc.SaveCanvas(ctx, todo.Canvas{Name: "Plans", Root: todo.WidgetNode{}}))(t)
		for _, err := range []error{a.svc.DeleteTask(ctx, w.proposal.ID), a.svc.DeleteView(ctx, old.ID),
			a.svc.DeleteCollection(ctx, home.ID), a.svc.DeleteCanvas(ctx, plans.ID)} {
			if err != nil {
				t.Fatal(err)
			}
		}

		id := w.proposal.ID
		there := fmt.Sprintf("task %d is in the Trash and can be restored from there", id)
		a.fails("read_task", object{"id": id}, there)
		a.fails("edit_tasks", object{"tasks": []object{{"id": id, "title": "Proposal"}}}, there)
		a.fails("complete_tasks", object{"ids": []any{id}}, there)
		a.fails("delete_tasks", object{"ids": []any{id}}, there)

		in := func(kind, name string, id int64) string {
			return fmt.Sprintf(`The %s "%s" is in the Trash: restore_from_trash brings it back, given its ID, %d`, kind, name, id)
		}
		view := in("view", "Old", int64(old.ID))
		a.fails("read_view", object{"view": "old"}, `there is no view called "old"; there is "Kept"`, view)
		a.fails("delete_views", object{"views": []string{"Old"}}, view)
		a.fails("create_canvases", object{"canvases": []object{{"name": "New", "layout": object{"view": "Old"}}}}, view)
		a.ask("list_canvases", nil)
		a.fails("edit_canvases", object{"canvases": []object{{"canvas": "Main", "layout": object{"view": "Old"}}}}, view, "Nothing was changed")
		a.fails("edit_canvases", object{"canvases": []object{{"canvas": "Main", "widgets": []object{{"widget": 1, "view": "Old"}}}}}, view, "Nothing was changed")
		a.fails("find_tasks", object{"collection": "Home"}, in("collection", "Home", int64(home.ID)))
		a.fails("delete_canvases", object{"canvases": []string{"Plans"}}, in("canvas", "Plans", int64(plans.ID)))

		if err := a.svc.DeleteCollection(ctx, w.ID); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"Kept", "Old"} { // Old was deleted before Work was
			a.fails("read_view", object{"view": strings.ToLower(name)}, fmt.Sprintf(`The view "%s" is in the collection "Work", which is in the Trash: restore_from_trash brings that collection back, given its ID, %d`, name, w.ID))
		}
		if text, _ := a.call("read_view", object{"view": "Never"}); strings.Contains(text, "Trash") {
			t.Errorf("a view that never was: %s", text)
		}
	})
}

// TestFirstDay gives the one day that would be stored as no date.
func TestFirstDay(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		w := newWork(t, a.svc)
		const want = "0001-01-01 can't be used as a date"
		a.fails("add_tasks", object{"collection": "Work", "tasks": []object{{"title": "Old", "values": object{"Due": "0001-01-01"}}}}, `column "Due": `+want)
		a.fails("edit_tasks", object{"tasks": []object{{"id": w.proposal.ID, "values": object{"Meeting": "0001-01-01T14:30"}}}}, `column "Meeting": `+want)
		a.fails("add_columns", object{"collection": "Work", "columns": []object{{"name": "Start", "type": "date", "default": "0001-01-01"}}}, want)
	})
}
