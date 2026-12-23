package mcpserver_test

import (
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
)

// TestLocks has an assistant refused a change to what is locked, told what to
// do, and unlock it in a call of its own.
func TestLocks(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		ids := newViews(t, a.svc, "Today", "Errands")
		layout := leftRight(0.5, show(ids["Today"]), todo.WidgetNode{})
		for _, c := range []todo.Canvas{{Name: "Main", Root: layout}, {Name: "Other"}} {
			must(a.svc.SaveCanvas(t.Context(), c))(t)
		}
		if v, c := a.viewNow("Today"), a.canvasNow("Main"); v["locked"] != nil || c["locked"] != nil {
			t.Errorf("before locking anything, the view is %v and the canvas %v", v, c)
		}
		wantJSON(t, "set_locks", a.ask("set_locks", object{"canvases": []string{"main"}, "views": []string{"today"}, "locked": true}),
			object{"locked": []object{{"canvas": "Main"}, {"view": "Today"}}})
		view, canvas := a.viewNow("Today"), a.canvasNow("Main")
		if view["locked"] != true || canvas["locked"] != true || a.viewNow("Errands")["locked"] != nil || a.canvasNow("Other")["locked"] != nil {
			t.Errorf("after locking them, the view is %v and the canvas %v", view, canvas)
		}

		how := "unlock it first with set_locks, in a call of its own"
		viewSays, canvasSays := `view "Today" is locked`, `canvas "Main" is locked`
		a.editFails("Today", object{"type": "table"}, viewSays, how)
		a.editFails("Today", object{"name": "Now"}, viewSays, how)
		a.fails("delete_views", object{"views": []string{"Today"}}, viewSays, how)
		a.canvasFails("Main", object{"name": "Home"}, canvasSays, how)
		a.canvasFails("Main", object{"widgets": []object{{"widget": "Today", "width": 0.7}}}, canvasSays, how)
		a.canvasFails("Main", object{"widgets": []object{{"widget": 2, "view": "Errands"}}}, canvasSays, how)
		a.canvasFails("Main", object{"layout": object{"view": "Errands"}}, canvasSays, how)
		a.fails("delete_canvases", object{"canvases": []string{"Main"}}, canvasSays, how)
		// Nothing unlocks along with something else.
		a.editFails("Today", object{"locked": false, "type": "table"}, "only set_locks")
		a.editFails("Errands", object{"locked": true}, "only set_locks")
		a.canvasFails("Main", object{"locked": false, "name": "Home"}, "only set_locks")
		a.canvasFails("Other", object{"locked": true}, "only set_locks")
		a.wantRoot("Main", layout)

		// What was listed can be sent back, and changes nothing.
		same := object{}
		for k, v := range view {
			same[k] = v
		}
		if got := a.editView("Today", same); got["unchanged"] != true {
			t.Errorf("the locked view sent back = %v, want it unchanged", got)
		}
		if got := a.editCanvas("Main", object{"name": "Main", "locked": true, "layout": canvas["layout"]}); got["unchanged"] != true {
			t.Errorf("the locked canvas sent back = %v, want it unchanged", got)
		}
		view["name"], canvas["name"] = "Today too", "Main too"
		if got := list(a.ask("create_views", object{"views": []object{view}}), "created")[0]; got["locked"] != nil {
			t.Errorf("a view made from a locked one = %v", got)
		}
		if got := list(a.ask("create_canvases", object{"canvases": []object{canvas}}), "created")[0]; got["locked"] != nil {
			t.Errorf("a canvas made from a locked one = %v", got)
		}
		// What a lock leaves alone.
		a.editCanvas("Main", object{"before": nil})
		a.ask("duplicate_views", object{"views": []string{"Today"}})
		if got := a.viewNow("Today copy"); got["locked"] != nil {
			t.Errorf("the copy of a locked view = %v", got)
		}

		wantJSON(t, "set_locks", a.ask("set_locks", object{"canvases": []string{"Main"}, "views": []string{"Today"}, "locked": false}),
			object{"unlocked": []object{{"canvas": "Main"}, {"view": "Today"}}})
		a.editView("Today", object{"type": "table"})
		a.editCanvas("Main", object{"name": "Home"})
		a.ask("delete_views", object{"views": []string{"Today"}})

		a.fails("set_locks", object{"locked": true}, "name canvases, views or both")
		a.fails("set_locks", object{"views": []string{"Today", "Nowhere"}, "locked": true}, "Trash", `"Nowhere"`)
	})
}
