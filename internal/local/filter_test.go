package local

import (
	"slices"
	"testing"
	"time"

	"github.com/dsrosen6/todomux/internal/todo"
)

// filterFixture is two collections. Home has a column of every type; Work
// has only Notes and Pri, aligned with Home's (Pri with differently cased
// labels), so Work tasks lack Est, Flag, Due and Tags.
type filterFixture struct {
	columns []todo.Column
	tasks   []todo.Task
}

const (
	home, work = todo.CollectionID(1), todo.CollectionID(2)

	homeNotes, homeEst, homeFlag, homeDue, homePri, homeTags = todo.ColumnID(10), todo.ColumnID(11), todo.ColumnID(12), todo.ColumnID(13), todo.ColumnID(14), todo.ColumnID(15)
	workNotes, workPri                                       = todo.ColumnID(20), todo.ColumnID(24)
)

func newFilterFixture() filterFixture {
	col := func(id todo.ColumnID, coll todo.CollectionID, name string, typ todo.ColumnType, opts ...string) todo.Column {
		c := todo.Column{ID: id, CollectionID: coll, Name: name, Type: typ}
		for i, l := range opts {
			c.Options = append(c.Options, todo.Option{ID: todo.OptionID(i + 1), Label: l})
		}
		return c
	}
	task := func(id todo.TaskID, coll todo.CollectionID, title string, done bool, vals map[todo.ColumnID]todo.Value) todo.Task {
		return todo.Task{ID: id, CollectionID: coll, Title: title, Done: done, Values: vals}
	}
	return filterFixture{
		columns: []todo.Column{
			col(homeNotes, home, "Notes", todo.TypeText),
			col(homeEst, home, "Est", todo.TypeNumber),
			col(homeFlag, home, "Flag", todo.TypeCheckbox),
			col(homeDue, home, "Due", todo.TypeDate),
			col(homePri, home, "Pri", todo.TypeSelect, "High", "Low"),
			col(homeTags, home, "Tags", todo.TypeMultiSelect, "a", "b", "c"),
			col(workNotes, work, "notes", todo.TypeText),
			col(workPri, work, "Pri", todo.TypeSelect, "LOW", "Urgent"),
		},
		tasks: []todo.Task{
			task(1, home, "Buy Milk", false, map[todo.ColumnID]todo.Value{
				homeNotes: todo.Text("Straße"), homeEst: todo.Number(3), homeFlag: todo.Checkbox(true),
				homeDue: todo.NewDateTime(2026, 12, 15, 14, 30), homePri: todo.Select(1), homeTags: todo.MultiSelect{1, 2},
			}),
			task(2, home, "call mom", true, nil),
			task(3, home, "", false, map[todo.ColumnID]todo.Value{
				homeNotes: todo.Text("milk run "), homeEst: todo.Number(5), homeDue: todo.NewDate(2026, 12, 14),
				homePri: todo.Select(2), homeTags: todo.MultiSelect{3},
			}),
			task(4, work, "Report", false, map[todo.ColumnID]todo.Value{workNotes: todo.Text("MILK"), workPri: todo.Select(1)}),
			task(5, work, "Plan", true, nil),
		},
	}
}

func TestFilterOperators(t *testing.T) {
	day := func(d int) todo.DateOperand { return todo.DateOperand{Day: todo.NewDate(2026, 12, d)} }
	text := func(id todo.ColumnID, op todo.Operator, s string) todo.Condition {
		return todo.Condition{Column: id, Op: op, Text: s}
	}
	num := func(op todo.Operator, n float64) todo.Condition {
		return todo.Condition{Column: homeEst, Op: op, Number: n}
	}
	date := func(op todo.Operator, d int) todo.Condition {
		return todo.Condition{Column: homeDue, Op: op, Date: day(d)}
	}
	labels := func(id todo.ColumnID, op todo.Operator, ls ...string) todo.Condition {
		return todo.Condition{Column: id, Op: op, Labels: ls}
	}
	op := func(id todo.ColumnID, op todo.Operator) todo.Condition { return todo.Condition{Column: id, Op: op} }

	// Tasks by ID: 1 Buy Milk, 2 call mom (done, no values), 3 "" (no
	// title), 4 Report (Work), 5 Plan (Work, done, no values).
	tests := []struct {
		name string
		cond todo.Condition
		want []todo.TaskID
	}{
		// Title, a built-in Text column every source has.
		{"TitleIs", text(todo.TitleColumnID, todo.OpIs, "buy milk"), []todo.TaskID{1}},
		{"TitleIsNoTrim", text(todo.TitleColumnID, todo.OpIs, "buy milk "), nil},
		{"TitleIsNot", text(todo.TitleColumnID, todo.OpIsNot, "BUY MILK"), []todo.TaskID{2, 3, 4, 5}},
		{"TitleContains", text(todo.TitleColumnID, todo.OpContains, "MO"), []todo.TaskID{2}},
		{"TitleDoesNotContain", text(todo.TitleColumnID, todo.OpNotContains, "l"), []todo.TaskID{3, 4}},
		{"TitleEmpty", op(todo.TitleColumnID, todo.OpEmpty), []todo.TaskID{3}},
		{"TitleNotEmpty", op(todo.TitleColumnID, todo.OpNotEmpty), []todo.TaskID{1, 2, 4, 5}},

		// Text, aligned across both sources (Notes and notes).
		{"TextIs", text(homeNotes, todo.OpIs, "milk"), []todo.TaskID{4}},
		{"TextIsByOtherMember", text(workNotes, todo.OpIs, "milk"), []todo.TaskID{4}},
		{"TextIsFoldsCase", text(homeNotes, todo.OpIs, "STRASSE"), nil}, // simple folding: ß is not ss
		{"TextIsUnicode", text(homeNotes, todo.OpIs, "STRAẞE"), []todo.TaskID{1}},
		{"TextIsNot", text(homeNotes, todo.OpIsNot, "milk"), []todo.TaskID{1, 2, 3, 5}},
		{"TextContains", text(homeNotes, todo.OpContains, "Milk"), []todo.TaskID{3, 4}},
		{"TextContainsNoTrim", text(homeNotes, todo.OpContains, "run "), []todo.TaskID{3}},
		{"TextContainsUnicode", text(homeNotes, todo.OpContains, "ẞ"), []todo.TaskID{1}},
		{"TextDoesNotContain", text(homeNotes, todo.OpNotContains, "milk"), []todo.TaskID{1, 2, 5}},
		{"TextEmpty", op(homeNotes, todo.OpEmpty), []todo.TaskID{2, 5}},
		{"TextNotEmpty", op(homeNotes, todo.OpNotEmpty), []todo.TaskID{1, 3, 4}},

		// Number: only Home has Est, so Work tasks match nothing.
		{"NumberEq", num(todo.OpEq, 3), []todo.TaskID{1}},
		{"NumberNe", num(todo.OpNe, 3), []todo.TaskID{2, 3}},
		{"NumberLt", num(todo.OpLt, 5), []todo.TaskID{1}},
		{"NumberLe", num(todo.OpLe, 5), []todo.TaskID{1, 3}},
		{"NumberGt", num(todo.OpGt, 3), []todo.TaskID{3}},
		{"NumberGe", num(todo.OpGe, 3), []todo.TaskID{1, 3}},
		{"NumberGeFraction", num(todo.OpGe, 3.5), []todo.TaskID{3}},
		{"NumberEmpty", op(homeEst, todo.OpEmpty), []todo.TaskID{2}},
		{"NumberNotEmpty", op(homeEst, todo.OpNotEmpty), []todo.TaskID{1, 3}},

		// Checkbox, and Done, which every source has.
		{"CheckboxChecked", op(homeFlag, todo.OpChecked), []todo.TaskID{1}},
		{"CheckboxUnchecked", op(homeFlag, todo.OpUnchecked), []todo.TaskID{2, 3}},
		{"DoneChecked", op(todo.DoneColumnID, todo.OpChecked), []todo.TaskID{2, 5}},
		{"DoneUnchecked", op(todo.DoneColumnID, todo.OpUnchecked), []todo.TaskID{1, 3, 4}},

		// Date, by day: 14:30 on the 15th is the 15th.
		{"DateIs", date(todo.OpIs, 15), []todo.TaskID{1}},
		{"DateIsDateOnly", date(todo.OpIs, 14), []todo.TaskID{3}},
		{"DateBefore", date(todo.OpBefore, 15), []todo.TaskID{3}},
		{"DateBeforeSameDay", date(todo.OpBefore, 14), nil},
		{"DateAfter", date(todo.OpAfter, 14), []todo.TaskID{1}},
		{"DateAfterSameDay", date(todo.OpAfter, 15), nil},
		{"DateOnOrBefore", date(todo.OpOnOrBefore, 15), []todo.TaskID{1, 3}},
		{"DateOnOrBeforeEarlier", date(todo.OpOnOrBefore, 14), []todo.TaskID{3}},
		{"DateOnOrAfter", date(todo.OpOnOrAfter, 15), []todo.TaskID{1}},
		{"DateEmpty", op(homeDue, todo.OpEmpty), []todo.TaskID{2}},
		{"DateNotEmpty", op(homeDue, todo.OpNotEmpty), []todo.TaskID{1, 3}},

		// Select, by label across sources: Home's "Low" and Work's "LOW".
		{"SelectAnyOf", labels(homePri, todo.OpAnyOf, "low"), []todo.TaskID{3, 4}},
		{"SelectAnyOfTwo", labels(workPri, todo.OpAnyOf, "High", "Low"), []todo.TaskID{1, 3, 4}},
		{"SelectAnyOfUnknown", labels(homePri, todo.OpAnyOf, "Urgent"), nil},
		{"SelectNoneOf", labels(homePri, todo.OpNoneOf, "Low"), []todo.TaskID{1, 2, 5}},
		{"SelectEmpty", op(homePri, todo.OpEmpty), []todo.TaskID{2, 5}},
		{"SelectNotEmpty", op(homePri, todo.OpNotEmpty), []todo.TaskID{1, 3, 4}},

		// Multi-select: only Home has Tags.
		{"MultiAnyOf", labels(homeTags, todo.OpAnyOf, "B", "c"), []todo.TaskID{1, 3}},
		{"MultiAllOf", labels(homeTags, todo.OpAllOf, "a", "B"), []todo.TaskID{1}},
		{"MultiAllOfMore", labels(homeTags, todo.OpAllOf, "a", "c"), nil},
		{"MultiNoneOf", labels(homeTags, todo.OpNoneOf, "a"), []todo.TaskID{2, 3}},
		{"MultiEmpty", op(homeTags, todo.OpEmpty), []todo.TaskID{2}},
		{"MultiNotEmpty", op(homeTags, todo.OpNotEmpty), []todo.TaskID{1, 3}},

		// A column the view doesn't have matches nothing.
		{"UnknownColumn", op(99, todo.OpEmpty), nil},
		{"UnknownColumnNegative", text(99, todo.OpIsNot, "x"), nil},
	}
	fx := newFilterFixture()
	sources := []todo.CollectionID{home, work}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := todo.View{Sources: sources, Filter: todo.Filter{Conditions: []todo.Condition{tt.cond}}}
			if err := v.Filter.Check(align(sources, fx.columns)); err != nil {
				t.Fatalf("Check: %v", err)
			}
			r := computeView(v, fx.columns, fx.tasks, time.Time{}, time.Monday)
			if got := ids(r.Tasks); !slices.Equal(got, tt.want) {
				t.Errorf("tasks = %v, want %v", got, tt.want)
			}
			if r.Hidden != len(fx.tasks)-len(tt.want) {
				t.Errorf("Hidden = %d, want %d", r.Hidden, len(fx.tasks)-len(tt.want))
			}
		})
	}
}

func TestFilterJoins(t *testing.T) {
	notDone := todo.Condition{Column: todo.DoneColumnID, Op: todo.OpUnchecked}
	milk := todo.Condition{Column: homeNotes, Op: todo.OpContains, Text: "milk"}
	estSmall := todo.Condition{Column: homeEst, Op: todo.OpLt, Number: 4}
	tests := []struct {
		name   string
		filter todo.Filter
		want   []todo.TaskID
	}{
		{"None", todo.Filter{}, []todo.TaskID{1, 2, 3, 4, 5}},
		{"AndByDefault", todo.Filter{Conditions: []todo.Condition{notDone, milk}}, []todo.TaskID{3, 4}},
		{"And", todo.Filter{Join: todo.And, Conditions: []todo.Condition{notDone, milk}}, []todo.TaskID{3, 4}},
		{"Or", todo.Filter{Join: todo.Or, Conditions: []todo.Condition{milk, estSmall}}, []todo.TaskID{1, 3, 4}},
		{
			// done OR (milk AND est < 4): a nested group.
			"NestedGroup",
			todo.Filter{Join: todo.Or, Conditions: []todo.Condition{
				{Column: todo.DoneColumnID, Op: todo.OpChecked},
				{Group: &todo.Filter{Conditions: []todo.Condition{milk, {Column: homeEst, Op: todo.OpGt, Number: 4}}}},
			}},
			[]todo.TaskID{2, 3, 5},
		},
		{"EmptyGroupMatchesAll", todo.Filter{Join: todo.Or, Conditions: []todo.Condition{{Group: &todo.Filter{Join: todo.Or}}}}, []todo.TaskID{1, 2, 3, 4, 5}},
	}
	fx := newFilterFixture()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := todo.View{Sources: []todo.CollectionID{home, work}, Filter: tt.filter}
			r := computeView(v, fx.columns, fx.tasks, time.Time{}, time.Monday)
			if got := ids(r.Tasks); !slices.Equal(got, tt.want) {
				t.Errorf("tasks = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestFilterMemberOutsideSources checks that a reference to a member
// outside the view's sources matches nothing.
func TestFilterMemberOutsideSources(t *testing.T) {
	fx := newFilterFixture()
	// Only Work is a source: homeNotes resolves to nothing.
	v := todo.View{Sources: []todo.CollectionID{work}, Filter: todo.Filter{Conditions: []todo.Condition{{Column: homeNotes, Op: todo.OpEmpty}}}}
	r := computeView(v, fx.columns, fx.tasks[3:], time.Time{}, time.Monday)
	if len(r.Tasks) != 0 || r.Hidden != 2 {
		t.Errorf("tasks = %v, hidden %d; want none, 2 hidden", ids(r.Tasks), r.Hidden)
	}
	// Through Work's own member it resolves.
	v.Filter.Conditions[0].Column = workNotes
	r = computeView(v, fx.columns, fx.tasks[3:], time.Time{}, time.Monday)
	if got := ids(r.Tasks); !slices.Equal(got, []todo.TaskID{5}) {
		t.Errorf("tasks = %v, want [5]", got)
	}
}

func TestFilterCheck(t *testing.T) {
	fx := newFilterFixture()
	columns := align([]todo.CollectionID{home, work}, fx.columns)
	day := todo.DateOperand{Day: todo.NewDate(2026, 12, 15)}
	tests := []struct {
		name string
		cond todo.Condition
		ok   bool
	}{
		{"TextOp", todo.Condition{Column: todo.TitleColumnID, Op: todo.OpContains, Text: "x"}, true},
		{"NumberOpOnText", todo.Condition{Column: todo.TitleColumnID, Op: todo.OpLt}, false},
		{"EmptyOnCheckbox", todo.Condition{Column: todo.DoneColumnID, Op: todo.OpEmpty}, false},
		{"Date", todo.Condition{Column: homeDue, Op: todo.OpBefore, Date: day}, true},
		{"DateMissing", todo.Condition{Column: homeDue, Op: todo.OpBefore}, false},
		{"DateWithTime", todo.Condition{Column: homeDue, Op: todo.OpIs, Date: todo.DateOperand{Day: todo.NewDateTime(2026, 12, 15, 9, 0)}}, false},
		{"WithinFixedDay", todo.Condition{Column: homeDue, Op: todo.OpWithin, Date: day}, false},
		{"WithinRange", todo.Condition{Column: homeDue, Op: todo.OpWithin, Date: todo.DateOperand{Relative: todo.RelWeek}}, true},
		{"IsRange", todo.Condition{Column: homeDue, Op: todo.OpIs, Date: todo.DateOperand{Relative: todo.RelMonth, Offset: -1}}, false},
		{"WithinRelativeDay", todo.Condition{Column: homeDue, Op: todo.OpWithin, Date: todo.DateOperand{Relative: todo.RelDay}}, false},
		{"RelativeDay", todo.Condition{Column: homeDue, Op: todo.OpBefore, Date: todo.DateOperand{Relative: todo.RelDay, Offset: -30}}, true},
		{"RelativeAndFixed", todo.Condition{Column: homeDue, Op: todo.OpIs, Date: todo.DateOperand{Day: todo.NewDate(2026, 12, 15), Relative: todo.RelDay}}, false},
		{"FixedWithOffset", todo.Condition{Column: homeDue, Op: todo.OpIs, Date: todo.DateOperand{Day: todo.NewDate(2026, 12, 15), Offset: 1}}, false},
		{"UnknownRelative", todo.Condition{Column: homeDue, Op: todo.OpIs, Date: todo.DateOperand{Relative: "fortnight"}}, false},
		{"TwoWeeksAgo", todo.Condition{Column: homeDue, Op: todo.OpWithin, Date: todo.DateOperand{Relative: todo.RelWeek, Offset: -2}}, false},
		{"PastZeroDays", todo.Condition{Column: homeDue, Op: todo.OpWithin, Date: todo.DateOperand{Relative: todo.RelPastDays}}, false},
		{"NextHugeDays", todo.Condition{Column: homeDue, Op: todo.OpWithin, Date: todo.DateOperand{Relative: todo.RelNextDays, Offset: 1 << 40}}, false},
		{"DateEmptyNeedsNoOperand", todo.Condition{Column: homeDue, Op: todo.OpEmpty}, true},
		{"LabelsMissing", todo.Condition{Column: homePri, Op: todo.OpAnyOf}, false},
		{"AllOfOnSelect", todo.Condition{Column: homePri, Op: todo.OpAllOf, Labels: []string{"High"}}, false},
		{"AllOfOnMulti", todo.Condition{Column: homeTags, Op: todo.OpAllOf, Labels: []string{"a"}}, true},
		{"UnresolvedKnownOp", todo.Condition{Column: 99, Op: todo.OpLt}, true},
		{"UnresolvedUnknownOp", todo.Condition{Column: 99, Op: "near"}, false},
		{"BadNestedGroup", todo.Condition{Group: &todo.Filter{Conditions: []todo.Condition{{Column: homeEst, Op: todo.OpContains}}}}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := todo.Filter{Conditions: []todo.Condition{tt.cond}}.Check(columns)
			if (err == nil) != tt.ok {
				t.Errorf("Check = %v, want ok %v", err, tt.ok)
			}
		})
	}
	if err := (todo.Filter{Join: "xor"}).Check(columns); err == nil {
		t.Error("Check accepted join xor")
	}
}

func TestFoldCase(t *testing.T) {
	for _, s := range [][2]string{{"Milk", "mILK"}, {"Straße", "STRAẞE"}, {"Σίσυφος", "ΣΊΣΥΦΟΣ"}, {"K", "K"}} {
		if foldCase(s[0]) != foldCase(s[1]) {
			t.Errorf("foldCase(%q) = %q, foldCase(%q) = %q; want equal", s[0], foldCase(s[0]), s[1], foldCase(s[1]))
		}
	}
}

func ids(tasks []todo.Task) []todo.TaskID {
	var out []todo.TaskID
	for _, t := range tasks {
		out = append(out, t.ID)
	}
	return out
}
