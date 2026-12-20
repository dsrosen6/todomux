package todo

// CategoryID identifies a category of a Status column. Category IDs are
// assigned by the service and are unique within their column only.
type CategoryID int64

// A Category is one group of a Status column's statuses, such as "In
// progress". A Status column's categories are ordered, and so are the
// statuses of each.
type Category struct {
	ID   CategoryID `json:"id,omitzero"`
	Name string     `json:"name"`
	// Statuses are the category's statuses. A status's ID is unique
	// across all its column's categories, and so is its label (ignoring
	// case), so a status is known by its label alone.
	Statuses []Option `json:"statuses,omitzero"`
}

// Status is a Status column value: the ID of the task's status. Status
// IDs start at 1, so Status(0) is an empty value.
type Status OptionID

func (Status) Type() ColumnType { return TypeStatus }
func (Status) isValue()         {}

// Default categories of a new Status column, and their statuses.
const (
	CategoryNotStarted = "Not started"
	CategoryInProgress = "In progress"
	CategoryComplete   = "Complete"
)

// DefaultCategories returns the categories a new Status column starts
// with, in gray, blue, green and red: Not started (To do), In progress
// (Doing) and Complete (Done, Cancelled). Their IDs are 0, to be assigned by the service.
func DefaultCategories() []Category {
	return []Category{
		{Name: CategoryNotStarted, Statuses: []Option{{Label: "To do", Color: ColorGray}}},
		{Name: CategoryInProgress, Statuses: []Option{{Label: "Doing", Color: ColorBlue}}},
		{Name: CategoryComplete, Statuses: []Option{{Label: "Done", Color: ColorGreen}, {Label: "Cancelled", Color: ColorRed}}},
	}
}

// Category returns the Status column's category with the given ID.
func (c Column) Category(id CategoryID) (Category, bool) {
	for _, k := range c.Categories {
		if k.ID == id {
			return k, true
		}
	}
	return Category{}, false
}

// CategoryOf returns the category holding the Status column's status
// with the given ID.
func (c Column) CategoryOf(id OptionID) (Category, bool) {
	for _, k := range c.Categories {
		for _, s := range k.Statuses {
			if s.ID == id {
				return k, true
			}
		}
	}
	return Category{}, false
}

// Statuses returns a Status column's statuses in order: by category,
// then within each category.
func (c Column) Statuses() []Option {
	var out []Option
	for _, k := range c.Categories {
		out = append(out, k.Statuses...)
	}
	return out
}

// firstStatus returns the first status of the first category of c, other
// than skip, that has any statuses.
func (c Column) firstStatus(skip CategoryID) (OptionID, bool) {
	for _, k := range c.Categories {
		if k.ID != skip && len(k.Statuses) > 0 {
			return k.Statuses[0].ID, true
		}
	}
	return 0, false
}
