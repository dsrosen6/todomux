package mcpserver

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/dsrosen6/todomux/internal/todo"
)

// A filterArg is a [todo.Filter] with names for its columns, both as tools
// take one and as they give a view's.
type filterArg struct {
	Match      string         `json:"match,omitzero"` // matchAll if empty
	Conditions []conditionArg `json:"conditions"`
}

// How a filter's conditions combine: And, and Or.
const (
	matchAll = "all"
	matchAny = "any"
)

// A conditionArg is a [todo.Condition]: a test of a column or, with
// conditions of its own, a group.
type conditionArg struct {
	Column   string        `json:"column,omitzero"`
	Operator todo.Operator `json:"operator,omitzero"`
	Value    any           `json:"value,omitzero"`

	Match      string         `json:"match,omitzero"`
	Conditions []conditionArg `json:"conditions,omitzero"`
}

// types are the column types, in the order descriptions list them.
var types = []todo.ColumnType{todo.TypeText, todo.TypeNumber, todo.TypeCheckbox, todo.TypeDate, todo.TypeSelect, todo.TypeMultiSelect, todo.TypeStatus}

// filterSchema describes a filter to the assistant. Groups go one deep,
// which says all that any depth could and spares clients a schema that
// refers to itself. brief leaves out what operators and values there are by
// type, for a tool beside one that says it.
func filterSchema(brief bool) *jsonschema.Schema {
	var operators []any
	var byType []string
	for _, t := range types {
		var names []string
		for _, op := range todo.Operators(t) {
			names = append(names, string(op))
			if !slices.Contains(operators, any(string(op))) {
				operators = append(operators, string(op))
			}
		}
		byType = append(byType, string(t)+": "+strings.Join(names, ", "))
	}
	match := func(of string) *jsonschema.Schema {
		return &jsonschema.Schema{Type: "string", Enum: []any{matchAll, matchAny},
			Description: "whether a task must meet all of " + of + " (the default) or any of them"}
	}
	condition := func(brief bool) *jsonschema.Schema {
		c := &jsonschema.Schema{
			Type: "object",
			Properties: map[string]*jsonschema.Schema{
				"column": {Type: "string", Description: "the name of a column, built-in ones included"},
				"operator": {Type: "string", Enum: operators,
					Description: "the test, by the column's type. " + strings.Join(byType, "; ")},
				"value": {
					Types: []string{"string", "number", "array"}, Items: &jsonschema.Schema{Type: "string"},
					Description: `what to compare with; left out for empty, not_empty, checked and unchecked. ` +
						`Text: a string, case ignored. Number: a number. ` +
						`Date: a day, such as "2026-12-20", "today" or "3 days ago"; for within, a range: "this week", "last month", "next week", "past 7 days" or "next 30 days". ` +
						`Select, multi_select and status: a list of option or status names; for in_category and not_in_category, of a status column's categories`,
				},
			},
			PropertyOrder:        []string{"column", "operator", "value", "match", "conditions"},
			AdditionalProperties: &jsonschema.Schema{Not: &jsonschema.Schema{}},
		}
		if brief {
			for _, p := range c.Properties {
				p.Description = ""
			}
		}
		return c
	}
	inner := condition(true)
	inner.Properties["operator"].Enum = nil // as the outer one's
	inner.Required = []string{"column", "operator"}
	outer := condition(brief)
	outer.Description = "a test of one column (column, operator, value), or a group of tests (match, conditions)"
	outer.Properties["match"] = match("the group")
	outer.Properties["conditions"] = &jsonschema.Schema{Type: "array", Items: inner, Description: "for a group in place of a test: its tests"}
	f := &jsonschema.Schema{
		Type: "object",
		Properties: map[string]*jsonschema.Schema{
			"match":      match("the conditions"),
			"conditions": {Type: "array", Items: outer},
		},
		PropertyOrder:        []string{"match", "conditions"},
		Required:             []string{"conditions"},
		AdditionalProperties: &jsonschema.Schema{Not: &jsonschema.Schema{}},
		Examples: []any{map[string]any{"conditions": []any{
			map[string]any{"column": "Due", "operator": todo.OpWithin, "value": "this week"},
			map[string]any{"column": "Done", "operator": todo.OpUnchecked},
		}}},
	}
	if brief {
		f.Examples = nil
	}
	return f
}

// filter reads f, a filter of t's tasks.
func (s *server) filter(t table, f filterArg) (todo.Filter, error) {
	var out todo.Filter
	switch f.Match {
	case "", matchAll:
	case matchAny:
		out.Join = todo.Or
	default:
		return out, fmt.Errorf("match is %q or %q, not %q", matchAll, matchAny, f.Match)
	}
	for _, a := range f.Conditions {
		c, err := s.condition(t, a)
		if err != nil {
			return out, err
		}
		out.Conditions = append(out.Conditions, c)
	}
	return out, nil
}

func (s *server) condition(t table, a conditionArg) (todo.Condition, error) {
	none := todo.Condition{}
	if a.Conditions != nil || a.Match != "" {
		if a.Column != "" || a.Operator != "" || a.Value != nil {
			return none, fmt.Errorf("a condition is a test (column, operator, value) or a group (match, conditions), not both: %q is", a.Column)
		}
		g, err := s.filter(t, filterArg{a.Match, a.Conditions})
		if err != nil {
			return none, err
		}
		return todo.Condition{Group: &g}, nil
	}
	c, err := t.column(a.Column)
	if err != nil {
		return none, err
	}
	if ops := todo.Operators(c.Type); !slices.Contains(ops, a.Operator) {
		names := make([]string, len(ops))
		for i, op := range ops {
			names[i] = string(op)
		}
		return none, fmt.Errorf("column %q is %s, which has no operator %q; it has %s", c.Name, c.Type, a.Operator, quoted(names))
	}
	out := todo.Condition{Column: c.ID, Op: a.Operator}
	if !a.Operator.TakesOperand() {
		return out, nil // a value with it changes nothing
	}
	wrong := func(want string) error {
		got, _ := json.Marshal(a.Value)
		return fmt.Errorf("column %q: %s takes %s, not %s", c.Name, a.Operator, want, got)
	}
	var ok bool
	switch c.Type {
	case todo.TypeText:
		if out.Text, ok = a.Value.(string); !ok {
			return none, wrong("text")
		}
	case todo.TypeNumber:
		if out.Number, ok = number(a.Value); !ok {
			return none, wrong("a number")
		}
	case todo.TypeDate:
		text, _ := a.Value.(string)
		var err error
		if out.Date, ok, err = s.operand(text, a.Operator == todo.OpWithin); err != nil {
			return none, fmt.Errorf("column %q: %w", c.Name, err)
		} else if !ok {
			if a.Operator == todo.OpWithin {
				return none, wrong(`a range: "this week", "last week", "next month", "past 7 days" or "next 30 days", for example`)
			}
			return none, wrong(`a day: "2026-12-20", "today" or "3 days ago", for example`)
		}
	default:
		labels, ok := texts(a.Value)
		if !ok || len(labels) == 0 {
			return none, wrong("a list of names")
		}
		for _, l := range labels {
			name := ""
			if a.Operator.Categorical() {
				k, err := category(c, l)
				if err != nil {
					return none, err
				}
				name = k.Name
			} else {
				o, err := option(c, l)
				if err != nil {
					return none, err
				}
				name = o.Label
			}
			out.Labels = append(out.Labels, name)
		}
	}
	return out, nil
}

// operand reads what a date is compared with: a range if within is set,
// and otherwise a day. Words that [todo.ParseRelative] doesn't read, such
// as "next friday", mean the day they name now. It reports false for what
// isn't one, and returns an error for the one day that can't be used.
func (s *server) operand(text string, within bool) (todo.DateOperand, bool, error) {
	if rel, ok := todo.ParseRelative(text); ok {
		return rel, rel.IsRange() == within, nil
	}
	d, err := s.date(text, false)
	switch {
	case errors.Is(err, todo.ErrNoDay) && !within:
		return todo.DateOperand{}, false, err
	case err != nil || d.IsZero() || within:
		return todo.DateOperand{}, false, nil
	}
	return todo.DateOperand{Day: d.DateOnly()}, true, nil
}

// filterOf returns f as [server.filter] reads it, or nil for none.
func (t table) filterOf(f todo.Filter) *filterArg {
	if f.IsZero() {
		return nil
	}
	out := &filterArg{Match: matchAll}
	if f.Join == todo.Or {
		out.Match = matchAny
	}
	for _, c := range f.Conditions {
		if c.Group != nil {
			a := conditionArg{Match: matchAll}
			if g := t.filterOf(*c.Group); g != nil {
				a.Match, a.Conditions = g.Match, g.Conditions
			}
			out.Conditions = append(out.Conditions, a)
			continue
		}
		out.Conditions = append(out.Conditions, t.conditionOf(c))
	}
	return out
}

// conditionOf returns c, a test of one column.
func (t table) conditionOf(c todo.Condition) conditionArg {
	a := conditionArg{Column: t.nameOf(c.Column), Operator: c.Op}
	if c.Op.TakesOperand() {
		a.Value = t.operandOf(c)
	}
	return a
}

func (t table) operandOf(c todo.Condition) any {
	col, _ := t.column(t.nameOf(c.Column))
	switch col.Type {
	case todo.TypeText:
		return c.Text
	case todo.TypeNumber:
		return c.Number
	case todo.TypeDate:
		return c.Date.String()
	}
	return c.Labels
}

// A sortArg is a [todo.Sort] by a column's name.
type sortArg struct {
	Column     string `json:"column" jsonschema:"the name of a column, built-in ones included"`
	Descending bool   `json:"descending,omitzero" jsonschema:"largest, latest or Z first; tasks with no value come last either way"`
}

// sorts reads list, an order of t's tasks.
func (t table) sorts(list []sortArg) ([]todo.Sort, error) {
	var out []todo.Sort
	for _, a := range list {
		c, err := t.column(a.Column)
		if err != nil {
			return nil, err
		}
		if !c.Sortable() {
			var names []string
			for _, c := range t.columns() {
				if c.Sortable() {
					names = append(names, c.Name)
				}
			}
			return nil, fmt.Errorf("tasks can't be sorted by column %q; they can by %s", c.Name, quoted(names))
		}
		out = append(out, todo.Sort{Column: c.ID, Desc: a.Descending})
	}
	return out, nil
}

// sortsOf returns sorts as [table.sorts] reads them.
func (t table) sortsOf(sorts []todo.Sort) []sortArg {
	var out []sortArg
	for _, s := range sorts {
		out = append(out, sortArg{t.nameOf(s.Column), s.Desc})
	}
	return out
}
