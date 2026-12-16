package todo

// Created and Updated are built-in columns beside Title: every collection
// has them, showing when each task was created and when its title or
// values last changed. Like Title they can be renamed but not deleted or
// retyped. They read as Date columns with a time of day, so filters and
// sorts treat them as such, but their values are kept by the service and
// can't be set. A view lists them among its columns (see
// [ViewResult.Columns]), hidden unless its column entries show them.

// Reserved IDs of the Created and Updated columns, used wherever a view
// refers to a column by ID. (-3 was a virtual Collection column's, from
// before a view showed one collection; it is not reused.)
const (
	CreatedColumnID ColumnID = -4
	UpdatedColumnID ColumnID = -5
)

// Default names of the Created and Updated columns.
const (
	CreatedColumn = "Created"
	UpdatedColumn = "Updated"
)

// IsStamp reports whether id is the Created or Updated column's.
func IsStamp(id ColumnID) bool {
	return id == CreatedColumnID || id == UpdatedColumnID
}

// IsBuiltIn reports whether id is a built-in column's: Title, Created,
// Updated or the body.
func IsBuiltIn(id ColumnID) bool {
	return id == TitleColumnID || id == BodyColumnID || IsStamp(id)
}

// Created returns the collection's Created column: a Date column with a
// time of day, [CreatedColumnID] and the collection's name for it.
func (c Collection) Created() Column {
	return c.stamp(CreatedColumnID, c.CreatedName, CreatedColumn)
}

// Updated returns the collection's Updated column, as [Collection.Created]
// does.
func (c Collection) Updated() Column {
	return c.stamp(UpdatedColumnID, c.UpdatedName, UpdatedColumn)
}

func (c Collection) stamp(id ColumnID, name, fallback string) Column {
	if name == "" {
		name = fallback
	}
	return Column{ID: id, CollectionID: c.ID, Name: name, Type: TypeDate, HasTime: true}
}

// Stamps returns the collection's Created and Updated columns.
func (c Collection) Stamps() []Column {
	return []Column{c.Created(), c.Updated()}
}

// BuiltIns returns the collection's built-in columns: Title, Created,
// Updated and the body.
func (c Collection) BuiltIns() []Column {
	return []Column{c.Title(), c.Created(), c.Updated(), c.Body()}
}

// BuiltIn returns the collection's built-in column with the given ID.
func (c Collection) BuiltIn(id ColumnID) (Column, bool) {
	for _, b := range c.BuiltIns() {
		if b.ID == id {
			return b, true
		}
	}
	return Column{}, false
}

// WithBuiltInName returns c with its built-in column id named name. Any
// other id leaves c as it is.
func (c Collection) WithBuiltInName(id ColumnID, name string) Collection {
	switch id {
	case TitleColumnID:
		c.TitleName = name
	case CreatedColumnID:
		c.CreatedName = name
	case UpdatedColumnID:
		c.UpdatedName = name
	case BodyColumnID:
		c.BodyName = name
	}
	return c
}
