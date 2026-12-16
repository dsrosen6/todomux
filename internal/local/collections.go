package local

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/dsrosen6/todomux/internal/todo"
)

// RenameCollection implements [todo.Service].
func (s *Service) RenameCollection(ctx context.Context, id todo.CollectionID, name string) (todo.Collection, error) {
	name, err := cleanName("collection", name)
	if err != nil {
		return todo.Collection{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	collections, err := s.store.ListCollections(ctx)
	if err != nil {
		return todo.Collection{}, err
	}
	i := slices.IndexFunc(collections, func(c todo.Collection) bool { return c.ID == id })
	if i < 0 {
		return todo.Collection{}, fmt.Errorf("collection %d: %w", id, todo.ErrNotFound)
	}
	for _, c := range collections {
		if c.ID != id && strings.EqualFold(c.Name, name) {
			return todo.Collection{}, fmt.Errorf("collection %q already exists: %w", c.Name, todo.ErrConflict)
		}
	}
	if err := s.store.RenameCollection(ctx, id, name); err != nil {
		return todo.Collection{}, err
	}
	c := collections[i]
	c.Name = name
	s.events.publish(todo.Event{Kind: todo.CollectionUpdated, CollectionID: id})
	return c, nil
}

// RenameBuiltIn implements [todo.Service].
func (s *Service) RenameBuiltIn(ctx context.Context, id todo.CollectionID, column todo.ColumnID, name string) (todo.Collection, error) {
	if !todo.IsBuiltIn(column) {
		return todo.Collection{}, fmt.Errorf("column %d is not a built-in column: %w", column, todo.ErrInvalid)
	}
	name, err := cleanName("column", name)
	if err != nil {
		return todo.Collection{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	c, err := collection(ctx, s.store, id)
	if err != nil {
		return todo.Collection{}, err
	}
	cols, err := s.store.ListColumns(ctx, id)
	if err != nil {
		return todo.Collection{}, err
	}
	for _, other := range append(cols, c.BuiltIns()...) {
		if other.ID != column && strings.EqualFold(other.Name, name) {
			return todo.Collection{}, fmt.Errorf("column %q already exists: %w", other.Name, todo.ErrConflict)
		}
	}
	if b, _ := c.BuiltIn(column); name == b.Name {
		return c, nil
	}
	c = c.WithBuiltInName(column, name)
	if err := s.store.RenameBuiltIns(ctx, c); err != nil {
		return todo.Collection{}, err
	}
	s.events.publish(todo.Event{Kind: todo.CollectionUpdated, CollectionID: id})
	return c, nil
}

// collection returns the collection with the given ID, or an error
// wrapping [todo.ErrNotFound].
func collection(ctx context.Context, store Store, id todo.CollectionID) (todo.Collection, error) {
	collections, err := store.ListCollections(ctx)
	if err != nil {
		return todo.Collection{}, err
	}
	i := slices.IndexFunc(collections, func(c todo.Collection) bool { return c.ID == id })
	if i < 0 {
		return todo.Collection{}, fmt.Errorf("collection %d: %w", id, todo.ErrNotFound)
	}
	return collections[i], nil
}

// DeleteCollection implements [todo.Service].
func (s *Service) DeleteCollection(ctx context.Context, id todo.CollectionID) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	var (
		deleted  []todo.ViewID
		canvases []todo.CanvasID
	)
	err := s.store.InTx(ctx, func(tx Store) error {
		collections, err := tx.ListCollections(ctx)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(collections, func(c todo.Collection) bool { return c.ID == id }) {
			return fmt.Errorf("collection %d: %w", id, todo.ErrNotFound)
		}

		// Only the collection's own views refer to its columns, and they
		// go with it.
		views, err := tx.ListViews(ctx)
		if err != nil {
			return err
		}
		for _, v := range views {
			if v.Collection != id {
				continue
			}
			if err := tx.DeleteView(ctx, v.ID); err != nil {
				return err
			}
			deleted = append(deleted, v.ID)
		}

		if len(deleted) > 0 {
			all, err := tx.ListCanvases(ctx)
			if err != nil {
				return err
			}
			for _, c := range all {
				n := 0
				for _, v := range deleted {
					var k int
					c.Root, k = todo.EmptyWidgets(c.Root, v)
					n += k
				}
				if n == 0 {
					continue
				}
				if err := tx.UpdateCanvas(ctx, c); err != nil {
					return err
				}
				canvases = append(canvases, c.ID)
			}
		}
		return tx.DeleteCollection(ctx, id)
	})
	if err != nil {
		return err
	}

	// Deleted views first, so that a client empties their widgets before
	// anything prompts it to query them.
	for _, v := range deleted {
		s.events.publish(todo.Event{Kind: todo.ViewDeleted, ViewID: v})
	}
	s.events.publish(todo.Event{Kind: todo.CollectionDeleted, CollectionID: id})
	for _, c := range canvases {
		s.events.publish(todo.Event{Kind: todo.CanvasUpdated, CanvasID: c})
	}
	return nil
}
