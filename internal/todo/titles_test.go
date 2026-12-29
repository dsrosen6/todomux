package todo_test

import (
	"reflect"
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
)

func TestTitleLines(t *testing.T) {
	open := func(titles ...string) []todo.TitleLine {
		var lines []todo.TitleLine
		for _, s := range titles {
			lines = append(lines, todo.TitleLine{Title: s})
		}
		return lines
	}
	for _, tc := range []struct {
		name, text string
		want       []todo.TitleLine
	}{
		{"nothing", "", nil},
		{"only blank lines", "\n \t\r\n\n", nil},
		{"one line", "Milk", open("Milk")},
		{"line breaks of every system", "Milk\r\nEggs\rBread\nJam", open("Milk", "Eggs", "Bread", "Jam")},
		{"blank lines and one at the end", "\nMilk\n\n \t \nEggs\n", open("Milk", "Eggs")},
		{"marks", "- Milk\n* Eggs\n1. Bread\n12. Jam\n- [ ] Tea", open("Milk", "Eggs", "Bread", "Jam", "Tea")},
		{"indented marks", "  - Milk\n\t* Eggs\n\u00a0 3.\u00a0Bread\n    - [ ]  Tea ", open("Milk", "Eggs", "Bread", "Tea")},
		{"ticked", "- [x] Milk\n  - [X] Eggs\n* [x] Bread\n1. [ ] Jam", []todo.TitleLine{
			{Title: "Milk", Done: true}, {Title: "Eggs", Done: true}, {Title: "Bread", Done: true}, {Title: "Jam"},
		}},
		{"only a mark", "-\n- \n*\n1.\n- [ ]\n- [x] \nMilk", open("Milk")},
		{"control characters", "Eggs\n\a\n- \x1b[0m\n\x1b[31m- Red\x1b[0m wine\a\nMilk", open("Eggs", "Red wine", "Milk")},
		{"several control characters in a row", "Milk\t\t2%\n- Eggs\a\x1b[0m\t\a10\nRye  bread", open("Milk 2%", "Eggs 10", "Rye  bread")},
		{"one mark is taken off", "- - Milk\n- 1. Eggs", open("- Milk", "1. Eggs")},
		{"no marks", "-5 degrees\n1.5 litres of milk\n*Eggs*\n[x] Bread\n- [x](http://x.test)\n- []\n-- Jam\n2) Tea",
			open("-5 degrees", "1.5 litres of milk", "*Eggs*", "[x] Bread", "[x](http://x.test)", "[]", "-- Jam", "2) Tea")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := todo.TitleLines(tc.text); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("TitleLines(%q) = %+v, want %+v", tc.text, got, tc.want)
			}
		})
	}
}
