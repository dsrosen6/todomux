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
	return env.Saving(func() (tea.Msg, error) {
		r, err := env.Service.QueryCollection(env.Ctx, coll, env.QueryOptions)
		if err != nil {
			return ErrorMsg{Err: err}, err
		}
		n := 0
		for _, t := range r.Tasks {
			if v, ok := t.Values[col]; ok && (lost == nil || lost(v)) {
				n++
			}
		}
		p := prompt(n)
		if p == "" {
			return yes(), nil
		}
		return ConfirmMsg{Prompt: p, Yes: yes}, nil
	})
}

// ConfirmStatusLoss is [ConfirmLoss] for deleting the statuses ids, and
// perhaps categories, of a Status column, which leaves it as changed. The
// question also says whose Done when that turns off.
func ConfirmStatusLoss(env Env, changed todo.Column, ids []todo.OptionID, prompt func(n int, done DoneWhenLoss) string, yes tea.Cmd) tea.Cmd {
	return env.Saving(func() (tea.Msg, error) {
		done, err := LosesDoneWhen(env, changed)
		if err != nil {
			return ErrorMsg{Err: err}, err
		}
		counted := func(n int) string { return prompt(n, done) }
		return ConfirmLoss(env, changed.CollectionID, changed.ID, HasOption(ids...), counted, yes)(), nil
	})
}

// A DoneWhenLoss is whose Done when a change to a column turns off, as it
// names a status or category that goes.
type DoneWhenLoss struct {
	// Collection is set if the collection's own is.
	Collection bool
	// Views counts the views whose own is.
	Views int
}

// LosesDoneWhen reads whose Done when changing a column to changed turns off.
func LosesDoneWhen(env Env, changed todo.Column) (DoneWhenLoss, error) {
	var l DoneWhenLoss
	colls, err := env.Service.ListCollections(env.Ctx)
	if err != nil {
		return l, err
	}
	views, err := env.Service.ListViews(env.Ctx)
	if err != nil {
		return l, err
	}
	for _, c := range colls {
		if c.ID == changed.CollectionID && c.Check.LostBy(changed) {
			l.Collection = true
		}
	}
	for _, v := range views {
		if v.Collection == changed.CollectionID && v.Check.LostBy(changed) {
			l.Views++
		}
	}
	return l, nil
}

// IsZero reports whether no Done when is turned off.
func (l DoneWhenLoss) IsZero() bool { return l == DoneWhenLoss{} }

// String says what is turned off, as in `turns off "Done when" for the
// collection and 2 views`.
func (l DoneWhenLoss) String() string {
	var whose []string
	if l.Collection {
		whose = append(whose, "the collection")
	}
	if l.Views > 0 {
		whose = append(whose, Count(l.Views, "view"))
	}
	return `turns off "Done when" for ` + strings.Join(whose, " and ")
}

// after is question prompt with l said at its end: in its last sentence if
// that says what else the change does, else in one of its own.
func (l DoneWhenLoss) after(prompt string, does bool) string {
	switch {
	case l.IsZero():
		return prompt
	case does:
		return fmt.Sprintf("%s, and %s.", strings.TrimSuffix(prompt, "."), l)
	}
	return fmt.Sprintf("%s This %s.", prompt, l)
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

// DeleteStatusPrompt is [DeleteOptionPrompt] for the status called label,
// which also turns off done.
func DeleteStatusPrompt(label string, n int, done DoneWhenLoss) string {
	return done.after(DeleteOptionPrompt(fmt.Sprintf("status %q", label), n), n > 0)
}

// DeleteCategoryPrompt asks to delete category name of a Status column
// with its statuses, n tasks having one of them, which also turns off done:
// `Delete category "Complete" and its statuses? This removes them from 2
// tasks, and turns off "Done when" for the collection.`
func DeleteCategoryPrompt(name string, n int, done DoneWhenLoss) string {
	prompt := fmt.Sprintf("Delete category %q and its statuses?", name)
	if n == 0 {
		return done.after(prompt+" No task has one of them.", false)
	}
	return done.after(fmt.Sprintf("%s This removes them from %s.", prompt, Tasks(n)), true)
}

// DeleteEmptyCategoryPrompt asks to delete category name, which has no
// statuses, which turns off done.
func DeleteEmptyCategoryPrompt(name string, done DoneWhenLoss) string {
	return done.after(fmt.Sprintf("Delete category %q?", name), false)
}

// MergeCategoryPrompt asks to delete category name and move its statuses, n
// of them, to category to, which turns off done: `Delete category "Complete"
// and move its 2 statuses to "In progress"? This turns off "Done when" for
// the collection.`
func MergeCategoryPrompt(name string, n int, to string, done DoneWhenLoss) string {
	return done.after(fmt.Sprintf("Delete category %q and move %s to %q?", name, ItsStatuses(n), to), false)
}

// ItsStatuses is "its status" for one status, else as in "its 2 statuses".
func ItsStatuses(n int) string {
	if n == 1 {
		return "its status"
	}
	return "its " + Count(n, "status")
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
