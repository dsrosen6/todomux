package sqlite

import (
	"fmt"

	"github.com/dsrosen6/todomux/internal/todo"
)

// filterDefinition is a view's [todo.Filter] as stored: a group, whose
// conditions may themselves be groups. The MVP saves flat filters, but
// reading nested ones needs no change to saved views.
//
//	{"join":"and","conditions":[
//	  {"column":-2,"op":"contains","text":"milk"},
//	  {"group":{"join":"or","conditions":[…]}}]}
type filterDefinition struct {
	Join       todo.Join             `json:"join,omitempty"`
	Conditions []conditionDefinition `json:"conditions,omitempty"`
}

// conditionDefinition is one [todo.Condition]: a test of a column, or a
// nested group when Group is set. Only the operand the operator uses is
// written.
type conditionDefinition struct {
	Column todo.ColumnID `json:"column,omitzero"`
	Op     todo.Operator `json:"op,omitempty"`
	Text   string        `json:"text,omitempty"`
	Number float64       `json:"number,omitzero"`
	// Date is a fixed day, "2026-12-15". Relative dates (ticket 16) add
	// their own fields beside it.
	Date   string            `json:"date,omitempty"`
	Labels []string          `json:"labels,omitempty"`
	Group  *filterDefinition `json:"group,omitempty"`
}

func encodeFilter(f todo.Filter) filterDefinition {
	def := filterDefinition{Join: f.Join}
	for _, c := range f.Conditions {
		cd := conditionDefinition{Column: c.Column, Op: c.Op, Text: c.Text, Number: c.Number, Labels: c.Labels}
		if !c.Date.IsZero() {
			cd.Date = c.Date.Day.String()
		}
		if c.Group != nil {
			cd.Group = new(encodeFilter(*c.Group))
		}
		def.Conditions = append(def.Conditions, cd)
	}
	return def
}

func decodeFilter(def filterDefinition) (todo.Filter, error) {
	f := todo.Filter{Join: def.Join}
	for _, cd := range def.Conditions {
		c := todo.Condition{Column: cd.Column, Op: cd.Op, Text: cd.Text, Number: cd.Number, Labels: cd.Labels}
		if cd.Date != "" {
			d, err := todo.ParseDate(cd.Date)
			if err != nil {
				return todo.Filter{}, fmt.Errorf("filter: %w", err)
			}
			c.Date.Day = d
		}
		if cd.Group != nil {
			g, err := decodeFilter(*cd.Group)
			if err != nil {
				return todo.Filter{}, err
			}
			c.Group = &g
		}
		f.Conditions = append(f.Conditions, c)
	}
	return f, nil
}
