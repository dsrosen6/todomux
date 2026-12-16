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

// DeleteCollection implements [todo.Service].
func (s *Service) DeleteCollection(ctx context.Context, id todo.CollectionID) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	var (
		updated  []todo.ViewID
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

		// References to the collection's columns first, while the views
		// still draw on it: they move to members in other sources, or go.
		columns, err := tx.ListColumns(ctx, []todo.CollectionID{id})
		if err != nil {
			return err
		}
		for _, c := range columns {
			vs, err := unrefColumn(ctx, tx, c)
			if err != nil {
				return err
			}
			updated = append(updated, vs...)
		}

		views, err := tx.ListViews(ctx)
		if err != nil {
			return err
		}
		for _, v := range views {
			if !slices.Contains(v.Sources, id) {
				continue
			}
			if len(v.Sources) == 1 {
				if err := tx.DeleteView(ctx, v.ID); err != nil {
					return err
				}
				deleted = append(deleted, v.ID)
				continue
			}
			v.Sources = slices.DeleteFunc(v.Sources, func(src todo.CollectionID) bool { return src == id })
			if err := tx.UpdateView(ctx, v); err != nil {
				return err
			}
			updated = append(updated, v.ID)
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
	for _, v := range uniq(updated) {
		if !slices.Contains(deleted, v) {
			s.events.publish(todo.Event{Kind: todo.ViewUpdated, ViewID: v})
		}
	}
	s.events.publish(todo.Event{Kind: todo.CollectionDeleted, CollectionID: id})
	for _, c := range canvases {
		s.events.publish(todo.Event{Kind: todo.CanvasUpdated, CanvasID: c})
	}
	return nil
}
