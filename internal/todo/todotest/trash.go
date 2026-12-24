package todotest

import (
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/dsrosen6/todomux/internal/todo"
)

// testTrash covers deleting to the Trash, and restoring and deleting for
// good from it.
func testTrash(t *testing.T, newService func(t *testing.T) todo.Service) {
	t.Run("Lists", func(t *testing.T) {
		svc := newService(t)
		if got := mustListTrash(t, svc); len(got) != 0 {
			t.Errorf("ListTrash on a new service = %+v, want none", got)
		}
		home := mustCreateCollection(t, svc, "Home")
		work := mustCreateCollection(t, svc, "Work")
		est := mustAddColumn(t, svc, home.ID, "Est", todo.TypeNumber)
		for title, n := range map[string]todo.Number{"Milk": 1, "Eggs": 2} {
			mustCreateTaskWith(t, svc, todo.Task{CollectionID: home.ID, Title: title, Values: map[todo.ColumnID]todo.Value{est.ID: n}})
		}
		bread := mustCreateTask(t, svc, home.ID, "Bread")
		v := mustSaveView(t, svc, todo.View{Name: "Table", Type: todo.ViewTable, Collection: home.ID})
		canvas := mustSaveCanvas(t, svc, todo.Canvas{Name: "Main"})
		mustCreateTask(t, svc, work.ID, "Report")
		mustSaveView(t, svc, todo.View{Name: "Work", Type: todo.ViewTable, Collection: work.ID})

		mustDelete(t, svc, bread.ID)
		mustDelete(t, svc, v.ID)
		mustDelete(t, svc, canvas.ID)
		mustDelete(t, svc, est.ID)
		mustDelete(t, svc, work.ID)
		// A collection's name is the one it has now.
		if _, err := svc.RenameCollection(t.Context(), home.ID, "House"); err != nil {
			t.Fatal(err)
		}

		got := mustListTrash(t, svc)
		if !slices.IsSortedFunc(got, func(a, b todo.TrashEntry) int { return b.Deleted.Compare(a.Deleted) }) {
			t.Errorf("ListTrash = %+v, want the newest first", got)
		}
		for i, e := range got {
			if e.Deleted.IsZero() || e.Deleted.Location() != time.UTC || e.DaysLeft != todo.TrashDays {
				t.Errorf("%s: deleted %v, %d days left; want a time in UTC and %d", e.Name, e.Deleted, e.DaysLeft, todo.TrashDays)
			}
			got[i].Deleted, got[i].DaysLeft = time.Time{}, 0
		}
		want := []todo.TrashEntry{
			{TrashRef: todo.InTrash(work.ID), Name: "Work", Tasks: 1, Views: 1, ViewNames: []string{"Work"}},
			{TrashRef: todo.InTrash(est.ID), Name: "Est", Collection: home.ID, CollectionName: "House", Tasks: 2},
			{TrashRef: todo.InTrash(canvas.ID), Name: "Main"},
			{TrashRef: todo.InTrash(v.ID), Name: "Table", Collection: home.ID, CollectionName: "House"},
			{TrashRef: todo.InTrash(bread.ID), Name: "Bread", Collection: home.ID, CollectionName: "House"},
		}
		// Things deleted at the same instant come in no promised order.
		for _, w := range want {
			if !slices.ContainsFunc(got, func(e todo.TrashEntry) bool { return reflect.DeepEqual(e, w) }) {
				t.Errorf("ListTrash lacks %+v", w)
			}
		}
		if len(got) != len(want) {
			t.Errorf("ListTrash = %+v,\nwant %+v", got, want)
		}
	})

	t.Run("Task", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		est := mustAddColumn(t, svc, home.ID, "Est", todo.TypeNumber)
		milk := mustCreateTaskWith(t, svc, todo.Task{CollectionID: home.ID, Title: "Milk", Body: "Oat", Values: map[todo.ColumnID]todo.Value{est.ID: todo.Number(2)}})
		mustCreateTask(t, svc, home.ID, "Eggs")
		v := mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewTable, Collection: home.ID})
		before := mustQuery(t, svc, v.ID)
		mustDelete(t, svc, milk.ID)
		mustCreateTask(t, svc, home.ID, "Milk") // a title isn't a name
		if _, err := svc.MatchingViews(t.Context(), milk.ID, todo.QueryOptions{}); !isKind(err, todo.ErrNotFound) {
			t.Errorf("MatchingViews of a deleted task: error = %v, want ErrNotFound", err)
		}
		if r, err := svc.QueryCollection(t.Context(), home.ID, todo.QueryOptions{}); err != nil || len(r.Tasks) != 2 {
			t.Errorf("QueryCollection = %d tasks, %v; want Eggs and the new Milk", len(r.Tasks), err)
		}

		if e := mustRestore(t, svc, milk.ID); e.Name != "Milk" {
			t.Errorf("Restore = %+v, want Milk", e)
		}
		// Back where it was, its times as they were.
		if got := mustQuery(t, svc, v.ID).Tasks; len(got) != 3 || !reflect.DeepEqual(got[:2], before.Tasks) {
			t.Errorf("after restoring, the view holds %+v, want %+v and the new Milk", got, before.Tasks)
		}
		if n := mustList(t, svc)[0].TaskCount; n != 3 {
			t.Errorf("after restoring, the collection counts %d tasks, want 3", n)
		}
		if got := mustListTrash(t, svc); len(got) != 0 {
			t.Errorf("after restoring, the trash holds %+v", got)
		}
	})

	// A task in the Trash is kept up with the columns it has values in.
	t.Run("TaskFollowsColumns", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		shop := mustAddColumnWith(t, svc, todo.Column{CollectionID: home.ID, Name: "Shop", Type: todo.TypeSelect, Options: []todo.Option{{Label: "Corner"}, {Label: "Market"}}})
		est := mustAddColumn(t, svc, home.ID, "Est", todo.TypeNumber)
		milk := mustCreateTaskWith(t, svc, todo.Task{CollectionID: home.ID, Title: "Milk",
			Values: map[todo.ColumnID]todo.Value{shop.ID: todo.Select(shop.Options[1].ID), est.ID: todo.Number(1)}})
		mustDelete(t, svc, milk.ID)

		shop.Options = shop.Options[:1]
		shop, err := svc.UpdateColumn(t.Context(), shop)
		if err != nil {
			t.Fatal(err)
		}
		shop.Options = append(shop.Options, todo.Option{Label: "Online"}) // which may take the ID
		if _, err := svc.UpdateColumn(t.Context(), shop); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.ChangeColumnType(t.Context(), todo.Column{ID: est.ID, Type: todo.TypeText}); err != nil {
			t.Fatal(err)
		}
		mustRestore(t, svc, milk.ID)
		if got, err := svc.GetTask(t.Context(), milk.ID, todo.QueryOptions{}); err != nil || len(got.Values) != 0 {
			t.Errorf("restored task = %+v, %v; want no values left", got, err)
		}
	})

	t.Run("View", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		gone := mustSaveView(t, svc, todo.View{Name: "Gone", Type: todo.ViewChecklist, Collection: home.ID})
		kept := mustSaveView(t, svc, todo.View{Name: "Kept", Type: todo.ViewChecklist, Collection: home.ID})
		split := func(a, b todo.Node) todo.Split { return todo.Split{Dir: todo.LeftRight, Ratio: 0.5, A: a, B: b} }
		shown := todo.WidgetNode{ViewID: gone.ID, TitleOverride: "Mine"}
		link := todo.WidgetNode{Trashed: gone.ID, TitleOverride: "Mine"}
		main := mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: split(shown, todo.WidgetNode{ViewID: kept.ID})})
		filled := mustSaveCanvas(t, svc, todo.Canvas{Name: "Filled", Root: split(shown, shown)})
		closed := mustSaveCanvas(t, svc, todo.Canvas{Name: "Closed", Root: split(shown, todo.WidgetNode{})})
		unaware := mustSaveCanvas(t, svc, todo.Canvas{Name: "Unaware", Root: shown})
		trashed := mustSaveCanvas(t, svc, todo.Canvas{Name: "Trashed", Root: shown})
		mustDelete(t, svc, trashed.ID)

		mustDelete(t, svc, gone.ID)
		for what, err := range map[string]error{
			"GetView":       second(svc.GetView(t.Context(), gone.ID)),
			"SaveView":      second(svc.SaveView(t.Context(), gone)),
			"DuplicateView": second(svc.DuplicateView(t.Context(), gone.ID)),
			"QueryView":     second(svc.QueryView(t.Context(), gone.ID, todo.QueryOptions{})),
			"DeleteView":    svc.DeleteView(t.Context(), gone.ID),
			// The view was never on this one.
			"SaveCanvas": second(svc.SaveCanvas(t.Context(), todo.Canvas{Name: "New", Root: shown})),
		} {
			if !isKind(err, todo.ErrNotFound) {
				t.Errorf("%s with a deleted view: error = %v, want ErrNotFound", what, err)
			}
		}
		again := mustSaveView(t, svc, todo.View{Name: "gone", Type: todo.ViewTable, Collection: home.ID})

		// A canvas read, changed elsewhere and saved keeps its link.
		c, err := svc.GetCanvas(t.Context(), main.ID)
		if err != nil || !reflect.DeepEqual(c.Root, split(link, todo.WidgetNode{ViewID: kept.ID})) {
			t.Fatalf("GetCanvas = %+v, %v; want the widget emptied with a link", c, err)
		}
		c.Name = "Home"
		c.Root = split(todo.WidgetNode{}, c.Root)
		if got := mustSaveCanvas(t, svc, c); !reflect.DeepEqual(got, c) {
			t.Errorf("SaveCanvas = %+v, want %+v", got, c)
		}
		// So does one saved by a client that hasn't heard of the deletion.
		unaware.Name = "Surprised"
		if got := mustSaveCanvas(t, svc, unaware); got.Root != link {
			t.Errorf("SaveCanvas with the deleted view = %+v, want the link %+v", got, link)
		}
		// A widget filled with something else, or closed, has none.
		filled.Root = split(todo.WidgetNode{ViewID: kept.ID, Trashed: gone.ID}, link)
		mustSaveCanvas(t, svc, filled)
		closed.Root = todo.WidgetNode{}
		mustSaveCanvas(t, svc, closed)

		if e := mustRestore(t, svc, gone.ID); e.Name != "Gone 2" || e.Collection != home.ID {
			t.Errorf("Restore with the name taken = %+v, want Gone 2", e)
		}
		gone.Name = "Gone 2"
		if got := mustListViews(t, svc); !reflect.DeepEqual(got, []todo.View{gone, kept, again}) {
			t.Errorf("ListViews = %+v, want it back in its place", got)
		}
		mustRestore(t, svc, trashed.ID)
		c.Root = split(todo.WidgetNode{}, split(shown, todo.WidgetNode{ViewID: kept.ID}))
		filled.Root = split(todo.WidgetNode{ViewID: kept.ID}, shown)
		if got, want := mustListCanvases(t, svc), []todo.Canvas{c, filled, closed, unaware, trashed}; !reflect.DeepEqual(got, want) {
			t.Errorf("after restoring, ListCanvases =\n%+v\nwant\n%+v", got, want)
		}
		// A client that hasn't heard of the return sends its link.
		unaware.Root = link
		if got := mustSaveCanvas(t, svc, unaware); got.Root != shown {
			t.Errorf("SaveCanvas with a link to a restored view = %+v, want %+v", got, shown)
		}
	})

	// A view in the Trash follows changes to its columns.
	t.Run("ViewFollowsColumns", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		shop := mustAddColumnWith(t, svc, todo.Column{CollectionID: home.ID, Name: "Shop", Type: todo.TypeSelect, Options: []todo.Option{{Label: "Corner"}}})
		note := mustAddColumnWith(t, svc, todo.Column{CollectionID: home.ID, Name: "Note", Type: todo.TypeText})
		v := mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewTable, Collection: home.ID,
			Filter:  todo.Filter{Conditions: []todo.Condition{{Column: shop.ID, Op: todo.OpAnyOf, Labels: []string{"Corner"}}}},
			Columns: []todo.ColumnEntry{{Column: note.ID, Wrap: todo.WrapFull}},
			Sorts:   []todo.Sort{{Column: note.ID}}})
		mustDelete(t, svc, v.ID)
		shop.Options[0].Label = "Market"
		if _, err := svc.UpdateColumn(t.Context(), shop); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.ChangeColumnType(t.Context(), todo.Column{ID: note.ID, Type: todo.TypeNumber}); err != nil {
			t.Fatal(err)
		}
		mustRestore(t, svc, v.ID)
		v.Filter.Conditions[0].Labels = []string{"Market"}
		v.Columns = []todo.ColumnEntry{{Column: note.ID}}
		v.Sorts = nil
		if got := mustGetView(t, svc, v.ID); !reflect.DeepEqual(got, v) {
			t.Errorf("restored view = %+v,\nwant %+v", got, v)
		}
	})

	t.Run("Column", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		done := mustDone(t, svc, home.ID)
		day := mustAddColumn(t, svc, home.ID, "Day", todo.TypeDate)
		est := mustAddColumn(t, svc, home.ID, "Est", todo.TypeNumber)
		for id, d := range map[todo.ColumnID]todo.Default{est.ID: {Value: todo.Number(5)}, day.ID: {Day: "today"}} {
			if _, err := svc.SetDefault(t.Context(), id, d); err != nil {
				t.Fatal(err)
			}
		}
		milk := mustCreateTask(t, svc, home.ID, "Milk")
		deleted := mustCreateTask(t, svc, home.ID, "Deleted")
		view := func(name string) todo.View {
			return mustSaveView(t, svc, todo.View{Name: name, Type: todo.ViewNumber, Collection: home.ID,
				Filter: todo.Filter{Conditions: []todo.Condition{
					{Column: est.ID, Op: todo.OpGe, Number: 1},
					{Group: &todo.Filter{Join: todo.Or, Conditions: []todo.Condition{{Column: done.ID, Op: todo.OpUnchecked}, {Column: est.ID, Op: todo.OpEmpty}}}},
				}},
				Sorts:   []todo.Sort{{Column: est.ID, Desc: true}},
				Columns: []todo.ColumnEntry{{Column: done.ID}, {Column: est.ID, Width: 9}, {Column: day.ID}},
				Pin:     est.ID,
				Number:  todo.NumberSettings{Aggregate: todo.AggSum, Column: est.ID},
				Check:   todo.Check{Column: done.ID}})
		}
		kept, renamed, edited, trashed, checked := view("Kept"), view("Renamed"), view("Edited"), view("Trashed"), view("Checked")
		checked.Check = todo.Check{Column: done.ID}
		mustDelete(t, svc, trashed.ID)
		mustDelete(t, svc, deleted.ID)
		before := mustListColumns(t, svc, home.ID)

		mustDelete(t, svc, est.ID)
		mustDelete(t, svc, done.ID)
		if got := mustListColumns(t, svc, home.ID); !reflect.DeepEqual(got, []todo.Column{day}) {
			t.Errorf("ListColumns = %+v, want Day", got)
		}
		if got := mustList(t, svc)[0].Defaults; !reflect.DeepEqual(got, map[todo.ColumnID]todo.Default{day.ID: {Day: "today"}}) {
			t.Errorf("defaults = %+v, want Day's", got)
		}
		for what, err := range map[string]error{
			"UpdateColumn":     second(svc.UpdateColumn(t.Context(), est)),
			"ChangeColumnType": second(svc.ChangeColumnType(t.Context(), todo.Column{ID: est.ID, Type: todo.TypeText})),
			"SetDefault":       second(svc.SetDefault(t.Context(), est.ID, todo.Default{})),
			"DeleteColumn":     svc.DeleteColumn(t.Context(), est.ID),
		} {
			if !isKind(err, todo.ErrNotFound) {
				t.Errorf("%s with a deleted column: error = %v, want ErrNotFound", what, err)
			}
		}
		if _, err := svc.UpdateTask(t.Context(), milk.ID, todo.TaskPatch{Clear: []todo.ColumnID{est.ID}}, todo.QueryOptions{}); !isKind(err, todo.ErrInvalid) {
			t.Errorf("UpdateTask with a deleted column: error = %v, want ErrInvalid", err)
		}
		// Its name is free: for another column, and for a built-in one.
		mustAddColumn(t, svc, home.ID, "done", todo.TypeText)
		if _, err := svc.RenameBuiltIn(t.Context(), home.ID, todo.TitleColumnID, "Est"); err != nil {
			t.Fatalf("RenameBuiltIn to a deleted column's name: %v", err)
		}

		// What else changes meanwhile leaves the deleted column's part alone.
		task, err := svc.UpdateTask(t.Context(), milk.ID, todo.TaskPatch{Title: new("Oat milk"), Clear: []todo.ColumnID{day.ID}}, todo.QueryOptions{})
		if err != nil || len(task.Values) != 0 {
			t.Fatalf("UpdateTask = %+v, %v; want no values left", task, err)
		}
		if _, err := svc.SetDefault(t.Context(), day.ID, todo.Default{}); err != nil {
			t.Fatal(err)
		}
		bread := mustCreateTask(t, svc, home.ID, "Bread")
		if len(bread.Values) != 0 {
			t.Errorf("new task = %+v, want no values", bread)
		}
		// Saving a view as it reads, or renaming it, is no edit.
		v := mustGetView(t, svc, kept.ID)
		if len(v.Sorts) != 0 || v.Pin != todo.TitleColumnID || v.Number.Column != 0 || !v.Check.IsZero() || len(v.Columns) != 1 ||
			len(v.Filter.Conditions) != 1 || len(v.Filter.Conditions[0].Group.Conditions) != 0 {
			t.Errorf("view without its columns = %+v", v)
		}
		if r := mustQuery(t, svc, kept.ID); len(r.Tasks) != 2 || !reflect.DeepEqual(r.View, v) {
			t.Errorf("QueryView = %+v, want both tasks, unfiltered", r)
		}
		mustSaveView(t, svc, v)
		v = mustGetView(t, svc, renamed.ID)
		v.Name = "New name"
		mustSaveView(t, svc, v)
		v = mustGetView(t, svc, edited.ID)
		v.Number.Title = "Hours"
		if got := mustSaveView(t, svc, v); !reflect.DeepEqual(got, v) {
			t.Errorf("SaveView = %+v, want %+v", got, v)
		}
		// A client that hasn't heard of the deletion saves it as it was.
		if got := mustSaveView(t, svc, checked); !reflect.DeepEqual(got.Sorts, []todo.Sort(nil)) {
			t.Errorf("SaveView with the deleted column = %+v, want its references gone", got)
		}

		if e := mustRestore(t, svc, est.ID); e.Name != "Est 2" || e.Tasks != 1 {
			t.Errorf("Restore = %+v, want it named Est 2, with 1 value", e)
		}
		if e := mustRestore(t, svc, done.ID); e.Name != "Done 2" {
			t.Errorf("Restore = %+v, want it named Done 2", e)
		}
		mustRestore(t, svc, trashed.ID)
		mustRestore(t, svc, deleted.ID)
		before[0].Name, before[2].Name = "Done 2", "Est 2"
		if got := mustListColumns(t, svc, home.ID); len(got) != 4 || !reflect.DeepEqual(got[:3], before) {
			t.Errorf("ListColumns = %+v, want %+v first", got, before)
		}
		if got := mustList(t, svc)[0].Defaults; !reflect.DeepEqual(got, map[todo.ColumnID]todo.Default{est.ID: {Value: todo.Number(5)}}) {
			t.Errorf("defaults = %+v, want Est's back", got)
		}
		r := mustQuery(t, svc, kept.ID)
		if !reflect.DeepEqual(r.View, kept) {
			t.Errorf("view = %+v,\nwant it as it was: %+v", r.View, kept)
		}
		if len(r.Tasks) != 2 || r.Tasks[0].Values[est.ID] != todo.Number(5) || r.Tasks[1].ID != deleted.ID || r.Tasks[1].Values[est.ID] != todo.Number(5) ||
			!r.Tasks[0].Updated.Equal(task.Updated) {
			t.Errorf("tasks = %+v, want both old ones with their value", r.Tasks)
		}
		if got := mustGetView(t, svc, trashed.ID); !reflect.DeepEqual(got, trashed) {
			t.Errorf("view restored after = %+v,\nwant %+v", got, trashed)
		}
		if got := mustGetView(t, svc, checked.ID); !reflect.DeepEqual(got, checked) {
			t.Errorf("view saved by an unaware client = %+v,\nwant %+v", got, checked)
		}
		renamed.Name = "New name"
		if got := mustGetView(t, svc, renamed.ID); !reflect.DeepEqual(got, renamed) {
			t.Errorf("renamed view = %+v,\nwant %+v", got, renamed)
		}
		v.Name = "Edited"
		if got := mustGetView(t, svc, edited.ID); !reflect.DeepEqual(got, v) {
			t.Errorf("edited view = %+v,\nwant it as edited: %+v", got, v)
		}
	})

	t.Run("Collection", func(t *testing.T) {
		svc := newService(t)
		mustCreateCollection(t, svc, "Home")
		work := mustCreateCollection(t, svc, "Work")
		est := mustAddColumn(t, svc, work.ID, "Est", todo.TypeNumber)
		old := mustAddColumn(t, svc, work.ID, "Old", todo.TypeText)
		report := mustCreateTaskWith(t, svc, todo.Task{CollectionID: work.ID, Title: "Report", Values: map[todo.ColumnID]todo.Value{est.ID: todo.Number(1)}})
		earlier := mustCreateTask(t, svc, work.ID, "Earlier")
		v := mustSaveView(t, svc, todo.View{Name: "Work", Type: todo.ViewTable, Collection: work.ID, Sorts: []todo.Sort{{Column: est.ID}}})
		gone := mustSaveView(t, svc, todo.View{Name: "Gone", Type: todo.ViewTable, Collection: work.ID})
		main := mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: v.ID}})
		mustDelete(t, svc, earlier.ID)
		mustDelete(t, svc, gone.ID)
		mustDelete(t, svc, old.ID)
		before := mustQuery(t, svc, v.ID)
		mustDelete(t, svc, work.ID)

		if got := mustListTrash(t, svc); len(got) != 1 || got[0].TrashRef != todo.InTrash(work.ID) || got[0].Tasks != 1 || got[0].Views != 1 {
			t.Errorf("ListTrash = %+v, want only Work, with 1 task and 1 view", got)
		} else if want := []string{"Work", "Gone"}; !slices.Equal(got[0].ViewNames, want) {
			t.Errorf("ViewNames = %q, want %q: the view deleted before its collection too", got[0].ViewNames, want)
		}
		for what, err := range map[string]error{
			"GetTask":          second(svc.GetTask(t.Context(), report.ID, todo.QueryOptions{})),
			"UpdateTask":       second(svc.UpdateTask(t.Context(), report.ID, todo.TaskPatch{Title: new("X")}, todo.QueryOptions{})),
			"DeleteTask":       svc.DeleteTask(t.Context(), report.ID),
			"MatchingViews":    second(svc.MatchingViews(t.Context(), report.ID, todo.QueryOptions{})),
			"CreateTask":       second(svc.CreateTask(t.Context(), todo.Task{CollectionID: work.ID, Title: "X"}, todo.QueryOptions{})),
			"ListColumns":      second(svc.ListColumns(t.Context(), work.ID)),
			"AddColumn":        second(svc.AddColumn(t.Context(), todo.Column{CollectionID: work.ID, Name: "X", Type: todo.TypeText})),
			"UpdateColumn":     second(svc.UpdateColumn(t.Context(), est)),
			"ChangeColumnType": second(svc.ChangeColumnType(t.Context(), todo.Column{ID: est.ID, Type: todo.TypeText})),
			"DeleteColumn":     svc.DeleteColumn(t.Context(), est.ID),
			"SetDefault":       second(svc.SetDefault(t.Context(), est.ID, todo.Default{})),
			"SetBodyDefault":   second(svc.SetBodyDefault(t.Context(), work.ID, "X")),
			"SetCheck":         second(svc.SetCheck(t.Context(), work.ID, todo.Check{})),
			"RenameCollection": second(svc.RenameCollection(t.Context(), work.ID, "X")),
			"RenameBuiltIn":    second(svc.RenameBuiltIn(t.Context(), work.ID, todo.TitleColumnID, "X")),
			"DeleteCollection": svc.DeleteCollection(t.Context(), work.ID),
			"QueryCollection":  second(svc.QueryCollection(t.Context(), work.ID, todo.QueryOptions{})),
			"FindTasks":        second(svc.FindTasks(t.Context(), work.ID, todo.TaskQuery{}, todo.QueryOptions{})),
			"SaveView":         second(svc.SaveView(t.Context(), todo.View{Name: "X", Type: todo.ViewTable, Collection: work.ID})),
			"GetView":          second(svc.GetView(t.Context(), v.ID)),
			// Nothing in it can be reached through the Trash.
			"Restore a task":         second(svc.Restore(t.Context(), todo.InTrash(earlier.ID))),
			"Restore a view":         second(svc.Restore(t.Context(), todo.InTrash(v.ID))),
			"DeleteForGood a column": svc.DeleteForGood(t.Context(), todo.InTrash(old.ID)),
			"DeleteForGood a view":   svc.DeleteForGood(t.Context(), todo.InTrash(v.ID)),
		} {
			if !isKind(err, todo.ErrNotFound) {
				t.Errorf("%s in a deleted collection: error = %v, want ErrNotFound", what, err)
			}
		}
		mustCreateCollection(t, svc, "work")
		mustCreateCollection(t, svc, "Work 2")
		other := mustSaveView(t, svc, todo.View{Name: "WORK", Type: todo.ViewTable, Collection: mustList(t, svc)[0].ID})

		if e := mustRestore(t, svc, work.ID); e.Name != "Work 3" {
			t.Errorf("Restore = %+v, want Work 3", e)
		}
		before.View.Name, before.Collection.Name = "Work 2", "Work 3"
		if got := mustQuery(t, svc, v.ID); !reflect.DeepEqual(got, before) {
			t.Errorf("after restoring, the view is\n%+v,\nwant\n%+v", got, before)
		}
		if got := mustListViews(t, svc); len(got) != 2 || got[0].ID != v.ID || got[1].ID != other.ID {
			t.Errorf("after restoring, views = %+v, want the collection's own and the other", got)
		}
		if got := mustListCanvases(t, svc); !reflect.DeepEqual(got, []todo.Canvas{main}) {
			t.Errorf("after restoring, canvases = %+v, want %+v", got, main)
		}
		// What was deleted earlier is in the Trash again.
		var names []string
		for _, e := range mustListTrash(t, svc) {
			names = append(names, e.Name)
		}
		slices.Sort(names)
		if want := []string{"Earlier", "Gone", "Old"}; !slices.Equal(names, want) {
			t.Errorf("after restoring, the trash holds %q, want %q", names, want)
		}
	})

	t.Run("Canvas", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		v := mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewTable, Collection: home.ID})
		main := mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: v.ID}})
		mustDelete(t, svc, main.ID)
		if _, err := svc.SaveCanvas(t.Context(), main); !isKind(err, todo.ErrNotFound) {
			t.Errorf("SaveCanvas of a deleted canvas: error = %v, want ErrNotFound", err)
		}
		other := mustSaveCanvas(t, svc, todo.Canvas{Name: "main"})
		if e := mustRestore(t, svc, main.ID); e.Name != "Main 2" {
			t.Errorf("Restore = %+v, want Main 2", e)
		}
		main.Name = "Main 2"
		if got := mustListCanvases(t, svc); !reflect.DeepEqual(got, []todo.Canvas{main, other}) {
			t.Errorf("ListCanvases = %+v, want both", got)
		}
	})

	t.Run("ForGood", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		est := mustAddColumn(t, svc, home.ID, "Est", todo.TypeNumber)
		if _, err := svc.SetDefault(t.Context(), est.ID, todo.Default{Value: todo.Number(3)}); err != nil {
			t.Fatal(err)
		}
		milk := mustCreateTask(t, svc, home.ID, "Milk")
		v := mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewTable, Collection: home.ID})
		onCanvas := mustSaveView(t, svc, todo.View{Name: "Gone", Type: todo.ViewTable, Collection: home.ID})
		main := mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: onCanvas.ID, TitleOverride: "Mine"}})
		refs := []todo.TrashRef{todo.InTrash(est.ID), todo.InTrash(milk.ID), todo.InTrash(onCanvas.ID)}
		for _, ref := range refs {
			if err := svc.DeleteForGood(t.Context(), ref); !isKind(err, todo.ErrNotFound) {
				t.Errorf("DeleteForGood of %v, not in the trash: error = %v, want ErrNotFound", ref, err)
			}
		}
		mustDelete(t, svc, onCanvas.ID)
		mustDelete(t, svc, est.ID)
		mustDelete(t, svc, milk.ID)
		link := mustListCanvases(t, svc)[0]
		for _, ref := range refs {
			if err := svc.DeleteForGood(t.Context(), ref); err != nil {
				t.Errorf("DeleteForGood of %v: %v", ref, err)
			}
			if _, err := svc.Restore(t.Context(), ref); !isKind(err, todo.ErrNotFound) {
				t.Errorf("Restore of %v, gone for good: error = %v, want ErrNotFound", ref, err)
			}
		}
		if got := mustListTrash(t, svc); len(got) != 0 {
			t.Errorf("the trash holds %+v, want nothing", got)
		}
		// A client may still save the link it read.
		main.Root = todo.WidgetNode{}
		if got := mustListCanvases(t, svc); !reflect.DeepEqual(got, []todo.Canvas{main}) {
			t.Errorf("canvases = %+v, want the widget empty", got)
		}
		if got := mustSaveCanvas(t, svc, link); !reflect.DeepEqual(got, main) {
			t.Errorf("SaveCanvas with a link to a view gone for good = %+v, want %+v", got, main)
		}
		// IDs are never used again.
		if c := mustAddColumn(t, svc, home.ID, "Est", todo.TypeNumber); c.ID == est.ID {
			t.Errorf("a new column has the ID %d of the one gone", c.ID)
		}
		if task := mustCreateTask(t, svc, home.ID, "Milk"); task.ID == milk.ID || len(task.Values) != 0 {
			t.Errorf("new task = %+v, want its own ID and no values", task)
		}
		if got := mustGetView(t, svc, v.ID); !reflect.DeepEqual(got, v) {
			t.Errorf("view = %+v, want it untouched", got)
		}
	})

	t.Run("Empty", func(t *testing.T) {
		svc := newService(t)
		if n, err := svc.EmptyTrash(t.Context()); n != 0 || err != nil {
			t.Errorf("EmptyTrash of an empty trash = %d, %v; want 0", n, err)
		}
		home := mustCreateCollection(t, svc, "Home")
		work := mustCreateCollection(t, svc, "Work")
		earlier := mustCreateTask(t, svc, work.ID, "Earlier")
		v := mustSaveView(t, svc, todo.View{Name: "Work", Type: todo.ViewTable, Collection: work.ID})
		main := mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: v.ID}})
		milk := mustCreateTask(t, svc, home.ID, "Milk")
		mustDelete(t, svc, earlier.ID)
		mustDelete(t, svc, milk.ID)
		mustDelete(t, svc, work.ID)
		// Milk and Work: Earlier goes with its collection.
		if n, err := svc.EmptyTrash(t.Context()); n != 2 || err != nil {
			t.Errorf("EmptyTrash = %d, %v; want 2", n, err)
		}
		if got := mustListTrash(t, svc); len(got) != 0 {
			t.Errorf("after emptying, the trash holds %+v", got)
		}
		main.Root = todo.WidgetNode{}
		if got := mustListCanvases(t, svc); !reflect.DeepEqual(got, []todo.Canvas{main}) {
			t.Errorf("canvases = %+v, want the widget empty", got)
		}
		if got := mustList(t, svc); len(got) != 1 || got[0].ID != home.ID {
			t.Errorf("collections = %+v, want Home", got)
		}
	})

	// Whatever is asked for by its ID while it is in the Trash, the answer
	// says that it is there.
	t.Run("Says", func(t *testing.T) {
		svc := newService(t)
		ctx, opts := t.Context(), todo.QueryOptions{}
		home := mustCreateCollection(t, svc, "Home")
		est := mustAddColumn(t, svc, home.ID, "Est", todo.TypeNumber)
		milk, eggs := mustCreateTask(t, svc, home.ID, "Milk"), mustCreateTask(t, svc, home.ID, "Eggs")
		v := mustSaveView(t, svc, todo.View{Name: "Old", Type: todo.ViewTable, Collection: home.ID})
		kept := mustSaveView(t, svc, todo.View{Name: "Kept", Type: todo.ViewTable, Collection: home.ID})
		canvas := mustSaveCanvas(t, svc, todo.Canvas{Name: "Main"})
		mustDelete(t, svc, milk.ID)
		mustDelete(t, svc, v.ID)
		mustDelete(t, svc, est.ID)
		mustDelete(t, svc, canvas.ID)

		task := func(id todo.TaskID, want string) {
			t.Helper()
			title := "Oat milk"
			wantSays(t, "GetTask", second(svc.GetTask(ctx, id, opts)), want)
			wantSays(t, "UpdateTask", second(svc.UpdateTask(ctx, id, todo.TaskPatch{Title: &title}, opts)), want)
			wantSays(t, "DeleteTask", svc.DeleteTask(ctx, id), want)
			wantSays(t, "MatchingViews", second(svc.MatchingViews(ctx, id, opts)), want)
			wantSays(t, "MoveTasks", second(svc.MoveTasks(ctx, []todo.TaskID{id}, 0)), want)
			wantSays(t, "CopyTasks", second(svc.CopyTasks(ctx, []todo.TaskID{id}, 0, opts)), want)
		}
		view := func(v todo.View, want string) {
			t.Helper()
			wantSays(t, "GetView", second(svc.GetView(ctx, v.ID)), want)
			wantSays(t, "QueryView", second(svc.QueryView(ctx, v.ID, opts)), want)
			wantSays(t, "DuplicateView", second(svc.DuplicateView(ctx, v.ID)), want)
			wantSays(t, "DeleteView", svc.DeleteView(ctx, v.ID), want)
			wantSays(t, "MoveView", svc.MoveView(ctx, v.ID, 0), want)
		}
		const there = " is in the Trash and can be restored from there"
		task(milk.ID, fmt.Sprintf("task %d", milk.ID)+there)
		view(v, fmt.Sprintf("view %d", v.ID)+there)
		wantSays(t, "SaveView", second(svc.SaveView(ctx, v)), fmt.Sprintf("view %d", v.ID)+there)
		wantSays(t, "SaveCanvas with a view", second(svc.SaveCanvas(ctx, todo.Canvas{Name: "New", Root: todo.WidgetNode{ViewID: v.ID}})),
			fmt.Sprintf("canvas \"New\": view %d", v.ID)+there)
		wantSays(t, "SaveCanvas", second(svc.SaveCanvas(ctx, canvas)), fmt.Sprintf("canvas %d", canvas.ID)+there)
		wantSays(t, "GetCanvas", second(svc.GetCanvas(ctx, canvas.ID)), fmt.Sprintf("canvas %d", canvas.ID)+there)
		wantSays(t, "DeleteCanvas", svc.DeleteCanvas(ctx, canvas.ID), fmt.Sprintf("canvas %d", canvas.ID)+there)
		wantSays(t, "UpdateColumn", second(svc.UpdateColumn(ctx, est)), fmt.Sprintf("column %d", est.ID)+there)
		wantSays(t, "DeleteColumn", svc.DeleteColumn(ctx, est.ID), fmt.Sprintf("column %d", est.ID)+there)

		// What went with its collection comes back with that.
		mustDelete(t, svc, home.ID)
		with := func(kind string, id int64) string {
			return fmt.Sprintf("%s %d is in collection \"Home\", which", kind, id) + there
		}
		task(eggs.ID, with("task", int64(eggs.ID)))
		task(milk.ID, with("task", int64(milk.ID)))
		view(kept, with("view", int64(kept.ID)))
		gone := fmt.Sprintf("collection %d", home.ID) + there
		wantSays(t, "ListColumns", second(svc.ListColumns(ctx, home.ID)), gone)
		wantSays(t, "RenameCollection", second(svc.RenameCollection(ctx, home.ID, "House")), gone)
		wantSays(t, "DeleteCollection", svc.DeleteCollection(ctx, home.ID), gone)
		wantSays(t, "QueryCollection", second(svc.QueryCollection(ctx, home.ID, opts)), gone)
		wantSays(t, "CreateTask", second(svc.CreateTask(ctx, todo.Task{CollectionID: home.ID, Title: "Tea"}, opts)), gone)

		// Restored, it is found again, and gone for good it never was there.
		mustRestore(t, svc, home.ID)
		if _, err := svc.GetTask(ctx, eggs.ID, opts); err != nil {
			t.Errorf("GetTask after restoring: %v", err)
		}
		if _, err := svc.EmptyTrash(ctx); err != nil {
			t.Fatal(err)
		}
		task(milk.ID, fmt.Sprintf("there is no task %d", milk.ID))
		view(v, fmt.Sprintf("there is no view %d", v.ID))
		wantSays(t, "Restore", second(svc.Restore(ctx, todo.InTrash(milk.ID))), fmt.Sprintf("task %d is not in the Trash", milk.ID))
	})

	t.Run("Events", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		est := mustAddColumn(t, svc, home.ID, "Est", todo.TypeNumber)
		milk := mustCreateTask(t, svc, home.ID, "Milk")
		v := mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewTable, Collection: home.ID, Sorts: []todo.Sort{{Column: est.ID}}})
		main := mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: v.ID}})
		events := svc.Subscribe(t.Context())
		wants := func(want ...todo.Event) {
			t.Helper()
			for _, e := range want {
				wantEvent(t, events, e)
			}
		}
		task := todo.Event{Kind: todo.TaskDeleted, CollectionID: home.ID, TaskIDs: []todo.TaskID{milk.ID}}
		canvas := todo.Event{Kind: todo.CanvasUpdated, CanvasID: main.ID}

		mustDelete(t, svc, milk.ID)
		mustRestore(t, svc, milk.ID)
		back := task
		back.Kind = todo.TaskCreated
		wants(task, back)
		mustDelete(t, svc, est.ID)
		mustRestore(t, svc, est.ID)
		wants(todo.Event{Kind: todo.ColumnDeleted, CollectionID: home.ID}, todo.Event{Kind: todo.ViewUpdated, ViewID: v.ID},
			todo.Event{Kind: todo.ColumnCreated, CollectionID: home.ID}, todo.Event{Kind: todo.ViewUpdated, ViewID: v.ID})
		mustDelete(t, svc, v.ID)
		mustRestore(t, svc, v.ID)
		wants(todo.Event{Kind: todo.ViewDeleted, ViewID: v.ID}, canvas, todo.Event{Kind: todo.ViewCreated, ViewID: v.ID}, canvas)
		mustDelete(t, svc, main.ID)
		mustRestore(t, svc, main.ID)
		wants(todo.Event{Kind: todo.CanvasDeleted, CanvasID: main.ID}, todo.Event{Kind: todo.CanvasCreated, CanvasID: main.ID})
		mustDelete(t, svc, home.ID)
		mustRestore(t, svc, home.ID)
		wants(todo.Event{Kind: todo.ViewDeleted, ViewID: v.ID}, todo.Event{Kind: todo.CollectionDeleted, CollectionID: home.ID}, canvas,
			todo.Event{Kind: todo.CollectionCreated, CollectionID: home.ID}, todo.Event{Kind: todo.ViewCreated, ViewID: v.ID}, canvas)

		mustDelete(t, svc, milk.ID)
		if err := svc.DeleteForGood(t.Context(), todo.InTrash(milk.ID)); err != nil {
			t.Fatal(err)
		}
		wants(task, todo.Event{Kind: todo.TrashPurged})
		if _, err := svc.EmptyTrash(t.Context()); err != nil { // nothing in it
			t.Fatal(err)
		}
		mustDelete(t, svc, home.ID)
		if _, err := svc.EmptyTrash(t.Context()); err != nil {
			t.Fatal(err)
		}
		wants(todo.Event{Kind: todo.ViewDeleted, ViewID: v.ID}, todo.Event{Kind: todo.CollectionDeleted, CollectionID: home.ID}, canvas,
			todo.Event{Kind: todo.TrashPurged})
	})
}

// testTrashDays covers how long things stay in the Trash.
func testTrashDays(t *testing.T, newService func(t *testing.T, now func() time.Time) todo.Service) {
	const day = 24 * time.Hour
	clk := &clock{t: time.Date(2026, time.December, 14, 9, 30, 15, 0, time.UTC)}
	svc := newService(t, clk.now)
	home := mustCreateCollection(t, svc, "Home")
	milk := mustCreateTask(t, svc, home.ID, "Milk")
	eggs := mustCreateTask(t, svc, home.ID, "Eggs")
	wantLeft := func(want map[string]int) {
		t.Helper()
		got := map[string]int{}
		for _, e := range mustListTrash(t, svc) {
			got[e.Name] = e.DaysLeft
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("days left = %v, want %v", got, want)
		}
	}

	mustDelete(t, svc, milk.ID)
	wantLeft(map[string]int{"Milk": 30})
	clk.advance(time.Minute)
	wantLeft(map[string]int{"Milk": 30})
	clk.advance(day)
	mustDelete(t, svc, eggs.ID)
	mustDelete(t, svc, home.ID) // which hides both
	wantLeft(map[string]int{"Home": 30})
	clk.advance(28 * day)
	wantLeft(map[string]int{"Home": 2})
	if e := mustRestore(t, svc, home.ID); e.DaysLeft != 2 {
		t.Errorf("Restore = %+v, want its entry as it was", e)
	}
	got := mustListTrash(t, svc)
	if len(got) != 2 || got[0].Name != "Eggs" {
		t.Errorf("ListTrash = %+v, want the newest, Eggs, first", got)
	}
	wantLeft(map[string]int{"Milk": 1, "Eggs": 2})
	clk.advance(day - time.Minute)
	wantLeft(map[string]int{"Eggs": 2}) // Milk's 30 days are just over
	if _, err := svc.Restore(t.Context(), todo.InTrash(milk.ID)); !isKind(err, todo.ErrNotFound) {
		t.Errorf("Restore after 30 days: error = %v, want ErrNotFound", err)
	}

	// Deleting anew starts the days again, whoever asks first.
	mustRestore(t, svc, eggs.ID)
	mustDelete(t, svc, eggs.ID)
	wantLeft(map[string]int{"Eggs": 30})
	clk.advance(30 * day)
	// Too late to restore, so it isn't said to be there.
	wantSays(t, "GetTask after 30 days", second(svc.GetTask(t.Context(), eggs.ID, todo.QueryOptions{})), fmt.Sprintf("there is no task %d", eggs.ID))
	if _, err := svc.Restore(t.Context(), todo.InTrash(eggs.ID)); !isKind(err, todo.ErrNotFound) {
		t.Errorf("Restore after 30 days: error = %v, want ErrNotFound", err)
	}
	if got := mustList(t, svc); len(got) != 1 || got[0].TaskCount != 0 {
		t.Errorf("collections = %+v, want Home with no tasks", got)
	}
}

// second returns the error of a call with a result.
func second[T any](_ T, err error) error { return err }

func mustListTrash(t *testing.T, svc todo.Service) []todo.TrashEntry {
	t.Helper()
	entries, err := svc.ListTrash(t.Context())
	if err != nil {
		t.Fatalf("ListTrash: %v", err)
	}
	return entries
}

func mustListColumns(t *testing.T, svc todo.Service, id todo.CollectionID) []todo.Column {
	t.Helper()
	cols, err := svc.ListColumns(t.Context(), id)
	if err != nil {
		t.Fatalf("ListColumns: %v", err)
	}
	return cols
}

// mustDelete deletes the thing with the given ID.
func mustDelete[ID todo.TaskID | todo.CollectionID | todo.ViewID | todo.CanvasID | todo.ColumnID](t *testing.T, svc todo.Service, id ID) {
	t.Helper()
	var err error
	switch id := any(id).(type) {
	case todo.TaskID:
		err = svc.DeleteTask(t.Context(), id)
	case todo.CollectionID:
		err = svc.DeleteCollection(t.Context(), id)
	case todo.ViewID:
		err = svc.DeleteView(t.Context(), id)
	case todo.CanvasID:
		err = svc.DeleteCanvas(t.Context(), id)
	case todo.ColumnID:
		err = svc.DeleteColumn(t.Context(), id)
	}
	if err != nil {
		t.Fatalf("deleting %v: %v", todo.InTrash(id), err)
	}
}

func mustRestore[ID todo.TaskID | todo.CollectionID | todo.ViewID | todo.CanvasID | todo.ColumnID](t *testing.T, svc todo.Service, id ID) todo.TrashEntry {
	t.Helper()
	e, err := svc.Restore(t.Context(), todo.InTrash(id))
	if err != nil {
		t.Fatalf("Restore %v: %v", todo.InTrash(id), err)
	}
	return e
}
