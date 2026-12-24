// Package values shows custom values as text and reads typed text back,
// the same way wherever a value is edited: a Table cell and the task
// page.
package values

import (
	"fmt"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"charm.land/lipgloss/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/datefmt"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// separator goes between the labels of a Multi-select value.
const separator = ", "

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
		return strings.Join(labels, separator)
	}
	return ""
}

// Colors returns the color of each rune of column c's value v as [Show] has
// it: those of the labels of a Select, Multi-select or Status value, whose
// commas are plain. It is nil when there are none.
func Colors(c todo.Column, v todo.Value) []todo.Color {
	var ids []todo.OptionID
	switch v := v.(type) {
	case todo.Select:
		ids = []todo.OptionID{todo.OptionID(v)}
	case todo.Status:
		ids = []todo.OptionID{todo.OptionID(v)}
	case todo.MultiSelect:
		ids = v
	}
	var out []todo.Color
	colored := false
	for i, id := range ids {
		if i > 0 {
			out = append(out, slices.Repeat([]todo.Color{todo.ColorNone}, len(separator))...)
		}
		o, _ := c.Option(id)
		color := o.Color.OrNone()
		colored = colored || color != todo.ColorNone
		out = append(out, slices.Repeat([]todo.Color{color}, utf8.RuneCountInString(Label(c, id)))...)
	}
	if !colored {
		return nil
	}
	return out
}

// LineColors is [Colors] for value v as drawn on lines (see
// [textfield.Origins]): the colors of each line's runes. It is nil when there
// are none.
func LineColors(c todo.Column, v todo.Value, shown string, lines []string) [][]todo.Color {
	colors := Colors(c, v)
	if colors == nil {
		return nil
	}
	origins, _ := textfield.Origins(shown, lines)
	out := make([][]todo.Color, len(lines))
	for i, line := range origins {
		out[i] = make([]todo.Color, len(line))
		for j, at := range line {
			out[i][j] = todo.ColorNone
			if at >= 0 && at < len(colors) {
				out[i][j] = colors[at]
			}
		}
	}
	return out
}

// Paint draws lines, which are column c's value v as drawn (shown, wrapped
// or cut short), each label in the look of its color and the rest in that of
// [todo.ColorNone].
func Paint(c todo.Column, v todo.Value, shown string, lines []string, look func(todo.Color) lipgloss.Style) []string {
	colors := LineColors(c, v, shown, lines)
	out := make([]string, len(lines))
	for i, l := range lines {
		if colors == nil {
			out[i] = look(todo.ColorNone).Render(l)
			continue
		}
		out[i] = widget.PaintRunes(l, func(from, _ int) todo.Color { return colors[i][from] }, look)
	}
	return out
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
		if f == 0 {
			f = 0 // "-0" shows as 0 before it is saved too
		}
		return todo.Number(f), nil
	case todo.TypeDate:
		d, err := dates.ParseAt(s, now, weekStart, c.HasTime)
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

// Toggles are the edits that tick those of tasks that ticked says aren't, or
// untick them all if all of them are. toggle is the change that flips one task;
// one that it leaves as it is has no edit.
func Toggles(tasks []todo.Task, ticked func(todo.Task) bool, toggle func(todo.Task) todo.TaskPatch) []widget.TaskEdit {
	flip := slices.DeleteFunc(slices.Clone(tasks), ticked)
	if len(flip) == 0 {
		flip = tasks
	}
	var edits []widget.TaskEdit
	for _, t := range flip {
		if p := toggle(t); Changes(t, p) {
			edits = append(edits, widget.TaskEdit{Task: t, Patch: p})
		}
	}
	return edits
}
