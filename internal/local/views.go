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
	if !v.Number.Aggregate.Valid() {
		return todo.View{}, fmt.Errorf("view aggregate %q: %w", v.Number.Aggregate, todo.ErrInvalid)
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
	if err := s.checkSorts(ctx, v); err != nil {
		return todo.View{}, err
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

// checkSorts rejects a sort by a Multi-select column of v's sources, or by
// no column at all. A sort by a column the sources lack is kept: it sorts
// nothing, and it applies again if the column's collection becomes a
// source once more.
func (s *Service) checkSorts(ctx context.Context, v todo.View) error {
	if len(v.Sorts) == 0 {
		return nil
	}
	columns, err := s.store.ListColumns(ctx, v.Sources)
	if err != nil {
		return err
	}
	for _, sort := range v.Sorts {
		switch sort.Column {
		case 0:
			return fmt.Errorf("view %q sorts by no column: %w", v.Name, todo.ErrInvalid)
		case todo.TitleColumnID, todo.DoneColumnID:
			continue
		}
		i := slices.IndexFunc(columns, func(c todo.Column) bool { return c.ID == sort.Column })
		if i >= 0 && !columns[i].Type.Sortable() {
			return fmt.Errorf("view %q can't sort by %s column %q: %w", v.Name, columns[i].Type, columns[i].Name, todo.ErrInvalid)
		}
	}
	return nil
}

// GetView implements [todo.Service].
func (s *Service) GetView(ctx context.Context, id todo.ViewID) (todo.View, error) {
	return s.store.GetView(ctx, id)
}

// ListViews implements [todo.Service].
func (s *Service) ListViews(ctx context.Context) ([]todo.View, error) {
	return s.store.ListViews(ctx)
}

// DuplicateView implements [todo.Service].
func (s *Service) DuplicateView(ctx context.Context, id todo.ViewID) (todo.View, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	v, err := s.store.GetView(ctx, id)
	if err != nil {
		return todo.View{}, err
	}
	views, err := s.store.ListViews(ctx)
	if err != nil {
		return todo.View{}, err
	}
	v.ID = 0
	v.Name = copyName(v.Name, views)
	if v, err = s.store.CreateView(ctx, v); err != nil {
		return todo.View{}, err
	}
	s.events.publish(todo.Event{Kind: todo.ViewCreated, ViewID: v.ID})
	return v, nil
}

// copyName returns the first of "<name> copy", "<name> copy 2", "<name>
// copy 3", … that no view in views has, ignoring case.
func copyName(name string, views []todo.View) string {
	taken := func(n string) bool {
		return slices.ContainsFunc(views, func(v todo.View) bool { return strings.EqualFold(v.Name, n) })
	}
	candidate := name + " copy"
	for n := 2; taken(candidate); n++ {
		candidate = fmt.Sprintf("%s copy %d", name, n)
	}
	return candidate
}

// DeleteView implements [todo.Service].
func (s *Service) DeleteView(ctx context.Context, id todo.ViewID) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, err := s.store.GetView(ctx, id); err != nil {
		return err
	}
	canvases, err := s.store.ListCanvases(ctx)
	if err != nil {
		return err
	}
	var changed []todo.Canvas
	for _, c := range canvases {
		root, n := todo.EmptyWidgets(c.Root, id)
		if n > 0 {
			c.Root = root
			changed = append(changed, c)
		}
	}
	err = s.store.InTx(ctx, func(tx Store) error {
		if err := tx.DeleteView(ctx, id); err != nil {
			return err
		}
		for _, c := range changed {
			if err := tx.UpdateCanvas(ctx, c); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.events.publish(todo.Event{Kind: todo.ViewDeleted, ViewID: id})
	for _, c := range changed {
		s.events.publish(todo.Event{Kind: todo.CanvasUpdated, CanvasID: c.ID})
	}
	return nil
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
