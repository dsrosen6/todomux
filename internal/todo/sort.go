package todo

import "slices"

// IDs that stand for the built-in columns wherever a view refers to a
// column by ID, as its sorts do. Collections don't store the built-ins, so
// their IDs are negative and never clash with a store-assigned one.
const (
	DoneColumnID  ColumnID = -1
	TitleColumnID ColumnID = -2
	// CollectionColumnID stands for the virtual, read-only Collection
	// column of a multi-source Table, in its column entries only: see
	// [ViewResult.Layout].
	CollectionColumnID ColumnID = -3
)

// A Sort is one key of a view's ordering. A view's sorts apply in order,
// each breaking ties for the one before; tasks that tie on every key keep
// creation order. Empty values, and tasks whose collection lacks the
// column, come last in both directions.
type Sort struct {
	// Column is the column sorted by: [TitleColumnID], [DoneColumnID], or
	// one member of an aligned custom column, which stands for the whole
	// aligned column, so every source with a member sorts by it. A column
	// that isn't one of the view's sorts nothing.
	Column ColumnID
	// Desc sorts in descending order.
	Desc bool
}

// Sortable reports whether a view can sort by columns of type t: every
// type but Multi-select.
func (t ColumnType) Sortable() bool {
	return t.Valid() && t != TypeMultiSelect
}

// FindColumn returns the column of a view's result that id refers to, as
// a [Sort] does: the aligned column with a member whose ID is id, or, for
// [TitleColumnID] and [DoneColumnID], a column with the built-in's name
// and type (Text and Checkbox) and no members.
func FindColumn(columns []ViewColumn, id ColumnID) (ViewColumn, bool) {
	switch id {
	case TitleColumnID:
		return ViewColumn{Name: TitleColumn, Type: TypeText}, true
	case DoneColumnID:
		return ViewColumn{Name: DoneColumn, Type: TypeCheckbox}, true
	}
	for _, c := range columns {
		if slices.ContainsFunc(c.Members, func(m Column) bool { return m.ID == id }) {
			return c, true
		}
	}
	return ViewColumn{}, false
}

// SortFirst returns sorts with a sort by the column id, in the given
// direction, as the first key. Any other sort by the same column (any
// member of its aligned column, given as members) is dropped.
func SortFirst(sorts []Sort, id ColumnID, desc bool, members []Column) []Sort {
	same := func(s Sort) bool {
		return s.Column == id || slices.ContainsFunc(members, func(m Column) bool { return m.ID == s.Column })
	}
	out := []Sort{{Column: id, Desc: desc}}
	for _, s := range sorts {
		if !same(s) {
			out = append(out, s)
		}
	}
	return out
}
