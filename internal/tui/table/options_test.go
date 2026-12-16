package table

import (
	"reflect"
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
)

func TestSpreadOptions(t *testing.T) {
	opt := func(id todo.OptionID, label string) todo.Option { return todo.Option{ID: id, Label: label} }
	old := []todo.Option{opt(1, "Low"), opt(2, "Med"), opt(3, "High")}
	// other has the same labels under other IDs and case, plus Urgent.
	other := []todo.Option{opt(5, "low"), opt(6, "Urgent"), opt(7, "high"), opt(8, "Med")}

	tests := []struct {
		name string
		new  []todo.Option
		want []todo.Option
	}{
		{"Unchanged", old, []todo.Option{opt(5, "low"), opt(6, "Urgent"), opt(8, "Med"), opt(7, "high")}},
		{"Rename", []todo.Option{opt(1, "Minor"), opt(2, "Med"), opt(3, "High")},
			[]todo.Option{opt(5, "Minor"), opt(6, "Urgent"), opt(8, "Med"), opt(7, "high")}},
		{"Delete", []todo.Option{opt(1, "Low"), opt(3, "High")},
			[]todo.Option{opt(5, "low"), opt(6, "Urgent"), opt(7, "high")}},
		{"Add", []todo.Option{opt(1, "Low"), opt(2, "Med"), opt(3, "High"), opt(0, "Top")},
			[]todo.Option{opt(5, "low"), opt(6, "Urgent"), opt(8, "Med"), opt(7, "high"), opt(0, "Top")}},
		{"AddExisting", []todo.Option{opt(1, "Low"), opt(2, "Med"), opt(3, "High"), opt(0, "urgent")},
			[]todo.Option{opt(5, "low"), opt(8, "Med"), opt(7, "high"), opt(6, "Urgent")}},
		{"Move", []todo.Option{opt(3, "High"), opt(1, "Low"), opt(2, "Med")},
			[]todo.Option{opt(7, "high"), opt(5, "low"), opt(6, "Urgent"), opt(8, "Med")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := spreadOptions(old, tt.new, other); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("spreadOptions = %+v, want %+v", got, tt.want)
			}
		})
	}
}
