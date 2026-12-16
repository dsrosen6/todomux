package todo

import (
	"fmt"
	"slices"
)

// A Filter decides which tasks a view shows: a group of conditions joined
// by one [Join]. The zero Filter has no conditions and hides nothing.
//
// The MVP builds flat filters, but a condition may itself be a nested
// group (see [Condition.Group]), so that richer filters need no change to
// saved views.
type Filter struct {
	Join       Join
	Conditions []Condition
}

// Join says how a filter's conditions combine.
type Join string

const (
	// And matches a task that meets every condition. It is the default:
	// a Filter with no Join is an And.
	And Join = "and"
	// Or matches a task that meets at least one condition.
	Or Join = "or"
)

// IsZero reports whether f has no conditions, so it hides nothing.
func (f Filter) IsZero() bool { return len(f.Conditions) == 0 }

// A Condition tests one column of a task with an operator. When Group is
// set the condition is a nested group instead, and its other fields are
// unused.
type Condition struct {
	// Column is the column tested: [TitleColumnID], [DoneColumnID], or the
	// ID of one member of an aligned column, which stands for the whole
	// aligned column (see [FindColumn]). The operators it takes follow
	// that column's type.
	Column ColumnID
	Op     Operator

	// The operand, by the column's type. Only the field the operator
	// uses is set; operators such as [OpEmpty] take none.
	//
	// Text is a Text operand, matched ignoring case and never trimmed.
	Text string
	// Number is a Number operand.
	Number float64
	// Date is a Date operand.
	Date DateOperand
	// Labels are Select and Multi-select operands: option labels, so one
	// condition works across collections.
	Labels []string

	// Group, when set, makes the condition a nested group.
	Group *Filter
}

// A DateOperand is the day a Date condition compares with. Comparisons
// are by day, ignoring any time of day.
//
// yagni: only fixed days for now. Relative dates (today, this week, past
// N days) join as more fields here, alongside Day, with a Range method
// working them out from the query's time and week start.
type DateOperand struct {
	// Day is a fixed date with no time of day.
	Day Date
}

// IsZero reports whether d gives no date.
func (d DateOperand) IsZero() bool { return d.Day.IsZero() }

// Operator is a condition's test. Which operators a column takes depends
// on its type; see [Operators].
type Operator string

const (
	// Text (and Date: OpIs, "is" that day).
	OpIs          Operator = "is"
	OpIsNot       Operator = "is_not"
	OpContains    Operator = "contains"
	OpNotContains Operator = "not_contains"

	// Every type but Checkbox.
	OpEmpty    Operator = "empty"
	OpNotEmpty Operator = "not_empty"

	// Number.
	OpEq Operator = "eq"
	OpNe Operator = "ne"
	OpLt Operator = "lt"
	OpLe Operator = "le"
	OpGt Operator = "gt"
	OpGe Operator = "ge"

	// Checkbox. Unchecked is the same as empty.
	OpChecked   Operator = "checked"
	OpUnchecked Operator = "unchecked"

	// Date, by day.
	OpBefore     Operator = "before"
	OpAfter      Operator = "after"
	OpOnOrBefore Operator = "on_or_before"
	OpOnOrAfter  Operator = "on_or_after"
	// OpWithin tests a date against a range such as "this week". Ranges
	// are relative dates, which aren't supported yet, so no condition
	// may use it.
	OpWithin Operator = "within"

	// Select ("is any of", "is none of") and Multi-select ("has any of",
	// "has all of", "has none of").
	OpAnyOf  Operator = "any_of"
	OpAllOf  Operator = "all_of"
	OpNoneOf Operator = "none_of"
)

// Operators returns the operators a column of type t takes, in the order
// to offer them.
//
// yagni: OpWithin is left out until relative-date ranges exist.
func Operators(t ColumnType) []Operator {
	switch t {
	case TypeText:
		return []Operator{OpIs, OpIsNot, OpContains, OpNotContains, OpEmpty, OpNotEmpty}
	case TypeNumber:
		return []Operator{OpEq, OpNe, OpLt, OpLe, OpGt, OpGe, OpEmpty, OpNotEmpty}
	case TypeCheckbox:
		return []Operator{OpChecked, OpUnchecked}
	case TypeDate:
		return []Operator{OpIs, OpBefore, OpAfter, OpOnOrBefore, OpOnOrAfter, OpEmpty, OpNotEmpty}
	case TypeSelect:
		return []Operator{OpAnyOf, OpNoneOf, OpEmpty, OpNotEmpty}
	case TypeMultiSelect:
		return []Operator{OpAnyOf, OpAllOf, OpNoneOf, OpEmpty, OpNotEmpty}
	}
	return nil
}

// TakesOperand reports whether op needs an operand.
func (op Operator) TakesOperand() bool {
	switch op {
	case OpEmpty, OpNotEmpty, OpChecked, OpUnchecked:
		return false
	}
	return true
}

// Label returns how op reads on a column of type t, such as "is any of"
// for a Select and "has any of" for a Multi-select.
func (op Operator) Label(t ColumnType) string {
	if t == TypeMultiSelect {
		switch op {
		case OpAnyOf:
			return "has any of"
		case OpAllOf:
			return "has all of"
		case OpNoneOf:
			return "has none of"
		}
	}
	switch op {
	case OpIs:
		return "is"
	case OpIsNot:
		return "is not"
	case OpContains:
		return "contains"
	case OpNotContains:
		return "does not contain"
	case OpEmpty:
		return "is empty"
	case OpNotEmpty:
		return "is not empty"
	case OpEq:
		return "="
	case OpNe:
		return "≠"
	case OpLt:
		return "<"
	case OpLe:
		return "≤"
	case OpGt:
		return ">"
	case OpGe:
		return "≥"
	case OpChecked:
		return "is checked"
	case OpUnchecked:
		return "is unchecked"
	case OpBefore:
		return "is before"
	case OpAfter:
		return "is after"
	case OpOnOrBefore:
		return "is on or before"
	case OpOnOrAfter:
		return "is on or after"
	case OpWithin:
		return "is within"
	case OpAnyOf:
		return "is any of"
	case OpAllOf:
		return "has all of"
	case OpNoneOf:
		return "is none of"
	}
	return string(op)
}

// Check reports whether f is well formed against the view's aligned
// columns: every join is And or Or (or unset), and every condition uses an
// operator of its column's type, with the operand that operator needs. A
// condition whose column doesn't resolve is kept (it matches nothing), so
// only its operator's existence is checked. Errors wrap [ErrInvalid].
func (f Filter) Check(columns []ViewColumn) error {
	if f.Join != "" && f.Join != And && f.Join != Or {
		return fmt.Errorf("filter join %q: %w", f.Join, ErrInvalid)
	}
	for _, c := range f.Conditions {
		if err := c.check(columns); err != nil {
			return err
		}
	}
	return nil
}

// allOperators is every operator any type takes, OpWithin aside.
var allOperators = slices.Concat(
	Operators(TypeText), Operators(TypeNumber), Operators(TypeCheckbox),
	Operators(TypeDate), Operators(TypeSelect), Operators(TypeMultiSelect))

func (c Condition) check(columns []ViewColumn) error {
	if c.Group != nil {
		return c.Group.Check(columns)
	}
	col, ok := FindColumn(columns, c.Column)
	if !ok {
		if !slices.Contains(allOperators, c.Op) {
			return fmt.Errorf("filter operator %q: %w", c.Op, ErrInvalid)
		}
		return nil
	}
	if !slices.Contains(Operators(col.Type), c.Op) {
		return fmt.Errorf("filter on %s column %q: no operator %q: %w", col.Type, col.Name, c.Op, ErrInvalid)
	}
	if !c.Op.TakesOperand() {
		return nil
	}
	switch col.Type {
	case TypeDate:
		if c.Date.IsZero() {
			return fmt.Errorf("filter on %q has no date: %w", col.Name, ErrInvalid)
		}
		if c.Date.Day.HasTime {
			return fmt.Errorf("filter on %q compares by day, not time: %w", col.Name, ErrInvalid)
		}
	case TypeSelect, TypeMultiSelect:
		if len(c.Labels) == 0 {
			return fmt.Errorf("filter on %q has no options: %w", col.Name, ErrInvalid)
		}
	}
	return nil
}
