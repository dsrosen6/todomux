package mcpserver

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/datefmt"
)

// values are the values given for a task's columns, by column name.
type values map[string]any

func valuesSchema() *jsonschema.Schema {
	return &jsonschema.Schema{
		Type: "object",
		AdditionalProperties: &jsonschema.Schema{
			Types: []string{"string", "number", "boolean", "array", "null"},
			Items: &jsonschema.Schema{Type: "string"},
		},
		Examples: []any{map[string]any{"Due": "next friday", "Estimate": 2.5, "Urgent": true, "Status": "Doing", "Tags": []string{"Home", "Errand"}, "Client": nil}},
	}
}

// A field is a name and its value, for JSON objects in an order of their
// own: a collection's columns stay in theirs.
type field struct {
	name  string
	value any
}

type fields []field

// MarshalJSONTo implements [json.MarshalerTo].
func (fs fields) MarshalJSONTo(enc *jsontext.Encoder) error {
	if err := enc.WriteToken(jsontext.BeginObject); err != nil {
		return err
	}
	for _, f := range fs {
		if err := enc.WriteToken(jsontext.String(f.name)); err != nil {
			return err
		}
		if err := json.MarshalEncode(enc, f.value); err != nil {
			return err
		}
	}
	return enc.WriteToken(jsontext.EndObject)
}

// encode returns v, a value of column c, as plain JSON that [server.decode]
// reads back as v.
func encode(c todo.Column, v todo.Value) any {
	switch v := v.(type) {
	case todo.Text:
		return string(v)
	case todo.Number:
		return float64(v)
	case todo.Checkbox:
		return bool(v)
	case todo.Date:
		return v.String()
	case todo.Select:
		o, _ := c.Option(todo.OptionID(v))
		return o.Label
	case todo.Status:
		o, _ := c.Option(todo.OptionID(v))
		return o.Label
	case todo.MultiSelect:
		labels := make([]string, 0, len(v))
		for _, id := range v {
			if o, ok := c.Option(id); ok {
				labels = append(labels, o.Label)
			}
		}
		return labels
	}
	return nil
}

// takes says what a column of c's type is given, for errors.
func takes(c todo.Column) string {
	switch c.Type {
	case todo.TypeNumber:
		return "a number such as 2.5"
	case todo.TypeCheckbox:
		return "true or false"
	case todo.TypeDate:
		if c.HasTime {
			return `a date such as "2026-12-20", "2026-12-20T14:30" or "tomorrow 2pm"`
		}
		return `a date such as "2026-12-20" or "next friday"`
	case todo.TypeSelect:
		return "the name of one of its options"
	case todo.TypeMultiSelect:
		return "a list of names of its options"
	case todo.TypeStatus:
		return "the name of one of its statuses"
	}
	return "text"
}

// decode reads v, a value given for custom column c. The result is nil for
// an empty value.
func (s *server) decode(c todo.Column, v any) (todo.Value, error) {
	return decode(c, v, s.date, ", or null to leave it empty")
}

// ReadValue reads v for custom column c as tools read it, for `todomux add`.
// Dates in words count from now, with weeks starting on weekStart. Its errors
// say what the column takes, but not null, which a command can't be given.
func ReadValue(c todo.Column, v any, now time.Time, weekStart time.Weekday) (todo.Value, error) {
	return decode(c, v, func(text string, withTime bool) (todo.Date, error) {
		return readDate(text, now, weekStart, withTime)
	}, "")
}

// decode is [server.decode], reading dates with date. orEmpty is what its
// errors add to what the column takes: how to leave it empty.
func decode(c todo.Column, v any, date func(text string, withTime bool) (todo.Date, error), orEmpty string) (todo.Value, error) {
	wrong := func() error {
		got, _ := json.Marshal(v)
		return fmt.Errorf("column %q takes %s%s, not %s", c.Name, takes(c), orEmpty, got)
	}
	if v == nil {
		return nil, nil
	}
	text, isText := v.(string)
	if isText && strings.TrimSpace(text) == "" && c.Type != todo.TypeText {
		return nil, nil
	}
	var out todo.Value
	switch c.Type {
	case todo.TypeText:
		if !isText {
			return nil, wrong()
		}
		out = todo.Text(text)
	case todo.TypeNumber:
		n, ok := number(v)
		if !ok {
			return nil, wrong()
		}
		out = todo.Number(n)
	case todo.TypeCheckbox:
		b, ok := v.(bool)
		if !ok {
			return nil, wrong()
		}
		out = todo.Checkbox(b)
	case todo.TypeDate:
		if !isText {
			return nil, wrong()
		}
		d, err := date(text, c.HasTime)
		if err != nil {
			return nil, fmt.Errorf("column %q: %w", c.Name, err)
		}
		if d.HasTime && !c.HasTime {
			return nil, fmt.Errorf("column %q holds dates with no time of day: give %s", c.Name, d.DateOnly())
		}
		out = d
	case todo.TypeSelect, todo.TypeStatus:
		if !isText {
			return nil, wrong()
		}
		o, err := option(c, text)
		if err != nil {
			return nil, err
		}
		out = todo.Select(o.ID)
		if c.Type == todo.TypeStatus {
			out = todo.Status(o.ID)
		}
	case todo.TypeMultiSelect:
		labels, ok := texts(v)
		if !ok {
			return nil, wrong()
		}
		var ids todo.MultiSelect
		for _, l := range labels {
			o, err := option(c, l)
			if err != nil {
				return nil, err
			}
			if !slices.Contains(ids, o.ID) {
				ids = append(ids, o.ID)
			}
		}
		out = ids
	default:
		return nil, fmt.Errorf("column %q is of a type this version can't change", c.Name)
	}
	if todo.IsEmpty(out) {
		return nil, nil
	}
	return out, nil
}

// A given is a value that may be left out, which isn't the same as null.
type given struct {
	set   bool
	value any
}

// UnmarshalJSON is called for null too.
func (g *given) UnmarshalJSON(b []byte) error {
	g.set = true
	return json.Unmarshal(b, &g.value)
}

// defaultValue reads v, given as what column c starts as in new tasks: a
// value as [server.decode] takes it, except that a day in words that
// follow today, such as "tomorrow", stays those words.
func (s *server) defaultValue(c todo.Column, v any) (todo.Default, error) {
	if text, ok := v.(string); ok && c.Type == todo.TypeDate {
		if day, ok := todo.RelativeDay(text); ok {
			return todo.Default{Day: day}, nil
		}
		if datefmt.RelativeWithTime(text) {
			return todo.Default{}, fmt.Errorf(`column %q: a default counted from the day a task is added has no time of day: give a day such as "today", or a fixed date and time`, c.Name)
		}
	}
	value, err := s.decode(c, v)
	return todo.Default{Value: value}, err
}

// number reads a number, which some assistants put in quotes.
func number(v any) (float64, bool) {
	switch v := v.(type) {
	case float64:
		return v, true
	case string:
		n, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		return n, err == nil
	}
	return 0, false
}

// texts reads a list of texts, or a single one.
func texts(v any) ([]string, bool) {
	if s, ok := v.(string); ok {
		return []string{s}, true
	}
	list, ok := v.([]any)
	if !ok {
		return nil, false
	}
	out := make([]string, len(list))
	for i, e := range list {
		if out[i], ok = e.(string); !ok {
			return nil, false
		}
	}
	return out, true
}

// date reads a date as the app's date fields do, in ISO form or in words.
// Other forms, such as 12/5, could mean two days. withTime says that a time
// of day is wanted too, for the example in the error.
func (s *server) date(text string, withTime bool) (todo.Date, error) {
	return readDate(text, s.now(), s.query().WeekStart, withTime)
}

func readDate(text string, now time.Time, weekStart time.Weekday, withTime bool) (todo.Date, error) {
	return datefmt.Format{}.ParseAt(text, now, weekStart, withTime)
}

// A taskArg is what is given for a task's title, body and columns. What is
// left out isn't in it.
type taskArg struct {
	title, body *string
	// custom values by column: nil empties one.
	custom map[todo.ColumnID]todo.Value
}

// taskArg reads what is given for a task of t. Every mistake is reported,
// so that one more call can put them all right.
func (s *server) taskArg(t table, title, body *string, vals values) (taskArg, error) {
	out := taskArg{title: title, body: body, custom: map[todo.ColumnID]todo.Value{}}
	var errs []error
	seen := map[todo.ColumnID]bool{todo.TitleColumnID: title != nil, todo.BodyColumnID: body != nil}
	for _, name := range slices.Sorted(maps.Keys(vals)) {
		c, err := t.column(name)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if seen[c.ID] {
			errs = append(errs, fmt.Errorf("column %q is given twice", c.Name))
			continue
		}
		seen[c.ID] = true
		v := vals[name]
		switch {
		case todo.IsStamp(c.ID):
			errs = append(errs, fmt.Errorf("column %q can't be set: todomux keeps it", c.Name))
		case todo.IsBuiltIn(c.ID): // meant as the title or body argument
			text, ok := v.(string)
			if !ok && v != nil {
				errs = append(errs, fmt.Errorf("column %q takes text", c.Name))
				continue
			}
			if c.ID == todo.TitleColumnID {
				out.title = &text
			} else {
				out.body = &text
			}
		default:
			if out.custom[c.ID], err = s.decode(c, v); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return out, joined(errs)
}

// joined returns errs as one error on one line, or nil.
func joined(errs []error) error {
	if len(errs) == 0 {
		return nil
	}
	var texts []string
	for _, e := range errs {
		texts = append(texts, e.Error())
	}
	return errors.New(strings.Join(texts, "; "))
}

// tooLong is the length in bytes from which a text value is left out of a
// list of tasks: never cut short, as it could be sent back that way.
const tooLong = 500

// A taskResult is a task as tools give it.
type taskResult struct {
	ID         todo.TaskID `json:"id"`
	Collection string      `json:"collection,omitzero"`
	Title      string      `json:"title"`
	// Done is what Done when says, nil when nothing marks tasks done.
	Done *bool `json:"done,omitzero"`
	// Values are the custom columns' that aren't empty.
	Values fields `json:"values,omitzero"`
	// HasBody marks a body a list leaves out, and TooLong names the
	// columns whose values it does.
	HasBody bool     `json:"has_body,omitzero"`
	TooLong []string `json:"too_long,omitzero"`
	Body    string   `json:"body,omitzero"`
	Created string   `json:"created,omitzero"`
	Updated string   `json:"updated,omitzero"`
	// Views are those showing the task.
	Views []string `json:"views,omitzero"`
	// Unchanged marks a task that was already as asked.
	Unchanged bool `json:"unchanged,omitzero"`
}

// listed returns t as a list gives it: with the values of cols alone.
func listed(t todo.Task, cols []todo.ViewColumn) taskResult {
	r := taskResult{ID: t.ID, Title: t.Title, HasBody: t.Body != ""}
	for _, c := range cols {
		v, ok := c.Value(t)
		switch {
		case !ok:
		case c.ID == todo.CreatedColumnID:
			r.Created = stamp(t.Created)
		case c.ID == todo.UpdatedColumnID:
			r.Updated = stamp(t.Updated)
		case !todo.IsCustom(c.ID):
		default:
			if text, isText := v.(todo.Text); isText && len(text) > tooLong {
				r.TooLong = append(r.TooLong, c.Name)
				continue
			}
			r.Values = append(r.Values, field{c.Name, encode(c.Column, v)})
		}
	}
	return r
}

// whole returns task, one of t's, in full.
func (t table) whole(task todo.Task) taskResult {
	r := taskResult{ID: task.ID, Collection: t.Name, Title: task.Title, Body: task.Body,
		Created: stamp(task.Created), Updated: stamp(task.Updated)}
	for _, c := range t.custom {
		if v, ok := task.Values[c.ID]; ok {
			r.Values = append(r.Values, field{c.Name, encode(c, v)})
		}
	}
	return r
}

// brief returns task as a change reports it: as a list does, with every
// custom column.
func (t table) brief(task todo.Task) taskResult {
	return listed(task, shown(t.custom))
}

// shown returns cols as a view that shows them has them.
func shown(cols []todo.Column) []todo.ViewColumn {
	out := make([]todo.ViewColumn, len(cols))
	for i, c := range cols {
		out[i] = todo.ViewColumn{Column: c}
	}
	return out
}

// stamp writes a time as a Date with a time of day is written: the user's
// wall clock.
func stamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return todo.DateOf(t, true).String()
}
