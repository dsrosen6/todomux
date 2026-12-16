package todo

import "slices"

// A ColumnEntry is one column's place in a view: the order of a view's
// entries is the order of its columns, and Hidden hides one from a Table.
// Entries are keyed by column ID, so renaming a column keeps its place.
// Done's entry uses [DoneColumnID] and the virtual Collection column's
// [CollectionColumnID]; Title has none, since it can't be
// hidden or moved ([TitleColumnID] is not a valid entry).
//
// An aligned column takes its place, and its Hidden flag, from the first
// of its members listed. Done is always first when shown, whatever its
// place in the list; only its Hidden flag counts.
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
// flags changed. Every member of each column is listed, so an aligned
// column keeps its place if a source is removed. Entries naming no member
// of cols, such as Done's or those of a collection that is no longer a
// source, are kept, after the others. Widths are kept.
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
		for _, m := range c.Members {
			entries = append(entries, ColumnEntry{Column: m.ID, Hidden: c.Hidden, Width: width(m.ID)})
		}
	}
	for _, e := range old {
		if !slices.ContainsFunc(entries, func(n ColumnEntry) bool { return n.Column == e.Column }) {
			entries = append(entries, e)
		}
	}
	v.Columns = entries
	return v
}
