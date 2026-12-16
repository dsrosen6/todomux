package todo

import "slices"

// A ColumnEntry is one column's place in a view: the order of a view's
// entries is the order of its columns, Hidden hides one from a Table, and
// Width sizes it. Entries are keyed by column ID, so renaming a column
// keeps its place. Custom columns and Created and Updated have entries.
// A custom column with no entry is shown; Created or Updated with no
// entry is hidden. Title is always shown, first: its entry, if any,
// carries only a Width, and its place in the list means nothing.
type ColumnEntry struct {
	Column ColumnID
	Hidden bool
	// Width is the column's width in a Table, in cells: zero means
	// automatic, otherwise at least [MinColumnWidth]. Title's is the
	// least it takes; it also takes any spare space.
	Width int
}

// MinColumnWidth is the narrowest a column can be set to, in cells: a
// checkbox.
const MinColumnWidth = 3

// Width returns the width v's column entries set for the column with the
// given ID: zero for automatic.
func (v View) Width(id ColumnID) int {
	i := slices.IndexFunc(v.Columns, func(e ColumnEntry) bool { return e.Column == id })
	if i < 0 {
		return 0
	}
	return v.Columns[i].Width
}

// WithWidth returns v with the column with the given ID set to width w
// (zero for automatic). An unlisted column gets an entry at the end,
// which may move it after other unlisted columns: [View.Arrange] first
// keeps the order. Title's entry goes when its width is automatic.
func (v View) WithWidth(id ColumnID, w int) View {
	v.Columns = slices.Clone(v.Columns)
	i := slices.IndexFunc(v.Columns, func(e ColumnEntry) bool { return e.Column == id })
	switch {
	case i < 0 && w != 0:
		v.Columns = append(v.Columns, ColumnEntry{Column: id, Hidden: IsStamp(id), Width: w})
	case i >= 0 && w == 0 && id == TitleColumnID:
		v.Columns = slices.Delete(v.Columns, i, i+1)
	case i >= 0:
		v.Columns[i].Width = w
	}
	return v
}

// Hidden reports whether v's column entries hide the column with the
// given ID.
func (v View) Hidden(id ColumnID) bool {
	i := slices.IndexFunc(v.Columns, func(e ColumnEntry) bool { return e.Column == id })
	if i < 0 {
		return IsStamp(id)
	}
	return v.Columns[i].Hidden
}

// WithHidden returns v with the column with the given ID hidden or shown.
// An unlisted column gets an entry at the end.
func (v View) WithHidden(id ColumnID, hidden bool) View {
	v.Columns = slices.Clone(v.Columns)
	i := slices.IndexFunc(v.Columns, func(e ColumnEntry) bool { return e.Column == id })
	if i < 0 {
		v.Columns = append(v.Columns, ColumnEntry{Column: id, Hidden: hidden})
	} else {
		v.Columns[i].Hidden = hidden
	}
	return v
}

// Arrange returns v with its column entries rewritten so that its custom
// columns come in the order of cols, hidden as each one's Hidden flag
// says. cols is typically a [ViewResult]'s Columns, reordered or with
// flags changed. Entries naming none of cols are kept, after the others.
// Widths are kept.
func (v View) Arrange(cols []ViewColumn) View {
	old := v.Columns
	width := func(id ColumnID) int {
		if i := slices.IndexFunc(old, func(e ColumnEntry) bool { return e.Column == id }); i >= 0 {
			return old[i].Width
		}
		return 0
	}
	var entries []ColumnEntry
	for _, c := range cols {
		entries = append(entries, ColumnEntry{Column: c.ID, Hidden: c.Hidden, Width: width(c.ID)})
	}
	for _, e := range old {
		if !slices.ContainsFunc(entries, func(n ColumnEntry) bool { return n.Column == e.Column }) {
			entries = append(entries, e)
		}
	}
	v.Columns = entries
	return v
}

// Pinned reports whether v pins the column with the given ID, given the
// view's columns in order (a [ViewResult]'s Columns): with a pin, Title
// and every column up to and including v.Pin, hidden ones too.
func (v View) Pinned(cols []ViewColumn, id ColumnID) bool {
	if v.Pin == 0 {
		return false
	}
	if id == TitleColumnID {
		return true
	}
	at := func(id ColumnID) int { return slices.IndexFunc(cols, func(c ViewColumn) bool { return c.ID == id }) }
	i, pin := at(id), at(v.Pin)
	return i >= 0 && i <= pin
}

// DropRefs returns v without the filter conditions, sorts, column
// entries, Number column and check that refer to a column for which drop
// reports true (the Number column becomes 0 and the check none), and how
// many references went. Filter groups stay, even when emptied. A pin on
// such a column moves back to the nearest column entry before it that
// stays, or to Title, so the run keeps the rest of its columns.
func (v View) DropRefs(drop func(ColumnID) bool) (View, int) {
	n := 0
	if v.Pin != 0 && v.Pin != TitleColumnID && drop(v.Pin) {
		n++
		v.Pin = pinBefore(v.Columns, v.Pin, drop)
	}
	v.Filter, _ = v.Filter.Rewrite(func(c Condition) (Condition, bool) {
		if drop(c.Column) {
			n++
			return c, false
		}
		return c, true
	})
	keep := func(id ColumnID) bool {
		if drop(id) {
			n++
			return false
		}
		return true
	}
	var sorts []Sort
	for _, s := range v.Sorts {
		if keep(s.Column) {
			sorts = append(sorts, s)
		}
	}
	v.Sorts = sorts
	var entries []ColumnEntry
	for _, e := range v.Columns {
		if keep(e.Column) {
			entries = append(entries, e)
		}
	}
	v.Columns = entries
	if v.Number.Column != 0 && !keep(v.Number.Column) {
		v.Number.Column = 0
	}
	if v.Check.Column != 0 && !keep(v.Check.Column) {
		v.Check = Check{}
	}
	return v, n
}

// pinBefore returns the column of the nearest entry before pin's that
// drop keeps, or Title. An unlisted pin comes after every entry.
func pinBefore(entries []ColumnEntry, pin ColumnID, drop func(ColumnID) bool) ColumnID {
	i := slices.IndexFunc(entries, func(e ColumnEntry) bool { return e.Column == pin })
	if i < 0 {
		i = len(entries)
	}
	for j := i - 1; j >= 0; j-- {
		if id := entries[j].Column; id != TitleColumnID && !drop(id) {
			return id
		}
	}
	return TitleColumnID
}

// Strays returns a predicate for [View.DropRefs] that is true for any
// column but the built-in ones and the given ones: the references a view
// of the collection with these columns can't have.
func Strays(cols []Column) func(ColumnID) bool {
	return func(id ColumnID) bool {
		if IsBuiltIn(id) {
			return false
		}
		return !slices.ContainsFunc(cols, func(c Column) bool { return c.ID == id })
	}
}
