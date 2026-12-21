package local

import (
	"context"
	"fmt"
	"maps"
	"reflect"
	"time"

	"github.com/dsrosen6/todomux/internal/todo"
)

// SetDefault implements [todo.Service].
func (s *Service) SetDefault(ctx context.Context, id todo.ColumnID, d todo.Default) (todo.Collection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var c todo.Collection
	err := s.store.InTx(ctx, func(tx Store) error {
		col, err := tx.GetColumn(ctx, id)
		if err != nil {
			return err
		}
		if d, err = cleanDefault(col, d); err != nil {
			return err
		}
		if c, err = collection(ctx, tx, col.CollectionID); err != nil {
			return err
		}
		c.Defaults = withDefault(c.Defaults, id, d)
		return tx.SetDefaults(ctx, c.ID, c.Defaults)
	})
	if err != nil {
		return todo.Collection{}, err
	}
	s.events.publish(todo.Event{Kind: todo.CollectionUpdated, CollectionID: c.ID})
	return c, nil
}

// SetBodyDefault implements [todo.Service].
func (s *Service) SetBodyDefault(ctx context.Context, id todo.CollectionID, body string) (todo.Collection, error) {
	body = lines(body)
	s.mu.Lock()
	defer s.mu.Unlock()

	c, err := collection(ctx, s.store, id)
	if err != nil {
		return todo.Collection{}, err
	}
	if c.BodyDefault == body {
		return c, nil
	}
	if err := s.store.SetBodyDefault(ctx, id, body); err != nil {
		return todo.Collection{}, err
	}
	c.BodyDefault = body
	s.events.publish(todo.Event{Kind: todo.CollectionUpdated, CollectionID: c.ID})
	return c, nil
}

// cleanDefault checks d against its column c and returns it in the form
// it is stored in: the zero Default when it gives nothing.
func cleanDefault(c todo.Column, d todo.Default) (todo.Default, error) {
	if d.Day != "" {
		if c.Type != todo.TypeDate {
			return todo.Default{}, fmt.Errorf("column %q is %s: only a Date column's default can be a relative day: %w", c.Name, c.Type, todo.ErrInvalid)
		}
		if !todo.IsEmpty(d.Value) {
			return todo.Default{}, fmt.Errorf("column %q: a default is a value or a relative day, not both: %w", c.Name, todo.ErrInvalid)
		}
		day, ok := todo.RelativeDay(d.Day)
		if !ok {
			return todo.Default{}, fmt.Errorf("column %q: %q isn't a relative day like today, tomorrow or fri: %w", c.Name, d.Day, todo.ErrInvalid)
		}
		return todo.Default{Day: day}, nil
	}
	if d.Value == nil {
		return todo.Default{}, nil
	}
	v, err := cleanValue(c, d.Value)
	if err != nil {
		return todo.Default{}, err
	}
	if todo.IsEmpty(v) {
		return todo.Default{}, nil
	}
	return todo.Default{Value: v}, nil
}

// withDefault returns a copy of defaults with column id's default set to
// d, or removed when d is zero.
func withDefault(defaults map[todo.ColumnID]todo.Default, id todo.ColumnID, d todo.Default) map[todo.ColumnID]todo.Default {
	out := maps.Clone(defaults)
	if out == nil {
		out = map[todo.ColumnID]todo.Default{}
	}
	if d.IsZero() {
		delete(out, id)
	} else {
		out[id] = d
	}
	return nilIfEmpty(out)
}

// dropDefault removes column c's default, if it has one, inside tx.
func dropDefault(ctx context.Context, tx Store, c todo.Column) error {
	coll, err := collection(ctx, tx, c.CollectionID)
	if err != nil {
		return err
	}
	if _, ok := coll.Defaults[c.ID]; !ok {
		return nil
	}
	return tx.SetDefaults(ctx, coll.ID, withDefault(coll.Defaults, c.ID, todo.Default{}))
}

// migrateDefault brings the default of column old, now changed to c, in
// line with it, as [Service.migrateValues] does task values: a deleted
// option leaves it, and turning HasTime off cuts the time from a date.
func migrateDefault(ctx context.Context, tx Store, old, c todo.Column) error {
	coll, err := collection(ctx, tx, c.CollectionID)
	if err != nil {
		return err
	}
	d, ok := coll.Defaults[c.ID]
	if !ok || d.Value == nil {
		return nil
	}
	nv := migrateValue(d.Value, deletedOptions(old, c), old.HasTime && !c.HasTime)
	if reflect.DeepEqual(nv, d.Value) {
		return nil
	}
	return tx.SetDefaults(ctx, coll.ID, withDefault(coll.Defaults, c.ID, todo.Default{Value: nv}))
}

// applyDefaults returns values with the defaults of coll, resolved at now
// with weeks starting on weekStart, for every column values leaves out. A
// column values gives an empty value (nil included) gets no default; the
// empty value is dropped later.
func applyDefaults(coll todo.Collection, values map[todo.ColumnID]todo.Value, now time.Time, weekStart time.Weekday) map[todo.ColumnID]todo.Value {
	defaults := coll.ResolveDefaults(now, weekStart)
	if len(defaults) == 0 {
		return values
	}
	out := maps.Clone(values)
	if out == nil {
		out = map[todo.ColumnID]todo.Value{}
	}
	for id, v := range defaults {
		if _, given := values[id]; !given {
			out[id] = v
		}
	}
	return out
}
