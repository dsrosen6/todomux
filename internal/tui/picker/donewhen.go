package picker

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
)

// DoneWhen returns the list of what can mark tasks done in a collection
// with the given columns: None, its Checkbox columns, and for each Status
// column its categories, then its statuses; the cursor on cur. chosen is
// called with the choice, cur itself included.
func DoneWhen(cols []todo.Column, cur todo.Check, chosen func(todo.Check) tea.Cmd) *Picker {
	checks := []todo.Check{{}}
	names := []string{"None"}
	add := func(c todo.Check, col todo.Column) {
		checks = append(checks, c)
		names = append(names, CheckName(c, col))
	}
	for _, c := range cols {
		switch c.Type {
		case todo.TypeCheckbox:
			add(todo.Check{Column: c.ID}, c)
		case todo.TypeStatus:
			for _, k := range c.Categories {
				add(todo.Check{Column: c.ID, Category: k.ID}, c)
			}
			for _, s := range c.Statuses() {
				add(todo.Check{Column: c.ID, Status: s.ID}, c)
			}
		}
	}
	return &Picker{Title: "Done when", Choices: names, Searched: true, Always: 1, Cursor: max(0, slices.Index(checks, cur)),
		Chosen: func(i int) tea.Cmd { return chosen(checks[i]) }}
}

// CheckName describes check c with column col, as in "Done" (a
// Checkbox), "Status is Done" or "Status is in Complete".
func CheckName(c todo.Check, col todo.Column) string {
	switch {
	case c.Status != 0:
		return col.Name + " is " + c.Label(col)
	case c.Category != 0:
		return col.Name + " is in " + c.Label(col)
	}
	return col.Name
}
