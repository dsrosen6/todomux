package sqlite

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"github.com/dsrosen6/todomux/internal/sqlite/sqlcgen"
	"github.com/dsrosen6/todomux/internal/todo"
)

// encodeValues returns the tasks.data JSON for a task's custom values: an
// object keyed by column ID as a string. Empty values are left out.
func encodeValues(values map[todo.ColumnID]todo.Value) (string, error) {
	data := make(map[string]any, len(values))
	for id, v := range values {
		enc, err := encodeValue(v)
		if err != nil {
			return "", err
		}
		if enc != nil {
			data[strconv.FormatInt(int64(id), 10)] = enc
		}
	}
	b, err := json.Marshal(data)
	if err != nil {
		return "", fmt.Errorf("encoding task values: %w", err)
	}
	return string(b), nil
}

// encodeValue returns v as it is stored in JSON, nil for an empty value.
func encodeValue(v todo.Value) (any, error) {
	switch v := v.(type) {
	case todo.Text:
		if v == "" {
			return nil, nil
		}
		return string(v), nil
	case todo.Number:
		return float64(v), nil
	case todo.Checkbox:
		if !v {
			return nil, nil // unchecked is empty
		}
		return true, nil
	case todo.Date:
		if v.IsZero() {
			return nil, nil
		}
		return v.String(), nil
	case todo.Select:
		if v == 0 {
			return nil, nil
		}
		return int64(v), nil
	case todo.Status:
		if v == 0 {
			return nil, nil
		}
		return int64(v), nil
	case todo.MultiSelect:
		if len(v) == 0 {
			return nil, nil
		}
		return []todo.OptionID(v), nil
	case nil:
		return nil, nil
	}
	return nil, fmt.Errorf("storing a %s value: %w", v.Type(), errors.ErrUnsupported)
}

// dayDefault is how a relative Date default is stored in
// collections.defaults, where a fixed value is stored as in tasks.data.
type dayDefault struct {
	Day string `json:"day"`
}

// encodeDefaults returns the collections.defaults JSON for a collection's
// defaults: an object keyed by column ID as a string, holding each value
// as tasks.data does, or a relative day as {"day": "today"}.
func encodeDefaults(defaults map[todo.ColumnID]todo.Default) (string, error) {
	data := make(map[string]any, len(defaults))
	for id, d := range defaults {
		enc, err := encodeValue(d.Value)
		if err != nil {
			return "", err
		}
		if d.Day != "" {
			enc = dayDefault{Day: d.Day}
		}
		if enc != nil {
			data[strconv.FormatInt(int64(id), 10)] = enc
		}
	}
	b, err := json.Marshal(data)
	if err != nil {
		return "", fmt.Errorf("encoding defaults: %w", err)
	}
	return string(b), nil
}

// decodeDefaults reads a collection's collections.defaults JSON. types
// gives the type of each of its columns; a key for any other column is
// ignored. It returns nil when there are no defaults.
func decodeDefaults(data string, types map[todo.ColumnID]todo.ColumnType) (map[todo.ColumnID]todo.Default, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(data), &raw); err != nil {
		return nil, fmt.Errorf("decoding defaults: %w", err)
	}
	var defaults map[todo.ColumnID]todo.Default
	for key, msg := range raw {
		n, err := strconv.ParseInt(key, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("decoding defaults: column key %q: %w", key, err)
		}
		id := todo.ColumnID(n)
		typ, ok := types[id]
		if !ok {
			continue
		}
		var d todo.Default
		var day dayDefault
		if typ == todo.TypeDate && json.Unmarshal(msg, &day) == nil {
			d.Day = day.Day
		} else if d.Value, err = decodeValue(typ, msg); err != nil {
			return nil, fmt.Errorf("decoding default for column %d: %w", id, err)
		}
		if defaults == nil {
			defaults = map[todo.ColumnID]todo.Default{}
		}
		defaults[id] = d
	}
	return defaults, nil
}

// decodeValues reads a task's tasks.data JSON. types gives the type of
// each column the task's collection has; a key for any other column is
// ignored. It returns nil when the task has no values.
func decodeValues(data string, types map[todo.ColumnID]todo.ColumnType) (map[todo.ColumnID]todo.Value, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(data), &raw); err != nil {
		return nil, fmt.Errorf("decoding task values: %w", err)
	}
	var values map[todo.ColumnID]todo.Value
	for key, msg := range raw {
		n, err := strconv.ParseInt(key, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("decoding task values: column key %q: %w", key, err)
		}
		id := todo.ColumnID(n)
		typ, ok := types[id]
		if !ok {
			continue
		}
		v, err := decodeValue(typ, msg)
		if err != nil {
			return nil, fmt.Errorf("decoding task value for column %d: %w", id, err)
		}
		if values == nil {
			values = map[todo.ColumnID]todo.Value{}
		}
		values[id] = v
	}
	return values, nil
}

func decodeValue(typ todo.ColumnType, msg json.RawMessage) (todo.Value, error) {
	switch typ {
	case todo.TypeText:
		var s string
		err := json.Unmarshal(msg, &s)
		return todo.Text(s), err
	case todo.TypeNumber:
		var f float64
		err := json.Unmarshal(msg, &f)
		if f == 0 {
			f = 0 // not the -0 that earlier versions stored
		}
		return todo.Number(f), err
	case todo.TypeCheckbox:
		var b bool
		err := json.Unmarshal(msg, &b)
		return todo.Checkbox(b), err
	case todo.TypeDate:
		var s string
		if err := json.Unmarshal(msg, &s); err != nil {
			return nil, err
		}
		return todo.ParseDate(s)
	case todo.TypeSelect:
		var id todo.OptionID
		err := json.Unmarshal(msg, &id)
		return todo.Select(id), err
	case todo.TypeStatus:
		var id todo.OptionID
		err := json.Unmarshal(msg, &id)
		return todo.Status(id), err
	case todo.TypeMultiSelect:
		var ids []todo.OptionID
		err := json.Unmarshal(msg, &ids)
		return todo.MultiSelect(ids), err
	}
	return nil, fmt.Errorf("reading a %s value: %w", typ, errors.ErrUnsupported)
}

// columnConfig is the JSON stored in columns.config: the type-specific
// settings of a column.
//
// A Status column's categories are
// {"categories": [{"id": n, "name": "...", "statuses": [{"id": n, "label": "...", "color": "red"}]}]}.
type columnConfig struct {
	HasTime    bool             `json:"has_time,omitzero"`
	Overdue    bool             `json:"overdue,omitzero"`
	Options    []optionConfig   `json:"options,omitempty"`
	Categories []categoryConfig `json:"categories,omitempty"`
}

type categoryConfig struct {
	ID       todo.CategoryID `json:"id"`
	Name     string          `json:"name"`
	Statuses []optionConfig  `json:"statuses,omitempty"`
}

type optionConfig struct {
	ID    todo.OptionID `json:"id"`
	Label string        `json:"label"`
	// Color is left out for [todo.ColorNone], as it is missing from columns
	// stored before options had colors.
	Color todo.Color `json:"color,omitzero"`
}

func encodeOption(o todo.Option) optionConfig {
	if o.Color == todo.ColorNone {
		o.Color = ""
	}
	return optionConfig(o)
}

func decodeOption(o optionConfig) todo.Option {
	o.Color = o.Color.OrNone()
	return todo.Option(o)
}

func encodeConfig(c todo.Column) (string, error) {
	cfg := columnConfig{HasTime: c.HasTime, Overdue: c.Overdue}
	for _, o := range c.Options {
		cfg.Options = append(cfg.Options, encodeOption(o))
	}
	for _, k := range c.Categories {
		kc := categoryConfig{ID: k.ID, Name: k.Name}
		for _, o := range k.Statuses {
			kc.Statuses = append(kc.Statuses, encodeOption(o))
		}
		cfg.Categories = append(cfg.Categories, kc)
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		return "", fmt.Errorf("encoding column %q: %w", c.Name, err)
	}
	return string(b), nil
}

// decodeColumn converts a columns row.
func decodeColumn(r sqlcgen.Column) (todo.Column, error) {
	var cfg columnConfig
	if err := json.Unmarshal([]byte(r.Config), &cfg); err != nil {
		return todo.Column{}, fmt.Errorf("decoding column %d: %w", r.ID, err)
	}
	c := todo.Column{
		ID:           todo.ColumnID(r.ID),
		CollectionID: todo.CollectionID(r.CollectionID),
		Name:         r.Name,
		Type:         todo.ColumnType(r.Type),
		HasTime:      cfg.HasTime,
		Overdue:      cfg.Overdue,
	}
	for _, o := range cfg.Options {
		c.Options = append(c.Options, decodeOption(o))
	}
	for _, kc := range cfg.Categories {
		k := todo.Category{ID: kc.ID, Name: kc.Name}
		for _, o := range kc.Statuses {
			k.Statuses = append(k.Statuses, decodeOption(o))
		}
		c.Categories = append(c.Categories, k)
	}
	return c, nil
}
