package todo_test

import (
	"reflect"
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
)

func TestTaskLines(t *testing.T) {
	// open has the lines of a text by their titles, "" for one left out.
	open := func(titles ...string) []todo.TaskLine {
		var lines []todo.TaskLine
		for i, s := range titles {
			if s != "" {
				lines = append(lines, todo.TaskLine{Number: i + 1, Title: s})
			}
		}
		return lines
	}
	for _, tt := range []struct {
		name, text string
		want       []todo.TaskLine
	}{
		{"nothing", "", nil},
		{"blank lines only", "\n  \r\n\t\n", nil},
		{"no last line break", "milk\nbread", []todo.TaskLine{{Number: 1, Title: "milk"}, {Number: 2, Title: "bread"}}},
		{"Windows line breaks", "milk\r\n\r\nbread\r\n", []todo.TaskLine{{Number: 1, Title: "milk"}, {Number: 3, Title: "bread"}}},
		{"old Mac line breaks", "milk\rbread", []todo.TaskLine{{Number: 1, Title: "milk"}, {Number: 2, Title: "bread"}}},
		{"marks", "- a\n* b\n12. c\n- [ ] d\n- [x] e\n- [X] f", []todo.TaskLine{
			{Number: 1, Title: "a"}, {Number: 2, Title: "b"}, {Number: 3, Title: "c"},
			{Number: 4, Title: "d"}, {Number: 5, Title: "e", Done: true}, {Number: 6, Title: "f", Done: true}}},
		{"boxes after other marks", "* [x] a\n1. [ ] b", []todo.TaskLine{{Number: 1, Title: "a", Done: true}, {Number: 2, Title: "b"}}},
		{"indented", "  - a\n\t- [x]  b \n\u00a0*\u00a0c\n   d", []todo.TaskLine{
			{Number: 1, Title: "a"}, {Number: 2, Title: "b", Done: true}, {Number: 3, Title: "c"}, {Number: 4, Title: "d"}}},
		{"marks alone", "-\n- \n*\n1.\n- [ ]\n- [x] \n", nil},
		{"only one mark goes", "- - a\n- 1. b", []todo.TaskLine{{Number: 1, Title: "- a"}, {Number: 2, Title: "1. b"}}},
		{"no marks", "-5 degrees\n1.5 litres\n*bold*\n[x] a\n- [x](link)\na - b\n---", []todo.TaskLine{
			{Number: 1, Title: "-5 degrees"}, {Number: 2, Title: "1.5 litres"}, {Number: 3, Title: "*bold*"}, {Number: 4, Title: "[x] a"},
			{Number: 5, Title: "[x](link)"}, {Number: 6, Title: "a - b"}, {Number: 7, Title: "---"}}},
		{"one line", "Milk", open("Milk")},
		{"line breaks of every system", "Milk\r\nEggs\rBread\nJam", open("Milk", "Eggs", "Bread", "Jam")},
		{"blank lines and one at the end", "\nMilk\n\n \t \nEggs\n", open("", "Milk", "", "", "Eggs")},
		{"every mark", "- Milk\n* Eggs\n1. Bread\n12. Jam\n- [ ] Tea", open("Milk", "Eggs", "Bread", "Jam", "Tea")},
		{"indented marks", "  - Milk\n\t* Eggs\n\u00a0 3.\u00a0Bread\n    - [ ]  Tea ", open("Milk", "Eggs", "Bread", "Tea")},
		{"ticked", "- [x] Milk\n  - [X] Eggs\n* [x] Bread\n1. [ ] Jam", []todo.TaskLine{
			{Number: 1, Title: "Milk", Done: true}, {Number: 2, Title: "Eggs", Done: true}, {Number: 3, Title: "Bread", Done: true}, {Number: 4, Title: "Jam"}}},
		{"marks alone before a title", "-\n- \n*\n1.\n- [ ]\n- [x] \nMilk", open("", "", "", "", "", "", "Milk")},
		{"control characters", "Eggs\n\a\n- \x1b[0m\n\x1b[31m- Red\x1b[0m wine\a\nMilk", open("Eggs", "", "", "Red wine", "Milk")},
		{"several control characters in a row", "Milk\t\t2%\n- Eggs\a\x1b[0m\t\a10\nRye  bread", open("Milk 2%", "Eggs 10", "Rye  bread")},
		{"a line separator after a mark", "- [ ]\u2028Milk", open("Milk")},
		{"only one mark goes, before titles", "- - Milk\n- 1. Eggs", open("- Milk", "1. Eggs")},
		{"what looks like a mark", "-5 degrees\n1.5 litres of milk\n*Eggs*\n[x] Bread\n- [x](http://x.test)\n- []\n-- Jam\n2) Tea",
			open("-5 degrees", "1.5 litres of milk", "*Eggs*", "[x] Bread", "[x](http://x.test)", "[]", "-- Jam", "2) Tea")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := todo.TaskLines(tt.text); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("TaskLines(%q) = %+v, want %+v", tt.text, got, tt.want)
			}
		})
	}
}
