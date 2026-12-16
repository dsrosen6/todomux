package todo

import "time"

// ColumnType is the type of a custom column. Title and Done are built-in
// columns on every collection and have no ColumnType.
type ColumnType string

const (
	TypeText        ColumnType = "text"
	TypeNumber      ColumnType = "number"
	TypeCheckbox    ColumnType = "checkbox"
	TypeDate        ColumnType = "date"
	TypeSelect      ColumnType = "select"
	TypeMultiSelect ColumnType = "multi_select"
)

// A Column is a typed custom field defined on a collection.
type Column struct {
	ID           ColumnID
	CollectionID CollectionID
	Name         string
	Type         ColumnType
	// HasTime reports whether a Date column's values include a time of day.
	HasTime bool
	// Options are the ordered choices of a Select or Multi-select column.
	Options []Option
}

// An Option is one choice of a Select or Multi-select column.
type Option struct {
	ID    OptionID
	Label string
}

// A Value is a task's value for one custom column. There is one Value type
// per [ColumnType]; the interface is sealed so that only this package can
// add types.
type Value interface {
	isValue()
}

// Text is a Text column value.
type Text string

// Number is a Number column value.
type Number float64

// Checkbox is a Checkbox column value. Only checked boxes are stored; an
// unchecked box is an empty value.
type Checkbox bool

// Date is a Date column value: a floating wall-clock date with no time zone.
// Time carries the date (and the time of day when HasTime is set) in UTC by
// convention.
type Date struct {
	Time    time.Time
	HasTime bool
}

// Select is a Select column value: the ID of the chosen option.
type Select OptionID

// MultiSelect is a Multi-select column value: the IDs of the chosen options.
type MultiSelect []OptionID

func (Text) isValue()        {}
func (Number) isValue()      {}
func (Checkbox) isValue()    {}
func (Date) isValue()        {}
func (Select) isValue()      {}
func (MultiSelect) isValue() {}
