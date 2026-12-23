package todotest

import (
	"math"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/dsrosen6/todomux/internal/todo"
)

func testFilters(t *testing.T, newService func(t *testing.T) todo.Service) {
	t.Run("RoundTrip", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		est := mustAddColumn(t, svc, home.ID, "Est", todo.TypeNumber)
		due := mustAddColumn(t, svc, home.ID, "Due", todo.TypeDate)
		pri := mustAddColumnWith(t, svc, todo.Column{CollectionID: home.ID, Name: "Pri", Type: todo.TypeSelect, Options: labels("High", "Low")})
		f := todo.Filter{Join: todo.Or, Conditions: []todo.Condition{
			{Column: todo.TitleColumnID, Op: todo.OpContains, Text: " Milk "},
			{Column: mustDone(t, svc, home.ID).ID, Op: todo.OpUnchecked},
			{Column: est.ID, Op: todo.OpGe, Number: 2.5},
			{Column: due.ID, Op: todo.OpOnOrBefore, Date: todo.DateOperand{Day: todo.NewDate(2026, 12, 15)}},
			{Column: pri.ID, Op: todo.OpNoneOf, Labels: []string{"Low", "Gone"}},
			{Column: due.ID, Op: todo.OpIs, Date: todo.DateOperand{Relative: todo.RelDay}},
			{Column: due.ID, Op: todo.OpAfter, Date: todo.DateOperand{Relative: todo.RelDay, Offset: -3}},
			{Column: due.ID, Op: todo.OpWithin, Date: todo.DateOperand{Relative: todo.RelWeek, Offset: -1}},
			{Column: due.ID, Op: todo.OpWithin, Date: todo.DateOperand{Relative: todo.RelNextDays, Offset: 7}},
		}}
		v := mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewChecklist, Collection: home.ID, Filter: f})
		if !reflect.DeepEqual(v.Filter, f) {
			t.Errorf("SaveView filter = %+v, want %+v", v.Filter, f)
		}
		got, err := svc.GetView(t.Context(), v.ID)
		if err != nil {
			t.Fatalf("GetView: %v", err)
		}
		if !reflect.DeepEqual(got.Filter, f) {
			t.Errorf("GetView filter = %+v, want %+v", got.Filter, f)
		}
	})

	// "-0" is a number to Go and to JSON, but not to a reader.
	t.Run("NegativeZeroIsZero", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		est := mustAddColumn(t, svc, home.ID, "Est", todo.TypeNumber)
		c := todo.Condition{Column: est.ID, Op: todo.OpGt, Number: math.Copysign(0, -1)}
		zero := func(what string, f todo.Filter) {
			t.Helper()
			for _, c := range []todo.Condition{f.Conditions[0], f.Conditions[1].Group.Conditions[0]} {
				if c.Number != 0 || math.Signbit(c.Number) {
					t.Errorf("%s has the condition %+v, want its number 0", what, c)
				}
			}
		}
		v := mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewChecklist, Collection: home.ID,
			Filter: todo.Filter{Conditions: []todo.Condition{c, {Group: &todo.Filter{Conditions: []todo.Condition{c}}}}}})
		zero("the filter SaveView returns", v.Filter)
		v, err := svc.GetView(t.Context(), v.ID)
		if err != nil {
			t.Fatalf("GetView: %v", err)
		}
		zero("the filter stored", v.Filter)
	})

	// Filters are flat in the MVP, but the stored shape takes nested
	// groups, so richer filters need no change to saved views.
	t.Run("NestedGroup", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		est := mustAddColumn(t, svc, home.ID, "Est", todo.TypeNumber)
		doneCol := mustDone(t, svc, home.ID)
		mustCreateTask(t, svc, home.ID, "Milk")
		mustCreateTaskWith(t, svc, todo.Task{CollectionID: home.ID, Title: "Bread", Values: map[todo.ColumnID]todo.Value{est.ID: todo.Number(1)}})
		mustCreateTaskWith(t, svc, todo.Task{CollectionID: home.ID, Title: "Eggs", Values: map[todo.ColumnID]todo.Value{est.ID: todo.Number(5), doneCol.ID: todo.Checkbox(true)}})
		f := todo.Filter{Join: todo.And, Conditions: []todo.Condition{
			{Column: todo.TitleColumnID, Op: todo.OpNotEmpty},
			{Group: &todo.Filter{Join: todo.Or, Conditions: []todo.Condition{
				{Column: doneCol.ID, Op: todo.OpChecked},
				{Column: est.ID, Op: todo.OpLt, Number: 2},
			}}},
		}}
		v := mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewChecklist, Collection: home.ID, Filter: f})
		got, err := svc.GetView(t.Context(), v.ID)
		if err != nil {
			t.Fatalf("GetView: %v", err)
		}
		if !reflect.DeepEqual(got.Filter, f) {
			t.Errorf("GetView filter = %+v, want %+v", got.Filter, f)
		}
		if got := titles(mustQueryTasks(t, svc, v.ID)); !slices.Equal(got, []string{"Bread", "Eggs"}) {
			t.Errorf("tasks = %v, want [Bread Eggs]", got)
		}
	})

	// Relative dates are worked out from the local wall-clock date at
	// query time, so this needs a service reading the real clock.
	t.Run("RelativeDate", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		due := mustAddColumn(t, svc, home.ID, "Due", todo.TypeDate)
		day := func(offset int) todo.Date {
			y, m, d := time.Now().Date()
			return todo.NewDate(y, m, d+offset)
		}
		today := day(0)
		for _, task := range []struct {
			title string
			due   todo.Date
		}{{"Yesterday", day(-1)}, {"Today", today}, {"Tomorrow", day(1)}, {"Next month", day(40)}} {
			mustCreateTaskWith(t, svc, todo.Task{CollectionID: home.ID, Title: task.title, Values: map[todo.ColumnID]todo.Value{due.ID: task.due}})
		}
		cond := func(op todo.Operator, d todo.DateOperand) todo.Filter {
			return todo.Filter{Conditions: []todo.Condition{{Column: due.ID, Op: op, Date: d}}}
		}
		for _, tt := range []struct {
			name   string
			filter todo.Filter
			want   []string
		}{
			{"today", cond(todo.OpIs, todo.DateOperand{Relative: todo.RelDay}), []string{"Today"}},
			{"before tomorrow", cond(todo.OpBefore, todo.DateOperand{Relative: todo.RelDay, Offset: 1}), []string{"Yesterday", "Today"}},
			{"next 2 days", cond(todo.OpWithin, todo.DateOperand{Relative: todo.RelNextDays, Offset: 2}), []string{"Today", "Tomorrow"}},
			{"past 2 days", cond(todo.OpWithin, todo.DateOperand{Relative: todo.RelPastDays, Offset: 2}), []string{"Yesterday", "Today"}},
		} {
			v := mustSaveView(t, svc, todo.View{Name: tt.name, Type: todo.ViewChecklist, Collection: home.ID, Filter: tt.filter})
			got := titles(mustQueryTasks(t, svc, v.ID))
			if day(0) != today {
				t.Skip("the date changed during the test")
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("%s: tasks = %v, want %v", tt.name, got, tt.want)
			}
		}
	})

	t.Run("QueryHides", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		mustCreateTask(t, svc, home.ID, "Milk")
		mustCreateTask(t, svc, home.ID, "Bread")
		v := mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewChecklist, Collection: home.ID,
			Filter: todo.Filter{Conditions: []todo.Condition{{Column: todo.TitleColumnID, Op: todo.OpIs, Text: "MILK"}}}})
		r := mustQuery(t, svc, v.ID)
		if got := titles(r.Tasks); !slices.Equal(got, []string{"Milk"}) || r.Hidden != 1 {
			t.Errorf("tasks = %v, hidden %d; want [Milk], 1 hidden", got, r.Hidden)
		}
	})

	t.Run("Rejects", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		est := mustAddColumn(t, svc, home.ID, "Est", todo.TypeNumber)
		due := mustAddColumn(t, svc, home.ID, "Due", todo.TypeDate)
		tag := mustAddColumnWith(t, svc, todo.Column{CollectionID: home.ID, Name: "Tag", Type: todo.TypeSelect, Options: labels("a")})
		for name, c := range map[string]todo.Condition{
			"text operator on a number": {Column: est.ID, Op: todo.OpContains, Text: "1"},
			"is empty on Done":          {Column: mustDone(t, svc, home.ID).ID, Op: todo.OpEmpty},
			"date with no day":          {Column: due.ID, Op: todo.OpIs},
			"date with a time":          {Column: due.ID, Op: todo.OpIs, Date: todo.DateOperand{Day: todo.NewDateTime(2026, 12, 15, 9, 30)}},
			"select with no labels":     {Column: tag.ID, Op: todo.OpAnyOf},
			"has all of on a Select":    {Column: tag.ID, Op: todo.OpAllOf, Labels: []string{"a"}},
			"unknown operator":          {Column: 999, Op: "near"},
			"bad condition in a group":  {Group: &todo.Filter{Conditions: []todo.Condition{{Column: est.ID, Op: todo.OpChecked}}}},
			"within a fixed day":        {Column: due.ID, Op: todo.OpWithin, Date: todo.DateOperand{Day: todo.NewDate(2026, 12, 15)}},
			"is a range":                {Column: due.ID, Op: todo.OpIs, Date: todo.DateOperand{Relative: todo.RelWeek}},
			"unknown relative date":     {Column: due.ID, Op: todo.OpIs, Date: todo.DateOperand{Relative: "someday"}},
		} {
			v := todo.View{Name: "X", Type: todo.ViewChecklist, Collection: home.ID, Filter: todo.Filter{Conditions: []todo.Condition{c}}}
			if _, err := svc.SaveView(t.Context(), v); !isKind(err, todo.ErrInvalid) {
				t.Errorf("SaveView with %s: error = %v, want ErrInvalid", name, err)
			}
		}
		bad := todo.View{Name: "X", Type: todo.ViewChecklist, Collection: home.ID, Filter: todo.Filter{Join: "xor"}}
		if _, err := svc.SaveView(t.Context(), bad); !isKind(err, todo.ErrInvalid) {
			t.Errorf("SaveView with join xor: error = %v, want ErrInvalid", err)
		}
		if n := len(mustListViews(t, svc)); n != 0 {
			t.Errorf("after rejected saves, %d views exist, want 0", n)
		}
	})

	// A condition on a column of another collection goes when the view is
	// saved.
	t.Run("DropsOtherCollections", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		work := mustCreateCollection(t, svc, "Work")
		est := mustAddColumn(t, svc, work.ID, "Est", todo.TypeNumber)
		mustCreateTask(t, svc, home.ID, "Milk")
		f := todo.Filter{Conditions: []todo.Condition{{Column: est.ID, Op: todo.OpEmpty}}}
		v := mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewChecklist, Collection: home.ID, Filter: f})
		if !v.Filter.IsZero() {
			t.Errorf("filter = %+v, want no conditions", v.Filter)
		}
		if got := mustQueryTasks(t, svc, v.ID); len(got) != 1 {
			t.Errorf("tasks = %v, want Milk", titles(got))
		}
	})

	t.Run("DeleteColumn", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		est := mustAddColumn(t, svc, home.ID, "Est", todo.TypeNumber)
		notes := mustAddColumn(t, svc, home.ID, "Memo", todo.TypeText)
		estCond := todo.Condition{Column: est.ID, Op: todo.OpGt, Number: 1}
		notesCond := todo.Condition{Column: notes.ID, Op: todo.OpEmpty}
		title := todo.Condition{Column: todo.TitleColumnID, Op: todo.OpNotEmpty}
		group := todo.Condition{Group: &todo.Filter{Join: todo.Or, Conditions: []todo.Condition{estCond, title}}}
		all := mustSaveView(t, svc, todo.View{Name: "All", Type: todo.ViewTable, Collection: home.ID,
			Filter: todo.Filter{Conditions: []todo.Condition{estCond, notesCond, group}}})
		other := mustSaveView(t, svc, todo.View{Name: "Other", Type: todo.ViewTable, Collection: home.ID,
			Filter: todo.Filter{Conditions: []todo.Condition{title}}})

		events := svc.Subscribe(t.Context())
		if err := svc.DeleteColumn(t.Context(), est.ID); err != nil {
			t.Fatalf("DeleteColumn: %v", err)
		}
		wantEvent(t, events, todo.Event{Kind: todo.ColumnDeleted, CollectionID: home.ID})
		wantEvent(t, events, todo.Event{Kind: todo.ViewUpdated, ViewID: all.ID})

		// The conditions on Est go, nested ones too; groups stay.
		want := todo.Filter{Conditions: []todo.Condition{notesCond, {Group: &todo.Filter{Join: todo.Or, Conditions: []todo.Condition{title}}}}}
		if got := getView(t, svc, all.ID).Filter; !reflect.DeepEqual(got, want) {
			t.Errorf("All filter = %+v, want %+v", got, want)
		}
		if got := getView(t, svc, other.ID).Filter; !reflect.DeepEqual(got, other.Filter) {
			t.Errorf("Other filter = %+v, want it unchanged", got)
		}
	})

	t.Run("RenameColumn", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		est := mustAddColumn(t, svc, home.ID, "Est", todo.TypeNumber)
		f := todo.Filter{Conditions: []todo.Condition{{Column: est.ID, Op: todo.OpEmpty}}}
		v := mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewTable, Collection: home.ID, Filter: f})
		est.Name = "Estimate"
		if _, err := svc.UpdateColumn(t.Context(), est); err != nil {
			t.Fatalf("UpdateColumn: %v", err)
		}
		if got := getView(t, svc, v.ID).Filter; !reflect.DeepEqual(got, f) {
			t.Errorf("after renaming the column, filter = %+v, want %+v", got, f)
		}
	})

	t.Run("Options", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		pri := mustAddColumnWith(t, svc, todo.Column{CollectionID: home.ID, Name: "Pri", Type: todo.TypeSelect, Options: labels("High", "Low", "Mid")})
		cond := func(op todo.Operator, ls ...string) todo.Condition {
			return todo.Condition{Column: pri.ID, Op: op, Labels: ls}
		}
		v := mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewTable, Collection: home.ID,
			Filter: todo.Filter{Conditions: []todo.Condition{cond(todo.OpAnyOf, "high", "Low"), cond(todo.OpNoneOf, "Mid")}}})

		// Rename High to Top, Low to Minor, and delete Mid: labels
		// follow and the condition left with none goes.
		pri.Options = []todo.Option{{ID: pri.Options[0].ID, Label: "Top"}, {ID: pri.Options[1].ID, Label: "Minor"}}
		if _, err := svc.UpdateColumn(t.Context(), pri); err != nil {
			t.Fatalf("UpdateColumn: %v", err)
		}
		want := todo.Filter{Conditions: []todo.Condition{cond(todo.OpAnyOf, "Top", "Minor")}}
		if got := getView(t, svc, v.ID).Filter; !reflect.DeepEqual(got, want) {
			t.Errorf("Home filter = %+v, want %+v", got, want)
		}

		pri.Options = nil
		if _, err := svc.UpdateColumn(t.Context(), pri); err != nil {
			t.Fatalf("UpdateColumn: %v", err)
		}
		if got := getView(t, svc, v.ID).Filter; !got.IsZero() {
			t.Errorf("Home filter = %+v, want no conditions", got)
		}
	})
}

func getView(t *testing.T, svc todo.Service, id todo.ViewID) todo.View {
	t.Helper()
	v, err := svc.GetView(t.Context(), id)
	if err != nil {
		t.Fatalf("GetView: %v", err)
	}
	return v
}

func titles(tasks []todo.Task) []string {
	var out []string
	for _, t := range tasks {
		out = append(out, t.Title)
	}
	return out
}
