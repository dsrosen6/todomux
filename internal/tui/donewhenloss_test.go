package tui_test

import (
	"testing"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
)

// Deleting or merging away a status or category that a Done when names says
// first whose Done when that turns off, wherever the statuses are edited,
// and changes nothing unless the answer is yes.
func TestStatusDeleteSaysDoneWhen(t *testing.T) {
	// The editor opens on the first of Not started, To do, In progress,
	// Doing, Complete, Done, Cancelled.
	complete := []string{"down", "down", "down", "down", "d"}
	const (
		none = iota
		byStatus
		byCategory
	)
	type want struct {
		prompt string // "" when nothing is asked
		lost   bool
	}
	cases := map[string]struct {
		coll, view int // what they check with
		press      []string
		want       want
	}{
		"category, collection and view": {byCategory, byCategory, append(complete, "end", "enter"),
			want{`Delete category "Complete" and its statuses? This removes them from 1 task, and turns off "Done when" for the collection and 1 view.`, true}},
		"category, collection": {byCategory, none, append(complete, "end", "enter"),
			want{`This removes them from 1 task, and turns off "Done when" for the collection.`, true}},
		"category, a view's status": {none, byStatus, append(complete, "end", "enter"),
			want{`This removes them from 1 task, and turns off "Done when" for 1 view.`, true}},
		"category, none": {none, none, append(complete, "end", "enter"),
			want{`Delete category "Complete" and its statuses? This removes them from 1 task.`, false}},
		"merge": {byCategory, byCategory, append(complete, "down", "enter"),
			want{`Delete category "Complete" and move its 2 statuses to "In progress"? This turns off "Done when" for the collection and 1 view.`, true}},
		"merge, one status named": {byStatus, byStatus, append(complete, "down", "enter"), want{}},
		"merge, none":             {none, none, append(complete, "down", "enter"), want{}},
		"status": {byStatus, byStatus, []string{"end", "up", "up", "d"},
			want{`Delete status "Done"? This removes it from 1 task, and turns off "Done when" for the collection and 1 view.`, true}},
		"status, its category named": {byCategory, byCategory, []string{"end", "up", "up", "d"},
			want{`Delete status "Done"? This removes it from 1 task.`, false}},
	}
	places := map[string]func(h *harness){
		"table": func(h *harness) { h.press("right", "right", "m", "down", "down", "enter") },
		"collection settings": func(h *harness) {
			h.press("C")
			h.toColumn("Status")
			h.press("o")
		},
	}
	for place, open := range places {
		for name, tt := range cases {
			t.Run(place+"/"+name, func(t *testing.T) {
				test(t, func(t *testing.T) {
					svc := localtest.New(t)
					v := arrangeStatus(t, svc, todo.ViewTable)
					h := start(t, svc, 80, 24)
					col := h.statusColumn(v)
					last := col.Categories[2]
					check := map[int]todo.Check{
						byStatus:   {Column: col.ID, Status: last.Statuses[0].ID},
						byCategory: {Column: col.ID, Category: last.ID},
					}
					v.Check = check[tt.view]
					mustSaveView(t, svc, v)
					if _, err := svc.SetCheck(t.Context(), v.Collection, check[tt.coll]); err != nil {
						t.Fatal(err)
					}
					h.settle()
					checks := func(when string, coll, view todo.Check) {
						t.Helper()
						colls, err := svc.ListCollections(t.Context())
						if err != nil {
							t.Fatal(err)
						}
						if got := colls[0].Check; got != coll {
							t.Errorf("%s, the collection's check = %+v, want %+v", when, got, coll)
						}
						if got := h.view(v.ID).Check; got != view {
							t.Errorf("%s, the view's check = %+v, want %+v", when, got, view)
						}
					}

					open(h)
					h.press(tt.press...)
					if tt.want.prompt != "" {
						h.wantConfirm(tt.want.prompt)
						if !tt.want.lost {
							h.wantConfirm("from 1 task.") // and no more
						}
						h.press("n")
						checks("after no", check[tt.coll], check[tt.view])
						if n := len(h.statusColumn(v).Statuses()); n != 4 {
							t.Fatalf("after no, %d statuses are left, want 4", n)
						}
						// The cursor is where it was, but not the choice.
						h.press("home")
						h.press(tt.press...)
						h.press("y")
					} else {
						h.noScreen("Confirm")
					}
					if after := h.statusColumn(v); len(after.Categories) == 3 && len(after.Statuses()) == 4 {
						t.Errorf("nothing was deleted: %v", shapeOf(after))
					}
					if tt.want.lost {
						checks("after yes", todo.Check{}, todo.Check{})
					} else {
						checks("after yes", check[tt.coll], check[tt.view])
					}
				})
			})
		}
	}
}

// Deletes that take nothing from a task still say it.
func TestUnusedStatusDeleteSaysDoneWhen(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := statusApp(t, todo.ViewTable)
		col := h.statusColumn(v)
		set := func(c todo.Check) {
			t.Helper()
			if _, err := h.svc.SetCheck(t.Context(), v.Collection, c); err != nil {
				t.Fatal(err)
			}
			h.settle()
		}
		set(todo.Check{Column: col.ID, Status: col.Categories[2].Statuses[1].ID})
		h.press("right", "right", "m", "down", "down", "enter", "end", "up", "d")
		h.wantConfirm(`Delete status "Cancelled"? No task has it. This turns off "Done when" for the collection.`)
		h.press("n", "end", "enter")
		h.typeText("Waiting")
		h.press("enter")
		col = h.statusColumn(v)
		set(todo.Check{Column: col.ID, Category: col.Categories[3].ID})
		h.press("d")
		h.wantConfirm(`Delete category "Waiting"? This turns off "Done when" for the collection.`)
	})
}
