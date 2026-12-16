package local

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/dsrosen6/todomux/internal/todo"
)

// AddColumn implements [todo.Service].
func (s *Service) AddColumn(ctx context.Context, c todo.Column) (todo.Column, error) {
	if !c.Type.Valid() {
		return todo.Column{}, fmt.Errorf("column type %q: %w", c.Type, todo.ErrInvalid)
	}
	if err := cleanColumn(&c); err != nil {
		return todo.Column{}, err
	}
	c.ID = 0

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.checkColumnName(ctx, c); err != nil {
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

	old, err := s.store.GetColumn(ctx, c.ID)
	if err != nil {
		return todo.Column{}, err
	}
	if c.Type != old.Type {
		return todo.Column{}, fmt.Errorf("column %q is %s: changing a column's type isn't supported; delete the column and add it again: %w",
			old.Name, old.Type, todo.ErrInvalid)
	}
	c.CollectionID = old.CollectionID
	if err := cleanColumn(&c); err != nil {
		return todo.Column{}, err
	}
	if err := s.checkColumnName(ctx, c); err != nil {
		return todo.Column{}, err
	}
	if err := s.store.UpdateColumn(ctx, c); err != nil {
		return todo.Column{}, err
	}
	s.events.publish(todo.Event{Kind: todo.ColumnUpdated, CollectionID: c.CollectionID})
	return c, nil
}

// DeleteColumn implements [todo.Service].
func (s *Service) DeleteColumn(ctx context.Context, id todo.ColumnID) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	var c todo.Column
	err := s.store.InTx(ctx, func(tx Store) error {
		var err error
		if c, err = tx.GetColumn(ctx, id); err != nil {
			return err
		}
		if err := tx.DeleteColumn(ctx, id); err != nil {
			return err
		}
		// yagni: no filter conditions, sorts or column entries yet to
		// remove references from.
		return tx.ClearValues(ctx, c)
	})
	if err != nil {
		return err
	}
	s.events.publish(todo.Event{Kind: todo.ColumnDeleted, CollectionID: c.CollectionID})
	return nil
}

// cleanColumn trims c's name and checks the rules that need no stored
// data: the name isn't empty or reserved, and type-specific settings are
// only on the types that have them.
func cleanColumn(c *todo.Column) error {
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
	if len(c.Options) > 0 && c.Type != todo.TypeSelect && c.Type != todo.TypeMultiSelect {
		return fmt.Errorf("a %s column has no options: %w", c.Type, todo.ErrInvalid)
	}
	switch c.Type {
	case todo.TypeDate, todo.TypeSelect, todo.TypeMultiSelect:
		// yagni: their values and options arrive with ticket 11.
		return fmt.Errorf("%s columns aren't supported yet: %w", c.Type, todo.ErrInvalid)
	}
	return nil
}

// checkColumnName rejects c's name if another column of its collection
// already has it, ignoring case.
func (s *Service) checkColumnName(ctx context.Context, c todo.Column) error {
	cols, err := s.store.ListColumns(ctx, []todo.CollectionID{c.CollectionID})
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
	cols, err := s.store.ListColumns(ctx, []todo.CollectionID{id})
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
		if v == nil || v.Type() != c.Type {
			return fmt.Errorf("column %q holds %s values, not %T: %w", c.Name, c.Type, v, todo.ErrInvalid)
		}
		if n, ok := v.(todo.Number); ok && (math.IsNaN(float64(n)) || math.IsInf(float64(n), 0)) {
			return fmt.Errorf("column %q: %v is not a number that can be stored: %w", c.Name, n, todo.ErrInvalid)
		}
		if isEmpty(v) {
			delete(values, id)
		} else {
			values[id] = v
		}
	}
	return nil
}

// isEmpty reports whether v is an empty value, stored as no value at all.
func isEmpty(v todo.Value) bool {
	switch v := v.(type) {
	case todo.Text:
		return v == ""
	case todo.Checkbox:
		return !bool(v)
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
