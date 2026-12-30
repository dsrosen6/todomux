package todo

import (
	"errors"
	"fmt"
	"time"
)

// ColumnType is the type of a custom column. Of the built-in columns,
// Title has no ColumnType (it holds text), and Created and Updated read
// as Date columns with a time of day.
type ColumnType string

const (
	TypeText        ColumnType = "text"
	TypeNumber      ColumnType = "number"
	TypeCheckbox    ColumnType = "checkbox"
	TypeDate        ColumnType = "date"
	TypeSelect      ColumnType = "select"
	TypeMultiSelect ColumnType = "multi_select"
	TypeStatus      ColumnType = "status"
)

// A Column is a typed custom field defined on a collection.
type Column struct {
	ID           ColumnID     `json:"id,omitzero"`
	CollectionID CollectionID `json:"collection_id,omitzero"`
	Name         string       `json:"name"`
	Type         ColumnType   `json:"type"`
	// HasTime reports whether a Date column's values include a time of day.
	HasTime bool `json:"has_time,omitzero"`
	// Overdue reports whether a Date column's past dates are shown as
	// overdue on tasks that aren't done: see [ViewResult.Overdue].
	Overdue bool `json:"overdue,omitzero"`
	// Options are the ordered choices of a Select or Multi-select column.
	Options []Option `json:"options,omitzero"`
	// Categories are a Status column's ordered categories, each holding
	// its ordered statuses. A Status column has at least one.
	Categories []Category `json:"categories,omitzero"`
}

// An Option is one choice of a Select or Multi-select column. Option IDs
// are assigned by the service and are unique within their column only;
// across collections, options are matched by label.
type Option struct {
	ID    OptionID `json:"id,omitzero"`
	Label string   `json:"label"`
	// Color is never the zero Color in what the service returns. Given to
	// it, the zero Color leaves the color to the service.
	Color Color `json:"color,omitzero"`
}

// Option returns the column's option with the given ID: one of a Select
// or Multi-select column's options, or one of a Status column's statuses.
func (c Column) Option(id OptionID) (Option, bool) {
	for _, o := range c.Options {
		if o.ID == id {
			return o, true
		}
	}
	for _, k := range c.Categories {
		for _, o := range k.Statuses {
			if o.ID == id {
				return o, true
			}
		}
	}
	return Option{}, false
}

// Valid reports whether t is a known column type.
func (t ColumnType) Valid() bool {
	switch t {
	case TypeText, TypeNumber, TypeCheckbox, TypeDate, TypeSelect, TypeMultiSelect, TypeStatus:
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
	case TypeStatus:
		return "Status"
	}
	return string(t)
}

// Default column names. A new collection's Title column is named
// TitleColumn, and the collection starts with one custom Checkbox column
// named DoneColumn. Both can be renamed; DoneColumn is an ordinary column
// and can be deleted too.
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

// Date is a Date column value: a floating wall-clock date, with an
// optional time of day to the minute, in no time zone. 14:30 on a date is
// 14:30 wherever the user is.
//
// Time holds the wall clock in UTC with seconds and below zero; without
// HasTime its clock is midnight. Build values with [NewDate] and
// [NewDateTime], which keep to that form. The zero Date is an empty value.
type Date struct {
	Time    time.Time
	HasTime bool
}

// Storage forms of a Date, as ISO 8601 text with no zone.
const (
	dateLayout     = "2006-01-02"
	dateTimeLayout = "2006-01-02T15:04"
)

// NewDate returns a date with no time of day. Out-of-range values
// normalise as [time.Date] does.
func NewDate(year int, month time.Month, day int) Date {
	return Date{Time: time.Date(year, month, day, 0, 0, 0, 0, time.UTC)}
}

// NewDateTime returns a date with a time of day.
func NewDateTime(year int, month time.Month, day, hour, minute int) Date {
	return Date{Time: time.Date(year, month, day, hour, minute, 0, 0, time.UTC), HasTime: true}
}

// DateOf returns the wall clock of t as a Date, to the minute when
// withTime is set and as a date only otherwise. t's location is ignored
// beyond reading its clock.
func DateOf(t time.Time, withTime bool) Date {
	if !withTime {
		return NewDate(t.Date())
	}
	return NewDateTime(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute())
}

// ParseDate reads a Date in its ISO form, "2026-12-15" or
// "2026-12-15T14:30", as [Date.String] writes it.
func ParseDate(s string) (Date, error) {
	if t, err := time.Parse(dateLayout, s); err == nil {
		return Date{Time: t}, nil
	}
	t, err := time.Parse(dateTimeLayout, s)
	if err != nil {
		return Date{}, fmt.Errorf("date %q: want YYYY-MM-DD or YYYY-MM-DDTHH:MM", s)
	}
	return Date{Time: t, HasTime: true}, nil
}

// String returns d in its ISO form, "2026-12-15" or "2026-12-15T14:30".
// Values in that form sort as text in date order, a date-only value
// before the timed values of its day.
func (d Date) String() string {
	if d.HasTime {
		return d.Time.Format(dateTimeLayout)
	}
	return d.Time.Format(dateLayout)
}

// ErrNoDay is the error for the day 0001-01-01, typed or sent as a date.
// It is what an empty Date holds, so it would be stored as none.
var ErrNoDay = errors.New("0001-01-01 can't be used as a date: the first one is 0001-01-02")

// CheckDay returns [ErrNoDay] if d, a date that was given, is on that day,
// at any time of it. Nothing given at all is no matter for it: the caller
// tells an empty Date from it first.
func (d Date) CheckDay() error {
	if d.DateOnly().IsZero() {
		return ErrNoDay
	}
	return nil
}

// IsZero reports whether d is the empty Date.
func (d Date) IsZero() bool { return d.Time.IsZero() }

// DateOnly returns d without its time of day.
func (d Date) DateOnly() Date { return DateOf(d.Time, false) }

// Select is a Select column value: the ID of the chosen option. Option IDs
// start at 1, so Select(0) is an empty value.
type Select OptionID

// MultiSelect is a Multi-select column value: the IDs of the chosen
// options, in the column's option order. An empty list is an empty value.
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
