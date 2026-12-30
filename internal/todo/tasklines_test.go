package todo_test

import (
	"reflect"
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
)

func TestTaskLines(t *testing.T) {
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
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := todo.TaskLines(tt.text); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("TaskLines(%q) = %+v, want %+v", tt.text, got, tt.want)
			}
		})
	}
}
