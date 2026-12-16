// Package values shows custom values as text and reads typed text back,
// the same way wherever a value is edited: a Table cell and the task
// page.
package values

import (
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/datefmt"
)

// Show returns column c's value v as text, the way it is typed: "" when
// empty, but a Checkbox shows its box either way. A Text value keeps its
// line breaks; Select, Multi-select and Status values show their labels.
func Show(c todo.Column, v todo.Value, dates datefmt.Format) string {
	if c.Type == todo.TypeCheckbox {
		checked, _ := v.(todo.Checkbox)
		return Box(bool(checked))
	}
	switch v := v.(type) {
	case todo.Text:
		return string(v)
	case todo.Number:
		return strconv.FormatFloat(float64(v), 'f', -1, 64)
	case todo.Date:
		return dates.Show(v)
	case todo.Select:
		return Label(c, todo.OptionID(v))
	case todo.Status:
		return Label(c, todo.OptionID(v))
	case todo.MultiSelect:
		labels := make([]string, len(v))
		for i, id := range v {
			labels[i] = Label(c, id)
		}
		return strings.Join(labels, ", ")
	}
	return ""
}

// Box is a Checkbox as text: "[x]" checked, "[ ]" not.
func Box(checked bool) string {
	if checked {
		return "[x]"
	}
	return "[ ]"
}

// Label returns the label of option (or status) id of column c, or "?"
// when it has none.
func Label(c todo.Column, id todo.OptionID) string {
	if o, ok := c.Option(id); ok {
		return o.Label
	}
	return "?"
}

// Typed reports whether values of type t are edited by typing text:
// Text, Number and Date.
func Typed(t todo.ColumnType) bool {
	switch t {
	case todo.TypeText, todo.TypeNumber, todo.TypeDate:
		return true
	}
	return false
}

// Parse reads text typed as a value of column c. Blank text is an empty
// value (nil). A Text value is kept as typed, line breaks included; a
// Number that doesn't parse is an error to show the user. A Date is read
// in the format dates, words such as "fri" resolved at now to a fixed
// date, and can have a time of day only if c has one.
func Parse(c todo.Column, s string, dates datefmt.Format, now time.Time, weekStart time.Weekday) (todo.Value, error) {
	switch c.Type {
	case todo.TypeText:
		if strings.TrimSpace(s) == "" {
			return nil, nil
		}
		return todo.Text(s), nil
	case todo.TypeNumber:
		s = strings.TrimSpace(s)
		if s == "" {
			return nil, nil
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, fmt.Errorf("%q isn't a number", s)
		}
		return todo.Number(f), nil
	case todo.TypeDate:
		d, err := dates.ParseAt(s, now, weekStart)
		switch {
		case err != nil:
			return nil, err
		case d.IsZero():
			return nil, nil
		case d.HasTime && !c.HasTime:
			return nil, fmt.Errorf("%s has no time of day: type a date only, like %s", c.Name, dates.Example(false))
		}
		return d, nil
	}
	return nil, fmt.Errorf("%s values can't be typed", c.Type)
}

// Patch is the change that gives column id the value v: clearing it
// when v is nil. The body, a built-in column, has a field of its own.
func Patch(id todo.ColumnID, v todo.Value) todo.TaskPatch {
	if id == todo.BodyColumnID {
		text, _ := v.(todo.Text)
		return todo.TaskPatch{Body: new(string(text))}
	}
	if v == nil {
		return todo.TaskPatch{Clear: []todo.ColumnID{id}}
	}
	return todo.TaskPatch{Set: map[todo.ColumnID]todo.Value{id: v}}
}

// Changes reports whether p changes t.
func Changes(t todo.Task, p todo.TaskPatch) bool {
	if p.Title != nil && *p.Title != t.Title {
		return true
	}
	if p.Body != nil && *p.Body != t.Body {
		return true
	}
	for _, id := range p.Clear {
		if _, ok := t.Values[id]; ok {
			return true
		}
	}
	for id, v := range p.Set {
		if old, ok := t.Values[id]; !ok || !reflect.DeepEqual(old, v) {
			return true
		}
	}
	return false
}
