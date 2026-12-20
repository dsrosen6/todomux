package todotest

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/dsrosen6/todomux/internal/todo"
)

// values is shorthand for a task's custom values.
type values = map[todo.ColumnID]todo.Value

func testDates(t *testing.T, newService func(t *testing.T) todo.Service) {
	// setup returns a service holding Work with a Date column Due (no
	// time) and a Date column Meeting (with time), and a Table view.
	setup := func(t *testing.T) (svc todo.Service, c todo.Collection, v todo.View, due, meeting todo.Column) {
		t.Helper()
		svc = newService(t)
		c = mustCreateCollection(t, svc, "Work")
		due = mustAddColumn(t, svc, c.ID, "Due", todo.TypeDate)
		meeting = mustAddColumnWith(t, svc, todo.Column{CollectionID: c.ID, Name: "Meeting", Type: todo.TypeDate, HasTime: true})
		v = mustSaveView(t, svc, todo.View{Name: "Work", Type: todo.ViewTable, Collection: c.ID})
		return svc, c, v, due, meeting
	}

	t.Run("AddWithTime", func(t *testing.T) {
		_, c, _, due, meeting := setup(t)
		if due.HasTime {
			t.Errorf("Due has time; a Date column has no time unless asked")
		}
		want := todo.Column{ID: meeting.ID, CollectionID: c.ID, Name: "Meeting", Type: todo.TypeDate, HasTime: true}
		if !reflect.DeepEqual(meeting, want) {
			t.Errorf("AddColumn = %+v, want %+v", meeting, want)
		}
	})

	t.Run("RoundTrip", func(t *testing.T) {
		tests := []struct {
			name string
			set  func(due, meeting todo.ColumnID) values
		}{
			{"DateOnly", func(due, _ todo.ColumnID) values {
				return values{due: todo.NewDate(2026, time.December, 15)}
			}},
			{"WithTime", func(_, meeting todo.ColumnID) values {
				return values{meeting: todo.NewDateTime(2026, time.December, 15, 14, 30)}
			}},
			{"DateOnlyInTimedColumn", func(_, meeting todo.ColumnID) values {
				return values{meeting: todo.NewDate(2026, time.December, 15)}
			}},
			{"Midnight", func(_, meeting todo.ColumnID) values {
				return values{meeting: todo.NewDateTime(2027, time.January, 1, 0, 0)}
			}},
			{"Both", func(due, meeting todo.ColumnID) values {
				return values{due: todo.NewDate(1999, time.February, 28), meeting: todo.NewDateTime(9999, time.December, 31, 23, 59)}
			}},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				svc, c, v, due, meeting := setup(t)
				vals := tt.set(due.ID, meeting.ID)
				created := mustCreateTaskWith(t, svc, todo.Task{CollectionID: c.ID, Title: "Report", Values: vals})
				if !reflect.DeepEqual(created.Values, vals) {
					t.Errorf("CreateTask values = %v, want %v", created.Values, vals)
				}
				other := mustCreateTask(t, svc, c.ID, "Review")
				updated, err := svc.UpdateTask(t.Context(), other.ID, todo.TaskPatch{Set: vals}, todo.QueryOptions{})
				if err != nil {
					t.Fatalf("UpdateTask: %v", err)
				}
				if !reflect.DeepEqual(updated.Values, vals) {
					t.Errorf("UpdateTask values = %v, want %v", updated.Values, vals)
				}
				if got, want := mustQueryTasks(t, svc, v.ID), []todo.Task{created, updated}; !reflect.DeepEqual(got, want) {
					t.Errorf("QueryView tasks = %+v, want %+v", got, want)
				}
			})
		}
	})

	t.Run("StoredAsFloatingWallClockToTheMinute", func(t *testing.T) {
		svc, c, v, due, meeting := setup(t)
		tokyo := time.FixedZone("JST", 9*60*60)
		task := mustCreateTaskWith(t, svc, todo.Task{CollectionID: c.ID, Title: "Report", Values: values{
			// The wall clock is kept, whatever the zone; seconds go.
			meeting.ID: todo.Date{Time: time.Date(2026, time.December, 15, 8, 30, 45, 999, tokyo), HasTime: true},
			// A date-only value keeps only its date.
			due.ID: todo.Date{Time: time.Date(2026, time.December, 15, 23, 59, 0, 0, tokyo)},
		}})
		want := values{
			meeting.ID: todo.NewDateTime(2026, time.December, 15, 8, 30),
			due.ID:     todo.NewDate(2026, time.December, 15),
		}
		if !reflect.DeepEqual(task.Values, want) {
			t.Errorf("CreateTask values = %v, want %v", task.Values, want)
		}
		if got := mustQueryTasks(t, svc, v.ID); !reflect.DeepEqual(got[0].Values, want) {
			t.Errorf("QueryView values = %v, want %v", got[0].Values, want)
		}
	})

	t.Run("EmptyDateIsNotStored", func(t *testing.T) {
		svc, c, _, due, _ := setup(t)
		task := mustCreateTaskWith(t, svc, todo.Task{CollectionID: c.ID, Title: "Report", Values: values{due.ID: todo.NewDate(2026, time.December, 15)}})
		got, err := svc.UpdateTask(t.Context(), task.ID, todo.TaskPatch{Set: values{due.ID: todo.Date{}}}, todo.QueryOptions{})
		if err != nil {
			t.Fatalf("UpdateTask: %v", err)
		}
		if got.Values != nil {
			t.Errorf("after setting the zero Date, values = %v, want none", got.Values)
		}
	})

	t.Run("RejectsTimeInDateOnlyColumn", func(t *testing.T) {
		svc, c, _, due, _ := setup(t)
		_, err := svc.CreateTask(t.Context(), todo.Task{CollectionID: c.ID, Title: "Report", Values: values{due.ID: todo.NewDateTime(2026, time.December, 15, 14, 30)}}, todo.QueryOptions{})
		if !errors.Is(err, todo.ErrInvalid) {
			t.Errorf("CreateTask with a time in a date-only column: error = %v, want ErrInvalid", err)
		}
	})

	t.Run("HasTimeOffCutsTimes", func(t *testing.T) {
		svc, c, v, due, meeting := setup(t)
		timed := mustCreateTaskWith(t, svc, todo.Task{CollectionID: c.ID, Title: "Standup", Values: values{
			meeting.ID: todo.NewDateTime(2026, time.December, 15, 9, 15), due.ID: todo.NewDate(2026, time.December, 1),
		}})
		dateOnly := mustCreateTaskWith(t, svc, todo.Task{CollectionID: c.ID, Title: "Offsite", Values: values{meeting.ID: todo.NewDate(2026, time.December, 20)}})
		empty := mustCreateTask(t, svc, c.ID, "Lunch")

		events := svc.Subscribe(t.Context())
		meeting.HasTime = false
		got, err := svc.UpdateColumn(t.Context(), meeting)
		if err != nil {
			t.Fatalf("UpdateColumn: %v", err)
		}
		if got.HasTime {
			t.Errorf("UpdateColumn = %+v, want HasTime off", got)
		}
		wantEvent(t, events, todo.Event{Kind: todo.ColumnUpdated, CollectionID: c.ID})
		wantEvent(t, events, todo.Event{Kind: todo.TaskUpdated, CollectionID: c.ID, TaskIDs: []todo.TaskID{timed.ID}})

		timed.Values[meeting.ID] = todo.NewDate(2026, time.December, 15)
		if tasks := mustQueryTasks(t, svc, v.ID); !reflect.DeepEqual(tasks, []todo.Task{timed, dateOnly, empty}) {
			t.Errorf("after turning has-time off, tasks = %+v, want %+v", tasks, []todo.Task{timed, dateOnly, empty})
		}

		// Turning it back on leaves the dates date-only.
		meeting.HasTime = true
		if _, err := svc.UpdateColumn(t.Context(), meeting); err != nil {
			t.Fatalf("UpdateColumn: %v", err)
		}
		wantEvent(t, events, todo.Event{Kind: todo.ColumnUpdated, CollectionID: c.ID})
		if tasks := mustQueryTasks(t, svc, v.ID); !reflect.DeepEqual(tasks, []todo.Task{timed, dateOnly, empty}) {
			t.Errorf("after turning has-time on, tasks = %+v, want %+v", tasks, []todo.Task{timed, dateOnly, empty})
		}
		// Now times can be set again.
		if _, err := svc.UpdateTask(t.Context(), empty.ID, todo.TaskPatch{Set: values{meeting.ID: todo.NewDateTime(2026, time.December, 16, 12, 0)}}, todo.QueryOptions{}); err != nil {
			t.Errorf("setting a time after turning has-time on: %v", err)
		}
	})
}

func testOptions(t *testing.T, newService func(t *testing.T) todo.Service) {
	// setup returns a service holding Work with a Select column Priority
	// (Low, Med, High) and a Multi-select column Tags (home, work, urgent),
	// and a Table view.
	setup := func(t *testing.T) (svc todo.Service, c todo.Collection, v todo.View, prio, tags todo.Column) {
		t.Helper()
		svc = newService(t)
		c = mustCreateBare(t, svc, "Work")
		prio = mustAddColumnWith(t, svc, todo.Column{CollectionID: c.ID, Name: "Priority", Type: todo.TypeSelect, Options: labels("Low", "Med", "High")})
		tags = mustAddColumnWith(t, svc, todo.Column{CollectionID: c.ID, Name: "Tags", Type: todo.TypeMultiSelect, Options: labels("home", "work", "urgent")})
		v = mustSaveView(t, svc, todo.View{Name: "Work", Type: todo.ViewTable, Collection: c.ID})
		return svc, c, v, prio, tags
	}

	t.Run("AddAssignsIDs", func(t *testing.T) {
		svc := newService(t)
		c := mustCreateCollection(t, svc, "Work")
		got := mustAddColumnWith(t, svc, todo.Column{CollectionID: c.ID, Name: "Priority", Type: todo.TypeSelect, Options: []todo.Option{
			{ID: 7, Label: " Low "}, {ID: 7, Label: "Med"}, {Label: "High"},
		}})
		want := []todo.Option{{ID: 1, Label: "Low", Color: todo.ColorBlue}, {ID: 2, Label: "Med", Color: todo.ColorGreen}, {ID: 3, Label: "High", Color: todo.ColorOrange}}
		if !reflect.DeepEqual(got.Options, want) {
			t.Errorf("AddColumn options = %+v, want %+v (given IDs ignored, labels trimmed)", got.Options, want)
		}
		// A column with no options is fine; options come later.
		mustAddColumnWith(t, svc, todo.Column{CollectionID: c.ID, Name: "Tags", Type: todo.TypeMultiSelect})
	})

	t.Run("AddRejects", func(t *testing.T) {
		tests := []struct {
			name string
			opts []todo.Option
		}{
			{"EmptyLabel", labels("Low", "  ")},
			{"DuplicateLabel", labels("Low", " LOW")},
		}
		for _, tt := range tests {
			for _, typ := range []todo.ColumnType{todo.TypeSelect, todo.TypeMultiSelect} {
				t.Run(tt.name+"/"+string(typ), func(t *testing.T) {
					svc := newService(t)
					c := mustCreateCollection(t, svc, "Work")
					col := todo.Column{CollectionID: c.ID, Name: "Priority", Type: typ, Options: tt.opts}
					if _, err := svc.AddColumn(t.Context(), col); !errors.Is(err, todo.ErrInvalid) {
						t.Errorf("AddColumn(%+v) error = %v, want ErrInvalid", col, err)
					}
				})
			}
		}
	})

	t.Run("EditOptions", func(t *testing.T) {
		svc, _, v, prio, _ := setup(t)
		low, med, high := prio.Options[0], prio.Options[1], prio.Options[2]
		// Rename Med, move High first, add Urgent.
		prio.Options = []todo.Option{high, low, {ID: med.ID, Label: " Medium "}, {Label: "Urgent"}}
		got, err := svc.UpdateColumn(t.Context(), prio)
		if err != nil {
			t.Fatalf("UpdateColumn: %v", err)
		}
		want := []todo.Option{high, low, {ID: med.ID, Label: "Medium", Color: todo.ColorGreen}, {ID: 4, Label: "Urgent", Color: todo.ColorPurple}}
		if !reflect.DeepEqual(got.Options, want) {
			t.Errorf("UpdateColumn options = %+v, want %+v", got.Options, want)
		}
		if cols := mustQuery(t, svc, v.ID).Columns; !reflect.DeepEqual(cols[0].Column.Options, want) {
			t.Errorf("QueryView options = %+v, want %+v", cols[0].Column.Options, want)
		}
		// A change of case only is a rename.
		got.Options[0].Label = "HIGH"
		if again, err := svc.UpdateColumn(t.Context(), got); err != nil || again.Options[0].Label != "HIGH" {
			t.Errorf("UpdateColumn renaming by case = %+v, %v", again.Options, err)
		}
	})

	t.Run("EditRejects", func(t *testing.T) {
		tests := []struct {
			name   string
			change func(opts []todo.Option) []todo.Option
		}{
			{"EmptyLabel", func(o []todo.Option) []todo.Option { o[1].Label = ""; return o }},
			{"TakenLabel", func(o []todo.Option) []todo.Option { o[1].Label = "low"; return o }},
			{"NewTakenLabel", func(o []todo.Option) []todo.Option { return append(o, todo.Option{Label: "HIGH"}) }},
			{"UnknownID", func(o []todo.Option) []todo.Option { return append(o, todo.Option{ID: 99, Label: "Later"}) }},
			{"RepeatedID", func(o []todo.Option) []todo.Option {
				return append(o, todo.Option{ID: o[0].ID, Label: "Lowest"})
			}},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				svc, _, v, prio, _ := setup(t)
				changed := prio
				changed.Options = tt.change(append([]todo.Option(nil), prio.Options...))
				if _, err := svc.UpdateColumn(t.Context(), changed); !errors.Is(err, todo.ErrInvalid) {
					t.Errorf("UpdateColumn(%+v) error = %v, want ErrInvalid", changed.Options, err)
				}
				if cols := mustQuery(t, svc, v.ID).Columns; !reflect.DeepEqual(cols[0].Column, prio) {
					t.Errorf("after a rejected UpdateColumn, column = %+v, want %+v", cols[0].Column, prio)
				}
			})
		}
	})

	t.Run("RoundTrip", func(t *testing.T) {
		svc, c, v, prio, tags := setup(t)
		vals := values{prio.ID: todo.Select(prio.Options[2].ID), tags.ID: todo.MultiSelect{tags.Options[0].ID, tags.Options[2].ID}}
		created := mustCreateTaskWith(t, svc, todo.Task{CollectionID: c.ID, Title: "Report", Values: vals})
		if !reflect.DeepEqual(created.Values, vals) {
			t.Errorf("CreateTask values = %v, want %v", created.Values, vals)
		}
		other := mustCreateTask(t, svc, c.ID, "Review")
		updated, err := svc.UpdateTask(t.Context(), other.ID, todo.TaskPatch{Set: vals}, todo.QueryOptions{})
		if err != nil {
			t.Fatalf("UpdateTask: %v", err)
		}
		if !reflect.DeepEqual(updated.Values, vals) {
			t.Errorf("UpdateTask values = %v, want %v", updated.Values, vals)
		}
		if got, want := mustQueryTasks(t, svc, v.ID), []todo.Task{created, updated}; !reflect.DeepEqual(got, want) {
			t.Errorf("QueryView tasks = %+v, want %+v", got, want)
		}
	})

	t.Run("MultiSelectInOptionOrder", func(t *testing.T) {
		svc, c, _, _, tags := setup(t)
		home, urgent := tags.Options[0].ID, tags.Options[2].ID
		task := mustCreateTaskWith(t, svc, todo.Task{CollectionID: c.ID, Title: "Report", Values: values{tags.ID: todo.MultiSelect{urgent, home, urgent}}})
		if want := (todo.MultiSelect{home, urgent}); !reflect.DeepEqual(task.Values[tags.ID], want) {
			t.Errorf("stored %v, want %v: no duplicates, in option order", task.Values[tags.ID], want)
		}
	})

	t.Run("EmptyValuesAreNotStored", func(t *testing.T) {
		svc, c, _, prio, tags := setup(t)
		task := mustCreateTaskWith(t, svc, todo.Task{CollectionID: c.ID, Title: "Report", Values: values{prio.ID: todo.Select(0), tags.ID: todo.MultiSelect{}}})
		if task.Values != nil {
			t.Errorf("CreateTask with empty Select and Multi-select = %v, want no values", task.Values)
		}
	})

	t.Run("RejectsUnknownOption", func(t *testing.T) {
		tests := []struct {
			name string
			set  func(prio, tags todo.Column) values
		}{
			{"Select", func(prio, _ todo.Column) values { return values{prio.ID: todo.Select(99)} }},
			{"MultiSelect", func(_, tags todo.Column) values {
				return values{tags.ID: todo.MultiSelect{tags.Options[0].ID, 99}}
			}},
			{"WrongType", func(prio, _ todo.Column) values { return values{prio.ID: todo.MultiSelect{prio.Options[0].ID}} }},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				svc, c, _, prio, tags := setup(t)
				if _, err := svc.CreateTask(t.Context(), todo.Task{CollectionID: c.ID, Title: "Report", Values: tt.set(prio, tags)}, todo.QueryOptions{}); !errors.Is(err, todo.ErrInvalid) {
					t.Errorf("CreateTask error = %v, want ErrInvalid", err)
				}
			})
		}
	})

	t.Run("DeleteOptionRemovesValues", func(t *testing.T) {
		svc, c, v, prio, tags := setup(t)
		low, med, high := prio.Options[0].ID, prio.Options[1].ID, prio.Options[2].ID
		home, work, urgent := tags.Options[0].ID, tags.Options[1].ID, tags.Options[2].ID
		a := mustCreateTaskWith(t, svc, todo.Task{CollectionID: c.ID, Title: "A", Values: values{prio.ID: todo.Select(med), tags.ID: todo.MultiSelect{home, work}}})
		b := mustCreateTaskWith(t, svc, todo.Task{CollectionID: c.ID, Title: "B", Values: values{prio.ID: todo.Select(low), tags.ID: todo.MultiSelect{urgent}}})
		d := mustCreateTaskWith(t, svc, todo.Task{CollectionID: c.ID, Title: "C", Values: values{prio.ID: todo.Select(high), tags.ID: todo.MultiSelect{work}}})

		events := svc.Subscribe(t.Context())
		// Delete Med from Priority.
		prio.Options = []todo.Option{prio.Options[0], prio.Options[2]}
		if _, err := svc.UpdateColumn(t.Context(), prio); err != nil {
			t.Fatalf("UpdateColumn: %v", err)
		}
		wantEvent(t, events, todo.Event{Kind: todo.ColumnUpdated, CollectionID: c.ID})
		wantEvent(t, events, todo.Event{Kind: todo.TaskUpdated, CollectionID: c.ID, TaskIDs: []todo.TaskID{a.ID}})

		// Delete work from Tags.
		tags.Options = []todo.Option{tags.Options[0], tags.Options[2]}
		if _, err := svc.UpdateColumn(t.Context(), tags); err != nil {
			t.Fatalf("UpdateColumn: %v", err)
		}
		wantEvent(t, events, todo.Event{Kind: todo.ColumnUpdated, CollectionID: c.ID})
		wantEvent(t, events, todo.Event{Kind: todo.TaskUpdated, CollectionID: c.ID, TaskIDs: []todo.TaskID{a.ID}})
		wantEvent(t, events, todo.Event{Kind: todo.TaskUpdated, CollectionID: c.ID, TaskIDs: []todo.TaskID{d.ID}})

		a.Values = values{tags.ID: todo.MultiSelect{home}}
		d.Values = values{prio.ID: todo.Select(high)}
		if got, want := mustQueryTasks(t, svc, v.ID), []todo.Task{a, b, d}; !reflect.DeepEqual(got, want) {
			t.Errorf("after deleting options, tasks = %+v, want %+v", got, want)
		}
		if _, err := svc.UpdateTask(t.Context(), b.ID, todo.TaskPatch{Set: values{prio.ID: todo.Select(med)}}, todo.QueryOptions{}); !errors.Is(err, todo.ErrInvalid) {
			t.Errorf("setting a deleted option: error = %v, want ErrInvalid", err)
		}
	})

	t.Run("DeleteOptionLeavesOtherCollections", func(t *testing.T) {
		svc, c, _, prio, _ := setup(t)
		home := mustCreateCollection(t, svc, "Home")
		other := mustAddColumnWith(t, svc, todo.Column{CollectionID: home.ID, Name: "Priority", Type: todo.TypeSelect, Options: labels("Low", "Med", "High")})
		task := mustCreateTaskWith(t, svc, todo.Task{CollectionID: home.ID, Title: "Dishes", Values: values{other.ID: todo.Select(other.Options[1].ID)}})
		mustCreateTaskWith(t, svc, todo.Task{CollectionID: c.ID, Title: "Report", Values: values{prio.ID: todo.Select(prio.Options[1].ID)}})

		prio.Options = prio.Options[:1]
		if _, err := svc.UpdateColumn(t.Context(), prio); err != nil {
			t.Fatalf("UpdateColumn: %v", err)
		}
		v := mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewTable, Collection: home.ID})
		if got := mustQueryTasks(t, svc, v.ID); !reflect.DeepEqual(got, []todo.Task{task}) {
			t.Errorf("Home tasks = %+v, want %+v", got, []todo.Task{task})
		}
	})
}

// labels returns new options with the given labels.
func labels(ls ...string) []todo.Option {
	opts := make([]todo.Option, len(ls))
	for i, l := range ls {
		opts[i] = todo.Option{Label: l}
	}
	return opts
}

func mustAddColumnWith(t *testing.T, svc todo.Service, c todo.Column) todo.Column {
	t.Helper()
	got, err := svc.AddColumn(t.Context(), c)
	if err != nil {
		t.Fatalf("AddColumn(%+v): %v", c, err)
	}
	return got
}
