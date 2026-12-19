package widget

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
)

// ConfirmLoss returns a command that confirms, as [Confirm] does, a change
// taking column col's values from tasks of collection coll. It first
// counts the tasks that would lose something, across the whole collection
// and not only a view's tasks: those with a value in col for which lost
// reports true (every value, when lost is nil). The question is prompt(n);
// when prompt returns "" nothing is asked and yes runs at once. A failed
// read is reported as an [ErrorMsg] and nothing changes.
func ConfirmLoss(env Env, coll todo.CollectionID, col todo.ColumnID, lost func(todo.Value) bool, prompt func(n int) string, yes tea.Cmd) tea.Cmd {
	return func() tea.Msg {
		r, err := env.Service.QueryCollection(env.Ctx, coll, env.QueryOptions)
		if err != nil {
			return ErrorMsg{Err: err}
		}
		n := 0
		for _, t := range r.Tasks {
			if v, ok := t.Values[col]; ok && (lost == nil || lost(v)) {
				n++
			}
		}
		p := prompt(n)
		if p == "" {
			return yes()
		}
		return ConfirmMsg{Prompt: p, Yes: yes}
	}
}

// Count is n with its noun, plural unless n is 1: "2 canvases".
func Count(n int, noun string) string {
	switch {
	case n == 1:
		return "1 " + noun
	case strings.HasSuffix(noun, "s"):
		return fmt.Sprintf("%d %ses", n, noun)
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// Tasks says how many tasks n is: "1 task" or "12 tasks".
func Tasks(n int) string { return Count(n, "task") }

// ItsValues is "its value" for one task, else "its values".
func ItsValues(n int) string {
	if n == 1 {
		return "its value"
	}
	return "its values"
}

// DeleteColumnPrompt asks to delete column name of collection coll, n of
// whose tasks have a value in it, such as `Delete column "Store"? It goes
// to the Trash with its values in 12 tasks in Groceries.`
func DeleteColumnPrompt(name, coll string, n int) string {
	prompt := fmt.Sprintf("Delete column %q? It goes to the Trash", name)
	if n == 0 {
		return prompt + fmt.Sprintf(". No task in %s has a value in it.", coll)
	}
	return prompt + fmt.Sprintf(" with %s in %s in %s.", ItsValues(n), Tasks(n), coll)
}

// TimeOffPrompt asks to turn off the time of day in Date column name, n
// of whose tasks' dates have a time, such as `Turn off the time of day
// in "Due"? 5 tasks' dates in it lose their time.`
func TimeOffPrompt(name string, n int) string {
	prompt := fmt.Sprintf("Turn off the time of day in %q?", name)
	switch n {
	case 0:
		return prompt + " No task's date in it has a time."
	case 1:
		return prompt + " 1 task's date in it loses its time."
	}
	return fmt.Sprintf("%s %d tasks' dates in it lose their time.", prompt, n)
}

// HasTime reports whether v is a date with a time of day: what turning
// off a Date column's time of day takes from it.
func HasTime(v todo.Value) bool {
	d, ok := v.(todo.Date)
	return ok && d.HasTime
}

// DeleteOptionPrompt asks to delete what, an option or status such as
// `option "High"`, which n tasks have: `Delete option "High"? This
// removes it from 2 tasks.`
func DeleteOptionPrompt(what string, n int) string {
	if n == 0 {
		return fmt.Sprintf("Delete %s? No task has it.", what)
	}
	return fmt.Sprintf("Delete %s? This removes it from %s.", what, Tasks(n))
}

// DeleteCategoryPrompt asks to delete category name of a Status column
// with its statuses, n tasks having one of them: `Delete category
// "Complete" and its statuses? This removes them from 2 tasks.`
func DeleteCategoryPrompt(name string, n int) string {
	prompt := fmt.Sprintf("Delete category %q and its statuses?", name)
	if n == 0 {
		return prompt + " No task has one of them."
	}
	return fmt.Sprintf("%s This removes them from %s.", prompt, Tasks(n))
}

// HasOption returns a test of whether a Select, Multi-select or Status
// value holds one of ids: what deleting those options or statuses takes
// from it.
func HasOption(ids ...todo.OptionID) func(todo.Value) bool {
	return func(v todo.Value) bool {
		switch v := v.(type) {
		case todo.Select:
			return slices.Contains(ids, todo.OptionID(v))
		case todo.Status:
			return slices.Contains(ids, todo.OptionID(v))
		case todo.MultiSelect:
			return slices.ContainsFunc(v, func(id todo.OptionID) bool { return slices.Contains(ids, id) })
		}
		return false
	}
}
