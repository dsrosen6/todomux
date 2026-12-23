package local

import (
	"context"
	"slices"
	"strings"

	"github.com/dsrosen6/todomux/internal/todo"
)

// MoveCollection implements [todo.Service].
func (s *Service) MoveCollection(ctx context.Context, id, before todo.CollectionID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	moved, err := s.move(ctx, id, before, order[todo.CollectionID]{
		thing: "collection",
		shown: func(tx Store) (ids []todo.CollectionID, err error) {
			collections, err := tx.ListCollections(ctx)
			for _, c := range collections {
				ids = append(ids, c.ID)
			}
			return ids, err
		},
		all: func(tx Store) ([]todo.CollectionID, error) { return tx.CollectionOrder(ctx) },
		set: func(tx Store, ids []todo.CollectionID) error { return tx.SetCollectionOrder(ctx, ids) },
	})
	if err != nil || !moved {
		return err
	}
	s.events.publish(todo.Event{Kind: todo.CollectionUpdated, CollectionID: id})
	return nil
}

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
		return todo.Collection{}, s.missing(ctx, s.store, todo.InTrash(id), noCollection(id))
	}
	for _, c := range collections {
		if c.ID != id && strings.EqualFold(c.Name, name) {
			return todo.Collection{}, todo.Conflictf("collection %q already exists", c.Name)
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
		return todo.Collection{}, todo.Invalidf("column %d is not a built-in column", column)
	}
	name, err := cleanName("column", name)
	if err != nil {
		return todo.Collection{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	c, err := s.collection(ctx, s.store, id)
	if err != nil {
		return todo.Collection{}, err
	}
	cols, err := s.store.ListColumns(ctx, id)
	if err != nil {
		return todo.Collection{}, err
	}
	for _, other := range append(cols, c.BuiltIns()...) {
		if other.ID != column && strings.EqualFold(other.Name, name) {
			return todo.Collection{}, todo.Conflictf("column %q already exists", other.Name)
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

func noCollection(id todo.CollectionID) error {
	return todo.NotFoundf("there is no collection %d", id)
}

// collection is the function collection for an ID a client gave: the error
// says so when that is in the Trash.
func (s *Service) collection(ctx context.Context, store Store, id todo.CollectionID) (todo.Collection, error) {
	c, err := collection(ctx, store, id)
	return c, s.missing(ctx, store, todo.InTrash(id), err)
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
		return todo.Collection{}, noCollection(id)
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
		now      = s.now()
	)
	err := s.store.InTx(ctx, func(tx Store) error {
		collections, err := tx.ListCollections(ctx)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(collections, func(c todo.Collection) bool { return c.ID == id }) {
			return s.missing(ctx, tx, todo.InTrash(id), noCollection(id))
		}

		// Only the collection's own views refer to its columns, and they
		// go with it. Its tasks and columns need no mark of their own:
		// nothing reaches them but through it.
		views, err := tx.ListViews(ctx)
		if err != nil {
			return err
		}
		for _, v := range views {
			if v.Collection != id {
				continue
			}
			if err := tx.Trash(ctx, todo.InTrash(v.ID), now, true); err != nil {
				return err
			}
			deleted = append(deleted, v.ID)
		}

		all, err := tx.ListCanvases(ctx)
		if err != nil {
			return err
		}
		canvases = canvasesShowing(all, deleted...)
		return tx.Trash(ctx, todo.InTrash(id), now, false)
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
