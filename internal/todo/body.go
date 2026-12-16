package todo

// The body is a built-in Text column beside Title, Created and Updated:
// every task has one, free text of any length, like a Notion page's
// content. It can be renamed but not deleted or retyped. Its value is
// [Task.Body], kept apart from the custom values; a collection may give
// it a default, [Collection.BodyDefault]. Filters treat it as a Text
// column, but views can't sort by it, and a Table hides it until a
// column entry shows it.

// BodyColumnID is the body column's reserved ID, used wherever a view
// refers to a column by ID.
const BodyColumnID ColumnID = -6

// Default names of the body column. A collection that already had a
// column named [BodyColumn] when the body was added calls it
// [BodyColumnAlt] instead.
const (
	BodyColumn    = "Notes"
	BodyColumnAlt = "Body"
)

// Body returns the collection's body column: a Text column with
// [BodyColumnID] and the collection's name for it.
func (c Collection) Body() Column {
	name := c.BodyName
	if name == "" {
		name = BodyColumn
	}
	return Column{ID: BodyColumnID, CollectionID: c.ID, Name: name, Type: TypeText}
}

// Placed returns the collection's built-in columns that a view places by
// column entries as it does custom columns: Created, Updated and the
// body. Title is always first and isn't among them. A Table hides each of
// them until an entry shows it (see [HiddenByDefault]).
func (c Collection) Placed() []Column {
	return []Column{c.Created(), c.Updated(), c.Body()}
}

// HiddenByDefault reports whether a view with no column entry for the
// column id hides it: true for the body, Created and Updated.
func HiddenByDefault(id ColumnID) bool {
	return id == BodyColumnID || IsStamp(id)
}

// IsCustom reports whether id is a custom column's: one the store
// assigned, not a built-in's reserved ID.
func IsCustom(id ColumnID) bool { return id > 0 }

// Sortable reports whether a view can sort by c: a column of a sortable
// type, except the body.
func (c Column) Sortable() bool {
	return c.ID != BodyColumnID && c.Type.Sortable()
}
