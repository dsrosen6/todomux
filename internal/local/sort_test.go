package local

import (
	"slices"
	"testing"
	"time"

	"github.com/dsrosen6/todomux/internal/todo"
)

func TestComputeSorts(t *testing.T) {
	const home, work = todo.CollectionID(1), todo.CollectionID(2)
	var (
		notes   = todo.Column{ID: 1, CollectionID: home, Name: "Notes", Type: todo.TypeText}
		est     = todo.Column{ID: 2, CollectionID: home, Name: "Est", Type: todo.TypeNumber}
		flag    = todo.Column{ID: 3, CollectionID: home, Name: "Flag", Type: todo.TypeCheckbox}
		due     = todo.Column{ID: 4, CollectionID: home, Name: "Due", Type: todo.TypeDate, HasTime: true}
		prio    = todo.Column{ID: 5, CollectionID: home, Name: "Prio", Type: todo.TypeSelect, Options: []todo.Option{{ID: 1, Label: "Low"}, {ID: 2, Label: "High"}}}
		tags    = todo.Column{ID: 6, CollectionID: home, Name: "Tags", Type: todo.TypeMultiSelect, Options: []todo.Option{{ID: 1, Label: "a"}}}
		workEst = todo.Column{ID: 7, CollectionID: work, Name: "est", Type: todo.TypeNumber}
		// Work's options are in another order, with other IDs: Med sits
		// at position 0 like home's Low, and High at position 1.
		workPrio = todo.Column{ID: 8, CollectionID: work, Name: "prio", Type: todo.TypeSelect, Options: []todo.Option{{ID: 7, Label: "Med"}, {ID: 9, Label: "high"}}}
	)
	columns := []todo.Column{notes, est, flag, due, prio, tags, workEst, workPrio}

	type vals = map[todo.ColumnID]todo.Value
	task := func(id todo.TaskID, coll todo.CollectionID, title string, done bool, values vals) todo.Task {
		return todo.Task{ID: id, CollectionID: coll, Title: title, Done: done, Values: values}
	}
	asc := func(id todo.ColumnID) todo.Sort { return todo.Sort{Column: id} }
	desc := func(id todo.ColumnID) todo.Sort { return todo.Sort{Column: id, Desc: true} }

	tests := []struct {
		name  string
		sorts []todo.Sort
		tasks []todo.Task
		want  []todo.TaskID // in order
	}{
		{
			"NoSortsKeepsCreationOrder", nil,
			[]todo.Task{task(1, home, "b", false, nil), task(2, home, "a", false, nil)},
			[]todo.TaskID{1, 2},
		},
		{
			"TitleIgnoresCase", []todo.Sort{asc(todo.TitleColumnID)},
			[]todo.Task{task(1, home, "banana", false, nil), task(2, home, "Apple", false, nil), task(3, home, "cherry", false, nil), task(4, home, "apple", false, nil)},
			[]todo.TaskID{2, 4, 1, 3}, // Apple and apple tie: creation order
		},
		{
			"TitleDesc", []todo.Sort{desc(todo.TitleColumnID)},
			[]todo.Task{task(1, home, "banana", false, nil), task(2, home, "Apple", false, nil), task(3, home, "cherry", false, nil), task(4, home, "apple", false, nil)},
			[]todo.TaskID{3, 1, 2, 4}, // ties stay in creation order when descending too
		},
		{
			"DoneUncheckedFirst", []todo.Sort{asc(todo.DoneColumnID)},
			[]todo.Task{task(1, home, "x", true, nil), task(2, home, "y", false, nil), task(3, home, "z", true, nil)},
			[]todo.TaskID{2, 1, 3},
		},
		{
			"TextIgnoresCaseEmptyLast", []todo.Sort{asc(notes.ID)},
			[]todo.Task{
				task(1, home, "", false, nil),
				task(2, home, "", false, vals{notes.ID: todo.Text("b")}),
				task(3, home, "", false, vals{notes.ID: todo.Text("A")}),
			},
			[]todo.TaskID{3, 2, 1},
		},
		{
			"NumberNumeric", []todo.Sort{asc(est.ID)},
			[]todo.Task{
				task(1, home, "", false, vals{est.ID: todo.Number(10)}),
				task(2, home, "", false, vals{est.ID: todo.Number(9)}),
				task(3, home, "", false, nil),
				task(4, home, "", false, vals{est.ID: todo.Number(-1.5)}),
			},
			[]todo.TaskID{4, 2, 1, 3},
		},
		{
			"NumberDescEmptyStillLast", []todo.Sort{desc(est.ID)},
			[]todo.Task{
				task(1, home, "", false, nil),
				task(2, home, "", false, vals{est.ID: todo.Number(9)}),
				task(3, home, "", false, nil),
				task(4, home, "", false, vals{est.ID: todo.Number(10)}),
			},
			[]todo.TaskID{4, 2, 1, 3},
		},
		{
			"CheckboxUncheckedFirst", []todo.Sort{asc(flag.ID)},
			[]todo.Task{
				task(1, home, "", false, vals{flag.ID: todo.Checkbox(true)}),
				task(2, home, "", false, nil), // unchecked, not empty
				task(3, work, "", false, nil), // Work has no Flag: last
			},
			[]todo.TaskID{2, 1, 3},
		},
		{
			"CheckboxDesc", []todo.Sort{desc(flag.ID)},
			[]todo.Task{
				task(1, work, "", false, nil),
				task(2, home, "", false, nil),
				task(3, home, "", false, vals{flag.ID: todo.Checkbox(true)}),
			},
			[]todo.TaskID{3, 2, 1},
		},
		{
			"DateAsTextDateOnlyBeforeTimed", []todo.Sort{asc(due.ID)},
			[]todo.Task{
				task(1, home, "", false, vals{due.ID: todo.NewDateTime(2026, 12, 15, 9, 0)}),
				task(2, home, "", false, nil),
				task(3, home, "", false, vals{due.ID: todo.NewDate(2026, 12, 15)}),
				task(4, home, "", false, vals{due.ID: todo.NewDate(2026, 1, 2)}),
			},
			[]todo.TaskID{4, 3, 1, 2},
		},
		{
			"DateDesc", []todo.Sort{desc(due.ID)},
			[]todo.Task{
				task(1, home, "", false, nil),
				task(2, home, "", false, vals{due.ID: todo.NewDate(2026, 1, 2)}),
				task(3, home, "", false, vals{due.ID: todo.NewDateTime(2026, 12, 15, 9, 0)}),
			},
			[]todo.TaskID{3, 2, 1},
		},
		{
			"SelectByOptionPosition", []todo.Sort{asc(prio.ID)},
			[]todo.Task{
				task(1, home, "", false, vals{prio.ID: todo.Select(2)}), // High
				task(2, home, "", false, vals{prio.ID: todo.Select(1)}), // Low
				task(3, home, "", false, nil),
				task(4, home, "", false, vals{prio.ID: todo.Select(99)}), // a deleted option: empty
			},
			[]todo.TaskID{2, 1, 3, 4},
		},
		{
			"SelectAcrossCollectionsPositionThenLabel", []todo.Sort{asc(workPrio.ID)},
			[]todo.Task{
				task(1, home, "", false, vals{prio.ID: todo.Select(2)}),     // High, position 1
				task(2, work, "", false, vals{workPrio.ID: todo.Select(7)}), // Med, position 0
				task(3, home, "", false, vals{prio.ID: todo.Select(1)}),     // Low, position 0
				task(4, work, "", false, vals{workPrio.ID: todo.Select(9)}), // high, position 1: ties with High
			},
			[]todo.TaskID{3, 2, 1, 4},
		},
		{
			"SelectDesc", []todo.Sort{desc(prio.ID)},
			[]todo.Task{
				task(1, home, "", false, nil),
				task(2, home, "", false, vals{prio.ID: todo.Select(1)}),
				task(3, home, "", false, vals{prio.ID: todo.Select(2)}),
			},
			[]todo.TaskID{3, 2, 1},
		},
		{
			"AlignedNumberAcrossSources", []todo.Sort{asc(est.ID)},
			[]todo.Task{
				task(1, work, "", false, vals{workEst.ID: todo.Number(3)}),
				task(2, home, "", false, vals{est.ID: todo.Number(5)}),
				task(3, work, "", false, vals{workEst.ID: todo.Number(1)}),
			},
			[]todo.TaskID{3, 1, 2},
		},
		{
			"MissingColumnLastBothDirections", []todo.Sort{desc(notes.ID)},
			[]todo.Task{
				task(1, work, "", false, nil), // Work has no Notes
				task(2, home, "", false, vals{notes.ID: todo.Text("a")}),
				task(3, home, "", false, nil),
				task(4, home, "", false, vals{notes.ID: todo.Text("b")}),
			},
			[]todo.TaskID{4, 2, 1, 3},
		},
		{
			"MultiKeyTies", []todo.Sort{asc(todo.DoneColumnID), desc(est.ID), asc(todo.TitleColumnID)},
			[]todo.Task{
				task(1, home, "b", false, vals{est.ID: todo.Number(1)}),
				task(2, home, "a", true, vals{est.ID: todo.Number(5)}),
				task(3, home, "c", false, vals{est.ID: todo.Number(5)}),
				task(4, home, "a", false, vals{est.ID: todo.Number(1)}),
				task(5, home, "z", false, nil),
			},
			[]todo.TaskID{3, 4, 1, 5, 2},
		},
		{
			"AllTieCreationOrder", []todo.Sort{asc(est.ID)},
			[]todo.Task{
				task(3, home, "", false, vals{est.ID: todo.Number(1)}),
				task(1, home, "", false, vals{est.ID: todo.Number(1)}),
				task(2, home, "", false, vals{est.ID: todo.Number(1)}),
			},
			[]todo.TaskID{1, 2, 3},
		},
		{
			"MultiSelectAndUnknownColumnsSortNothing", []todo.Sort{asc(tags.ID), asc(99)},
			[]todo.Task{
				task(1, home, "", false, vals{tags.ID: todo.MultiSelect{1}}),
				task(2, home, "", false, nil),
			},
			[]todo.TaskID{1, 2},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := todo.View{Type: todo.ViewTable, Sources: []todo.CollectionID{home, work}, Sorts: tt.sorts}
			got := computeView(v, columns, slices.Clone(tt.tasks), time.Time{}, time.Monday).Tasks
			var ids []todo.TaskID
			for _, task := range got {
				ids = append(ids, task.ID)
			}
			if !slices.Equal(ids, tt.want) {
				t.Errorf("task order = %v, want %v", ids, tt.want)
			}
		})
	}
}
