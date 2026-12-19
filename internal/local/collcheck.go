package local

import (
	"context"
	"fmt"
	"slices"

	"github.com/dsrosen6/todomux/internal/todo"
)

// SetCheck implements [todo.Service].
func (s *Service) SetCheck(ctx context.Context, id todo.CollectionID, c todo.Check) (todo.Collection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	coll, err := collection(ctx, s.store, id)
	if err != nil {
		return todo.Collection{}, err
	}
	if !c.IsZero() {
		cols, err := s.store.ListColumns(ctx, id)
		if err != nil {
			return todo.Collection{}, err
		}
		i := slices.IndexFunc(cols, func(col todo.Column) bool { return col.ID == c.Column })
		if i < 0 {
			return todo.Collection{}, fmt.Errorf("collection %q has no column %d to check tasks with: %w", coll.Name, c.Column, todo.ErrInvalid)
		}
		if !c.Fits(cols[i]) {
			return todo.Collection{}, fmt.Errorf("collection %q can't check tasks with column %q like that: %w", coll.Name, cols[i].Name, todo.ErrInvalid)
		}
	}
	// None is written even over none, which may be one that comes back with
	// a column in the Trash.
	if err := s.store.SetCheck(ctx, id, c); err != nil {
		return todo.Collection{}, err
	}
	coll.Check = c
	s.events.publish(todo.Event{Kind: todo.CollectionUpdated, CollectionID: id})
	return coll, nil
}

// checkComplete sets the check of column c's collection to c's category
// [todo.CategoryComplete] if it has none, inside tx. c is a Status column
// that fresh has just given [todo.DefaultCategories], of which that is the
// last.
func checkComplete(ctx context.Context, tx Store, c todo.Column) error {
	coll, err := collection(ctx, tx, c.CollectionID)
	if err != nil || !coll.Check.IsZero() {
		return err
	}
	complete := c.Categories[len(c.Categories)-1]
	return tx.SetCheck(ctx, coll.ID, todo.Check{Column: c.ID, Category: complete.ID})
}

// dropCheck removes the check of column c's collection if it names c and
// doesn't fit it any more, inside tx.
func dropCheck(ctx context.Context, tx Store, c todo.Column) error {
	coll, err := collection(ctx, tx, c.CollectionID)
	if err != nil || coll.Check.Column != c.ID || coll.Check.Fits(c) {
		return err
	}
	return tx.SetCheck(ctx, coll.ID, todo.Check{})
}
