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
	Join Join `json:"join,omitzero"`
	// Conditions are always in the JSON, so that an empty nested group is
	// told from none.
	Conditions []Condition `json:"conditions"`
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

// Rewrite applies fn to every condition of f, nested groups included
// (groups themselves are kept). fn returns the condition to keep, or false
// to drop it. changed reports whether anything changed.
func (f Filter) Rewrite(fn func(Condition) (Condition, bool)) (out Filter, changed bool) {
	out = Filter{Join: f.Join}
	for _, c := range f.Conditions {
		if c.Group != nil {
			g, ch := c.Group.Rewrite(fn)
			changed = changed || ch
			c.Group = &g
			out.Conditions = append(out.Conditions, c)
			continue
		}
		nc, keep := fn(c)
		if !keep {
			changed = true
			continue
		}
		changed = changed || !nc.equal(c)
		out.Conditions = append(out.Conditions, nc)
	}
	return out, changed
}

func (c Condition) equal(o Condition) bool {
	return c.Column == o.Column && c.Op == o.Op && c.Text == o.Text && c.Number == o.Number &&
		c.Date == o.Date && slices.Equal(c.Labels, o.Labels) && c.Group == o.Group
}

// UsesRelativeDate reports whether any condition of f, nested groups
// included, compares with a relative date, so that what f lets through
// changes from one day to the next.
func (f Filter) UsesRelativeDate() bool {
	return slices.ContainsFunc(f.Conditions, func(c Condition) bool {
		if c.Group != nil {
			return c.Group.UsesRelativeDate()
		}
		return c.Op.TakesOperand() && c.Date.Relative != ""
	})
}

// A Condition tests one column of a task with an operator. When Group is
// set the condition is a nested group instead, and its other fields are
// unused.
type Condition struct {
	// Column is the column tested: a built-in column's reserved ID or a
	// custom column of the view's collection (see [FindColumn]). The
	// operators it takes follow that column's type; Created and Updated
	// take a Date's.
	Column ColumnID `json:"column,omitzero"`
	Op     Operator `json:"op,omitzero"`

	// The operand, by the column's type. Only the field the operator
	// uses is set; operators such as [OpEmpty] take none.
	//
	// Text is a Text operand, matched ignoring case and never trimmed.
	Text string `json:"text,omitzero"`
	// Number is a Number operand.
	Number float64 `json:"number,omitzero"`
	// Date is a Date operand.
	Date DateOperand `json:"date,omitempty"`
	// Labels are Select, Multi-select and Status operands: option labels,
	// or status labels, or (for [OpInCategory] and [OpNotInCategory])
	// category names. A rename follows them.
	Labels []string `json:"labels,omitzero"`

	// Group, when set, makes the condition a nested group.
	Group *Filter `json:"group,omitempty"`
}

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
	// OpWithin tests a date against a range such as "this week": its
	// operand is a relative range (see [DateOperand.IsRange]). The other
	// date operators take a single day, fixed or relative.
	OpWithin Operator = "within"

	// Select ("is any of", "is none of") and Multi-select ("has any of",
	// "has all of", "has none of").
	OpAnyOf  Operator = "any_of"
	OpAllOf  Operator = "all_of"
	OpNoneOf Operator = "none_of"

	// Status, besides OpAnyOf ("is") and OpNoneOf ("is not") a status:
	// whether the task's status is in one of some categories. Not in
	// matches an empty value.
	OpInCategory    Operator = "in_category"
	OpNotInCategory Operator = "not_in_category"
)

// Operators returns the operators a column of type t takes, in the order
// to offer them.
func Operators(t ColumnType) []Operator {
	switch t {
	case TypeText:
		return []Operator{OpIs, OpIsNot, OpContains, OpNotContains, OpEmpty, OpNotEmpty}
	case TypeNumber:
		return []Operator{OpEq, OpNe, OpLt, OpLe, OpGt, OpGe, OpEmpty, OpNotEmpty}
	case TypeCheckbox:
		return []Operator{OpChecked, OpUnchecked}
	case TypeDate:
		return []Operator{OpIs, OpBefore, OpAfter, OpOnOrBefore, OpOnOrAfter, OpWithin, OpEmpty, OpNotEmpty}
	case TypeSelect:
		return []Operator{OpAnyOf, OpNoneOf, OpEmpty, OpNotEmpty}
	case TypeMultiSelect:
		return []Operator{OpAnyOf, OpAllOf, OpNoneOf, OpEmpty, OpNotEmpty}
	case TypeStatus:
		return []Operator{OpAnyOf, OpNoneOf, OpInCategory, OpNotInCategory, OpEmpty, OpNotEmpty}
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

// Categorical reports whether op takes category names as its operand:
// [OpInCategory] and [OpNotInCategory].
func (op Operator) Categorical() bool {
	return op == OpInCategory || op == OpNotInCategory
}

// Label returns how op reads on a column of type t, such as "is any of"
// for a Select, "has any of" for a Multi-select and "is" for a Status.
func (op Operator) Label(t ColumnType) string {
	if t == TypeStatus {
		switch op {
		case OpAnyOf:
			return "is"
		case OpNoneOf:
			return "is not"
		}
	}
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
	case OpInCategory:
		return "is in"
	case OpNotInCategory:
		return "is not in"
	}
	return string(op)
}

// Check reports whether f is well formed against the view's columns:
// every join is And or Or (or unset), and every condition uses an operator
// of its column's type, with the operand that operator needs. A condition
// whose column doesn't resolve (the service drops those) only has its
// operator's existence checked. Errors wrap [ErrInvalid].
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

// allOperators is every operator any type takes.
var allOperators = slices.Concat(
	Operators(TypeText), Operators(TypeNumber), Operators(TypeCheckbox),
	Operators(TypeDate), Operators(TypeSelect), Operators(TypeMultiSelect), Operators(TypeStatus))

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
		if err := c.Date.check(c.Op == OpWithin); err != nil {
			return fmt.Errorf("filter on %q: %w", col.Name, err)
		}
	case TypeSelect, TypeMultiSelect, TypeStatus:
		if len(c.Labels) == 0 {
			return fmt.Errorf("filter on %q has no options: %w", col.Name, ErrInvalid)
		}
	}
	return nil
}
