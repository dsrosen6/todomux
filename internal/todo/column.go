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

// Valid reports whether t is a known column type.
func (t ColumnType) Valid() bool {
	switch t {
	case TypeText, TypeNumber, TypeCheckbox, TypeDate, TypeSelect, TypeMultiSelect:
		return true
	}
	return false
}

// String returns how the type is shown to the user, such as "Multi-select".
func (t ColumnType) String() string {
	switch t {
	case TypeText:
		return "Text"
	case TypeNumber:
		return "Number"
	case TypeCheckbox:
		return "Checkbox"
	case TypeDate:
		return "Date"
	case TypeSelect:
		return "Select"
	case TypeMultiSelect:
		return "Multi-select"
	}
	return string(t)
}

// Reserved column names: the built-in columns every collection has. No
// custom column may use them, ignoring case.
const (
	TitleColumn = "Title"
	DoneColumn  = "Done"
)

// A Value is a task's value for one custom column. There is one Value type
// per [ColumnType], and Type reports which; the interface is sealed so that
// only this package can add types.
type Value interface {
	// Type is the type of column the value belongs in.
	Type() ColumnType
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

func (Text) Type() ColumnType        { return TypeText }
func (Number) Type() ColumnType      { return TypeNumber }
func (Checkbox) Type() ColumnType    { return TypeCheckbox }
func (Date) Type() ColumnType        { return TypeDate }
func (Select) Type() ColumnType      { return TypeSelect }
func (MultiSelect) Type() ColumnType { return TypeMultiSelect }

func (Text) isValue()        {}
func (Number) isValue()      {}
func (Checkbox) isValue()    {}
func (Date) isValue()        {}
func (Select) isValue()      {}
func (MultiSelect) isValue() {}
