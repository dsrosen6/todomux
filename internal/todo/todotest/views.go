package todotest

import (
	"reflect"
	"strings"
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
)

func testViews(t *testing.T, newService func(t *testing.T) todo.Service) {
	t.Run("ListEmpty", func(t *testing.T) {
		svc := newService(t)
		if got := mustListViews(t, svc); len(got) != 0 {
			t.Errorf("ListViews on a new service = %+v, want none", got)
		}
	})

	t.Run("CreateGetList", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		work := mustCreateCollection(t, svc, "Work")
		v, err := svc.SaveView(t.Context(), todo.View{Name: " Everything ", Type: todo.ViewTable, Collection: work.ID})
		if err != nil {
			t.Fatalf("SaveView: %v", err)
		}
		if v.ID == 0 {
			t.Error("SaveView returned ID 0")
		}
		// A new view checks tasks off with its collection's Done column.
		want := todo.View{ID: v.ID, Name: "Everything", Type: todo.ViewTable, Collection: work.ID,
			Check: todo.Check{Column: mustDone(t, svc, work.ID).ID}}
		if !reflect.DeepEqual(v, want) {
			t.Errorf("SaveView = %+v, want %+v (trimmed name, Done check)", v, want)
		}
		got, err := svc.GetView(t.Context(), v.ID)
		if err != nil {
			t.Fatalf("GetView: %v", err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("GetView = %+v, want %+v", got, want)
		}

		second := mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewChecklist, Collection: home.ID})
		if got, want := mustListViews(t, svc), []todo.View{want, second}; !reflect.DeepEqual(got, want) {
			t.Errorf("ListViews = %+v, want %+v", got, want)
		}
	})

	t.Run("Update", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		work := mustCreateCollection(t, svc, "Work")
		v := mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewChecklist, Collection: home.ID})

		v.Name = "Everything"
		v.Type = todo.ViewTable
		v.Collection = work.ID
		v.Check = todo.Check{Column: mustDone(t, svc, work.ID).ID}
		got, err := svc.SaveView(t.Context(), v)
		if err != nil {
			t.Fatalf("SaveView (update): %v", err)
		}
		if !reflect.DeepEqual(got, v) {
			t.Errorf("SaveView (update) = %+v, want %+v", got, v)
		}
		if list := mustListViews(t, svc); !reflect.DeepEqual(list, []todo.View{v}) {
			t.Errorf("after update, ListViews = %+v, want only %+v", list, v)
		}

		// Changing only the case of its own name is not a conflict.
		v.Name = "EVERYTHING"
		if _, err := svc.SaveView(t.Context(), v); err != nil {
			t.Errorf("SaveView renaming a view to a different case: %v", err)
		}
	})

	t.Run("DropsOtherCollectionsColumns", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		work := mustCreateCollection(t, svc, "Work")
		homeEst := mustAddColumn(t, svc, home.ID, "Est", todo.TypeNumber)
		workEst := mustAddColumn(t, svc, work.ID, "Est", todo.TypeNumber)
		homeDone := mustDone(t, svc, home.ID)
		v := mustSaveView(t, svc, todo.View{
			Name: "Home", Type: todo.ViewNumber, Collection: home.ID,
			Filter: todo.Filter{Conditions: []todo.Condition{
				{Column: homeEst.ID, Op: todo.OpGe, Number: 1},
				{Column: todo.TitleColumnID, Op: todo.OpContains, Text: "a"},
			}},
			Sorts:   []todo.Sort{{Column: homeEst.ID}, {Column: todo.TitleColumnID}},
			Columns: []todo.ColumnEntry{{Column: homeEst.ID, Hidden: true}, {Column: homeDone.ID, Hidden: true}},
			Number:  todo.NumberSettings{Aggregate: todo.AggSum, Column: homeEst.ID},
		})

		// Moving the view to Work keeps only what refers to Title: Home's
		// Done is not Work's, so the check goes too.
		v.Collection = work.ID
		got, err := svc.SaveView(t.Context(), v)
		if err != nil {
			t.Fatalf("SaveView (new collection): %v", err)
		}
		want := v
		want.Filter = todo.Filter{Conditions: v.Filter.Conditions[1:]}
		want.Sorts = []todo.Sort{{Column: todo.TitleColumnID}}
		want.Columns = nil
		want.Number.Column = 0
		want.Check = todo.Check{}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("SaveView = %+v,\nwant %+v", got, want)
		}
		if got, err := svc.GetView(t.Context(), v.ID); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("GetView = %+v, %v;\nwant %+v", got, err, want)
		}

		// A new view keeps only its own collection's columns too.
		nv := mustSaveView(t, svc, todo.View{Name: "Work", Type: todo.ViewTable, Collection: work.ID,
			Sorts: []todo.Sort{{Column: homeEst.ID}, {Column: workEst.ID}}})
		if want := []todo.Sort{{Column: workEst.ID}}; !reflect.DeepEqual(nv.Sorts, want) {
			t.Errorf("new view sorts = %+v, want %+v", nv.Sorts, want)
		}
	})

	t.Run("Rejects", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewChecklist, Collection: home.ID})
		src := home.ID
		tests := []struct {
			name string
			view todo.View
			want error
		}{
			{"empty name", todo.View{Name: "  ", Type: todo.ViewChecklist, Collection: src}, todo.ErrInvalid},
			{"duplicate name", todo.View{Name: " hOME ", Type: todo.ViewChecklist, Collection: src}, todo.ErrConflict},
			{"unknown type", todo.View{Name: "X", Type: "kanban", Collection: src}, todo.ErrInvalid},
			{"no collection", todo.View{Name: "X", Type: todo.ViewChecklist}, todo.ErrInvalid},
			{"missing collection", todo.View{Name: "X", Type: todo.ViewChecklist, Collection: 999}, todo.ErrNotFound},
			{"unknown aggregate", todo.View{Name: "X", Type: todo.ViewNumber, Collection: src, Number: todo.NumberSettings{Aggregate: "median"}}, todo.ErrInvalid},
			{"unknown number style", todo.View{Name: "X", Type: todo.ViewNumber, Collection: src, Number: todo.NumberSettings{Style: "huge"}}, todo.ErrInvalid},
			{"missing view", todo.View{ID: 999, Name: "X", Type: todo.ViewChecklist, Collection: src}, todo.ErrNotFound},
		}
		for _, tt := range tests {
			if _, err := svc.SaveView(t.Context(), tt.view); !isKind(err, tt.want) {
				t.Errorf("SaveView with %s: error = %v, want %v", tt.name, err, tt.want)
			}
		}
		if n := len(mustListViews(t, svc)); n != 1 {
			t.Errorf("after rejected saves, %d views exist, want 1", n)
		}
	})

	t.Run("RejectsBadUpdate", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewChecklist, Collection: home.ID})
		v := mustSaveView(t, svc, todo.View{Name: "Chores", Type: todo.ViewChecklist, Collection: home.ID})

		renamed := v
		renamed.Name = "HOME"
		if _, err := svc.SaveView(t.Context(), renamed); !isKind(err, todo.ErrConflict) {
			t.Errorf("renaming a view to another's name in a different case: error = %v, want ErrConflict", err)
		}
		missing := v
		missing.Collection = 999
		if _, err := svc.SaveView(t.Context(), missing); !isKind(err, todo.ErrNotFound) {
			t.Errorf("moving a view to a missing collection: error = %v, want ErrNotFound", err)
		}
		if got, err := svc.GetView(t.Context(), v.ID); err != nil || !reflect.DeepEqual(got, v) {
			t.Errorf("after rejected updates, GetView = %+v, %v; want %+v unchanged", got, err, v)
		}
	})

	t.Run("NumberSettingsRoundTrip", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		est := mustAddColumn(t, svc, home.ID, "Est", todo.TypeNumber)
		v := mustSaveView(t, svc, todo.View{Name: "Hours", Type: todo.ViewNumber, Collection: home.ID,
			Number: todo.NumberSettings{Aggregate: todo.AggSum, Column: est.ID, Title: "Left", Prefix: "~", Suffix: " h", Style: todo.NumberThin}})
		got, err := svc.GetView(t.Context(), v.ID)
		if err != nil {
			t.Fatalf("GetView: %v", err)
		}
		if !reflect.DeepEqual(got, v) {
			t.Errorf("GetView = %+v, want %+v", got, v)
		}
		dup, err := svc.DuplicateView(t.Context(), v.ID)
		if err != nil {
			t.Fatalf("DuplicateView: %v", err)
		}
		if dup.Number != v.Number {
			t.Errorf("DuplicateView Number = %+v, want %+v", dup.Number, v.Number)
		}
	})

	t.Run("GetMissing", func(t *testing.T) {
		svc := newService(t)
		if _, err := svc.GetView(t.Context(), 999); !isKind(err, todo.ErrNotFound) {
			t.Errorf("GetView(999) error = %v, want ErrNotFound", err)
		}
	})
}

// testMoveView covers the order of a collection's views.
func testMoveView(t *testing.T, newService func(t *testing.T) todo.Service) {
	// arrange makes the collections Home, with the views A to D, and Work, with
	// X and Y, made between them. It returns the views by name, with none for "".
	type arranged struct {
		home, work todo.Collection
		views      map[string]todo.View
	}
	arrange := func(t *testing.T, svc todo.Service) arranged {
		t.Helper()
		a := arranged{mustCreateCollection(t, svc, "Home"), mustCreateCollection(t, svc, "Work"), map[string]todo.View{"": {}}}
		for _, name := range []string{"A", "X", "B", "C", "Y", "D"} {
			c := a.home
			if name >= "X" {
				c = a.work
			}
			a.views[name] = mustSaveView(t, svc, todo.View{Name: name, Type: todo.ViewTable, Collection: c.ID})
		}
		return a
	}
	move := func(t *testing.T, svc todo.Service, v, before todo.View) {
		t.Helper()
		if err := svc.MoveView(t.Context(), v.ID, before.ID); err != nil {
			t.Fatalf("MoveView(%s, %s): %v", v.Name, before.Name, err)
		}
	}
	// want checks the names of each collection's views, in order.
	want := func(t *testing.T, svc todo.Service, a arranged, home, work string) {
		t.Helper()
		names := map[todo.CollectionID][]string{}
		for _, v := range mustListViews(t, svc) {
			names[v.Collection] = append(names[v.Collection], v.Name)
		}
		if got := strings.Join(names[a.home.ID], " "); got != home {
			t.Errorf("Home's views = %s, want %s", got, home)
		}
		if got := strings.Join(names[a.work.ID], " "); got != work {
			t.Errorf("Work's views = %s, want %s", got, work)
		}
	}

	t.Run("Move", func(t *testing.T) {
		svc := newService(t)
		a := arrange(t, svc)
		for _, tt := range []struct{ id, before, want string }{
			{"D", "A", "D A B C"},
			{"D", "B", "A D B C"},
			{"A", "C", "D B A C"},
			{"D", "", "B A C D"},
			{"D", "", "B A C D"},  // last already
			{"B", "A", "B A C D"}, // there already
			{"C", "C", "B A C D"},
			{"B", "D", "A C B D"},
		} {
			move(t, svc, a.views[tt.id], a.views[tt.before])
			want(t, svc, a, tt.want, "X Y")
		}
		move(t, svc, a.views["Y"], a.views["X"])
		want(t, svc, a, "A C B D", "Y X")

		mustSaveView(t, svc, todo.View{Name: "New", Type: todo.ViewTable, Collection: a.home.ID})
		want(t, svc, a, "A C B D New", "Y X")

		// What else gives a collection's views has the same order.
		task := mustCreateTask(t, svc, a.home.ID, "Milk")
		matching, err := svc.MatchingViews(t.Context(), task.ID, todo.QueryOptions{})
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, v := range matching {
			names = append(names, v.Name)
		}
		if got := strings.Join(names, " "); got != "A C B D New" {
			t.Errorf("MatchingViews = %s, want them in their order", got)
		}
		mustDelete(t, svc, a.home.ID)
		if got := strings.Join(mustListTrash(t, svc)[0].ViewNames, " "); got != "A C B D New" {
			t.Errorf("the deleted collection's views = %s, want them in their order", got)
		}
		mustRestore(t, svc, a.home.ID)
		want(t, svc, a, "A C B D New", "Y X")
	})

	t.Run("Rejects", func(t *testing.T) {
		svc := newService(t)
		a := arrange(t, svc)
		id := func(name string) todo.ViewID { return a.views[name].ID }
		mustDelete(t, svc, id("B"))
		for _, ids := range [][2]todo.ViewID{{999, 0}, {0, 0}, {999, id("A")}, {id("A"), 999}, {id("B"), 0}, {id("A"), id("B")}, {999, 999}} {
			if err := svc.MoveView(t.Context(), ids[0], ids[1]); !isKind(err, todo.ErrNotFound) {
				t.Errorf("MoveView%v error = %v, want ErrNotFound", ids, err)
			}
		}
		if err := svc.MoveView(t.Context(), id("A"), id("B")); err == nil || !strings.Contains(err.Error(), "Trash") {
			t.Errorf("MoveView before one in the Trash: error = %v, want it to say where that is", err)
		}
		if err := svc.MoveView(t.Context(), id("A"), id("X")); !isKind(err, todo.ErrInvalid) {
			t.Errorf("MoveView before one of another collection: error = %v, want ErrInvalid", err)
		}
		want(t, svc, a, "A C D", "X Y")
	})

	// A client may save a view as it read it before a move: that leaves the
	// view where it was moved to.
	t.Run("SavingAnOldCopyKeepsThePlace", func(t *testing.T) {
		svc := newService(t)
		a := arrange(t, svc)
		move(t, svc, a.views["D"], a.views["A"])
		for _, name := range []string{"B", "D", "A"} {
			old := a.views[name]
			old.Name += "2"
			old.Type = todo.ViewChecklist
			mustSaveView(t, svc, old)
		}
		want(t, svc, a, "D2 A2 B2 C", "X Y")
	})

	t.Run("AnotherCollection", func(t *testing.T) {
		svc := newService(t)
		a := arrange(t, svc)
		v := a.views["A"]
		v.Collection = a.work.ID
		v = mustSaveView(t, svc, v)
		want(t, svc, a, "B C D", "X Y A")
		move(t, svc, v, a.views["X"])
		want(t, svc, a, "B C D", "A X Y")
		v.Collection = a.home.ID
		mustSaveView(t, svc, v)
		want(t, svc, a, "B C D A", "X Y")
	})

	t.Run("Duplicate", func(t *testing.T) {
		svc := newService(t)
		a := arrange(t, svc)
		move(t, svc, a.views["D"], a.views["B"])
		mustDelete(t, svc, a.views["B"].ID)
		for _, name := range []string{"A", "D", "A", "C"} {
			if _, err := svc.DuplicateView(t.Context(), a.views[name].ID); err != nil {
				t.Fatal(err)
			}
		}
		want(t, svc, a, "A A copy 2 A copy D D copy C C copy", "X Y")
		mustRestore(t, svc, a.views["B"].ID)
		want(t, svc, a, "A A copy 2 A copy D D copy B C C copy", "X Y")
	})

	t.Run("RestoredToItsPlace", func(t *testing.T) {
		for _, tt := range []struct {
			name, move, before string
			want               string // once B is back
		}{
			{name: "nothing moved", want: "D A B C"},
			{"moved across it", "C", "A", "D C A B"},
			{"moved to the end", "D", "", "A B C D"},
		} {
			t.Run(tt.name, func(t *testing.T) {
				svc := newService(t)
				a := arrange(t, svc)
				move(t, svc, a.views["D"], a.views["A"])
				mustDelete(t, svc, a.views["B"].ID)
				if tt.move != "" {
					move(t, svc, a.views[tt.move], a.views[tt.before])
				}
				mustRestore(t, svc, a.views["B"].ID)
				want(t, svc, a, tt.want, "X Y")
			})
		}
	})

	// A new view goes after one in the Trash that was last.
	t.Run("NewAfterTrashed", func(t *testing.T) {
		svc := newService(t)
		a := arrange(t, svc)
		mustDelete(t, svc, a.views["D"].ID)
		mustSaveView(t, svc, todo.View{Name: "E", Type: todo.ViewTable, Collection: a.home.ID})
		mustRestore(t, svc, a.views["D"].ID)
		want(t, svc, a, "A B C D E", "X Y")
	})

	// A view's place belongs to the list, so a lock doesn't hold it.
	t.Run("Locked", func(t *testing.T) {
		svc := newService(t)
		a := arrange(t, svc)
		mustLock(t, svc, a.views["C"].ID, true)
		move(t, svc, a.views["C"], a.views["A"])
		move(t, svc, a.views["D"], a.views["C"])
		want(t, svc, a, "D C A B", "X Y")
		if !mustGetView(t, svc, a.views["C"].ID).Locked {
			t.Error("moving the locked view unlocked it")
		}
	})
}

func testDuplicateView(t *testing.T, newService func(t *testing.T) todo.Service) {
	t.Run("Naming", func(t *testing.T) {
		svc := newService(t)
		work := mustCreateCollection(t, svc, "Work")
		v := mustSaveView(t, svc, todo.View{Name: "Today", Type: todo.ViewTable, Collection: work.ID})

		for _, name := range []string{"Today copy", "Today copy 2", "Today copy 3"} {
			dup, err := svc.DuplicateView(t.Context(), v.ID)
			if err != nil {
				t.Fatalf("DuplicateView: %v", err)
			}
			want := todo.View{ID: dup.ID, Name: name, Type: v.Type, Collection: v.Collection, Check: v.Check}
			if dup.ID == v.ID || !reflect.DeepEqual(dup, want) {
				t.Errorf("DuplicateView = %+v, want a new view %+v", dup, want)
			}
		}
		if n := len(mustListViews(t, svc)); n != 4 {
			t.Errorf("after three duplicates, %d views exist, want 4", n)
		}
	})

	t.Run("SkipsTakenNamesIgnoringCase", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		src := home.ID
		v := mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewChecklist, Collection: src})
		mustSaveView(t, svc, todo.View{Name: "HOME COPY", Type: todo.ViewChecklist, Collection: src})
		dup, err := svc.DuplicateView(t.Context(), v.ID)
		if err != nil {
			t.Fatalf("DuplicateView: %v", err)
		}
		if dup.Name != "Home copy 2" {
			t.Errorf("DuplicateView name = %q, want %q", dup.Name, "Home copy 2")
		}
	})

	t.Run("Independent", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		work := mustCreateCollection(t, svc, "Work")
		v := mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewChecklist, Collection: home.ID})
		dup, err := svc.DuplicateView(t.Context(), v.ID)
		if err != nil {
			t.Fatalf("DuplicateView: %v", err)
		}
		dup.Collection = work.ID
		mustSaveView(t, svc, dup)
		if got, err := svc.GetView(t.Context(), v.ID); err != nil || !reflect.DeepEqual(got, v) {
			t.Errorf("after changing the copy, the original is %+v, %v; want %+v", got, err, v)
		}
	})

	t.Run("Missing", func(t *testing.T) {
		svc := newService(t)
		if _, err := svc.DuplicateView(t.Context(), 999); !isKind(err, todo.ErrNotFound) {
			t.Errorf("DuplicateView(999) error = %v, want ErrNotFound", err)
		}
	})
}

func testDeleteView(t *testing.T, newService func(t *testing.T) todo.Service) {
	t.Run("EmptiesWidgetsOnEveryCanvas", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		src := home.ID
		gone := mustSaveView(t, svc, todo.View{Name: "Gone", Type: todo.ViewChecklist, Collection: src})
		kept := mustSaveView(t, svc, todo.View{Name: "Kept", Type: todo.ViewChecklist, Collection: src})

		main := mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.Split{
			Dir: todo.LeftRight, Ratio: 0.5,
			A: todo.WidgetNode{ViewID: gone.ID, TitleOverride: "Mine"},
			B: todo.Split{Dir: todo.TopBottom, Ratio: 0.3, A: todo.WidgetNode{ViewID: kept.ID}, B: todo.WidgetNode{ViewID: gone.ID}},
		}})
		other := mustSaveCanvas(t, svc, todo.Canvas{Name: "Other", Root: todo.WidgetNode{ViewID: gone.ID}})
		untouched := mustSaveCanvas(t, svc, todo.Canvas{Name: "Untouched", Root: todo.WidgetNode{ViewID: kept.ID}})

		events := svc.Subscribe(t.Context())
		if err := svc.DeleteView(t.Context(), gone.ID); err != nil {
			t.Fatalf("DeleteView: %v", err)
		}

		if got, want := mustListViews(t, svc), []todo.View{kept}; !reflect.DeepEqual(got, want) {
			t.Errorf("after DeleteView, ListViews = %+v, want %+v", got, want)
		}
		if _, err := svc.GetView(t.Context(), gone.ID); !isKind(err, todo.ErrNotFound) {
			t.Errorf("GetView of the deleted view: error = %v, want ErrNotFound", err)
		}
		main.Root = todo.Split{
			Dir: todo.LeftRight, Ratio: 0.5,
			A: todo.WidgetNode{Trashed: gone.ID, TitleOverride: "Mine"},
			B: todo.Split{Dir: todo.TopBottom, Ratio: 0.3, A: todo.WidgetNode{ViewID: kept.ID}, B: todo.WidgetNode{Trashed: gone.ID}},
		}
		other.Root = todo.WidgetNode{Trashed: gone.ID}
		if got, want := mustListCanvases(t, svc), []todo.Canvas{main, other, untouched}; !reflect.DeepEqual(got, want) {
			t.Errorf("after DeleteView, ListCanvases = %+v, want %+v", got, want)
		}

		wantEvent(t, events, todo.Event{Kind: todo.ViewDeleted, ViewID: gone.ID})
		wantEvent(t, events, todo.Event{Kind: todo.CanvasUpdated, CanvasID: main.ID})
		wantEvent(t, events, todo.Event{Kind: todo.CanvasUpdated, CanvasID: other.ID})
	})

	t.Run("KeepsTasks", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		mustCreateTask(t, svc, home.ID, "Milk")
		v := mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewChecklist, Collection: home.ID})
		if err := svc.DeleteView(t.Context(), v.ID); err != nil {
			t.Fatalf("DeleteView: %v", err)
		}
		if got := mustList(t, svc); len(got) != 1 || got[0].TaskCount != 1 {
			t.Errorf("after DeleteView, collections = %+v, want Home with its 1 task", got)
		}
	})

	t.Run("Missing", func(t *testing.T) {
		svc := newService(t)
		if err := svc.DeleteView(t.Context(), 999); !isKind(err, todo.ErrNotFound) {
			t.Errorf("DeleteView(999) error = %v, want ErrNotFound", err)
		}
	})
}

func testQueryView(t *testing.T, newService func(t *testing.T) todo.Service) {
	t.Run("CreationOrder", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		work := mustCreateCollection(t, svc, "Work")
		milk := mustCreateTask(t, svc, home.ID, "Milk")
		mustCreateTask(t, svc, work.ID, "Not in the view")
		eggs := mustCreateTask(t, svc, home.ID, "Eggs")

		v := mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewChecklist, Collection: home.ID})
		got, err := svc.QueryView(t.Context(), v.ID, todo.QueryOptions{WeekStart: 1})
		if err != nil {
			t.Fatalf("QueryView: %v", err)
		}
		home.TaskCount = 2
		want := todo.ViewResult{
			View:       v,
			Collection: home,
			Columns:    withStamps(home, todo.ViewColumn{Column: mustDone(t, svc, home.ID)}),
			Tasks:      []todo.Task{milk, eggs},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("QueryView = %+v, want %+v", got, want)
		}
	})

	t.Run("Empty", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		v := mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewChecklist, Collection: home.ID})
		got, err := svc.QueryView(t.Context(), v.ID, todo.QueryOptions{})
		if err != nil {
			t.Fatalf("QueryView: %v", err)
		}
		if len(got.Tasks) != 0 || !reflect.DeepEqual(got.View, v) {
			t.Errorf("QueryView of an empty collection = %+v, want view %+v and no tasks", got, v)
		}
	})

	t.Run("Number", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		homeEst := mustAddColumn(t, svc, home.ID, "Est", todo.TypeNumber)
		v := mustSaveView(t, svc, todo.View{Name: "Hours", Type: todo.ViewNumber, Collection: home.ID})

		number := func(s todo.NumberSettings) *float64 {
			t.Helper()
			v.Number = s
			v = mustSaveView(t, svc, v)
			return mustQuery(t, svc, v.ID).Number
		}
		want := func(name string, got *float64, want float64) {
			t.Helper()
			if got == nil || *got != want {
				t.Errorf("%s = %v, want %v", name, deref(got), want)
			}
		}
		// Nothing yet: count and sum are 0, average has no value.
		want("count of nothing", number(todo.NumberSettings{}), 0)
		want("sum of nothing", number(todo.NumberSettings{Aggregate: todo.AggSum, Column: homeEst.ID}), 0)
		if got := number(todo.NumberSettings{Aggregate: todo.AggAvg, Column: homeEst.ID}); got != nil {
			t.Errorf("average of nothing = %v, want no value", *got)
		}

		mustCreateTaskWith(t, svc, todo.Task{CollectionID: home.ID, Title: "A", Values: map[todo.ColumnID]todo.Value{homeEst.ID: todo.Number(3)}})
		mustCreateTaskWith(t, svc, todo.Task{CollectionID: home.ID, Title: "B", Values: map[todo.ColumnID]todo.Value{homeEst.ID: todo.Number(5)}})
		mustCreateTask(t, svc, home.ID, "C (no estimate)")

		want("count", number(todo.NumberSettings{Aggregate: todo.AggCount}), 3)
		want("sum", number(todo.NumberSettings{Aggregate: todo.AggSum, Column: homeEst.ID}), 8)
		want("average", number(todo.NumberSettings{Aggregate: todo.AggAvg, Column: homeEst.ID}), 4)
		want("minimum", number(todo.NumberSettings{Aggregate: todo.AggMin, Column: homeEst.ID}), 3)
		want("maximum", number(todo.NumberSettings{Aggregate: todo.AggMax, Column: homeEst.ID}), 5)

		// Without a column there is nothing to reduce, though the view saves.
		for _, a := range todo.Aggregates {
			if !a.NeedsColumn() {
				continue
			}
			if got := number(todo.NumberSettings{Aggregate: a}); got != nil {
				t.Errorf("%s with no column = %v, want no value", a, *got)
			}
			if v.Number.Aggregate != a {
				t.Errorf("saved aggregate = %q, want %q", v.Number.Aggregate, a)
			}
		}

		v.Type = todo.ViewChecklist
		v = mustSaveView(t, svc, v)
		if got := mustQuery(t, svc, v.ID).Number; got != nil {
			t.Errorf("Checklist view Number = %v, want nil", *got)
		}
	})

	t.Run("Missing", func(t *testing.T) {
		svc := newService(t)
		if _, err := svc.QueryView(t.Context(), 999, todo.QueryOptions{}); !isKind(err, todo.ErrNotFound) {
			t.Errorf("QueryView(999) error = %v, want ErrNotFound", err)
		}
	})
}

func testCanvases(t *testing.T, newService func(t *testing.T) todo.Service) {
	t.Run("ListEmpty", func(t *testing.T) {
		svc := newService(t)
		if got := mustListCanvases(t, svc); len(got) != 0 {
			t.Errorf("ListCanvases on a new service = %+v, want none", got)
		}
	})

	t.Run("CreateGetList", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		v := mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewChecklist, Collection: home.ID})

		layout := todo.Split{
			Dir: todo.LeftRight, Ratio: 0.6,
			A: todo.WidgetNode{ViewID: v.ID, TitleOverride: "Chores"},
			B: todo.Split{Dir: todo.TopBottom, Ratio: 0.25, A: todo.WidgetNode{}, B: todo.WidgetNode{ViewID: v.ID}},
		}
		c, err := svc.SaveCanvas(t.Context(), todo.Canvas{Name: " Main ", Root: layout})
		if err != nil {
			t.Fatalf("SaveCanvas: %v", err)
		}
		if c.ID == 0 {
			t.Error("SaveCanvas returned ID 0")
		}
		want := todo.Canvas{ID: c.ID, Name: "Main", Root: layout}
		if !reflect.DeepEqual(c, want) {
			t.Errorf("SaveCanvas = %+v, want %+v", c, want)
		}
		got, err := svc.GetCanvas(t.Context(), c.ID)
		if err != nil {
			t.Fatalf("GetCanvas: %v", err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("GetCanvas = %+v, want %+v", got, want)
		}

		empty := mustSaveCanvas(t, svc, todo.Canvas{Name: "Empty"})
		single := mustSaveCanvas(t, svc, todo.Canvas{Name: "Single", Root: todo.WidgetNode{}})
		if got, want := mustListCanvases(t, svc), []todo.Canvas{want, empty, single}; !reflect.DeepEqual(got, want) {
			t.Errorf("ListCanvases = %+v, want %+v", got, want)
		}
	})

	t.Run("Update", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		v := mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewChecklist, Collection: home.ID})
		c := mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{}})

		c.Name = "Today"
		c.Root = todo.WidgetNode{ViewID: v.ID}
		got, err := svc.SaveCanvas(t.Context(), c)
		if err != nil {
			t.Fatalf("SaveCanvas (update): %v", err)
		}
		if !reflect.DeepEqual(got, c) {
			t.Errorf("SaveCanvas (update) = %+v, want %+v", got, c)
		}
		if list := mustListCanvases(t, svc); !reflect.DeepEqual(list, []todo.Canvas{c}) {
			t.Errorf("after update, ListCanvases = %+v, want only %+v", list, c)
		}
	})

	t.Run("Rejects", func(t *testing.T) {
		svc := newService(t)
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Main"})
		leaf := todo.WidgetNode{}
		tests := []struct {
			name   string
			canvas todo.Canvas
			want   error
		}{
			{"empty name", todo.Canvas{Name: " "}, todo.ErrInvalid},
			{"duplicate name", todo.Canvas{Name: "MAIN"}, todo.ErrConflict},
			{"ratio 0", todo.Canvas{Name: "X", Root: todo.Split{Dir: todo.LeftRight, Ratio: 0, A: leaf, B: leaf}}, todo.ErrInvalid},
			{"ratio 1", todo.Canvas{Name: "X", Root: todo.Split{Dir: todo.LeftRight, Ratio: 1, A: leaf, B: leaf}}, todo.ErrInvalid},
			{"bad direction", todo.Canvas{Name: "X", Root: todo.Split{Dir: "diagonal", Ratio: 0.5, A: leaf, B: leaf}}, todo.ErrInvalid},
			{"missing child", todo.Canvas{Name: "X", Root: todo.Split{Dir: todo.TopBottom, Ratio: 0.5, A: leaf}}, todo.ErrInvalid},
			{"missing view", todo.Canvas{Name: "X", Root: todo.WidgetNode{ViewID: 999}}, todo.ErrNotFound},
			{"missing canvas", todo.Canvas{ID: 999, Name: "X"}, todo.ErrNotFound},
		}
		for _, tt := range tests {
			if _, err := svc.SaveCanvas(t.Context(), tt.canvas); !isKind(err, tt.want) {
				t.Errorf("SaveCanvas with %s: error = %v, want %v", tt.name, err, tt.want)
			}
		}
		if n := len(mustListCanvases(t, svc)); n != 1 {
			t.Errorf("after rejected saves, %d canvases exist, want 1", n)
		}
	})

	t.Run("GetMissing", func(t *testing.T) {
		svc := newService(t)
		if _, err := svc.GetCanvas(t.Context(), 999); !isKind(err, todo.ErrNotFound) {
			t.Errorf("GetCanvas(999) error = %v, want ErrNotFound", err)
		}
	})

	t.Run("Delete", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		v := mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewChecklist, Collection: home.ID})
		main := mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: v.ID}})
		other := mustSaveCanvas(t, svc, todo.Canvas{Name: "Other"})

		if err := svc.DeleteCanvas(t.Context(), main.ID); err != nil {
			t.Fatalf("DeleteCanvas: %v", err)
		}
		if got := mustListCanvases(t, svc); !reflect.DeepEqual(got, []todo.Canvas{other}) {
			t.Errorf("after delete, ListCanvases = %+v, want only %+v", got, other)
		}
		if _, err := svc.GetCanvas(t.Context(), main.ID); !isKind(err, todo.ErrNotFound) {
			t.Errorf("GetCanvas(deleted) error = %v, want ErrNotFound", err)
		}
		// The canvas's views are kept.
		if got := mustListViews(t, svc); len(got) != 1 || got[0].ID != v.ID {
			t.Errorf("after delete, ListViews = %+v, want the view kept", got)
		}
		// Its name is free again.
		again := mustSaveCanvas(t, svc, todo.Canvas{Name: "main"})

		// The last canvas can be deleted too: keeping one is the client's
		// job.
		for _, id := range []todo.CanvasID{other.ID, again.ID} {
			if err := svc.DeleteCanvas(t.Context(), id); err != nil {
				t.Fatalf("DeleteCanvas(%d): %v", id, err)
			}
		}
		if got := mustListCanvases(t, svc); len(got) != 0 {
			t.Errorf("after deleting every canvas, ListCanvases = %+v, want none", got)
		}
		if err := svc.DeleteCanvas(t.Context(), main.ID); !isKind(err, todo.ErrNotFound) {
			t.Errorf("DeleteCanvas(deleted) error = %v, want ErrNotFound", err)
		}
	})

	t.Run("Move", func(t *testing.T) {
		svc := newService(t)
		ids := map[string]todo.CanvasID{"": 0}
		for _, name := range []string{"A", "B", "C", "D"} {
			ids[name] = mustSaveCanvas(t, svc, todo.Canvas{Name: name, Root: todo.WidgetNode{}}).ID
		}
		for _, tt := range []struct{ id, before, want string }{
			{"D", "A", "D A B C"},
			{"D", "B", "A D B C"},
			{"A", "C", "D B A C"},
			{"D", "", "B A C D"},
			{"D", "", "B A C D"},  // last already
			{"B", "A", "B A C D"}, // there already
			{"C", "C", "B A C D"},
			{"B", "D", "A C B D"},
		} {
			if err := svc.MoveCanvas(t.Context(), ids[tt.id], ids[tt.before]); err != nil {
				t.Fatalf("MoveCanvas(%s, %q): %v", tt.id, tt.before, err)
			}
			wantCanvases(t, svc, tt.want)
		}

		mustSaveCanvas(t, svc, todo.Canvas{Name: "New"})
		wantCanvases(t, svc, "A C B D New")
	})

	t.Run("MoveMissing", func(t *testing.T) {
		svc := newService(t)
		a, b := mustSaveCanvas(t, svc, todo.Canvas{Name: "A"}), mustSaveCanvas(t, svc, todo.Canvas{Name: "B"})
		mustDelete(t, svc, b.ID)
		for _, ids := range [][2]todo.CanvasID{{999, 0}, {0, 0}, {999, a.ID}, {a.ID, 999}, {b.ID, 0}, {a.ID, b.ID}, {999, 999}} {
			if err := svc.MoveCanvas(t.Context(), ids[0], ids[1]); !isKind(err, todo.ErrNotFound) {
				t.Errorf("MoveCanvas%v error = %v, want ErrNotFound", ids, err)
			}
		}
		if err := svc.MoveCanvas(t.Context(), a.ID, b.ID); err == nil || !strings.Contains(err.Error(), "Trash") {
			t.Errorf("MoveCanvas before one in the Trash: error = %v, want it to say where that is", err)
		}
		wantCanvases(t, svc, "A")
	})

	// A client that saves the copy it read before a move, which is all of a
	// canvas, leaves the canvas where it was moved to.
	t.Run("SavingAnOldCopyKeepsThePlace", func(t *testing.T) {
		svc := newService(t)
		a, b := mustSaveCanvas(t, svc, todo.Canvas{Name: "A"}), mustSaveCanvas(t, svc, todo.Canvas{Name: "B"})
		c := mustSaveCanvas(t, svc, todo.Canvas{Name: "C"})
		if err := svc.MoveCanvas(t.Context(), c.ID, a.ID); err != nil {
			t.Fatal(err)
		}
		c.Name, c.Root = "Changed", todo.WidgetNode{}
		mustSaveCanvas(t, svc, c)
		mustSaveCanvas(t, svc, a)
		mustSaveCanvas(t, svc, b)
		wantCanvases(t, svc, "Changed A B")
	})

	t.Run("RestoredToItsPlace", func(t *testing.T) {
		for _, tt := range []struct {
			name, move, before string
			want               string // once B is back
		}{
			{name: "nothing moved", want: "D A B C"},
			{"moved across it", "C", "A", "D C A B"},
			{"moved up to it", "D", "C", "A D B C"},
			{"moved before it", "C", "D", "C D A B"},
			{"moved to the end", "D", "", "A B C D"},
		} {
			t.Run(tt.name, func(t *testing.T) {
				svc := newService(t)
				ids := map[string]todo.CanvasID{"": 0}
				for _, name := range []string{"A", "B", "C", "D"} {
					ids[name] = mustSaveCanvas(t, svc, todo.Canvas{Name: name}).ID
				}
				if err := svc.MoveCanvas(t.Context(), ids["D"], ids["A"]); err != nil {
					t.Fatal(err)
				}
				mustDelete(t, svc, ids["B"])
				if tt.move != "" {
					if err := svc.MoveCanvas(t.Context(), ids[tt.move], ids[tt.before]); err != nil {
						t.Fatal(err)
					}
				}
				mustRestore(t, svc, ids["B"])
				wantCanvases(t, svc, tt.want)
			})
		}
	})

	// A new canvas goes after one in the Trash that was last.
	t.Run("NewAfterTrashed", func(t *testing.T) {
		svc := newService(t)
		mustSaveCanvas(t, svc, todo.Canvas{Name: "A"})
		b := mustSaveCanvas(t, svc, todo.Canvas{Name: "B"})
		mustDelete(t, svc, b.ID)
		mustSaveCanvas(t, svc, todo.Canvas{Name: "C"})
		mustRestore(t, svc, b.ID)
		wantCanvases(t, svc, "A B C")
	})
}

// wantCanvases checks the canvases' names, in order.
func wantCanvases(t *testing.T, svc todo.Service, want string) {
	t.Helper()
	var names []string
	for _, c := range mustListCanvases(t, svc) {
		names = append(names, c.Name)
	}
	if got := strings.Join(names, " "); got != want {
		t.Errorf("canvases = %s, want %s", got, want)
	}
}

func mustSaveView(t *testing.T, svc todo.Service, v todo.View) todo.View {
	t.Helper()
	saved, err := svc.SaveView(t.Context(), v)
	if err != nil {
		t.Fatalf("SaveView(%q): %v", v.Name, err)
	}
	return saved
}

func mustListViews(t *testing.T, svc todo.Service) []todo.View {
	t.Helper()
	vs, err := svc.ListViews(t.Context())
	if err != nil {
		t.Fatalf("ListViews: %v", err)
	}
	return vs
}

func mustSaveCanvas(t *testing.T, svc todo.Service, c todo.Canvas) todo.Canvas {
	t.Helper()
	saved, err := svc.SaveCanvas(t.Context(), c)
	if err != nil {
		t.Fatalf("SaveCanvas(%q): %v", c.Name, err)
	}
	return saved
}

func mustListCanvases(t *testing.T, svc todo.Service) []todo.Canvas {
	t.Helper()
	cs, err := svc.ListCanvases(t.Context())
	if err != nil {
		t.Fatalf("ListCanvases: %v", err)
	}
	return cs
}

func deref(f *float64) any {
	if f == nil {
		return "no value"
	}
	return *f
}
