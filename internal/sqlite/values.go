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
		var enc any
		switch v := v.(type) {
		case todo.Text:
			if v == "" {
				continue
			}
			enc = string(v)
		case todo.Number:
			enc = float64(v)
		case todo.Checkbox:
			if !v {
				continue // unchecked is empty
			}
			enc = true
		case todo.Date:
			if v.IsZero() {
				continue
			}
			enc = v.String()
		case todo.Select:
			if v == 0 {
				continue
			}
			enc = int64(v)
		case todo.MultiSelect:
			if len(v) == 0 {
				continue
			}
			enc = []todo.OptionID(v)
		default:
			return "", fmt.Errorf("storing a %s value: %w", v.Type(), errors.ErrUnsupported)
		}
		data[strconv.FormatInt(int64(id), 10)] = enc
	}
	b, err := json.Marshal(data)
	if err != nil {
		return "", fmt.Errorf("encoding task values: %w", err)
	}
	return string(b), nil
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
	case todo.TypeMultiSelect:
		var ids []todo.OptionID
		err := json.Unmarshal(msg, &ids)
		return todo.MultiSelect(ids), err
	}
	return nil, fmt.Errorf("reading a %s value: %w", typ, errors.ErrUnsupported)
}

// columnConfig is the JSON stored in columns.config: the type-specific
// settings of a column.
type columnConfig struct {
	HasTime bool           `json:"has_time,omitzero"`
	Options []optionConfig `json:"options,omitempty"`
}

type optionConfig struct {
	ID    todo.OptionID `json:"id"`
	Label string        `json:"label"`
}

func encodeConfig(c todo.Column) (string, error) {
	cfg := columnConfig{HasTime: c.HasTime}
	for _, o := range c.Options {
		cfg.Options = append(cfg.Options, optionConfig(o))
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
	}
	for _, o := range cfg.Options {
		c.Options = append(c.Options, todo.Option(o))
	}
	return c, nil
}
