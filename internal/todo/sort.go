package todo

import "slices"

// IDs that stand for the built-in columns wherever a view refers to a
// column by ID, as its sorts do. Collections don't store the built-ins, so
// their IDs are negative and never clash with a store-assigned one.
const (
	DoneColumnID  ColumnID = -1
	TitleColumnID ColumnID = -2
)

// A Sort is one key of a view's ordering. A view's sorts apply in order,
// each breaking ties for the one before; tasks that tie on every key keep
// creation order. Empty values come last in both directions.
type Sort struct {
	// Column is the column sorted by: [TitleColumnID], [DoneColumnID], or
	// a custom column of the view's collection.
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
// a [Sort] does: the custom column with that ID, or, for [TitleColumnID]
// and [DoneColumnID], a column with the built-in's ID, name and type
// (Text and Checkbox).
func FindColumn(columns []ViewColumn, id ColumnID) (ViewColumn, bool) {
	switch id {
	case TitleColumnID:
		return ViewColumn{Column: Column{ID: id, Name: TitleColumn, Type: TypeText}}, true
	case DoneColumnID:
		return ViewColumn{Column: Column{ID: id, Name: DoneColumn, Type: TypeCheckbox}}, true
	}
	i := slices.IndexFunc(columns, func(c ViewColumn) bool { return c.ID == id })
	if i < 0 {
		return ViewColumn{}, false
	}
	return columns[i], true
}

// SortFirst returns sorts with a sort by the column id, in the given
// direction, as the first key. Any other sort by the same column is
// dropped.
func SortFirst(sorts []Sort, id ColumnID, desc bool) []Sort {
	out := []Sort{{Column: id, Desc: desc}}
	for _, s := range sorts {
		if s.Column != id {
			out = append(out, s)
		}
	}
	return out
}
