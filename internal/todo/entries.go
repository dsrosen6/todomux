package todo

import "slices"

// A ColumnEntry is one column's place in a view: the order of a view's
// entries is the order of its columns, and Hidden hides one from a Table.
// Entries are keyed by column ID, so renaming a column keeps its place.
// Done's entry uses [DoneColumnID]; Title has none, since it can't be
// hidden or moved ([TitleColumnID] is not a valid entry). Done is always
// first when shown, whatever its place in the list; only its Hidden flag
// counts.
type ColumnEntry struct {
	Column ColumnID
	Hidden bool
	// Width is reserved for user-set widths: zero means automatic, the
	// only kind there is for now.
	Width int
}

// Hidden reports whether v's column entries hide the column with the
// given ID, such as [DoneColumnID].
func (v View) Hidden(id ColumnID) bool {
	i := slices.IndexFunc(v.Columns, func(e ColumnEntry) bool { return e.Column == id })
	return i >= 0 && v.Columns[i].Hidden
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
// flags changed. Entries naming none of cols, such as Done's, are kept,
// after the others. Widths are kept.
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

// DropRefs returns v without the filter conditions, sorts, column entries
// and Number column that refer to a column for which drop reports true
// (the Number column becomes 0), and how many references went. Filter
// groups stay, even when emptied.
func (v View) DropRefs(drop func(ColumnID) bool) (View, int) {
	n := 0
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
	return v, n
}

// Strays returns a predicate for [View.DropRefs] that is true for any
// column but Title, Done and the given ones: the references a view of the
// collection with these columns can't have.
func Strays(cols []Column) func(ColumnID) bool {
	return func(id ColumnID) bool {
		if id == TitleColumnID || id == DoneColumnID {
			return false
		}
		return !slices.ContainsFunc(cols, func(c Column) bool { return c.ID == id })
	}
}
