package mcpserver_test

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/dsrosen6/todomux/internal/todo"
)

func get(t *testing.T, svc todo.Service, id todo.TaskID) todo.Task {
	t.Helper()
	return must(svc.GetTask(t.Context(), id, todo.QueryOptions{}))(t)
}

func TestAddTasks(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		w := newWork(t, a.svc)
		must(a.svc.SetDefault(t.Context(), w.size.ID, todo.Default{Value: todo.Select(w.size.Options[0].ID)}))(t)
		r := a.ask("add_tasks", object{"collection": "work", "tasks": []object{
			{"title": "Copy", "body": "Two\nlines", "values": proposalValues},
			{"title": "Plan", "values": object{"due": "next friday", "Meeting": "tomorrow 2pm", "est": "3", "Size": nil, "Tags": "errand", "done": true}},
			{"title": "Bad", "values": object{"Dew": 1, "Est": "lots", "Size": "Huge", "Due": "2026-12-20T10:00", "Created": "today"}},
			{"title": " "},
			{"title": "Bare"},
		}})
		added := list(r, "added")
		if len(added) != 3 {
			t.Fatalf("add_tasks = %v, want 3 added", r)
		}
		copied := get(t, a.svc, todo.TaskID(added[0]["id"].(float64)))
		if copied.Title != "Copy" || copied.Body != "Two\nlines" || !reflect.DeepEqual(copied.Values, w.proposal.Values) {
			t.Errorf("values sent back as they were read made %+v, want the proposal's %+v", copied, w.proposal.Values)
		}
		wantJSON(t, "words", added[1], object{"id": added[1]["id"], "title": "Plan", "done": true, "values": object{
			"Done": true, "Due": "2026-12-25", "Meeting": "2026-12-16T14:00", "Est": 3, "Tags": []string{"Errand"}}})
		wantJSON(t, "defaults", added[2], object{"id": added[2]["id"], "title": "Bare", "done": false, "values": object{"Size": "Small"}})
		failed := list(r, "failed")
		if len(failed) != 2 || failed[0]["item"] != "Bad" || failed[1]["item"] != " " {
			t.Fatalf("failed = %v, want Bad and the blank one", failed)
		}
		for _, want := range []string{`no column in Work called "Dew"`, `"Est" takes a number`, `"Small", "Large"`, "no time of day: give 2026-12-20", `"Created" can't be set`} {
			if !strings.Contains(failed[0]["error"].(string), want) {
				t.Errorf("Bad failed with %v, want it to say %s", failed[0]["error"], want)
			}
		}
		if n := must(a.svc.ListCollections(t.Context()))(t)[0].TaskCount; n != 6 {
			t.Errorf("%d tasks, want 6", n)
		}
		a.fails("add_tasks", object{"collection": "Work", "tasks": []object{{"title": ""}}}, "title is empty")
		a.fails("add_tasks", object{"collection": "Work", "tasks": []object{}}, "minItems")
		a.fails("add_tasks", object{"collection": "Work", "tasks": slices.Repeat([]object{{"title": "x"}}, 101)}, "maxItems")
		a.fails("add_tasks", object{"collection": "Work", "tasks": []object{{"title": "x", "due": "today"}}}, "due")
	})
}

func TestEditTasks(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		w := newWork(t, a.svc)
		other := must(a.svc.CreateCollection(t.Context(), "Home"))(t)
		milk := must(a.svc.CreateTask(t.Context(), todo.Task{CollectionID: other.ID, Title: "Milk"}, todo.QueryOptions{}))(t)
		r := a.ask("edit_tasks", object{"tasks": []object{
			{"id": w.proposal.ID, "values": object{"Client": nil, "Due": "today", "Tags": []string{"Errand"}}},
			{"id": w.invoice.ID, "title": "Send invoice", "body": "By post"},
			{"id": 999, "title": "Gone"},
			{"id": w.call.ID},
			{"id": milk.ID, "values": object{"Notes": "Oat", "Done": true}},
			{"id": w.call.ID, "values": object{"Due": "today", "due": "tomorrow"}},
		}})
		if n := len(list(r, "edited")); n != 3 {
			t.Fatalf("edit_tasks = %v, want 3 edited", r)
		}
		failed := list(r, "failed")
		if len(failed) != 3 || failed[0]["item"] != 999.0 || !strings.Contains(failed[1]["error"].(string), "nothing to change") || !strings.Contains(failed[2]["error"].(string), "twice") {
			t.Errorf("failed = %v", failed)
		}
		want := w.proposal
		want.Values[w.due.ID] = todo.NewDate(2026, 12, 15)
		want.Values[w.tags.ID] = todo.MultiSelect{w.tags.Options[1].ID}
		delete(want.Values, w.client.ID)
		if got := get(t, a.svc, w.proposal.ID); !reflect.DeepEqual(got.Values, want.Values) || got.Title != want.Title || got.Body != want.Body {
			t.Errorf("proposal = %+v, want only the named values changed: %+v", got, want)
		}
		if got := get(t, a.svc, w.invoice.ID); got.Title != "Send invoice" || got.Body != "By post" || !reflect.DeepEqual(got.Values, w.invoice.Values) {
			t.Errorf("invoice = %+v", got)
		}
		if got := get(t, a.svc, milk.ID); got.Body != "Oat" || len(got.Values) != 1 {
			t.Errorf("milk = %+v, want a body and Done", got)
		}
		a.ask("edit_tasks", object{"tasks": []object{{"id": milk.ID, "body": ""}}})
		if got := get(t, a.svc, milk.ID); got.Body != "" {
			t.Errorf("body = %q, want it emptied", got.Body)
		}
	})
}

// order returns the titles of the tasks of a collection in its own order.
func order(a *assistant, collection string) string {
	var titles []string
	for _, task := range list(a.ask("find_tasks", object{"collection": collection}), "tasks") {
		titles = append(titles, task["title"].(string))
	}
	return strings.Join(titles, ", ")
}

func TestMoveTasks(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		w := newWork(t, a.svc)
		milk := must(a.svc.CreateTask(t.Context(), todo.Task{CollectionID: must(a.svc.CreateCollection(t.Context(), "Home"))(t).ID, Title: "Milk"}, todo.QueryOptions{}))(t)
		a.ask("edit_tasks", object{"tasks": []object{{"id": w.call.ID, "before": w.proposal.ID}}})
		if got, want := order(a, "Work"), "Call back, Write proposal, Invoice"; got != want {
			t.Errorf("order = %s, want %s", got, want)
		}
		a.ask("edit_tasks", object{"tasks": []object{{"id": w.call.ID, "title": "Call", "before": nil}}})
		if got, want := order(a, "Work"), "Write proposal, Invoice, Call"; got != want {
			t.Errorf("order = %s, want %s", got, want)
		}
		a.fails("edit_tasks", object{"tasks": []object{{"id": w.call.ID, "before": milk.ID}}}, "another collection")
		a.fails("edit_tasks", object{"tasks": []object{{"id": w.call.ID, "title": "Ring", "before": 999}}}, "the rest was changed, but the task wasn't moved")
		if err := a.svc.DeleteTask(t.Context(), w.invoice.ID); err != nil {
			t.Fatal(err)
		}
		a.fails("edit_tasks", object{"tasks": []object{{"id": w.call.ID, "before": w.invoice.ID}}}, "in the Trash")
	})
}

func TestCopyTasks(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		w := newWork(t, a.svc)
		r := a.ask("copy_tasks", object{"ids": []any{w.proposal.ID, 999, w.invoice.ID}, "before": w.invoice.ID})
		copied, failed := list(r, "copied"), list(r, "failed")
		if len(copied) != 2 || len(failed) != 1 || failed[0]["item"] != 999.0 {
			t.Fatalf("copy_tasks = %v, want 2 copied and 999 failed", r)
		}
		wantJSON(t, "copy", copied[0]["values"], proposalValues)
		if copied[1]["done"] != true {
			t.Errorf("the copy of a finished task = %v, want it done", copied[1])
		}
		if got := get(t, a.svc, todo.TaskID(copied[0]["id"].(float64))); got.ID == w.proposal.ID || got.Body != w.proposal.Body {
			t.Errorf("copy = %+v, want a new task with the proposal's body", got)
		}
		a.ask("copy_tasks", object{"ids": []any{w.proposal.ID}})
		if got, want := order(a, "Work"), "Write proposal, Write proposal, Invoice, Invoice, Call back, Write proposal"; got != want {
			t.Errorf("order = %s, want %s", got, want)
		}
	})
}

func TestCompleteTasks(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		ctx := t.Context()
		w := newWork(t, a.svc)
		board := must(a.svc.SaveView(ctx, todo.View{Name: "Board", Type: todo.ViewTable, Collection: w.ID,
			Check: todo.Check{Column: w.status.ID, Category: w.status.Categories[2].ID}}))(t)
		unticked := must(a.svc.SaveView(ctx, todo.View{Name: "Unticked", Type: todo.ViewTable, Collection: w.ID}))(t)
		unticked.Check = todo.Check{} // a new view starts with the default one
		must(a.svc.SaveView(ctx, unticked))(t)
		status := func(id todo.TaskID) string {
			o, _ := w.status.Option(todo.OptionID(get(t, a.svc, id).Values[w.status.ID].(todo.Status)))
			return o.Label
		}
		ticked := func(id todo.TaskID) bool { return get(t, a.svc, id).Values[w.done.ID] == todo.Checkbox(true) }

		// By the collection's own check.
		r := list(a.ask("complete_tasks", object{"ids": []any{w.proposal.ID, w.invoice.ID}}), "changed")
		if !ticked(w.proposal.ID) || r[0]["done"] != true || r[0]["unchanged"] != nil || r[1]["unchanged"] != true || status(w.proposal.ID) != "Doing" {
			t.Errorf("complete_tasks = %v", r)
		}
		a.ask("complete_tasks", object{"ids": []any{w.proposal.ID}, "done": false})
		if ticked(w.proposal.ID) {
			t.Error("done: false left the task ticked")
		}

		// By a view's, and by one that is named.
		a.ask("complete_tasks", object{"ids": []any{w.proposal.ID}, "view": "board"})
		if status(w.proposal.ID) != "Done" || ticked(w.proposal.ID) {
			t.Errorf("by the view: status = %q, ticked %v; want Done and not", status(w.proposal.ID), ticked(w.proposal.ID))
		}
		a.ask("complete_tasks", object{"ids": []any{w.proposal.ID}, "done": false, "done_when": object{"column": "Status", "category": "Complete"}})
		if got := status(w.proposal.ID); got != "To do" {
			t.Errorf("not done by category: status = %q, want To do", got)
		}
		a.ask("complete_tasks", object{"ids": []any{w.proposal.ID}, "done_when": object{"column": "status", "status": "cancelled"}})
		if got := status(w.proposal.ID); got != "Cancelled" {
			t.Errorf("by a status: %q, want Cancelled", got)
		}

		ids := []any{w.call.ID}
		a.fails("complete_tasks", object{"ids": ids, "view": "Unticked"}, `nothing marks tasks done in view "Unticked"`, `"Done", "Status"`)
		a.fails("complete_tasks", object{"ids": ids, "view": "Board", "done_when": object{"column": "Done"}}, "not both")
		a.fails("complete_tasks", object{"ids": ids, "done_when": object{"column": "Status", "status": "Done", "category": "Complete"}}, "both a status and a category", "not both", `"To do", "Doing", "Done", "Cancelled"`, `"Complete"`)
		a.fails("complete_tasks", object{"ids": ids, "done_when": object{"column": "Status"}}, "nothing says", "not both", `"To do", "Doing", "Done", "Cancelled"`, `"Complete"`)
		a.fails("complete_tasks", object{"ids": ids, "done_when": object{"column": "Client"}}, "can't mark tasks done")
		a.fails("complete_tasks", object{"ids": []any{999}}, "there is no task 999")

		home := must(a.svc.CreateCollection(ctx, "Home"))(t)
		milk := must(a.svc.CreateTask(ctx, todo.Task{CollectionID: home.ID, Title: "Milk"}, todo.QueryOptions{}))(t)
		a.fails("complete_tasks", object{"ids": []any{milk.ID}, "view": "Board"}, "it is in Home")
		if err := a.svc.DeleteColumn(ctx, must(a.svc.ListColumns(ctx, home.ID))(t)[0].ID); err != nil {
			t.Fatal(err)
		}
		a.fails("complete_tasks", object{"ids": []any{milk.ID}}, "nothing marks tasks done in Home", "edit_collection", "no checkbox or status column at all")

		// A category with no statuses can't be given to a task.
		st := w.status
		st.Categories = slices.Clone(st.Categories)
		st.Categories[2].Statuses = nil
		must(a.svc.UpdateColumn(ctx, st))(t)
		if must(a.svc.GetView(ctx, board.ID))(t).Check.IsZero() {
			t.Fatal("the view lost its check")
		}
		a.fails("complete_tasks", object{"ids": ids, "view": "Board"}, `category "Complete" has no status`)
	})
}

func trash(kind string, id any) object { return object{"kind": kind, "id": id} }

func TestTrash(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		ctx := t.Context()
		w := newWork(t, a.svc)
		r := a.ask("delete_tasks", object{"ids": []any{w.proposal.ID, 999, w.call.ID}})
		wantJSON(t, "moved", r["moved_to_trash"], []todo.TaskID{w.proposal.ID, w.call.ID})
		wantJSON(t, "failed", r["failed"], []object{{"item": 999, "error": list(r, "failed")[0]["error"]}})
		if err := a.svc.DeleteColumn(ctx, w.due.ID); err != nil {
			t.Fatal(err)
		}
		home := must(a.svc.CreateCollection(ctx, "Home"))(t)
		must(a.svc.CreateTask(ctx, todo.Task{CollectionID: home.ID, Title: "Milk"}, todo.QueryOptions{}))(t)
		if err := a.svc.DeleteCollection(ctx, home.ID); err != nil {
			t.Fatal(err)
		}
		r = a.ask("list_trash", nil)
		if r["total"] != 4.0 {
			t.Fatalf("list_trash = %v, want 4", r)
		}
		byName := map[any]object{}
		for _, e := range list(r, "trash") {
			byName[e["name"]] = e
		}
		wantJSON(t, "the task", byName["Call back"], object{"kind": "task", "id": w.call.ID, "name": "Call back", "collection": "Work", "deleted": "2026-12-15T10:00", "days_left": 30})
		wantJSON(t, "the collection", byName["Home"], object{"kind": "collection", "id": home.ID, "name": "Home", "deleted": "2026-12-15T10:00", "days_left": 30, "tasks": 1})

		must(a.svc.CreateCollection(ctx, "Home"))(t)
		r = a.ask("restore_from_trash", object{"items": []object{trash("task", w.call.ID), trash("collection", home.ID), trash("view", 5)}})
		wantJSON(t, "restored", r["restored"], []object{
			{"kind": "task", "id": w.call.ID, "name": "Call back", "collection": "Work"}, {"kind": "collection", "id": home.ID, "name": "Home 2"}})
		if len(list(r, "failed")) != 1 {
			t.Errorf("restore_from_trash = %v, want the view to fail", r)
		}
		get(t, a.svc, w.call.ID)

		loss := a.ask("delete_for_good", object{"items": []object{trash("column", w.due.ID)}})
		wantJSON(t, "would delete", loss["would_delete_for_good"], object{"column": 1})
		if loss["column_values_in_tasks"] == nil || loss["code"] == "" || !strings.Contains(loss["next"].(string), "Nothing has been deleted or changed yet") {
			t.Errorf("delete_for_good, first step = %v", loss)
		}
		if n := len(must(a.svc.ListTrash(ctx))(t)); n != 2 {
			t.Fatalf("the first step left %d in the Trash, want both", n)
		}
		a.fails("delete_for_good", object{"items": []object{trash("task", w.call.ID)}}, "isn't in the Trash", "Nothing was deleted")
	})
}

// TestTwoSteps checks that a code does exactly what was described, once.
func TestTwoSteps(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		ctx := t.Context()
		w := newWork(t, a.svc)
		drop := func(ids ...todo.TaskID) {
			t.Helper()
			for _, id := range ids {
				if err := a.svc.DeleteTask(ctx, id); err != nil {
					t.Fatal(err)
				}
			}
		}
		left := func(want int) {
			t.Helper()
			if got := len(must(a.svc.ListTrash(ctx))(t)); got != want {
				t.Errorf("%d in the Trash, want %d", got, want)
			}
		}
		a.fails("empty_trash", nil, "empty already")
		drop(w.proposal.ID, w.invoice.ID)
		one, two := trash("task", w.proposal.ID), trash("task", w.invoice.ID)
		codeFor := func(tool string, args object) string {
			t.Helper()
			return a.ask(tool, args)["code"].(string)
		}

		a.fails("empty_trash", object{"code": "made up"}, "isn't valid", "Nothing was deleted")
		// Other things than it described, by the same or another tool.
		a.fails("delete_for_good", object{"items": []object{one, two}, "code": codeFor("delete_for_good", object{"items": []object{one}})}, "something else")
		a.fails("empty_trash", object{"code": codeFor("delete_for_good", object{"items": []object{one, two}})}, "is for delete_for_good")
		// Something deleted since.
		code := codeFor("empty_trash", nil)
		drop(w.call.ID)
		a.fails("empty_trash", object{"code": code}, "changed since")
		a.fails("empty_trash", object{"code": code}, "used already")
		// The collection they came from has another name since.
		code = codeFor("empty_trash", nil)
		must(a.svc.RenameCollection(ctx, w.ID, "Job"))(t)
		a.fails("empty_trash", object{"code": code}, "changed since")
		// Another process.
		a.fails("empty_trash", object{"code": codeFor("empty_trash", nil)[:9] + "?"}, "isn't valid")
		other := connect(t, a.svc, "")
		a.fails("empty_trash", object{"code": other.ask("empty_trash", nil)["code"]}, "another session")
		left(3)

		// The same things named in another order, or twice, are the same.
		code = codeFor("delete_for_good", object{"items": []object{one, two}})
		r := a.ask("delete_for_good", object{"items": []object{two, one, two}, "code": code})
		wantJSON(t, "deleted", r["deleted_for_good"], []object{two, one})
		left(1)
		a.fails("restore_from_trash", object{"items": []object{one}}, "is not in the Trash")
		r = a.ask("empty_trash", object{"code": codeFor("empty_trash", nil)})
		wantJSON(t, "emptied", r["deleted_for_good"], []object{trash("task", w.call.ID)})
		left(0)
	})
}

// faulty is a service whose changes fail with err from call number at on,
// after which it says nothing was sent. Reads work.
type faulty struct {
	todo.Service
	at    int
	err   error
	calls int
}

func (f *faulty) UpdateTask(ctx context.Context, id todo.TaskID, p todo.TaskPatch, opts todo.QueryOptions) (todo.Task, error) {
	if f.calls++; f.calls == f.at {
		return todo.Task{}, f.err
	}
	return f.Service.UpdateTask(ctx, id, p, opts)
}

func (f *faulty) DeleteForGood(ctx context.Context, ref todo.TrashRef) error {
	if f.calls++; f.calls == f.at {
		return f.err
	}
	return f.Service.DeleteForGood(ctx, ref)
}

// TestLostServer checks what becomes of a batch once the server can't be
// reached: what isn't known is said, nothing is sent twice, and the rest
// isn't tried.
func TestLostServer(t *testing.T) {
	lost := fmt.Errorf("%w (%w)", todo.ErrUnreachable, todo.ErrMaybeSaved)
	for _, tt := range []struct {
		name             string
		err              error
		unsure, notTried []int
		note             string
	}{
		{"reply lost", lost, []int{1}, []int{2, 3}, "before doing it again"},
		{"not sent", todo.ErrUnreachable, nil, []int{1, 2, 3}, "was not saved"},
		{"refused", todo.ErrRefused, nil, []int{1, 2, 3}, "refused"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			svc := &faulty{Service: localService(t), at: 2, err: tt.err}
			a := connect(t, svc, "")
			c := must(svc.CreateCollection(t.Context(), "Home"))(t)
			var ids []todo.TaskID
			var edits, items []object
			for i := range 4 {
				ids = append(ids, must(svc.CreateTask(t.Context(), todo.Task{CollectionID: c.ID, Title: fmt.Sprint(i)}, todo.QueryOptions{}))(t).ID)
				edits = append(edits, object{"id": ids[i], "title": "new"})
				items = append(items, trash("task", ids[i]))
			}
			at := func(is []int, item func(i int) any) any {
				var out []any
				for _, i := range is {
					out = append(out, item(i))
				}
				if out == nil {
					return nil
				}
				return out
			}
			r := a.ask("edit_tasks", object{"tasks": edits})
			if len(list(r, "edited")) != 1 || r["failed"] != nil || !strings.Contains(r["note"].(string), tt.note) {
				t.Errorf("edit_tasks = %v", r)
			}
			wantJSON(t, "may_have_been_saved", r["may_have_been_saved"], at(tt.unsure, func(i int) any { return ids[i] }))
			wantJSON(t, "not_tried", r["not_tried"], at(tt.notTried, func(i int) any { return ids[i] }))
			if svc.calls != 2 {
				t.Errorf("%d changes sent, want 2", svc.calls)
			}

			for _, id := range ids {
				if err := svc.DeleteTask(t.Context(), id); err != nil {
					t.Fatal(err)
				}
			}
			code := a.ask("delete_for_good", object{"items": items})["code"]
			svc.calls = 0
			r = a.ask("delete_for_good", object{"items": items, "code": code})
			wantJSON(t, "deleting: may_have_been_saved", r["may_have_been_saved"], at(tt.unsure, func(i int) any { return items[i] }))
			wantJSON(t, "deleting: not_tried", r["not_tried"], at(tt.notTried, func(i int) any { return items[i] }))

			// Nothing at all done is an error, which still tells the two apart.
			svc.at, svc.calls = 1, 0
			must(svc.Restore(t.Context(), todo.InTrash(ids[1])))(t)
			want := "not_tried"
			if tt.unsure != nil {
				want = "may_have_been_saved"
			}
			a.fails("edit_tasks", object{"tasks": edits[1:2]}, want)
		})
	}
}

// slow is a service whose second change waits to be cancelled.
type slow struct {
	todo.Service
	calls   int
	waiting chan struct{}
	ended   chan error
}

func (s *slow) DeleteTask(ctx context.Context, id todo.TaskID) error {
	if s.calls++; s.calls < 2 {
		return s.Service.DeleteTask(ctx, id)
	}
	close(s.waiting)
	<-ctx.Done()
	s.ended <- ctx.Err()
	return ctx.Err()
}

func TestCancelledCallStops(t *testing.T) {
	for _, version := range []string{"2025-11-25", "2026-07-28"} {
		svc := &slow{Service: localService(t), waiting: make(chan struct{}), ended: make(chan error, 1)}
		w := newWork(t, svc)
		a := connect(t, svc, version)
		ctx, cancel := context.WithCancel(t.Context())
		go func() {
			<-svc.waiting
			cancel()
		}()
		_, err := a.session.CallTool(ctx, &mcp.CallToolParams{Name: "delete_tasks", Arguments: object{"ids": []any{w.proposal.ID, w.invoice.ID, w.call.ID}}})
		if err == nil {
			t.Errorf("speaking %s: a cancelled call gave a reply", version)
		}
		<-svc.ended
		a.ask("list_collections", nil) // it still answers
		if svc.calls != 2 {
			t.Errorf("speaking %s: %d deletions, want none after it was cancelled", version, svc.calls)
		}
	}
}
