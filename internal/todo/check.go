package todo

import (
	"slices"
	"strings"
)

// A Check is what a view checks tasks off with: the "Check with" setting
// of Checklist and Table views. A Checklist draws a box beside each title
// showing whether the task is checked, and space toggles it; in a Table,
// space toggles it from any cell that isn't itself a checkbox. A checked
// task is drawn as done: faint, its title struck through.
//
// The zero Check is none: a Checklist shows titles without boxes.
//
// yagni: only a Checkbox column for now. A Status column's status or
// status category is a later kind of check (it needs no new storage
// beyond another field here).
type Check struct {
	// Column is a Checkbox column of the view's collection, or 0.
	Column ColumnID
}

// IsZero reports whether c is no check.
func (c Check) IsZero() bool { return c == Check{} }

// DefaultCheck is the check a new view of a collection with the given
// columns starts with: its Checkbox column named [DoneColumn] (ignoring
// case), else its first Checkbox column, else none.
func DefaultCheck(cols []Column) Check {
	box := func(c Column) bool { return c.Type == TypeCheckbox }
	if i := slices.IndexFunc(cols, func(c Column) bool { return box(c) && strings.EqualFold(c.Name, DoneColumn) }); i >= 0 {
		return Check{Column: cols[i].ID}
	}
	if i := slices.IndexFunc(cols, box); i >= 0 {
		return Check{Column: cols[i].ID}
	}
	return Check{}
}

// CheckColumn returns the column the view checks tasks off with. ok is
// false when it has none, or its check names no Checkbox column of the
// result.
func (r ViewResult) CheckColumn() (c ViewColumn, ok bool) {
	if r.View.Check.Column == 0 {
		return ViewColumn{}, false
	}
	i := slices.IndexFunc(r.Columns, func(c ViewColumn) bool {
		return c.ID == r.View.Check.Column && c.Type == TypeCheckbox
	})
	if i < 0 {
		return ViewColumn{}, false
	}
	return r.Columns[i], true
}

// Checked reports whether t is checked by the view's check: false when the
// view has none.
func (r ViewResult) Checked(t Task) bool {
	c, ok := r.CheckColumn()
	if !ok {
		return false
	}
	v, _ := c.Value(t)
	checked, _ := v.(Checkbox)
	return bool(checked)
}

// ToggleCheck returns the patch that flips t's check. ok is false when the
// view has none.
func (r ViewResult) ToggleCheck(t Task) (p TaskPatch, ok bool) {
	c, ok := r.CheckColumn()
	if !ok {
		return TaskPatch{}, false
	}
	return CheckPatch(c.ID, !r.Checked(t)), true
}
