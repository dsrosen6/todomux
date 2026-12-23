package todotest

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
)

// testLocks covers locking views and canvases: what a lock refuses, and what
// it leaves alone.
func testLocks(t *testing.T, newService func(t *testing.T) todo.Service) {
	// home is a collection with a table of it that refers to each of its
	// columns, on a canvas beside an empty widget.
	type home struct {
		todo.Collection
		est, tag todo.Column
		view     todo.View
		canvas   todo.Canvas
	}
	newHome := func(t *testing.T, svc todo.Service) home {
		t.Helper()
		h := home{Collection: mustCreateCollection(t, svc, "Home")}
		h.est = mustAddColumn(t, svc, h.ID, "Est", todo.TypeNumber)
		var err error
		if h.tag, err = svc.AddColumn(t.Context(), todo.Column{CollectionID: h.ID, Name: "Tag", Type: todo.TypeSelect, Options: []todo.Option{{Label: "Red"}, {Label: "Blue"}}}); err != nil {
			t.Fatal(err)
		}
		h.view = mustSaveView(t, svc, todo.View{
			Name: "Table", Type: todo.ViewTable, Collection: h.ID,
			Sorts:   []todo.Sort{{Column: h.est.ID}},
			Columns: []todo.ColumnEntry{{Column: h.est.ID, Width: 12}, {Column: h.tag.ID}},
			Pin:     h.est.ID,
			Filter:  todo.Filter{Conditions: []todo.Condition{{Column: h.tag.ID, Op: todo.OpAnyOf, Labels: []string{"Red"}}}},
		})
		h.canvas = mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.Split{
			Dir: todo.LeftRight, Ratio: 0.5, A: todo.WidgetNode{ViewID: h.view.ID, TitleOverride: "Chores"}, B: todo.WidgetNode{},
		}})
		return h
	}

	t.Run("View", func(t *testing.T) {
		svc := newService(t)
		h := newHome(t, svc)
		other := mustCreateCollection(t, svc, "Other")
		if h.view.Locked {
			t.Error("a new view is locked")
		}
		mustLock(t, svc, h.view.ID, true)
		locked := h.view
		locked.Locked = true
		if got := mustGetView(t, svc, h.view.ID); !reflect.DeepEqual(got, locked) {
			t.Errorf("GetView of a locked view = %+v, want %+v", got, locked)
		}
		if got := mustListViews(t, svc); !got[0].Locked {
			t.Errorf("ListViews = %+v, want it to say that the view is locked", got)
		}

		for name, change := range map[string]func(*todo.View){
			"name":         func(v *todo.View) { v.Name = "Other" },
			"name's case":  func(v *todo.View) { v.Name = "TABLE" },
			"type":         func(v *todo.View) { v.Type = todo.ViewChecklist },
			"collection":   func(v *todo.View) { *v = todo.View{ID: v.ID, Name: v.Name, Type: v.Type, Collection: other.ID} },
			"column order": func(v *todo.View) { slices.Reverse(v.Columns) },
			"hidden":       func(v *todo.View) { v.Columns[1].Hidden = true },
			"width":        func(v *todo.View) { v.Columns[0].Width = 20 },
			"wrap":         func(v *todo.View) { *v = v.WithWrap(todo.TitleColumnID, todo.WrapFull) },
			"pin":          func(v *todo.View) { v.Pin = 0 },
			"filter":       func(v *todo.View) { v.Filter = todo.Filter{} },
			"sorts":        func(v *todo.View) { v.Sorts = nil },
			"check":        func(v *todo.View) { v.Check = todo.Check{} },
			"number":       func(v *todo.View) { v.Number.Title = "Tasks" },
			// It says that the view is locked, not what else is wrong.
			"to what can't be": func(v *todo.View) { v.Sorts = []todo.Sort{{}} },
		} {
			// Whether or not the copy says that the view is locked.
			for _, v := range []todo.View{mustGetView(t, svc, h.view.ID), mustGetView(t, svc, h.view.ID)} {
				change(&v)
				_, err := svc.SaveView(t.Context(), v)
				wantLocked(t, "changing the "+name, err, `view "Table"`)
				v.Locked = false
				_, err = svc.SaveView(t.Context(), v)
				wantLocked(t, "changing the "+name+" in an old copy", err, `view "Table"`)
			}
		}
		wantLocked(t, "DeleteView", svc.DeleteView(t.Context(), h.view.ID), `view "Table"`)
		if got := mustGetView(t, svc, h.view.ID); !reflect.DeepEqual(got, locked) {
			t.Errorf("after refused changes, the view is %+v, want %+v", got, locked)
		}

		// The tasks and a copy of the view aren't what is locked.
		milk := mustCreateTaskWith(t, svc, todo.Task{CollectionID: h.ID, Title: "Milk", Values: map[todo.ColumnID]todo.Value{h.tag.ID: todo.Select(h.tag.Options[0].ID)}})
		if got := titles(mustQuery(t, svc, h.view.ID).Tasks); !slices.Equal(got, []string{"Milk"}) {
			t.Errorf("a locked view shows %q, want Milk", got)
		}
		if _, err := svc.UpdateTask(t.Context(), milk.ID, todo.TaskPatch{Title: new("Oat milk")}, todo.QueryOptions{}); err != nil {
			t.Errorf("UpdateTask: %v", err)
		}
		mustDelete(t, svc, milk.ID)
		dup, err := svc.DuplicateView(t.Context(), h.view.ID)
		if err != nil {
			t.Fatalf("DuplicateView of a locked view: %v", err)
		}
		if dup.Locked || mustGetView(t, svc, dup.ID).Locked {
			t.Error("the copy of a locked view is locked")
		}
		dup.Name = "Mine"
		mustSaveView(t, svc, dup)
		// Nor is a canvas it is on, or put on.
		h.canvas.Root = todo.WidgetNode{ViewID: h.view.ID}
		mustSaveCanvas(t, svc, h.canvas)

		mustLock(t, svc, h.view.ID, false)
		if got := mustGetView(t, svc, h.view.ID); !reflect.DeepEqual(got, h.view) {
			t.Errorf("after unlocking, the view is %+v, want %+v", got, h.view)
		}
		h.view.Name = "Renamed"
		mustSaveView(t, svc, h.view)
		mustDelete(t, svc, h.view.ID)
	})

	t.Run("Canvas", func(t *testing.T) {
		svc := newService(t)
		h := newHome(t, svc)
		before := mustSaveCanvas(t, svc, todo.Canvas{Name: "Other"})
		if h.canvas.Locked {
			t.Error("a new canvas is locked")
		}
		mustLock(t, svc, h.canvas.ID, true)
		locked := h.canvas
		locked.Locked = true
		if got := mustGetCanvas(t, svc, h.canvas.ID); !reflect.DeepEqual(got, locked) {
			t.Errorf("GetCanvas of a locked canvas = %+v, want %+v", got, locked)
		}

		root := h.canvas.Root.(todo.Split)
		with := func(fn func(*todo.Split)) todo.Node {
			s := root
			fn(&s)
			return s
		}
		for name, change := range map[string]func(*todo.Canvas){
			"split": func(c *todo.Canvas) {
				c.Root = with(func(s *todo.Split) { s.B = todo.Split{Dir: todo.TopBottom, Ratio: 0.5, A: s.B, B: todo.WidgetNode{}} })
			},
			"resize":       func(c *todo.Canvas) { c.Root = with(func(s *todo.Split) { s.Ratio = 0.6 }) },
			"close":        func(c *todo.Canvas) { c.Root = root.A },
			"close all":    func(c *todo.Canvas) { c.Root = nil },
			"swap":         func(c *todo.Canvas) { c.Root = with(func(s *todo.Split) { s.A, s.B = s.B, s.A }) },
			"view":         func(c *todo.Canvas) { c.Root = with(func(s *todo.Split) { s.B = todo.WidgetNode{ViewID: h.view.ID} }) },
			"title":        func(c *todo.Canvas) { c.Root = with(func(s *todo.Split) { s.A = todo.WidgetNode{ViewID: h.view.ID} }) },
			"name":         func(c *todo.Canvas) { c.Name = "Mine" },
			"name's case":  func(c *todo.Canvas) { c.Name = "MAIN" },
			"to a missing": func(c *todo.Canvas) { c.Root = todo.WidgetNode{ViewID: 999} },
		} {
			for _, c := range []todo.Canvas{locked, h.canvas} { // as it is, and an old copy
				change(&c)
				_, err := svc.SaveCanvas(t.Context(), c)
				wantLocked(t, name, err, `canvas "Main"`)
			}
		}
		wantLocked(t, "DeleteCanvas", svc.DeleteCanvas(t.Context(), h.canvas.ID), `canvas "Main"`)
		if got := mustGetCanvas(t, svc, h.canvas.ID); !reflect.DeepEqual(got, locked) {
			t.Errorf("after refused changes, the canvas is %+v, want %+v", got, locked)
		}

		// It moves among the others, and the view on it isn't locked.
		if err := svc.MoveCanvas(t.Context(), h.canvas.ID, 0); err != nil {
			t.Errorf("MoveCanvas of a locked canvas: %v", err)
		}
		if err := svc.MoveCanvas(t.Context(), before.ID, h.canvas.ID); err != nil {
			t.Errorf("MoveCanvas before a locked canvas: %v", err)
		}
		wantCanvases(t, svc, "Other Main")
		h.view.Name = "Renamed"
		mustSaveView(t, svc, h.view)

		mustLock(t, svc, h.canvas.ID, false)
		h.canvas.Name = "Mine"
		if got := mustSaveCanvas(t, svc, h.canvas); !reflect.DeepEqual(got, h.canvas) {
			t.Errorf("SaveCanvas once unlocked = %+v, want %+v", got, h.canvas)
		}
		mustDelete(t, svc, h.canvas.ID)
	})

	// An open app saves the whole of what it read, which may have been
	// before a lock was set, or say that a new one is locked.
	t.Run("SavingNeverChangesIt", func(t *testing.T) {
		svc := newService(t)
		h := newHome(t, svc)
		for _, locked := range []bool{true, false} {
			mustLock(t, svc, h.view.ID, locked)
			mustLock(t, svc, h.canvas.ID, locked)
			for _, says := range []bool{true, false} {
				h.view.Locked, h.canvas.Locked = says, says
				if v := mustSaveView(t, svc, h.view); v.Locked != locked || mustGetView(t, svc, v.ID).Locked != locked {
					t.Errorf("locked %t: saving a view that says %t gives %t", locked, says, v.Locked)
				}
				if c := mustSaveCanvas(t, svc, h.canvas); c.Locked != locked || mustGetCanvas(t, svc, c.ID).Locked != locked {
					t.Errorf("locked %t: saving a canvas that says %t gives %t", locked, says, c.Locked)
				}
			}
		}
		v := mustSaveView(t, svc, todo.View{Name: "New", Type: todo.ViewTable, Collection: h.ID, Locked: true})
		c := mustSaveCanvas(t, svc, todo.Canvas{Name: "New", Locked: true})
		if v.Locked || mustGetView(t, svc, v.ID).Locked || c.Locked || mustGetCanvas(t, svc, c.ID).Locked {
			t.Errorf("a new view and canvas are saved locked: %+v, %+v", v, c)
		}
	})

	t.Run("FollowsChangesElsewhere", func(t *testing.T) {
		svc := newService(t)
		h := newHome(t, svc)
		mustLock(t, svc, h.view.ID, true)
		mustLock(t, svc, h.canvas.ID, true)
		before := mustGetView(t, svc, h.view.ID)

		// A renamed option is renamed in the filter.
		h.tag.Options[0].Label = "Crimson"
		if _, err := svc.UpdateColumn(t.Context(), h.tag); err != nil {
			t.Fatal(err)
		}
		before.Filter.Conditions[0].Labels = []string{"Crimson"}
		if got := mustGetView(t, svc, h.view.ID); !reflect.DeepEqual(got, before) {
			t.Errorf("after renaming an option, the view is %+v, want %+v", got, before)
		}
		// A deleted column leaves it, and comes back. Meanwhile the view as
		// it shows can be saved.
		mustDelete(t, svc, h.est.ID)
		v := mustGetView(t, svc, h.view.ID)
		if len(v.Sorts) != 0 || len(v.Columns) != 1 || !v.Locked {
			t.Errorf("after deleting a column, the view is %+v", v)
		}
		mustSaveView(t, svc, v)
		mustRestore(t, svc, h.est.ID)
		if got := mustGetView(t, svc, h.view.ID); !reflect.DeepEqual(got, before) {
			t.Errorf("after restoring the column, the view is %+v, want %+v", got, before)
		}
		if err := svc.DeleteForGood(t.Context(), todo.InTrash(h.est.ID)); err == nil {
			t.Error("the column is still in the Trash")
		}
		mustDelete(t, svc, h.est.ID)
		if err := svc.DeleteForGood(t.Context(), todo.InTrash(h.est.ID)); err != nil {
			t.Fatal(err)
		}
		if v := mustGetView(t, svc, h.view.ID); len(v.Sorts) != 0 || !v.Locked {
			t.Errorf("after deleting the column for good, the view is %+v", v)
		}

		// A deleted view leaves an empty widget on the locked canvas, which
		// can be saved as it shows, and as it showed.
		full := mustGetCanvas(t, svc, h.canvas.ID)
		mustLock(t, svc, h.view.ID, false)
		mustDelete(t, svc, h.view.ID)
		emptied := mustGetCanvas(t, svc, h.canvas.ID)
		if w := emptied.Root.(todo.Split).A; w != (todo.WidgetNode{Trashed: h.view.ID, TitleOverride: "Chores"}) || !emptied.Locked {
			t.Errorf("after deleting its view, the canvas is %+v", emptied)
		}
		mustSaveCanvas(t, svc, emptied)
		mustSaveCanvas(t, svc, full)
		mustRestore(t, svc, h.view.ID)
		if got := mustGetCanvas(t, svc, h.canvas.ID); !reflect.DeepEqual(got, full) {
			t.Errorf("after restoring the view, the canvas is %+v, want %+v", got, full)
		}
		mustSaveCanvas(t, svc, emptied)
		mustDelete(t, svc, h.view.ID)
		if err := svc.DeleteForGood(t.Context(), todo.InTrash(h.view.ID)); err != nil {
			t.Fatal(err)
		}
		if got := mustGetCanvas(t, svc, h.canvas.ID); got.Root.(todo.Split).A != (todo.WidgetNode{}) || !got.Locked {
			t.Errorf("after deleting the view for good, the canvas is %+v", got)
		}
	})

	t.Run("Trash", func(t *testing.T) {
		svc := newService(t)
		h := newHome(t, svc)
		mustLock(t, svc, h.view.ID, true)
		mustLock(t, svc, h.canvas.ID, true)
		mustDelete(t, svc, h.ID) // with its locked view
		for what, err := range map[string]error{
			"view in the Trash":   svc.LockView(t.Context(), h.view.ID, false),
			"missing view":        svc.LockView(t.Context(), 999, true),
			"unlocking a missing": svc.LockView(t.Context(), 999, false),
			"missing canvas":      svc.LockCanvas(t.Context(), 999, true),
		} {
			if !isKind(err, todo.ErrNotFound) {
				t.Errorf("%s: error = %v, want ErrNotFound", what, err)
			}
		}
		mustRestore(t, svc, h.ID)
		if !mustGetView(t, svc, h.view.ID).Locked || !mustGetCanvas(t, svc, h.canvas.ID).Locked {
			t.Error("the view that went to the Trash with its collection isn't locked anymore, or the canvas it is on")
		}
	})

	t.Run("Events", func(t *testing.T) {
		svc := newService(t)
		h := newHome(t, svc)
		events := svc.Subscribe(t.Context())
		for _, locked := range []bool{true, false} {
			for range 2 { // the second changes nothing
				mustLock(t, svc, h.view.ID, locked)
			}
			wantEvent(t, events, todo.Event{Kind: todo.ViewUpdated, ViewID: h.view.ID})
			for range 2 {
				mustLock(t, svc, h.canvas.ID, locked)
			}
			wantEvent(t, events, todo.Event{Kind: todo.CanvasUpdated, CanvasID: h.canvas.ID})
		}
	})
}

// wantLocked checks that err refuses to change what, which is locked, and
// says so.
func wantLocked(t *testing.T, change string, err error, what string) {
	t.Helper()
	if !isKind(err, todo.ErrLocked) || !strings.Contains(err.Error(), what+" is locked") {
		t.Errorf("%s: error = %v, want ErrLocked naming %s", change, err, what)
	}
}

func mustLock[ID todo.ViewID | todo.CanvasID](t *testing.T, svc todo.Service, id ID, locked bool) {
	t.Helper()
	var err error
	switch id := any(id).(type) {
	case todo.ViewID:
		err = svc.LockView(t.Context(), id, locked)
	case todo.CanvasID:
		err = svc.LockCanvas(t.Context(), id, locked)
	}
	if err != nil {
		t.Fatalf("locking %v (%t): %v", todo.InTrash(id), locked, err)
	}
}

func mustGetCanvas(t *testing.T, svc todo.Service, id todo.CanvasID) todo.Canvas {
	t.Helper()
	c, err := svc.GetCanvas(t.Context(), id)
	if err != nil {
		t.Fatalf("GetCanvas(%d): %v", id, err)
	}
	return c
}
