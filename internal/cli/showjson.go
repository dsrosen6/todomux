package cli

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/dsrosen6/todomux/internal/todo"
)

// These types are the JSON that `todomux show --json` prints, for the
// user's scripts. The README documents it, so a change here is one there. It
// isn't the network format (package wire), which goes by column IDs. From
// 0.1.0 on it only gains fields, except in a release marked as breaking.

type viewJSON struct {
	// View and Type are left out for a whole collection.
	View       string        `json:"view,omitempty"`
	Type       todo.ViewType `json:"type,omitempty"`
	Collection string        `json:"collection"`
	// Number holds a *float64 for a Number view, nil for no value, and
	// nothing for any other.
	Number any        `json:"number,omitzero"`
	Tasks  []taskJSON `json:"tasks"`
}

type taskJSON struct {
	ID    todo.TaskID `json:"id"`
	Title string      `json:"title"`
	// Done is left out when nothing marks the tasks done.
	Done    *bool       `json:"done,omitzero"`
	Columns columnsJSON `json:"columns"`
	Body    string      `json:"body"`
	Created string      `json:"created"`
	Updated string      `json:"updated"`
}

// columnsJSON are a task's custom columns, an object in the view's order.
type columnsJSON []columnJSON

type columnJSON struct {
	name  string
	value any
}

// MarshalJSONTo implements [json.MarshalerTo].
func (cs columnsJSON) MarshalJSONTo(enc *jsontext.Encoder) error {
	if err := enc.WriteToken(jsontext.BeginObject); err != nil {
		return err
	}
	for _, c := range cs {
		if err := enc.WriteToken(jsontext.String(c.name)); err != nil {
			return err
		}
		if err := json.MarshalEncode(enc, c.value); err != nil {
			return err
		}
	}
	return enc.WriteToken(jsontext.EndObject)
}

// jsonResult returns r, a view's or a whole collection's, with times in
// zone.
func jsonResult(r todo.ViewResult, zone *time.Location) viewJSON {
	out := viewJSON{Collection: r.Collection.Name, Tasks: []taskJSON{}}
	if r.View.ID != 0 {
		out.View, out.Type = r.View.Name, r.View.Type
	}
	// A view that was another type before may still have a check, which a
	// Number view doesn't use.
	_, checks := r.CheckColumn()
	if r.View.Type == todo.ViewNumber {
		out.Number, checks = r.Number, false
	}
	for _, t := range r.Tasks {
		tj := taskJSON{
			ID: t.ID, Title: t.Title, Columns: columnsJSON{}, Body: t.Body,
			Created: t.Created.In(zone).Format(time.RFC3339),
			Updated: t.Updated.In(zone).Format(time.RFC3339),
		}
		if checks {
			tj.Done = new(r.Checked(t))
		}
		for _, c := range r.Columns {
			if todo.IsCustom(c.ID) {
				v, _ := c.Value(t)
				tj.Columns = append(tj.Columns, columnJSON{c.Name, jsonValue(c.Column, v)})
			}
		}
		out.Tasks = append(out.Tasks, tj)
	}
	return out
}

// jsonValue returns v, a value of column c, as plain JSON: options and
// statuses by label, dates in ISO form, and nil for an empty value. A
// checkbox is never empty: it is ticked or not.
func jsonValue(c todo.Column, v todo.Value) any {
	if c.Type == todo.TypeCheckbox {
		ticked, _ := v.(todo.Checkbox)
		return bool(ticked)
	}
	if todo.IsEmpty(v) {
		return nil
	}
	label := func(id todo.OptionID) string {
		o, _ := c.Option(id)
		return o.Label
	}
	switch v := v.(type) {
	case todo.Text:
		return string(v)
	case todo.Number:
		return float64(v)
	case todo.Date:
		return v.String()
	case todo.Select:
		return label(todo.OptionID(v))
	case todo.Status:
		return label(todo.OptionID(v))
	case todo.MultiSelect:
		labels := make([]string, len(v))
		for i, id := range v {
			labels[i] = label(id)
		}
		return labels
	}
	return nil
}

type listJSON struct {
	Collections []collectionJSON `json:"collections"`
}

type collectionJSON struct {
	Name  string         `json:"name"`
	Views []viewNameJSON `json:"views"`
}

type viewNameJSON struct {
	Name string        `json:"name"`
	Type todo.ViewType `json:"type"`
}

func jsonList(list []listed) listJSON {
	out := listJSON{Collections: []collectionJSON{}}
	for _, c := range list {
		cj := collectionJSON{Name: c.Name, Views: []viewNameJSON{}}
		for _, v := range c.views {
			cj.Views = append(cj.Views, viewNameJSON{v.Name, v.Type})
		}
		out.Collections = append(out.Collections, cj)
	}
	return out
}

// writeJSON prints v indented. JSON has the control characters a terminal
// obeys escaped, but for DEL and the C1 set, which are escaped here: they
// can only be inside strings.
func writeJSON(w io.Writer, v any) error {
	b, err := json.Marshal(v, jsontext.WithIndent("  "), jsontext.AllowInvalidUTF8(true))
	if err != nil {
		return err
	}
	var out strings.Builder
	for _, r := range string(b) {
		if isControl(r) && r != '\n' {
			fmt.Fprintf(&out, `\u%04x`, r)
			continue
		}
		out.WriteRune(r)
	}
	out.WriteByte('\n')
	_, err = io.WriteString(w, out.String())
	return err
}
