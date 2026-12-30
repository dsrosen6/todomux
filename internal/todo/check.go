package todo

import "slices"

// A Check is what a view checks tasks off with: the "Done when" setting
// of Checklist and Table views. A Checklist draws a box beside each title
// showing whether the task is checked, and space toggles it; in a Table,
// space toggles it from any cell that isn't itself a checkbox. A checked
// task is drawn as done: faint, its title struck through.
//
// A view checks with one of:
//   - a Checkbox column (Column only): checked when its box is;
//   - a status of a Status column (Column and Status): checked when the
//     task has that status;
//   - a category of a Status column (Column and Category): checked when
//     the task's status is in that category.
//
// The zero Check is none: a Checklist shows titles without boxes.
//
// A collection has one of its own, which its new views start with (see
// [Collection.Check]).
type Check struct {
	// Column is a Checkbox or Status column of the collection, or 0.
	Column ColumnID `json:"column,omitzero"`
	// Status is the status of a Status column that checks a task.
	Status OptionID `json:"status,omitzero"`
	// Category is the category of a Status column whose statuses check a
	// task.
	Category CategoryID `json:"category,omitzero"`
}

// IsZero reports whether c is no check.
func (c Check) IsZero() bool { return c == Check{} }

// Fits reports whether c is a well-formed check with column col: a
// Checkbox column with neither a status nor a category, or a Status
// column with exactly one of them, which col has.
func (c Check) Fits(col Column) bool {
	switch col.Type {
	case TypeCheckbox:
		return c.Status == 0 && c.Category == 0
	case TypeStatus:
		switch {
		case c.Status != 0 && c.Category == 0:
			_, ok := col.Option(c.Status)
			return ok
		case c.Category != 0 && c.Status == 0:
			_, ok := col.Category(c.Category)
			return ok
		}
	}
	return false
}

// LostBy reports whether changing c's column to col leaves c nothing to
// check with: c names col, and no longer fits it. The service then makes it
// none.
func (c Check) LostBy(col Column) bool { return c.Column == col.ID && !c.Fits(col) }

// Label returns what c checks with, given its column col: the column's
// name for a Checkbox, else the status's label or the category's name,
// as in "toggle Done".
func (c Check) Label(col Column) string {
	if s, ok := col.Option(c.Status); ok && c.Status != 0 {
		return s.Label
	}
	if k, ok := col.Category(c.Category); ok && c.Category != 0 {
		return k.Name
	}
	return col.Name
}

// CheckColumn returns the column the view checks tasks off with. ok is
// false when it has none, or its check doesn't fit any column of the
// result (see [Check.Fits]).
func (r ViewResult) CheckColumn() (c ViewColumn, ok bool) {
	if r.View.Check.Column == 0 {
		return ViewColumn{}, false
	}
	i := slices.IndexFunc(r.Columns, func(c ViewColumn) bool {
		return c.ID == r.View.Check.Column && r.View.Check.Fits(c.Column)
	})
	if i < 0 {
		return ViewColumn{}, false
	}
	return r.Columns[i], true
}

// CheckLabel returns what the view checks with, as [Check.Label] says,
// or "" when it has no check.
func (r ViewResult) CheckLabel() string {
	c, ok := r.CheckColumn()
	if !ok {
		return ""
	}
	return r.View.Check.Label(c.Column)
}

// Checked reports whether t is checked by the view's check: false when the
// view has none.
func (r ViewResult) Checked(t Task) bool {
	c, ok := r.CheckColumn()
	if !ok {
		return false
	}
	v, _ := c.Value(t)
	switch v := v.(type) {
	case Checkbox:
		return bool(v)
	case Status:
		if r.View.Check.Status != 0 {
			return OptionID(v) == r.View.Check.Status
		}
		k, ok := c.CategoryOf(OptionID(v))
		return ok && k.ID == r.View.Check.Category
	}
	return false
}

// Overdue reports whether t's value in column c is to be shown as overdue on
// the day today: c shows past dates so (see [Column.Overdue]), the value's day
// is before today, whatever its time of day, and t isn't done. Done is what the
// view's check says, or the collection's where the view has none. With neither
// no task is done.
func (r ViewResult) Overdue(c Column, t Task, today Date) bool {
	d, ok := t.Values[c.ID].(Date)
	if !ok || !c.Overdue || !d.DateOnly().Time.Before(today.Time) {
		return false
	}
	if _, ok := r.CheckColumn(); !ok {
		r.View.Check = r.Collection.Check
	}
	return !r.Checked(t)
}

// ToggleCheck returns the patch that flips t's check. ok is false when the
// view has none.
//
// With a Checkbox column it flips the box. With a status, ticking sets
// that status and unticking sets the column's first status (of its first
// category that has any), or clears the value when that is the checked
// status itself. With a category, ticking sets the category's first
// status (or does nothing when it has none) and unticking sets the first
// status of the first other category that has any (or clears the value
// when none has). Either way, unticking sets the collection's default
// status for the column instead when it has one that the check doesn't
// count as checked.
func (r ViewResult) ToggleCheck(t Task) (p TaskPatch, ok bool) {
	c, ok := r.CheckColumn()
	if !ok {
		return TaskPatch{}, false
	}
	if c.Type == TypeCheckbox {
		return CheckPatch(c.ID, !r.Checked(t)), true
	}
	check := r.View.Check
	tick := !r.Checked(t)
	var to OptionID
	switch {
	case check.Status != 0 && tick:
		to = check.Status
	case !tick && r.uncheckedDefault(c.Column) != 0:
		to = r.uncheckedDefault(c.Column)
	case check.Status != 0:
		if first, ok := c.firstStatus(0); ok && first != check.Status {
			to = first
		}
	case tick:
		k, _ := c.Category(check.Category)
		if len(k.Statuses) == 0 {
			return TaskPatch{}, true
		}
		to = k.Statuses[0].ID
	default:
		to, _ = c.firstStatus(check.Category)
	}
	if to == 0 {
		return TaskPatch{Clear: []ColumnID{c.ID}}, true
	}
	return TaskPatch{Set: map[ColumnID]Value{c.ID: Status(to)}}, true
}

// Tick returns t as ticking its check off leaves it: as it is when it is
// checked already or the view has no check.
func (r ViewResult) Tick(t Task) Task {
	if r.Checked(t) {
		return t
	}
	p, _ := r.ToggleCheck(t)
	return t.Apply(p)
}

// uncheckedDefault returns the default status of the view's collection
// for Status column c when the view's check doesn't count it as checked,
// else 0.
func (r ViewResult) uncheckedDefault(c Column) OptionID {
	d, ok := r.Collection.Defaults[c.ID].Value.(Status)
	if !ok || d == 0 {
		return 0
	}
	if _, ok := c.Option(OptionID(d)); !ok {
		return 0
	}
	if r.Checked(Task{Values: map[ColumnID]Value{c.ID: d}}) {
		return 0
	}
	return OptionID(d)
}
