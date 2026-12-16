package local

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/dsrosen6/todomux/internal/todo"
)

// SaveView implements [todo.Service].
func (s *Service) SaveView(ctx context.Context, v todo.View) (todo.View, error) {
	name, err := cleanName("view", v.Name)
	if err != nil {
		return todo.View{}, err
	}
	v.Name = name
	if !v.Type.Valid() {
		return todo.View{}, fmt.Errorf("view type %q: %w", v.Type, todo.ErrInvalid)
	}
	v.Sources = uniq(v.Sources)
	if len(v.Sources) == 0 {
		return todo.View{}, fmt.Errorf("view %q has no sources: %w", v.Name, todo.ErrInvalid)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	collections, err := s.store.ListCollections(ctx)
	if err != nil {
		return todo.View{}, err
	}
	for _, src := range v.Sources {
		if !slices.ContainsFunc(collections, func(c todo.Collection) bool { return c.ID == src }) {
			return todo.View{}, fmt.Errorf("view source collection %d: %w", src, todo.ErrNotFound)
		}
	}
	views, err := s.store.ListViews(ctx)
	if err != nil {
		return todo.View{}, err
	}
	for _, other := range views {
		if other.ID != v.ID && strings.EqualFold(other.Name, v.Name) {
			return todo.View{}, fmt.Errorf("view %q already exists: %w", other.Name, todo.ErrConflict)
		}
	}

	kind := todo.ViewUpdated
	if v.ID == 0 {
		kind = todo.ViewCreated
		if v, err = s.store.CreateView(ctx, v); err != nil {
			return todo.View{}, err
		}
	} else if err := s.store.UpdateView(ctx, v); err != nil {
		return todo.View{}, err
	}
	s.events.publish(todo.Event{Kind: kind, ViewID: v.ID})
	return v, nil
}

// GetView implements [todo.Service].
func (s *Service) GetView(ctx context.Context, id todo.ViewID) (todo.View, error) {
	return s.store.GetView(ctx, id)
}

// ListViews implements [todo.Service].
func (s *Service) ListViews(ctx context.Context) ([]todo.View, error) {
	return s.store.ListViews(ctx)
}

// QueryView implements [todo.Service].
func (s *Service) QueryView(ctx context.Context, id todo.ViewID, opts todo.QueryOptions) (todo.ViewResult, error) {
	v, err := s.store.GetView(ctx, id)
	if err != nil {
		return todo.ViewResult{}, err
	}
	columns, err := s.store.ListColumns(ctx, v.Sources)
	if err != nil {
		return todo.ViewResult{}, err
	}
	tasks, err := s.store.ListTasks(ctx, v.Sources)
	if err != nil {
		return todo.ViewResult{}, err
	}
	return computeView(v, columns, tasks, s.now(), opts.WeekStart), nil
}

// uniq returns ids without repeats, keeping the first of each.
func uniq[T comparable](ids []T) []T {
	var out []T
	for _, id := range ids {
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}
