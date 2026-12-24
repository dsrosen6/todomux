package todo

import "slices"

// TitleColumnID stands for the built-in Title column wherever a view
// refers to a column by ID, as its sorts do. Collections don't store
// Title as a column, so its ID is negative and never clashes with a
// store-assigned one. (-1 was the built-in Done column's, before Done
// became an ordinary Checkbox column; it is not reused.)
const TitleColumnID ColumnID = -2

// A Sort is one key of a view's ordering. A view's sorts apply in order,
// each breaking ties for the one before; tasks that tie on every key keep
// their collection's order. Empty values come last in both directions.
type Sort struct {
	// Column is the column sorted by: a built-in column's reserved ID
	// ([TitleColumnID], [CreatedColumnID], [UpdatedColumnID]) or a custom
	// column of the view's collection.
	Column ColumnID `json:"column"`
	// Desc sorts in descending order.
	Desc bool `json:"desc,omitzero"`
}

// Sortable reports whether a view can sort by columns of type t: every
// type but Multi-select.
func (t ColumnType) Sortable() bool {
	return t.Valid() && t != TypeMultiSelect
}

// FindColumn returns the column of a view's result that id refers to, as
// a [Sort] does: the column of columns with that ID (a custom column, or
// Created or Updated), or, for [TitleColumnID],
// a Text column with Title's ID and its default name, [TitleColumn]. Use
// [ViewResult.FindColumn] or [Collection.Title] for the name a collection
// gives its Title.
func FindColumn(columns []ViewColumn, id ColumnID) (ViewColumn, bool) {
	if id == TitleColumnID {
		return ViewColumn{Column: Column{ID: id, Name: TitleColumn, Type: TypeText}}, true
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

// Title returns the collection's Title column as a Text column with
// [TitleColumnID] and the collection's name for it.
func (c Collection) Title() Column {
	name := c.TitleName
	if name == "" {
		name = TitleColumn
	}
	return Column{ID: TitleColumnID, CollectionID: c.ID, Name: name, Type: TypeText}
}

// FindColumn is [FindColumn] over r's columns, with Title named as r's
// collection names it.
func (r ViewResult) FindColumn(id ColumnID) (ViewColumn, bool) {
	if id == TitleColumnID {
		return ViewColumn{Column: r.Collection.Title()}, true
	}
	return FindColumn(r.Columns, id)
}
