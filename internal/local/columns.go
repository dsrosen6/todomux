package local

import (
	"context"
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"strings"

	"github.com/dsrosen6/todomux/internal/todo"
)

// ListColumns implements [todo.Service].
func (s *Service) ListColumns(ctx context.Context, id todo.CollectionID) ([]todo.Column, error) {
	collections, err := s.store.ListCollections(ctx)
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(collections, func(c todo.Collection) bool { return c.ID == id }) {
		return nil, fmt.Errorf("collection %d: %w", id, todo.ErrNotFound)
	}
	return s.store.ListColumns(ctx, id)
}

// AddColumn implements [todo.Service].
func (s *Service) AddColumn(ctx context.Context, c todo.Column) (todo.Column, error) {
	if !c.Type.Valid() {
		return todo.Column{}, fmt.Errorf("column type %q: %w", c.Type, todo.ErrInvalid)
	}
	c.ID = 0
	c.Options = slices.Clone(c.Options)
	for i := range c.Options {
		c.Options[i].ID = 0
	}
	if err := cleanColumn(&c, nil); err != nil {
		return todo.Column{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := checkColumnName(ctx, s.store, c); err != nil {
		return todo.Column{}, err
	}
	c, err := s.store.CreateColumn(ctx, c)
	if err != nil {
		return todo.Column{}, err
	}
	s.events.publish(todo.Event{Kind: todo.ColumnCreated, CollectionID: c.CollectionID})
	return c, nil
}

// UpdateColumn implements [todo.Service].
func (s *Service) UpdateColumn(ctx context.Context, c todo.Column) (todo.Column, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var (
		changed []todo.Task
		views   []todo.ViewID
	)
	err := s.store.InTx(ctx, func(tx Store) error {
		old, err := tx.GetColumn(ctx, c.ID)
		if err != nil {
			return err
		}
		return s.updateColumn(ctx, tx, old, &c, &changed, &views)
	})
	if err != nil {
		return todo.Column{}, err
	}
	s.events.publish(todo.Event{Kind: todo.ColumnUpdated, CollectionID: c.CollectionID})
	for _, t := range changed {
		s.events.publish(taskEvent(todo.TaskUpdated, t))
	}
	for _, id := range views {
		s.events.publish(todo.Event{Kind: todo.ViewUpdated, ViewID: id})
	}
	return c, nil
}

// updateColumn changes column old to c inside tx, adding the tasks whose
// values it changes to changed and the views whose filters it changes to
// views.
func (s *Service) updateColumn(ctx context.Context, tx Store, old todo.Column, c *todo.Column, changed *[]todo.Task, views *[]todo.ViewID) error {
	if c.Type != old.Type {
		return fmt.Errorf("column %q is %s: changing a column's type isn't supported; delete the column and add it again: %w",
			old.Name, old.Type, todo.ErrInvalid)
	}
	c.CollectionID = old.CollectionID
	if err := cleanColumn(c, old.Options); err != nil {
		return err
	}
	if err := checkColumnName(ctx, tx, *c); err != nil {
		return err
	}
	if err := tx.UpdateColumn(ctx, *c); err != nil {
		return err
	}
	tasks, err := s.migrateValues(ctx, tx, old, *c)
	if err != nil {
		return err
	}
	*changed = append(*changed, tasks...)
	vs, err := relabel(ctx, tx, old.Options, *c)
	*views = append(*views, vs...)
	return err
}

// migrateValues brings the values of column old, now changed to c, in
// line with it: deleted options leave every task's value, and turning
// HasTime off cuts the time from every date. It returns the tasks it
// changed.
func (s *Service) migrateValues(ctx context.Context, tx Store, old, c todo.Column) ([]todo.Task, error) {
	var deleted []todo.OptionID
	for _, o := range old.Options {
		if _, ok := c.Option(o.ID); !ok {
			deleted = append(deleted, o.ID)
		}
	}
	cutTime := old.HasTime && !c.HasTime
	if len(deleted) == 0 && !cutTime {
		return nil, nil
	}

	tasks, err := tx.ListTasks(ctx, c.CollectionID)
	if err != nil {
		return nil, err
	}
	now := s.now()
	var changed []todo.Task
	for _, t := range tasks {
		v, ok := t.Values[c.ID]
		if !ok {
			continue
		}
		var nv todo.Value
		switch v := v.(type) {
		case todo.Date:
			nv = v
			if cutTime {
				nv = v.DateOnly()
			}
		case todo.Select:
			nv = v
			if slices.Contains(deleted, todo.OptionID(v)) {
				nv = todo.Select(0)
			}
		case todo.MultiSelect:
			nv = slices.DeleteFunc(slices.Clone(v), func(id todo.OptionID) bool { return slices.Contains(deleted, id) })
		default:
			continue
		}
		if reflect.DeepEqual(nv, v) {
			continue
		}
		t.Values = maps.Clone(t.Values)
		if isEmpty(nv) {
			delete(t.Values, c.ID)
		} else {
			t.Values[c.ID] = nv
		}
		t.Values = nilIfEmpty(t.Values)
		if err := tx.UpdateTask(ctx, t, now); err != nil {
			return nil, err
		}
		changed = append(changed, t)
	}
	return changed, nil
}

// DeleteColumn implements [todo.Service].
func (s *Service) DeleteColumn(ctx context.Context, id todo.ColumnID) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	var (
		c     todo.Column
		views []todo.ViewID
	)
	err := s.store.InTx(ctx, func(tx Store) error {
		var err error
		if c, err = tx.GetColumn(ctx, id); err != nil {
			return err
		}
		if views, err = unref(ctx, tx, c, false); err != nil {
			return err
		}
		if err := tx.DeleteColumn(ctx, id); err != nil {
			return err
		}
		return tx.ClearValues(ctx, c)
	})
	if err != nil {
		return err
	}
	s.events.publish(todo.Event{Kind: todo.ColumnDeleted, CollectionID: c.CollectionID})
	for _, id := range views {
		s.events.publish(todo.Event{Kind: todo.ViewUpdated, ViewID: id})
	}
	return nil
}

// cleanColumn trims c's name and checks the rules that need no stored
// data: the name isn't empty or reserved, type-specific settings are only
// on the types that have them, and the options follow cleanOptions. old
// are the column's options before the change, nil for a new column.
func cleanColumn(c *todo.Column, old []todo.Option) error {
	name, err := cleanName("column", c.Name)
	if err != nil {
		return err
	}
	c.Name = name
	for _, reserved := range []string{todo.TitleColumn, todo.DoneColumn} {
		if strings.EqualFold(name, reserved) {
			return fmt.Errorf("%q is a built-in column: %w", reserved, todo.ErrInvalid)
		}
	}
	if c.HasTime && c.Type != todo.TypeDate {
		return fmt.Errorf("a %s column has no time: %w", c.Type, todo.ErrInvalid)
	}
	if len(c.Options) > 0 && !hasOptions(c.Type) {
		return fmt.Errorf("a %s column has no options: %w", c.Type, todo.ErrInvalid)
	}
	c.Options, err = cleanOptions(c.Options, old)
	return err
}

func hasOptions(t todo.ColumnType) bool {
	return t == todo.TypeSelect || t == todo.TypeMultiSelect
}

// cleanOptions returns opts with their labels trimmed and new options
// (ID 0) given IDs after the highest in use. Labels must not be empty and
// must be unique ignoring case; any other ID must be one of old's, once.
//
// yagni: deleting the highest option and adding another can reuse its ID.
// Harmless, since the delete removed it from every task in the same
// transaction and filters match options by label.
func cleanOptions(opts, old []todo.Option) ([]todo.Option, error) {
	if len(opts) == 0 {
		return nil, nil
	}
	var next todo.OptionID = 1
	for _, o := range slices.Concat(old, opts) {
		next = max(next, o.ID+1)
	}
	out := make([]todo.Option, 0, len(opts))
	for _, o := range opts {
		o.Label = strings.TrimSpace(o.Label)
		if o.Label == "" {
			return nil, fmt.Errorf("option label is empty: %w", todo.ErrInvalid)
		}
		for _, prev := range out {
			if strings.EqualFold(prev.Label, o.Label) {
				return nil, fmt.Errorf("option %q is listed twice: %w", o.Label, todo.ErrInvalid)
			}
			if o.ID != 0 && prev.ID == o.ID {
				return nil, fmt.Errorf("option %d is listed twice: %w", o.ID, todo.ErrInvalid)
			}
		}
		switch {
		case o.ID == 0:
			o.ID = next
			next++
		case !slices.ContainsFunc(old, func(p todo.Option) bool { return p.ID == o.ID }):
			return nil, fmt.Errorf("option %d is not one of the column's: %w", o.ID, todo.ErrInvalid)
		}
		out = append(out, o)
	}
	return out, nil
}

// checkColumnName rejects c's name if another column of its collection
// already has it, ignoring case.
func checkColumnName(ctx context.Context, store Store, c todo.Column) error {
	cols, err := store.ListColumns(ctx, c.CollectionID)
	if err != nil {
		return err
	}
	for _, other := range cols {
		if other.ID != c.ID && strings.EqualFold(other.Name, c.Name) {
			return fmt.Errorf("column %q already exists: %w", other.Name, todo.ErrConflict)
		}
	}
	return nil
}

// columnsOf returns the columns of a collection by ID.
func (s *Service) columnsOf(ctx context.Context, id todo.CollectionID) (map[todo.ColumnID]todo.Column, error) {
	cols, err := s.store.ListColumns(ctx, id)
	if err != nil {
		return nil, err
	}
	byID := make(map[todo.ColumnID]todo.Column, len(cols))
	for _, c := range cols {
		byID[c.ID] = c
	}
	return byID, nil
}

// setValues writes set into values after checking each value against its
// column in cols. An empty value deletes the key: empty values are never
// stored.
func setValues(values map[todo.ColumnID]todo.Value, cols map[todo.ColumnID]todo.Column, set map[todo.ColumnID]todo.Value) error {
	for id, v := range set {
		c, ok := cols[id]
		if !ok {
			return fmt.Errorf("column %d not in the task's collection: %w", id, todo.ErrInvalid)
		}
		v, err := cleanValue(c, v)
		if err != nil {
			return err
		}
		if isEmpty(v) {
			delete(values, id)
		} else {
			values[id] = v
		}
	}
	return nil
}

// cleanValue checks v against its column c and returns it in the form it
// is stored in.
func cleanValue(c todo.Column, v todo.Value) (todo.Value, error) {
	if v == nil || v.Type() != c.Type {
		return nil, fmt.Errorf("column %q holds %s values, not %T: %w", c.Name, c.Type, v, todo.ErrInvalid)
	}
	switch v := v.(type) {
	case todo.Number:
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return nil, fmt.Errorf("column %q: %v is not a number that can be stored: %w", c.Name, v, todo.ErrInvalid)
		}
	case todo.Date:
		if v.IsZero() {
			return v, nil
		}
		if v.HasTime && !c.HasTime {
			return nil, fmt.Errorf("column %q has no time of day: %w", c.Name, todo.ErrInvalid)
		}
		if y := v.Time.Year(); y < 1 || y > 9999 {
			return nil, fmt.Errorf("column %q: year %d is out of range: %w", c.Name, y, todo.ErrInvalid)
		}
		return todo.DateOf(v.Time, v.HasTime), nil
	case todo.Select:
		if _, ok := c.Option(todo.OptionID(v)); v != 0 && !ok {
			return nil, fmt.Errorf("column %q has no option %d: %w", c.Name, v, todo.ErrInvalid)
		}
	case todo.MultiSelect:
		for _, id := range v {
			if _, ok := c.Option(id); !ok {
				return nil, fmt.Errorf("column %q has no option %d: %w", c.Name, id, todo.ErrInvalid)
			}
		}
		var ids todo.MultiSelect
		for _, o := range c.Options {
			if slices.Contains(v, o.ID) {
				ids = append(ids, o.ID)
			}
		}
		return ids, nil
	}
	return v, nil
}

// isEmpty reports whether v is an empty value, stored as no value at all.
func isEmpty(v todo.Value) bool {
	switch v := v.(type) {
	case todo.Text:
		return v == ""
	case todo.Checkbox:
		return !bool(v)
	case todo.Date:
		return v.IsZero()
	case todo.Select:
		return v == 0
	case todo.MultiSelect:
		return len(v) == 0
	}
	return false
}

// nilIfEmpty returns nil for an empty map, so a task with no values always
// reads back the same way.
func nilIfEmpty[K comparable, V any](m map[K]V) map[K]V {
	if len(m) == 0 {
		return nil
	}
	return m
}

// ChangeColumnType implements [todo.Service].
func (s *Service) ChangeColumnType(ctx context.Context, c todo.Column) (todo.Column, error) {
	if !c.Type.Valid() {
		return todo.Column{}, fmt.Errorf("column type %q: %w", c.Type, todo.ErrInvalid)
	}
	c.Options = slices.Clone(c.Options)
	for i := range c.Options {
		c.Options[i].ID = 0
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	var views []todo.ViewID
	err := s.store.InTx(ctx, func(tx Store) error {
		old, err := tx.GetColumn(ctx, c.ID)
		if err != nil {
			return err
		}
		if c.Type == old.Type {
			return fmt.Errorf("column %q is already %s: %w", old.Name, old.Type, todo.ErrInvalid)
		}
		c.Name, c.CollectionID = old.Name, old.CollectionID
		if err := cleanColumn(&c, nil); err != nil {
			return err
		}
		if views, err = unref(ctx, tx, old, true); err != nil {
			return err
		}
		if err := tx.UpdateColumn(ctx, c); err != nil {
			return err
		}
		return tx.ClearValues(ctx, c)
	})
	if err != nil {
		return todo.Column{}, err
	}
	s.events.publish(todo.Event{Kind: todo.ColumnUpdated, CollectionID: c.CollectionID})
	for _, id := range views {
		s.events.publish(todo.Event{Kind: todo.ViewUpdated, ViewID: id})
	}
	return c, nil
}
